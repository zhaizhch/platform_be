package repo

import (
	"context"
	"errors"
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/constants"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/domain"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// DeleteRecommendationsForModel 删除模型对应的 recommendations 行。
func (r *modelRepoImpl) DeleteRecommendationsForModel(ctx context.Context, tx *gorm.DB, modelID types.UUID) error {
	db := tx
	if db == nil {
		db = r.db
	}
	return db.WithContext(ctx).
		Where("recommend_type = ? AND entity_id = ?", domain.RecommendTypeModel, modelID).
		Delete(&domain.RecommendationEntity{}).Error
}

// UpsertModelRecommendation 插入或更新推荐运营记录。
func (r *modelRepoImpl) UpsertModelRecommendation(
	ctx context.Context,
	tx *gorm.DB,
	rec *domain.RecommendationEntity,
) error {
	if rec == nil {
		return fmt.Errorf("%w: recommendation entity is nil", domain.ErrEntityNil)
	}
	db := tx
	if db == nil {
		db = r.db
	}
	// SELECT ... FOR UPDATE 处理“已有记录”的并发更新冲突；
	// ON CONFLICT 处理“无记录时并发插入”的冲突。
	var existing domain.RecommendationEntity
	err := db.WithContext(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("recommend_type = ? AND entity_id = ?", rec.RecommendType, rec.EntityID).
		First(&existing).Error
	if err == nil {
		updates := map[string]interface{}{
			"slogan":         rec.Slogan,
			"image_id":       rec.ImageID,
			"operator":       rec.Operator,
			"recommended_at": rec.RecommendedAt,
		}
		return db.WithContext(ctx).Model(&existing).Updates(updates).Error
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	if rec.ID == (types.UUID{}) {
		rec.ID = types.NewUUID()
	}
	return db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns: []clause.Column{
			{Name: "recommend_type"},
			{Name: "entity_id"},
		},
		DoUpdates: clause.AssignmentColumns([]string{
			"slogan",
			"image_id",
			"operator",
			"recommended_at",
		}),
	}).Create(rec).Error
}

// HasAtLeastPlatformModelsWithRecommendScore 判断平台共享模型中 recommend_score!=0 的数量是否达到阈值。
func (r *modelRepoImpl) HasAtLeastPlatformModelsWithRecommendScore(
	ctx context.Context,
	tx *gorm.DB,
	excludeID *types.UUID,
	minRequired int,
) (bool, error) {
	if minRequired <= 0 {
		return true, nil
	}
	db := tx
	if db == nil {
		db = r.db
	}
	q := db.WithContext(ctx).Model(&domain.ModelEntity{}).
		Select("id").
		Where("deleted_at IS NULL").
		Where("owner_type = ?", int32(types.OwnerTypePlatform)).
		Where("organization_id IS NULL").
		Where("project_id IS NULL").
		Where("recommend_score <> 0")
	if excludeID != nil {
		q = q.Where("id <> ?", excludeID)
	}
	var ids []types.UUID
	if err := q.Limit(minRequired).Pluck("id", &ids).Error; err != nil {
		return false, err
	}
	return len(ids) >= minRequired, nil
}

func (r *modelRepoImpl) listPlatformRecommendedModelIDs(
	ctx context.Context,
	db *gorm.DB,
	withRecTieBreak bool,
	limit, offset int,
	nonZeroScoreOnly bool,
	filterConditions map[string]interface{},
) ([]types.UUID, error) {
	q := db.WithContext(ctx).Table("models AS m").
		Select("m.id").
		Where("m.deleted_at IS NULL").
		Where("m.owner_type = ?", int32(types.OwnerTypePlatform)).
		Where("m.organization_id IS NULL").
		Where("m.project_id IS NULL")
	if nonZeroScoreOnly {
		q = q.Where("m.recommend_score <> 0")
	}
	if len(filterConditions) > 0 {
		q = r.applyQueryConditions(ctx, q, filterConditions)
	}
	if withRecTieBreak {
		q = q.Joins(`LEFT JOIN recommendations AS r ON r.entity_id = m.id AND r.recommend_type = ?`, domain.RecommendTypeModel).
			Order("m.recommend_score DESC").
			Order("COALESCE(r.recommended_at, m.updated_at) DESC")
	} else {
		q = q.Order("m.recommend_score DESC")
	}
	if offset > 0 {
		q = q.Offset(offset)
	}
	if limit > 0 {
		q = q.Limit(limit)
	}
	var ids []types.UUID
	if err := q.Pluck("m.id", &ids).Error; err != nil {
		return nil, err
	}
	return ids, nil
}

func loadModelsByIDsInOrder(ctx context.Context, db *gorm.DB, ids []types.UUID) ([]*domain.ModelEntity, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var list []*domain.ModelEntity
	if err := db.WithContext(ctx).Where("id IN ?", ids).Find(&list).Error; err != nil {
		return nil, err
	}
	byID := make(map[string]*domain.ModelEntity, len(list))
	for _, e := range list {
		byID[e.ID.String()] = e
	}
	out := make([]*domain.ModelEntity, 0, len(ids))
	for _, id := range ids {
		if e := byID[id.String()]; e != nil {
			out = append(out, e)
		}
	}
	return out, nil
}

func loadRecommendationsForModels(
	ctx context.Context,
	db *gorm.DB,
	modelIDs []types.UUID,
) (map[string]*domain.RecommendationEntity, error) {
	if len(modelIDs) == 0 {
		return map[string]*domain.RecommendationEntity{}, nil
	}
	var recs []domain.RecommendationEntity
	if err := db.WithContext(ctx).
		Where("recommend_type = ? AND entity_id IN ?", domain.RecommendTypeModel, modelIDs).
		Find(&recs).Error; err != nil {
		return nil, err
	}
	m := make(map[string]*domain.RecommendationEntity, len(recs))
	for i := range recs {
		row := &recs[i]
		m[row.EntityID.String()] = row
	}
	return m, nil
}

// ListPlatformRecommendedModels 实现设计文档中的三种 mode（constants.RecommendModeTop / constants.RecommendModeGeneral / constants.RecommendModeAll）。
//
//nolint:funlen // 函数较长，但逻辑清晰
func (r *modelRepoImpl) ListPlatformRecommendedModels(
	ctx context.Context,
	tx *gorm.DB,
	mode string,
	topK, topN int,
	pageNo, pageSize int32,
	filterConditions map[string]interface{},
) ([]*domain.RecommendedModelRow, int64, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	var (
		ids         []types.UUID
		total       int64
		includeMeta bool
		err         error
	)
	switch mode {
	case constants.RecommendModeTop:
		includeMeta = true
		ids, err = r.listPlatformRecommendedModelIDs(ctx, db, true, topK, 0, true, nil)
		total = int64(len(ids))
	case constants.RecommendModeGeneral:
		includeMeta = false
		ids, err = r.listPlatformRecommendedModelIDs(ctx, db, false, topN, 0, true, filterConditions)
		total = int64(len(ids))
	case constants.RecommendModeAll:
		includeMeta = true
		base := db.WithContext(ctx).Table("models AS m").
			Where("deleted_at IS NULL").
			Where("owner_type = ?", int32(types.OwnerTypePlatform)).
			Where("organization_id IS NULL").
			Where("project_id IS NULL")
		if len(filterConditions) > 0 {
			base = r.applyQueryConditions(ctx, base, filterConditions)
		}
		if err := base.Count(&total).Error; err != nil {
			return nil, 0, err
		}
		pn, ps := pageNo, pageSize
		if pn < 1 {
			pn = 1
		}
		if ps < 1 {
			ps = 20
		}
		off := int((pn - 1) * ps)
		ids, err = r.listPlatformRecommendedModelIDs(ctx, db, true, int(ps), off, false, filterConditions)
	default:
		return nil, 0, fmt.Errorf("%w: unknown recommended list mode %q", domain.ErrInvalidParameter, mode)
	}
	if err != nil {
		return nil, 0, err
	}
	modelsOrdered, err := loadModelsByIDsInOrder(ctx, db, ids)
	if err != nil {
		return nil, 0, err
	}
	var recMap map[string]*domain.RecommendationEntity
	if includeMeta && len(ids) > 0 {
		recMap, err = loadRecommendationsForModels(ctx, db, ids)
		if err != nil {
			return nil, 0, err
		}
	} else {
		recMap = map[string]*domain.RecommendationEntity{}
	}
	rows := make([]*domain.RecommendedModelRow, 0, len(modelsOrdered))
	for _, mdl := range modelsOrdered {
		row := &domain.RecommendedModelRow{Model: mdl}
		if includeMeta {
			if rec := recMap[mdl.ID.String()]; rec != nil {
				row.Slogan = rec.Slogan
				row.ImageID = rec.ImageID
				t := rec.RecommendedAt
				row.RecommendedAt = &t
				op := rec.Operator
				row.Operator = &op
			}
		}
		rows = append(rows, row)
	}
	return rows, total, nil
}

// PlatformTopRecommendModelIDSet 首推 TopK id 集合。
func (r *modelRepoImpl) PlatformTopRecommendModelIDSet(
	ctx context.Context,
	tx *gorm.DB,
	topK int,
) (map[string]struct{}, error) {
	return r.platformRecommendModelIDSet(ctx, tx, true, topK)
}

// PlatformGeneralRecommendModelIDSet 一般推荐 TopN id 集合。
func (r *modelRepoImpl) PlatformGeneralRecommendModelIDSet(
	ctx context.Context,
	tx *gorm.DB,
	topN int,
) (map[string]struct{}, error) {
	return r.platformRecommendModelIDSet(ctx, tx, false, topN)
}

func (r *modelRepoImpl) platformRecommendModelIDSet(
	ctx context.Context,
	tx *gorm.DB,
	withRecTieBreak bool,
	limit int,
) (map[string]struct{}, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	ids, err := r.listPlatformRecommendedModelIDs(ctx, db, withRecTieBreak, limit, 0, true, nil)
	if err != nil {
		return nil, err
	}
	m := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		m[id.String()] = struct{}{}
	}
	return m, nil
}
