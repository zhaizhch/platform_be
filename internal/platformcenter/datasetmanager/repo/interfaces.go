package repo

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/api"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
)

// DatasetRepoInterface 定义数据集数据访问接口
type DatasetRepoInterface interface {
	// Create 创建数据集
	Create(ctx context.Context, dataset *api.Dataset) error

	// GetByID 根据ID获取数据集
	GetByID(ctx context.Context, id string) (*api.Dataset, error)

	// List 列出数据集
	List(ctx context.Context, paging *pbcommon.PagingRequest, filter *api.DatasetFilter) ([]*api.Dataset, int, error)

	// Update 更新数据集
	Update(ctx context.Context, dataset *api.Dataset) error

	// Delete 删除数据集
	Delete(ctx context.Context, id string) error

	// CountByScope 按范围统计数据集
	CountByScope(ctx context.Context, scopeType, scopeID string) (*api.DatasetCountResult, error)

	// DeleteByScope 按范围删除数据集
	DeleteByScope(ctx context.Context, scopeType, scopeID string) (*api.ScopedDeletionResult, error)
}

// DatasetVersionRepoInterface 定义数据集版本数据访问接口
type DatasetVersionRepoInterface interface {
	// Create 创建版本
	Create(ctx context.Context, version *api.DatasetVersion) error

	// GetByID 根据ID获取版本
	GetByID(ctx context.Context, id string) (*api.DatasetVersion, error)

	// GetByDatasetID 根据数据集ID获取版本列表
	GetByDatasetID(ctx context.Context, datasetID string, paging *api.PagingRequest) ([]*api.DatasetVersion, int64, error)

	// Update 更新版本
	Update(ctx context.Context, version *api.DatasetVersion) error

	// BatchDelete 批量删除版本
	BatchDelete(ctx context.Context, ids []string) (*api.BatchDeletionResult, error)

	// BatchGet 批量获取版本
	BatchGet(ctx context.Context, versionIDs []*string) (*api.DatasetVersionMini, error)

	// ListVersionFiles 列出版本文件
	ListVersionFiles(ctx context.Context, datasetID string, versionID string, paging *api.PagingRequest, path string) (*api.VersionFileListResult, error)
}

// DatasetVersionSourceRepoInterface 定义数据集版本源数据访问接口
type DatasetVersionSourceRepoInterface interface {
	// Create 创建版本源
	Create(ctx context.Context, source *api.DatasetVersionSource) error

	// GetByID 根据ID获取版本源
	GetByID(ctx context.Context, id string) (*api.DatasetVersionSource, error)

	// Update 更新版本源
	Update(ctx context.Context, source *api.DatasetVersionSource) error

	// Delete 删除版本源
	Delete(ctx context.Context, id string) error
}

// PreprocessTaskRepoInterface 定义预处理任务数据访问接口
type PreprocessTaskRepoInterface interface {
	// Create 创建预处理任务
	Create(ctx context.Context, task *api.PreprocessTask) error

	// GetByID 根据ID获取预处理任务
	GetByID(ctx context.Context, id string) (*api.PreprocessTask, error)

	// Update 更新预处理任务
	Update(ctx context.Context, task *api.PreprocessTask) error

	// Delete 删除预处理任务
	Delete(ctx context.Context, id string) error
}
