package repo

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/api"

	"gorm.io/gorm"
)

// DatasetRepoInterface 定义数据集数据访问接口
type DatasetRepoInterface interface {
	// Create 创建数据集
	Create(ctx context.Context, tx *gorm.DB, dataset *api.Dataset) error

	// GetByID 根据ID获取数据集
	GetByID(ctx context.Context, tx *gorm.DB, id types.UUID) (*api.Dataset, error)

	// List 列出数据集
	List(
		ctx context.Context,
		tx *gorm.DB,
		paging types.Paging,
		filter *api.DatasetFilter,
	) ([]*api.Dataset, int, error)

	// Update 更新数据集
	Update(ctx context.Context, tx *gorm.DB, dataset *api.Dataset) error

	// Delete 删除数据集
	Delete(ctx context.Context, tx *gorm.DB, id types.UUID) error

	// CountByScope 按范围统计数据集
	CountByScope(ctx context.Context, tx *gorm.DB, scopeType, scopeID string) (*api.DatasetCountResult, error)

	// DeleteByScope 按范围删除数据集
	DeleteByScope(ctx context.Context, tx *gorm.DB, scopeType, scopeID string) (*api.ScopedDeletionResult, error)
}

// DatasetVersionRepoInterface 定义数据集版本数据访问接口
type DatasetVersionRepoInterface interface {
	// Create 创建版本
	Create(ctx context.Context, tx *gorm.DB, version *api.DatasetVersion) error

	// GetByID 根据ID获取版本
	GetByID(ctx context.Context, tx *gorm.DB, id types.UUID) (*api.DatasetVersion, error)

	// GetByDatasetID 根据数据集ID获取版本列表
	GetByDatasetID(
		ctx context.Context,
		tx *gorm.DB,
		datasetID types.UUID,
		paging types.Paging,
	) ([]*api.DatasetVersion, int64, error)

	// CountByDatasetID 根据数据集ID统计版本数量
	CountByDatasetID(
		ctx context.Context,
		tx *gorm.DB,
		datasetID types.UUID,
	) (int64, error)

	// Update 更新版本
	Update(ctx context.Context, tx *gorm.DB, version *api.DatasetVersion) error

	// Delete 删除版本
	Delete(ctx context.Context, tx *gorm.DB, id types.UUID) error

	// BatchDelete 批量删除版本
	BatchDelete(ctx context.Context, tx *gorm.DB, ids []string) (*api.BatchDeletionResult, error)

	// BatchGet 批量获取版本
	BatchGet(ctx context.Context, tx *gorm.DB, versionIDs []types.UUID) ([]*api.DatasetVersionBasic, error)

	// CountBySourceID 统计引用指定源ID的版本数量
	CountBySourceID(ctx context.Context, tx *gorm.DB, sourceID types.UUID) (int64, error)
}

// DatasetVersionSourceRepoInterface 定义数据集版本源数据访问接口
type DatasetVersionSourceRepoInterface interface {
	// Create 创建版本源
	Create(ctx context.Context, tx *gorm.DB, source *api.DatasetVersionSource) error

	// GetByID 根据ID获取版本源
	GetByID(ctx context.Context, tx *gorm.DB, id types.UUID) (*api.DatasetVersionSource, error)

	// Update 更新版本源
	Update(ctx context.Context, tx *gorm.DB, source *api.DatasetVersionSource) error

	// Delete 删除版本源
	Delete(ctx context.Context, tx *gorm.DB, id string) error
}

// PreprocessJobRepoInterface 定义预处理任务数据访问接口
type PreprocessJobRepoInterface interface {
	// Create 创建预处理任务
	Create(ctx context.Context, tx *gorm.DB, task *api.PreprocessJob) error

	// GetByID 根据ID获取预处理任务
	GetByID(ctx context.Context, tx *gorm.DB, id types.UUID) (*api.PreprocessJob, error)

	// List 获取预处理任务列表
	List(ctx context.Context, tx *gorm.DB, params *api.PreprocessJobQueryParams) ([]*api.PreprocessJob, int64, error)

	// Update 更新预处理任务
	Update(ctx context.Context, tx *gorm.DB, task *api.PreprocessJob) error

	// Delete 删除预处理任务
	Delete(ctx context.Context, tx *gorm.DB, id types.UUID) error

	// BatchDelete 批量删除预处理任务
	BatchDelete(ctx context.Context, tx *gorm.DB, ids []types.UUID) (*api.BatchOperationResult, error)

	// BatchUpdateStatus 批量更新预处理任务状态
	BatchUpdateStatus(
		ctx context.Context,
		tx *gorm.DB,
		ids []types.UUID,
		status types.State,
	) (*api.BatchOperationResult, error)

	// CountByScope 按范围统计预处理任务
	CountByScope(ctx context.Context, tx *gorm.DB, scopeType string, scopeID string) (map[string]int32, error)
}
