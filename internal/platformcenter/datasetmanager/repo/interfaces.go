package repo

import (
	"context"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/api"

	"gorm.io/gorm"
)

// DatasetRepoInterface 数据集仓库接口
type DatasetRepoInterface interface {
	// Create 创建数据集
	Create(ctx context.Context, tx *gorm.DB, dataset *api.Dataset) error

	// GetByID 根据ID获取数据集
	GetByID(ctx context.Context, tx *gorm.DB, id types.UUID) (*api.Dataset, error)

	// BatchGet 根据ID列表批量获取数据集
	BatchGet(ctx context.Context, tx *gorm.DB, ids []types.UUID) ([]*api.Dataset, error)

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

	// CountSharedByScopeWithParams 按参数范围统计共享数据集
	CountSharedByScopeWithParams(ctx context.Context, tx *gorm.DB, params *api.DatasetCountParams) (int64, error)

	// ListSharedByScopeWithParams 按参数范围列出共享数据集
	ListSharedByScopeWithParams(
		ctx context.Context,
		tx *gorm.DB,
		paging types.Paging,
		params *api.DatasetFilter,
	) ([]*api.Dataset, int, error)

	// CountPersonalByScopeWithParams 按参数范围统计个人数据集
	CountPersonalByScopeWithParams(ctx context.Context, tx *gorm.DB, params *api.DatasetCountParams) (int64, error)

	// ListPersonalByScopeWithParams 按参数范围列出个人数据集
	ListPersonalByScopeWithParams(
		ctx context.Context,
		tx *gorm.DB,
		paging types.Paging,
		params *api.DatasetFilter,
	) ([]*api.Dataset, int, error)

	// GetByScope 按范围获取数据集
	GetByScope(
		ctx context.Context,
		tx *gorm.DB,
		scopeType types.OwnerType,
		scopeID types.UUID,
		isRemoveMember bool,
		userID int64,
	) ([]*api.Dataset, error)

	// UpdateStatusAndAvailability 更新数据集状态和AvailableAt
	// status: 如果不为nil，则更新状态
	// availableAt: 如果updateAvailableAt为true，则更新available_at（nil表示设置为NULL）
	UpdateStatusAndAvailability(
		ctx context.Context,
		tx *gorm.DB,
		id types.UUID,
		status *types.DatasetState,
		availableAt *time.Time,
		updateAvailableAt bool,
	) error
}

// DatasetVersionRepoInterface 数据集版本仓库接口
type DatasetVersionRepoInterface interface {
	// Create 创建版本
	Create(ctx context.Context, tx *gorm.DB, version *api.DatasetVersion) error

	// GetByID 根据ID获取版本
	GetByID(ctx context.Context, tx *gorm.DB, id types.UUID) (*api.DatasetVersion, error)

	// GetByIDWithLock 根据ID获取版本并加锁
	GetByIDWithLock(ctx context.Context, tx *gorm.DB, id types.UUID) (*api.DatasetVersion, error)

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

	// CountAvailableVersionsForUpdate 统计可用版本数量并加锁
	CountAvailableVersionsForUpdate(
		ctx context.Context,
		tx *gorm.DB,
		datasetID types.UUID,
	) (int64, error)

	// BatchGet 批量获取版本
	BatchGet(ctx context.Context, tx *gorm.DB, versionIDs []types.UUID) ([]*api.DatasetVersionBasic, error)

	// CountBySourceID 统计引用指定源ID的版本数量
	CountBySourceID(ctx context.Context, tx *gorm.DB, sourceID types.UUID) (int64, error)

	// CountBySourceIDExcludingVersions 统计引用指定源ID的版本数量，但排除指定的版本ID列表
	CountBySourceIDExcludingVersions(
		ctx context.Context,
		tx *gorm.DB,
		sourceID types.UUID,
		excludedVersionIDs map[types.UUID]bool,
	) (int64, error)

	// BatchCountSourceRefs 批量统计多个源ID的引用数量，排除指定的版本ID列表
	BatchCountSourceRefs(
		ctx context.Context,
		tx *gorm.DB,
		versions []*api.DatasetVersion,
		excludedVersionIDs map[types.UUID]bool,
	) (map[types.UUID]int64, error)

	// BatchUpdateStatusToDeleting 批量更新版本状态为删除中
	BatchUpdateStatusToDeleting(ctx context.Context, tx *gorm.DB, versionIDs []types.UUID) error

	// GetVersionsWithDatasetInfoByStatuses 根据状态列表获取版本列表及所属数据集信息
	GetVersionsWithDatasetInfoByStatuses(
		ctx context.Context,
		tx *gorm.DB,
		statuses []types.DatasetVersionState,
	) ([]*api.VersionWithDatasetInfo, error)

	// GetVersionsWithDatasetInfoByStatusesAndTime 根据状态和更新时间获取版本列表（带数据集信息）
	// beforeTime: 只返回 updated_at 在此时间之前的版本
	GetVersionsWithDatasetInfoByStatusesAndTime(
		ctx context.Context,
		tx *gorm.DB,
		statuses []types.DatasetVersionState,
		beforeTime time.Time,
	) ([]*api.VersionWithDatasetInfo, error)

	// GetAvailableVersionsByDatasetID 根据数据集ID获取可用版本列表
	GetAvailableVersionsByDatasetID(
		ctx context.Context,
		tx *gorm.DB,
		datasetID types.UUID,
		excludePreprocess bool,
	) ([]*api.DatasetVersion, error)

	// GetVersionsByStatusesAndImportMethods 根据状态和导入方法获取版本列表
	GetVersionsByStatusesAndImportMethods(
		ctx context.Context,
		tx *gorm.DB,
		statuses []types.DatasetVersionState,
	) ([]*api.VersionWithFormat, error)

	GetVersionsByStateAndNonPersonalOwnership(
		ctx context.Context,
		db *gorm.DB,
		state types.DatasetVersionState,
	) ([]*api.DatasetVersion, error)

	// GetVersionWithDatasetInfoByID 根据ID获取版本及所属数据集信息
	GetVersionWithDatasetInfoByID(
		ctx context.Context,
		tx *gorm.DB,
		versionID types.UUID,
	) (*api.VersionWithDatasetInfo, error)

	// UpdateVersionStatusWithLock updates the version status with locking and state checking
	UpdateVersionStatusWithLock(
		ctx context.Context,
		tx *gorm.DB,
		versionID types.UUID,
		expectedPrevStatus types.DatasetVersionState,
		newStatus types.DatasetVersionState,
	) error
}

// DatasetVersionSourceRepoInterface 数据集版本源仓库接口
type DatasetVersionSourceRepoInterface interface {
	// Create 创建版本源
	Create(ctx context.Context, tx *gorm.DB, source *api.DatasetVersionSource) error

	// GetByID 根据ID获取版本源
	GetByID(ctx context.Context, tx *gorm.DB, id types.UUID) (*api.DatasetVersionSource, error)

	// Update 更新版本源
	Update(ctx context.Context, tx *gorm.DB, source *api.DatasetVersionSource) error

	// Delete 删除版本源
	Delete(ctx context.Context, tx *gorm.DB, id types.UUID) error
}

// PreprocessJobRepoInterface 定义预处理任务数据访问接口
type PreprocessJobRepoInterface interface {
	// Create 创建预处理任务
	Create(ctx context.Context, tx *gorm.DB, task *api.PreprocessJob) error

	// GetByID 根据ID获取预处理任务
	GetByID(ctx context.Context, tx *gorm.DB, id types.UUID) (*api.PreprocessJob, error)

	// GetByIDForUpdate 根据ID获取预处理任务并锁定
	GetByIDForUpdate(ctx context.Context, tx *gorm.DB, id types.UUID) (*api.PreprocessJob, error)

	// BatchGetByID 根据ID列表批量获取预处理任务
	BatchGetByID(ctx context.Context, tx *gorm.DB, ids []types.UUID) ([]*api.PreprocessJob, error)

	// BatchGetLite 根据ID列表批量获取预处理任务（仅包含必要字段）
	BatchGetLite(ctx context.Context, tx *gorm.DB, ids []types.UUID) ([]*api.PreprocessJob, error)

	// BatchUpdateStatus 批量更新预处理任务状态
	BatchUpdateStatus(
		ctx context.Context,
		tx *gorm.DB,
		ids []types.UUID,
		status types.State,
	) (*api.BatchOperationResult, error)

	// List 获取预处理任务列表
	List(ctx context.Context, tx *gorm.DB, params *api.PreprocessJobQueryParams) ([]*api.PreprocessJob, int64, error)

	// Update 更新预处理任务
	Update(ctx context.Context, tx *gorm.DB, task *api.PreprocessJob) error

	// Delete 删除预处理任务
	Delete(ctx context.Context, tx *gorm.DB, id types.UUID) error

	// BatchDelete 批量删除预处理任务
	BatchDelete(ctx context.Context, tx *gorm.DB, ids []types.UUID) (*api.BatchOperationResult, error)

	// Count 统计预处理任务数量
	Count(ctx context.Context, tx *gorm.DB, params *api.PreprocessCountParams) (int64, error)

	// GetByTargetVersionID 根据目标版本ID获取预处理任务
	GetByTargetVersionID(ctx context.Context, tx *gorm.DB, versionID types.UUID) (*api.PreprocessJob, error)
}
