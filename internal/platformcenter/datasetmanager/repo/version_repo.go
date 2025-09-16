package repo

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/api"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// DatasetVersionRepository GORM数据集版本仓库实现
type DatasetVersionRepository struct {
	db *gorm.DB
}

// NewDatasetVersionRepository 创建GORM数据集版本仓库实例
func NewDatasetVersionRepository(db *gorm.DB) *DatasetVersionRepository {
	return &DatasetVersionRepository{db: db}
}

// Create 创建版本
func (r *DatasetVersionRepository) Create(ctx context.Context, tx *gorm.DB, version *api.DatasetVersion) error {
	return tx.WithContext(ctx).Create(version).Error
}

// get 根据ID获取版本（支持加锁）
func (r *DatasetVersionRepository) get(
	ctx context.Context,
	tx *gorm.DB,
	id types.UUID,
	clauses ...clause.Expression,
) (*api.DatasetVersion, error) {
	var version api.DatasetVersion
	// 构建查询并应用传入的子句 (e.g., locking)
	db := tx.WithContext(ctx).Clauses(clauses...).Where("id = ?", id)
	err := db.First(&version).Error
	if err != nil {
		return nil, err
	}
	return &version, nil
}

// GetByID 根据ID获取版本
func (r *DatasetVersionRepository) GetByID(ctx context.Context, tx *gorm.DB, id types.UUID) (*api.DatasetVersion, error) {
	var version api.DatasetVersion
	if err := tx.WithContext(ctx).Where("id = ? AND deleted_at IS NULL", id).First(&version).Error; err != nil {
		return nil, err
	}
	return &version, nil
}

// GetByDatasetID 根据数据集ID获取版本列表
func (r *DatasetVersionRepository) GetByDatasetID(
	ctx context.Context,
	tx *gorm.DB,
	datasetID types.UUID,
	paging types.Paging,
) ([]*api.DatasetVersion, int64, error) {
	var versions []*api.DatasetVersion
	var total int64

	query := tx.WithContext(ctx).Model(&api.DatasetVersion{}).
		Where("dataset_id = ? AND deleted_at IS NULL", datasetID)

	// Get total count
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	// Apply pagination if provided
	if paging.Page > 0 && paging.PageSize > 0 {
		offset := int((paging.Page - 1) * paging.PageSize)
		limit := int(paging.PageSize)
		query = query.Offset(offset).Limit(limit)
	}

	// Execute query
	if err := query.Find(&versions).Error; err != nil {
		return nil, 0, err
	}

	return versions, total, nil
}

// Update 更新版本
func (r *DatasetVersionRepository) Update(ctx context.Context, tx *gorm.DB, version *api.DatasetVersion) error {
	return tx.WithContext(ctx).Save(version).Error
	return tx.WithContext(ctx).Save(version).Error
}

// BatchDelete 批量删除版本
func (r *DatasetVersionRepository) BatchDelete(
	ctx context.Context,
	tx *gorm.DB,
	ids []string,
) (*api.BatchDeletionResult, error) {
	_, _, _, _ = ctx, tx, ids, r
	// TODO: 实现批量删除版本逻辑
	return nil, nil
}

// BatchGet 批量获取版本
func (r *DatasetVersionRepository) BatchGet(
	ctx context.Context,
	tx *gorm.DB,
	versionIDs []*string,
) (*api.DatasetVersionBasic, error) {
	_, _, _, _ = ctx, tx, versionIDs, r
	// TODO: 实现批量获取版本逻辑
	return nil, nil
}

// ListVersionFiles 列出版本文件
func (r *DatasetVersionRepository) ListVersionFiles(
	ctx context.Context,
	tx *gorm.DB,
	datasetID string,
	versionID string,
	paging types.Paging,
	path string,
) ([]*api.FileInfo, int, error) {
	_, _, _, _, _, _ = ctx, tx, datasetID, versionID, paging, path
	// TODO: 实现列出版本文件逻辑
	return nil, 0, nil
}
