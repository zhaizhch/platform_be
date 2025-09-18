package repo

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/api"

	"gorm.io/gorm"
)

// DatasetVersionSourceRepository GORM数据集版本源仓库实现
type DatasetVersionSourceRepository struct {
	db *gorm.DB
}

// NewDatasetVersionSourceRepository 创建GORM数据集版本源仓库实例
func NewDatasetVersionSourceRepository(db *gorm.DB) DatasetVersionSourceRepoInterface {
	return &DatasetVersionSourceRepository{db: db}
}

// Create 创建版本源
func (r *DatasetVersionSourceRepository) Create(
	ctx context.Context,
	tx *gorm.DB,
	source *api.DatasetVersionSource,
) error {
	return tx.WithContext(ctx).Create(source).Error
}

// GetByID 根据ID获取版本源
func (r *DatasetVersionSourceRepository) GetByID(
	ctx context.Context,
	tx *gorm.DB,
	id types.UUID,
) (*api.DatasetVersionSource, error) {
	var source api.DatasetVersionSource
	err := tx.WithContext(ctx).Where("id = ?", id).First(&source).Error
	if err != nil {
		return nil, err
	}
	return &source, nil
}

// Update 更新版本源
func (r *DatasetVersionSourceRepository) Update(
	ctx context.Context,
	tx *gorm.DB,
	source *api.DatasetVersionSource,
) error {
	return tx.WithContext(ctx).Save(source).Error
}

// Delete 删除版本源
func (r *DatasetVersionSourceRepository) Delete(ctx context.Context, tx *gorm.DB, id string) error {
	// 软删除
	return tx.WithContext(ctx).Where("id = ?", id).Delete(&api.DatasetVersionSource{}).Error
}

// UpdateFileStoragePath 更新文件存储路径
func (r *DatasetVersionSourceRepository) UpdateFileStoragePath(
	ctx context.Context,
	tx *gorm.DB,
	id string,
	fileStoragePath string,
) error {
	return tx.WithContext(ctx).Model(&api.DatasetVersionSource{}).
		Where("id = ?", id).
		Update("file_storage_path", fileStoragePath).Error
}

// CountReferences 统计引用此源的版本数量
func (r *DatasetVersionSourceRepository) CountReferences(
	ctx context.Context,
	tx *gorm.DB,
	sourceID types.UUID,
) (int64, error) {
	var count int64
	err := tx.WithContext(ctx).Model(&api.DatasetVersion{}).
		Where("source_id = ?", sourceID).
		Count(&count).Error
	return count, err
}
