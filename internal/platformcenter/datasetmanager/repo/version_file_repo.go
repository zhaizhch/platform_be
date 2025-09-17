package repo

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/api"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// DatasetVersionFileRepoInterface 定义数据集版本文件数据访问接口
type DatasetVersionFileRepoInterface interface {
	// Create 创建版本文件记录
	Create(ctx context.Context, tx *gorm.DB, file *api.DatasetVersionFile) error

	// GetByDatasetAndVersionID 根据数据集ID和版本ID获取文件列表
	GetByDatasetAndVersionID(ctx context.Context, tx *gorm.DB, datasetID, versionID types.UUID) ([]*api.DatasetVersionFile, error)

	// GetByName 根据文件名获取文件记录
	GetByName(ctx context.Context, tx *gorm.DB, datasetID, versionID types.UUID, name string) (*api.DatasetVersionFile, error)

	// Update 更新文件记录
	Update(ctx context.Context, tx *gorm.DB, file *api.DatasetVersionFile) error

	// Upsert 插入或更新文件记录（同名文件更新，新文件插入）
	Upsert(ctx context.Context, tx *gorm.DB, file *api.DatasetVersionFile) error
}

// DatasetVersionFileRepository GORM数据集版本文件仓库实现
type DatasetVersionFileRepository struct {
	db *gorm.DB
}

// NewDatasetVersionFileRepository 创建GORM数据集版本文件仓库实例
func NewDatasetVersionFileRepository(db *gorm.DB) DatasetVersionFileRepoInterface {
	return &DatasetVersionFileRepository{db: db}
}

// Create 创建版本文件记录
func (r *DatasetVersionFileRepository) Create(
	ctx context.Context,
	tx *gorm.DB,
	file *api.DatasetVersionFile,
) error {
	return tx.WithContext(ctx).Create(file).Error
}

// GetByDatasetAndVersionID 根据数据集ID和版本ID获取文件列表
func (r *DatasetVersionFileRepository) GetByDatasetAndVersionID(
	ctx context.Context,
	tx *gorm.DB,
	datasetID, versionID types.UUID,
) ([]*api.DatasetVersionFile, error) {
	var files []*api.DatasetVersionFile
	err := tx.WithContext(ctx).
		Where("dataset_id = ? AND version_id = ?", datasetID, versionID).
		Find(&files).Error
	return files, err
}

// GetByName 根据文件名获取文件记录
func (r *DatasetVersionFileRepository) GetByName(
	ctx context.Context,
	tx *gorm.DB,
	datasetID, versionID types.UUID,
	name string,
) (*api.DatasetVersionFile, error) {
	var file api.DatasetVersionFile
	err := tx.WithContext(ctx).
		Where("dataset_id = ? AND version_id = ? AND name = ?", datasetID, versionID, name).
		First(&file).Error
	if err != nil {
		return nil, err
	}
	return &file, nil
}

// Update 更新文件记录
func (r *DatasetVersionFileRepository) Update(
	ctx context.Context,
	tx *gorm.DB,
	file *api.DatasetVersionFile,
) error {
	return tx.WithContext(ctx).Save(file).Error
}

// Upsert 插入或更新文件记录（同名文件更新，新文件插入）
// func (r *DatasetVersionFileRepository) Upsert(
// 	ctx context.Context,
// 	tx *gorm.DB,
// 	file *api.DatasetVersionFile,
// ) error {
// 	// First try to update existing record
// 	result := tx.WithContext(ctx).
// 		Model(&api.DatasetVersionFile{}).
// 		Where("dataset_id = ? AND version_id = ? AND name = ?", file.DatasetID, file.VersionID, file.Name).
// 		Updates(map[string]interface{}{
// 			"size":        file.Size,
// 			"modified_at": file.ModifiedAt,
// 		})

// 	// If no rows were affected, insert a new record
// 	if result.Error != nil {
// 		return result.Error
// 	}

// 	if result.RowsAffected == 0 {
// 		return tx.WithContext(ctx).Create(file).Error
// 	}

// 	return nil
// }

func (r *DatasetVersionFileRepository) Upsert(
	ctx context.Context,
	tx *gorm.DB,
	file *api.DatasetVersionFile,
) error {
	// 使用数据库特定的 UPSERT 语法
	// 例如 PostgreSQL 的 ON CONFLICT
	return tx.WithContext(ctx).
		Clauses(clause.OnConflict{
			Columns: []clause.Column{
				{Name: "dataset_id"},
				{Name: "version_id"},
				{Name: "name"},
			},
			DoUpdates: clause.AssignmentColumns([]string{"size", "modified_at"}),
		}).
		Create(file).Error
}
