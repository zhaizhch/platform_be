package repo

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/api"

	"gorm.io/gorm"
)

// DatasetVersionRepository GORM数据集版本仓库实现
type DatasetVersionRepository struct{}

// NewDatasetVersionRepository 创建GORM数据集版本仓库实例
func NewDatasetVersionRepository() DatasetVersionRepoInterface {
	return &DatasetVersionRepository{}
}

// Create 创建版本
func (r *DatasetVersionRepository) Create(ctx context.Context, tx *gorm.DB, version *api.DatasetVersion) error {
	return tx.WithContext(ctx).Create(version).Error
}

// GetByID 根据ID获取版本
func (r *DatasetVersionRepository) GetByID(
	ctx context.Context,
	tx *gorm.DB,
	id types.UUID,
) (*api.DatasetVersion, error) {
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
}

// Delete 删除版本
func (r *DatasetVersionRepository) Delete(ctx context.Context, tx *gorm.DB, id types.UUID) error {
	return tx.WithContext(ctx).Where("id = ?", id).Delete(&api.DatasetVersion{}).Error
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
	versionIDs []types.UUID,
) ([]*api.DatasetVersionBasic, error) {
	var versions []*api.DatasetVersionBasic

	// 构建查询
	query := tx.WithContext(ctx).Model(&api.DatasetVersion{})

	// 添加ID过滤条件
	query = query.Where("id IN ?", versionIDs)

	// 只查询AVAILABLE状态的版本
	query = query.Where("status = ?", types.DatasetVersionStateAvailable)

	// 执行查询
	if err := query.Find(&versions).Error; err != nil {
		return nil, err
	}

	return versions, nil
}

// CountByDatasetID 根据数据集ID统计版本数量
func (r *DatasetVersionRepository) CountByDatasetID(
	ctx context.Context,
	tx *gorm.DB,
	datasetID types.UUID,
) (int64, error) {
	var count int64
	err := tx.WithContext(ctx).Model(&api.DatasetVersion{}).Where("dataset_id = ?", datasetID).Count(&count).Error
	return count, err
}

// CountBySourceID 统计引用指定源ID的版本数量
func (r *DatasetVersionRepository) CountBySourceID(
	ctx context.Context,
	tx *gorm.DB,
	sourceID types.UUID,
) (int64, error) {
	var count int64
	err := tx.WithContext(ctx).Model(&api.DatasetVersion{}).Where("source_id = ?", sourceID).Count(&count).Error
	return count, err
}
