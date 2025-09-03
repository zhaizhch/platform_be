package repo

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/api"

	"gorm.io/gorm"
)

// DatasetVersionSourceRepository GORM数据集版本源仓库实现
type DatasetVersionSourceRepository struct {
	db *gorm.DB
}

// NewDatasetVersionSourceRepository 创建GORM数据集版本源仓库实例
func NewDatasetVersionSourceRepository(db *gorm.DB) *DatasetVersionSourceRepository {
	return &DatasetVersionSourceRepository{db: db}
}

// Create 创建版本源
func (r *DatasetVersionSourceRepository) Create(ctx context.Context, source *api.DatasetVersionSource) error {
	_, _ = ctx, source
	return nil
}

// GetByID 根据ID获取版本源
func (r *DatasetVersionSourceRepository) GetByID(ctx context.Context, id string) (*api.DatasetVersionSource, error) {
	_, _ = ctx, id
	return nil, nil
}

// Update 更新版本源
func (r *DatasetVersionSourceRepository) Update(ctx context.Context, source *api.DatasetVersionSource) error {
	_, _ = ctx, source
	return nil
}

// Delete 删除版本源
func (r *DatasetVersionSourceRepository) Delete(ctx context.Context, id string) error {
	_, _ = ctx, id
	return nil
}
