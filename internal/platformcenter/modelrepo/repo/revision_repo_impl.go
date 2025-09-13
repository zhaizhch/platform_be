package repo

import (
	"context"
	"errors"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	pkgerrors "gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/api"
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
		return nil, pkgerrors.NewRPCErrorf(codes.InvalidArguments, "revision entity is nil")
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
		return nil, pkgerrors.NewRPCErrorf(codes.InvalidArguments, "validation failed: %v", err)
	}

	// 检查ModelID对应的模型是否存在
	var modelExists bool
	if err := db.WithContext(ctx).Model(&domain.ModelEntity{}).Select("count(*) > 0").Where("id = ?", revision.ModelID).Find(&modelExists).Error; err != nil {
		zap.S().Debugf("Failed to check model existence: %v", err)
		return nil, pkgerrors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"failed to check model existence: %v",
			err,
		)
	}
	if !modelExists {
		zap.S().Debugf("Model with ID %s does not exist", revision.ModelID.String())
		return nil, pkgerrors.NewRPCErrorf(
			codes.InvalidArguments,
			"model with id %s does not exist",
			revision.ModelID.String(),
		)
	}

	// 检查SourceID对应的源是否存在
	var sourceExists bool
	if err := db.WithContext(ctx).Model(&domain.ModelRevisionSourceEntity{}).Select("count(*) > 0").Where("id = ?", revision.SourceID).Find(&sourceExists).Error; err != nil {
		zap.S().Debugf("Failed to check source existence: %v", err)
		return nil, pkgerrors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"failed to check source existence: %v",
			err,
		)
	}
	if !sourceExists {
		zap.S().Debugf("Source with ID %s does not exist", revision.SourceID.String())
		return nil, pkgerrors.NewRPCErrorf(
			codes.InvalidArguments,
			"source with id %s does not exist",
			revision.SourceID.String(),
		)
	}

	// 执行创建操作
	if err := db.WithContext(ctx).Create(revision).Error; err != nil {
		zap.S().Debugf("Failed to create model revision: %v", err)
		return nil, pkgerrors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"failed to create model revision: %v",
			err,
		)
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
		return nil, pkgerrors.NewRPCErrorf(codes.InvalidArguments, "revision id is nil")
	}

	db := tx
	if db == nil {
		db = r.db
	}

	var revision domain.ModelRevisionEntity
	if err := db.WithContext(ctx).Where("id = ?", id).First(&revision).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, pkgerrors.NewRPCErrorf(codes.ModelRepoFailOnDBOperations, "failed to get revision by id: %v", err)
	}

	return &revision, nil
}

// UpdateModelRevision 更新模型版本
func (r *modelRevisionRepoImpl) UpdateModelRevision(
	ctx context.Context,
	tx *gorm.DB,
	revision *domain.ModelRevisionEntity,
) (*domain.ModelRevisionEntity, error) {
	if revision == nil {
		return nil, pkgerrors.NewRPCErrorf(codes.InvalidArguments, "revision entity is nil")
	}

	db := tx
	if db == nil {
		db = r.db
	}

	if err := db.WithContext(ctx).Save(revision).Error; err != nil {
		return nil, pkgerrors.NewRPCErrorf(codes.ModelRepoFailOnDBOperations, "failed to update revision: %v", err)
	}

	return revision, nil
}

// DeleteModelRevision 删除模型版本
func (r *modelRevisionRepoImpl) DeleteModelRevision(ctx context.Context, tx *gorm.DB, id *types.UUID) error {
	if id == nil {
		return pkgerrors.NewRPCErrorf(codes.InvalidArguments, "revision id is nil")
	}

	db := tx
	if db == nil {
		db = r.db
	}

	if err := db.WithContext(ctx).Where("id = ?", id).Delete(&domain.ModelRevisionEntity{}).Error; err != nil {
		return pkgerrors.NewRPCErrorf(codes.ModelRepoFailOnDBOperations, "failed to delete revision: %v", err)
	}

	return nil
}

// ListModelRevisions 列出模型版本
func (r *modelRevisionRepoImpl) ListModelRevisions(
	ctx context.Context,
	tx *gorm.DB,
	req *api.ListModelRevisionsRequest,
) ([]*domain.ModelRevisionEntity, int64, error) {
	db := tx
	if db == nil {
		db = r.db
	}

	query := db.WithContext(ctx).Model(&domain.ModelRevisionEntity{})

	// 应用过滤条件
	if req != nil {
		if req.ModelID != "" {
			modelUUID, err := types.ParseUUID(req.ModelID)
			if err != nil {
				return nil, 0, pkgerrors.NewRPCErrorf(codes.InvalidArguments, "invalid model id: %v", err)
			}
			query = query.Where("model_id = ?", modelUUID)
		}
	}

	// 获取总数
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, pkgerrors.NewRPCErrorf(codes.ModelRepoFailOnDBOperations, "failed to count revisions: %v", err)
	}

	// 应用分页
	if req != nil && req.Paging != nil && req.Paging.PageSize > 0 {
		offset := 0
		if req.Paging.Page > 1 {
			offset = int(req.Paging.PageSize * (req.Paging.Page - 1))
		}
		query = query.Offset(offset).Limit(int(req.Paging.PageSize))
	}

	// 按创建时间倒序排列
	query = query.Order("created_at DESC")

	// 获取数据
	var revisions []*domain.ModelRevisionEntity
	if err := query.Find(&revisions).Error; err != nil {
		return nil, 0, pkgerrors.NewRPCErrorf(codes.ModelRepoFailOnDBOperations, "failed to list revisions: %v", err)
	}

	return revisions, total, nil
}

// GetModelRevisionsByModelID 根据模型ID获取版本列表
func (r *modelRevisionRepoImpl) GetModelRevisionsByModelID(
	ctx context.Context,
	tx *gorm.DB,
	modelID *types.UUID,
) ([]*domain.ModelRevisionEntity, error) {
	if modelID == nil {
		return nil, pkgerrors.NewRPCErrorf(codes.InvalidArguments, "model id is nil")
	}

	db := tx
	if db == nil {
		db = r.db
	}

	var revisions []*domain.ModelRevisionEntity
	if err := db.WithContext(ctx).Where("model_id = ?", modelID).Order("created_at DESC").Find(&revisions).Error; err != nil {
		return nil, pkgerrors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"failed to get revisions by model id: %v",
			err,
		)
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
		return nil, pkgerrors.NewRPCErrorf(codes.InvalidArguments, "model id is nil")
	}

	db := tx
	if db == nil {
		db = r.db
	}

	var revision domain.ModelRevisionEntity
	if err := db.WithContext(ctx).Where("model_id = ?", modelID).Order("created_at DESC").First(&revision).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, pkgerrors.NewRPCErrorf(codes.ModelRepoFailOnDBOperations, "failed to get latest revision: %v", err)
	}

	return &revision, nil
}
