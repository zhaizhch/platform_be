package repo

import (
	"context"
	"errors"
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	modelrepoapi "gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/debug"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/domain"

	"go.uber.org/zap"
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
	debug.LogModelRevisionEntity(revision)

	// 验证实体
	if err := debug.ValidateModelRevisionForCreation(revision); err != nil {
		zap.S().Debugf("Validation failed: %v", err)
		return nil, fmt.Errorf("%w: %w", api.ErrValidation, err)
	}

	// 检查ModelID对应的模型是否存在
	var modelExists bool
	if err := db.WithContext(ctx).Model(&domain.ModelEntity{}).Select("count(*) > 0").Where("id = ?", revision.ModelID).Find(&modelExists).Error; err != nil {
		zap.S().Debugf("Failed to check model existence: %v", err)
		return nil, fmt.Errorf("failed to check model existence: %w", err)
	}
	if !modelExists {
		zap.S().Debugf("Model with ID %s does not exist", revision.ModelID.String())
		return nil, fmt.Errorf("model with id %s does not exist", revision.ModelID.String())
	}

	// 检查SourceID对应的源是否存在
	var sourceExists bool
	if err := db.WithContext(ctx).Model(&domain.ModelRevisionSourceEntity{}).Select("count(*) > 0").Where("id = ?", revision.SourceID).Find(&sourceExists).Error; err != nil {
		zap.S().Debugf("Failed to check source existence: %v", err)
		return nil, fmt.Errorf("failed to check source existence: %w", err)
	}
	if !sourceExists {
		zap.S().Debugf("Source with ID %s does not exist", revision.SourceID.String())
		return nil, fmt.Errorf("source with id %s does not exist", revision.SourceID.String())
	}

	// 执行创建操作
	if err := db.WithContext(ctx).Create(revision).Error; err != nil {
		zap.S().Debugf("Failed to create model revision: %v", err)
		return nil, fmt.Errorf("failed to create model revision: %w", err)
	}

	zap.S().Debugf("Successfully created model revision with ID: %s", revision.ID.String())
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
