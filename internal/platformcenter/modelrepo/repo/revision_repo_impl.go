package repo

import (
	"context"
	"errors"
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	modelrepoapi "gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/debug"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/domain"

	"gorm.io/gorm"
)

// modelRevisionRepoImpl 模型版本数据访问实现
type modelRevisionRepoImpl struct {
	db *gorm.DB
}

// NewModelRevisionRepo 创建模型版本数据访问实例
func NewModelRevisionRepo(db *gorm.DB) ModelRevisionRepo {
	return &modelRevisionRepoImpl{
		db: db,
	}
}

// CreateModelRevision 创建模型版本
func (r *modelRevisionRepoImpl) CreateModelRevision(
	ctx context.Context,
	tx *gorm.DB,
	revision *domain.ModelRevisionEntity,
) (*domain.ModelRevisionEntity, error) {
	if revision == nil {
		return nil, fmt.Errorf("%w: revision entity is nil", api.ErrInternal)
	}

	// 使用传入的事务或默认数据库连接
	db := tx
	if db == nil {
		db = r.db
	}

	// 记录实体详细信息
	debug.LogModelRevisionEntity(ctx, revision)

	// 验证实体
	if err := debug.ValidateModelRevisionForCreation(ctx, revision); err != nil {
		trace.GetLogger(ctx).Debugf("Validation failed: %v", err)
		return nil, fmt.Errorf("%w: %w", api.ErrValidation, err)
	}

	// 检查ModelID对应的模型是否存在
	var modelExists bool
	if err := db.WithContext(ctx).Model(&domain.ModelEntity{}).Select("count(*) > 0").Where("id = ?", revision.ModelID).Find(&modelExists).Error; err != nil {
		trace.GetLogger(ctx).Debugf("Failed to check model existence: %v", err)
		return nil, fmt.Errorf("failed to check model existence: %w", err)
	}
	if !modelExists {
		trace.GetLogger(ctx).Debugf("Model with ID %s does not exist", revision.ModelID.String())
		return nil, fmt.Errorf("model with id %s does not exist", revision.ModelID.String())
	}

	// 检查SourceID对应的源是否存在
	var sourceExists bool
	if err := db.WithContext(ctx).Model(&domain.ModelRevisionSourceEntity{}).Select("count(*) > 0").Where("id = ?", revision.SourceID).Find(&sourceExists).Error; err != nil {
		trace.GetLogger(ctx).Debugf("Failed to check source existence: %v", err)
		return nil, fmt.Errorf("failed to check source existence: %w", err)
	}
	if !sourceExists {
		trace.GetLogger(ctx).Debugf("Source with ID %s does not exist", revision.SourceID.String())
		return nil, fmt.Errorf("source with id %s does not exist", revision.SourceID.String())
	}

	// 执行创建操作
	if err := db.WithContext(ctx).Create(revision).Error; err != nil {
		trace.GetLogger(ctx).Debugf("Failed to create model revision: %v", err)
		return nil, fmt.Errorf("failed to create model revision: %w", err)
	}

	trace.GetLogger(ctx).Debugf("Successfully created model revision with ID: %s", revision.ID.String())
	return revision, nil
}

// GetModelRevisionByID 根据ID获取模型版本
func (r *modelRevisionRepoImpl) GetModelRevisionByID(
	ctx context.Context,
	tx *gorm.DB,
	id *types.UUID,
) (*domain.ModelRevisionEntity, error) {
	if id == nil {
		return nil, fmt.Errorf("%w: revision id is nil", api.ErrValidation)
	}

	db := tx
	if db == nil {
		db = r.db
	}

	var revision domain.ModelRevisionEntity
	if err := db.WithContext(ctx).Where("id = ?", id).First(&revision).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, api.ErrNotFound
		}
		return nil, fmt.Errorf("failed to get revision by id: %w", err)
	}

	return &revision, nil
}

// GetModelRevisionByNameAndModelID 根据模型ID和版本名称获取模型版本
func (r *modelRevisionRepoImpl) GetModelRevisionByNameAndModelID(
	ctx context.Context,
	tx *gorm.DB,
	modelID *types.UUID,
	name string,
) (*domain.ModelRevisionEntity, error) {
	if modelID == nil {
		return nil, fmt.Errorf("%w: model id is nil", api.ErrValidation)
	}
	if name == "" {
		return nil, fmt.Errorf("%w: revision name is empty", api.ErrValidation)
	}

	db := tx
	if db == nil {
		db = r.db
	}

	var revision domain.ModelRevisionEntity
	if err := db.WithContext(ctx).Where("model_id = ? AND name = ?", modelID, name).First(&revision).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, api.ErrNotFound
		}
		return nil, fmt.Errorf("failed to get revision by name and model id: %w", err)
	}

	return &revision, nil
}

// UpdateRevisionState 更新模型版本状态
func (r *modelRevisionRepoImpl) UpdateRevisionState(
	ctx context.Context,
	tx *gorm.DB,
	revisionID types.UUID,
	state types.RevisionState,
) error {
	db := tx
	if db == nil {
		db = r.db
	}

	// 直接使用GORM更新revision状态
	result := db.WithContext(ctx).
		Model(&domain.ModelRevisionEntity{}).
		Where("id = ?", revisionID).
		Update("state", string(state))

	if result.Error != nil {
		return fmt.Errorf("failed to update revision state: %w", result.Error)
	}

	if result.RowsAffected == 0 {
		return fmt.Errorf("no revision found for revision_id: %s", revisionID)
	}

	return nil
}

// UpdateRevisionSourceStatus 更新模型版本源状态
func (r *modelRevisionRepoImpl) UpdateRevisionSourceStatus(
	ctx context.Context,
	tx *gorm.DB,
	revisionID types.UUID,
	status types.RevisionSourceStatus,
) error {
	db := tx
	if db == nil {
		db = r.db
	}

	// 直接使用GORM更新revision source状态
	result := db.WithContext(ctx).
		Model(&domain.ModelRevisionSourceEntity{}).
		Where("revision_id = ?", revisionID).
		Update("status", status)

	if result.Error != nil {
		return fmt.Errorf("failed to update revision source status: %w", result.Error)
	}

	if result.RowsAffected == 0 {
		return fmt.Errorf("no revision source found for revision_id: %s", revisionID)
	}

	return nil
}

// GetFileStoragePathByModelAndRevision 根据模型ID和版本ID获取文件存储路径
func (r *modelRevisionRepoImpl) GetFileStoragePathByModelAndRevision(
	ctx context.Context,
	tx *gorm.DB,
	modelID, revisionID types.UUID,
) (string, error) {
	db := tx
	if db == nil {
		db = r.db
	}

	// 首先查询ModelRevisionEntity获取SourceID
	var revision domain.ModelRevisionEntity
	if err := db.WithContext(ctx).Where("model_id = ? AND id = ?", modelID, revisionID).First(&revision).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", fmt.Errorf("%w: model revision not found", api.ErrNotFound)
		}
		return "", fmt.Errorf("failed to get model revision: %w", err)
	}

	// 然后根据SourceID查询ModelRevisionSourceEntity获取FileStoragePath
	var source domain.ModelRevisionSourceEntity
	if err := db.WithContext(ctx).Where("id = ?", revision.SourceID).First(&source).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", fmt.Errorf("%w: model revision source not found", api.ErrNotFound)
		}
		return "", fmt.Errorf("failed to get model revision source: %w", err)
	}

	return source.FileStoragePath, nil
}

// UpdateModelRevision 更新模型版本
func (r *modelRevisionRepoImpl) UpdateModelRevision(
	ctx context.Context,
	tx *gorm.DB,
	revision *domain.ModelRevisionEntity,
) (*domain.ModelRevisionEntity, error) {
	if revision == nil {
		return nil, fmt.Errorf("%w: revision entity is nil", api.ErrInternal)
	}

	db := tx
	if db == nil {
		db = r.db
	}

	if err := db.WithContext(ctx).Save(revision).Error; err != nil {
		return nil, fmt.Errorf("failed to update revision: %w", err)
	}

	return revision, nil
}

// DeleteModelRevision 删除模型版本
func (r *modelRevisionRepoImpl) DeleteModelRevision(ctx context.Context, tx *gorm.DB, id *types.UUID) error {
	if id == nil {
		return fmt.Errorf("%w: revision id is nil", api.ErrValidation)
	}

	db := tx
	if db == nil {
		db = r.db
	}

	if err := db.WithContext(ctx).Where("id = ?", id).Delete(&domain.ModelRevisionEntity{}).Error; err != nil {
		return fmt.Errorf("failed to delete revision: %w", err)
	}

	return nil
}

// ListModelRevisions 列出模型版本
func (r *modelRevisionRepoImpl) ListModelRevisions(
	ctx context.Context,
	tx *gorm.DB,
	req *modelrepoapi.ListModelRevisionsRequest,
) ([]*domain.ModelRevisionEntity, error) {
	if req == nil {
		return nil, fmt.Errorf("%w: request is nil", api.ErrValidation)
	}

	if req.ModelID == "" {
		return nil, fmt.Errorf("%w: model id is required", api.ErrValidation)
	}

	// 解析ModelID
	modelUUID, err := types.ParseUUID(req.ModelID)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid model id: %w", api.ErrValidation, err)
	}

	db := tx
	if db == nil {
		db = r.db
	}

	// 构建查询 - 使用GORM的软删除机制
	query := db.WithContext(ctx).Where("model_id = ?", modelUUID)

	// 应用分页
	if req.Paging != nil {
		if req.Paging.Page > 1 && req.Paging.PageSize > 0 {
			offset := (req.Paging.Page - 1) * req.Paging.PageSize
			query = query.Offset(int(offset))
		}
		if req.Paging.PageSize > 0 {
			query = query.Limit(int(req.Paging.PageSize))
		}
	}

	// 按创建时间倒序排列
	query = query.Order("created_at DESC")

	// 执行查询
	var revisions []*domain.ModelRevisionEntity
	if err := query.Find(&revisions).Error; err != nil {
		return nil, fmt.Errorf("failed to list revisions: %w", err)
	}

	// 添加调试日志
	fmt.Printf("DEBUG: ListModelRevisions for model %s, found %d revisions\n", modelUUID.String(), len(revisions))
	for i, rev := range revisions {
		fmt.Printf("DEBUG: Revision %d: ID=%s, Name=%s, State=%s, DeletedAt=%v\n",
			i, rev.ID.String(), rev.Name, rev.State, rev.DeletedAt)
	}

	return revisions, nil
}

// GetLatestModelRevision 获取模型的最新版本
func (r *modelRevisionRepoImpl) GetLatestModelRevision(
	ctx context.Context,
	tx *gorm.DB,
	modelID *types.UUID,
) (*domain.ModelRevisionEntity, error) {
	if modelID == nil {
		return nil, fmt.Errorf("%w: model id is nil", api.ErrValidation)
	}

	db := tx
	if db == nil {
		db = r.db
	}

	var revision domain.ModelRevisionEntity
	if err := db.WithContext(ctx).Where("model_id = ?", modelID).Order("created_at DESC").First(&revision).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, api.ErrNotFound
		}
		return nil, fmt.Errorf("failed to get latest revision: %w", err)
	}

	return &revision, nil
}

// BatchGetModelRevisionQuotaUsages 获取模型版本配额占用情况
func (r *modelRevisionRepoImpl) BatchGetModelRevisionQuotaUsages(
	ctx context.Context,
	db *gorm.DB,
	conditions map[string]interface{},
) ([]*ModelRevisionQuotaUsage, error) {
	if db == nil {
		db = r.db
	}

	// 构建查询SQL，关联模型表和版本表
	query := db.WithContext(ctx).
		Table("model_revisions mr").
		Select(`
			mr.id as revision_id,
			mr.model_id,
			m.organization_id,
			m.project_id,
			m.owner_id,
			m.owner_type,
			mr.total_size::bigint as total_size
		`).
		Joins("LEFT JOIN models m ON mr.model_id = m.id").
		Where("mr.state IN ?", conditions["states"])

	// 添加其他过滤条件
	if orgID, exists := conditions["organization_id"]; exists {
		query = query.Where("m.organization_id = ?", orgID)
	}
	if projectID, exists := conditions["project_id"]; exists {
		query = query.Where("m.project_id = ?", projectID)
	}
	if ownerID, exists := conditions["owner_id"]; exists {
		query = query.Where("m.owner_id = ?", ownerID)
	}
	if ownerType, exists := conditions["owner_type"]; exists {
		query = query.Where("m.owner_type = ?", ownerType)
	}

	// 执行查询
	var quotaUsages []*ModelRevisionQuotaUsage
	if err := query.Find(&quotaUsages).Error; err != nil {
		return nil, fmt.Errorf("failed to get model revision quota usage: %w", err)
	}

	return quotaUsages, nil
}

// BatchGetModelRevisionPaths 批量查询模型版本路径信息
func (r *modelRevisionRepoImpl) BatchGetModelRevisionPaths(
	ctx context.Context,
	db *gorm.DB,
	revisionIDs []string,
) ([]*ModelRevisionPathInfo, []string, error) {
	if db == nil {
		db = r.db
	}

	if len(revisionIDs) == 0 {
		return []*ModelRevisionPathInfo{}, []string{}, nil
	}

	// 构建查询SQL，只查询需要的字段
	query := db.WithContext(ctx).
		Table("model_revisions").
		Select("id as revision_id, model_id, file_mount_path").
		Where("id IN ?", revisionIDs)

	// 执行查询
	var revisionInfos []*ModelRevisionPathInfo
	if err := query.Find(&revisionInfos).Error; err != nil {
		return nil, nil, fmt.Errorf("failed to batch get model revision paths: %w", err)
	}

	// 找出未找到的版本ID
	foundIDs := make(map[string]bool)
	for _, info := range revisionInfos {
		foundIDs[info.RevisionID] = true
	}

	var notFoundIDs []string
	for _, id := range revisionIDs {
		if !foundIDs[id] {
			notFoundIDs = append(notFoundIDs, id)
		}
	}

	return revisionInfos, notFoundIDs, nil
}
