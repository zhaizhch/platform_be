// Package business provides interfaces for the dataset manager business layer.
package business

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/infra/client/workerclient"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/datasetmanager"
)

// DatasetCreationResult 数据集创建结果
type DatasetCreationResult struct {
	DatasetID types.UUID  `json:"dataset_id"`
	VersionID types.UUID  `json:"version_id"`
	TicketID  *types.UUID `json:"ticket_id"` // 字段可选，用指针
}

// DatasetManager 定义数据集管理的业务接口
type DatasetManager interface {
	// CreateDataset 创建数据集
	CreateDataset(
		ctx context.Context,
		header *pbcommon.Header,
		dataset *api.Dataset,
		version *api.DatasetVersion,
		comment string,
	) (*DatasetCreationResult, error)

	// ListDatasets 列出数据集
	ListDatasets(
		ctx context.Context,
		header *pbcommon.Header,
		paging types.Paging,
		filter *api.DatasetFilter,
	) (*[]DatasetListItem, int64, error)

	// ListBriefDatasetsWithVersions 列出简化版数据集（带全量版本信息，训练时UI选择数据集用）
	ListBriefDatasetsWithVersions(
		ctx context.Context,
		header *pbcommon.Header,
		tabType pb.TabTypeFilter,
		category pb.DatasetCategory,
		excludePreprocess bool,
	) (*[]BriefDatasetListItem, int64, error)

	// GetDataset 获取数据集详情
	GetDataset(
		ctx context.Context,
		header *pbcommon.Header,
		datasetID types.UUID,
		includeVersions bool,
	) (*DatasetDetailResult, error)

	// UpdateDataset 更新数据集
	UpdateDataset(
		ctx context.Context,
		header *pbcommon.Header,
		datasetID types.UUID,
		updateInfo *DatasetUpdateInfo,
	) error

	// DeleteDataset 删除数据集
	DeleteDataset(ctx context.Context, header *pbcommon.Header, datasetID types.UUID, force bool) error

	// DeleteDatasetCallback 删除数据集回调处理
	DeleteDatasetCallback(ctx context.Context, datasetID types.UUID, versionID types.UUID) error

	// CountDatasets 统计数据集
	CountDatasets(
		ctx context.Context,
		header *pbcommon.Header,
		params *api.DatasetCountParams,
	) (*api.DatasetCountResult, error)

	// DeleteScopedDataset 删除指定范围内的数据集
	DeleteScopedDataset(
		ctx context.Context,
		scopeType types.OwnerType,
		scopeID types.UUID,
		isRemoveMember bool,
		userID int64,
	) error

	// GetScopedDatasets 获取指定范围内的数据集
	GetScopedDatasets(
		ctx context.Context,
		scopeType types.OwnerType,
		scopeID types.UUID,
		isRemoveMember bool,
		userID int64,
	) ([]*api.Dataset, error)
}

// DatasetVersionManager 定义数据集版本管理的业务接口
type DatasetVersionManager interface {
	// UploadVersionFile 上传版本文件
	UploadVersionFile(
		ctx context.Context,
		header *pbcommon.Header,
		req *UploadRequest,
	) (*workerclient.UploadFilesResult, error)

	// AddVersion 添加版本
	AddVersion(
		ctx context.Context,
		header *pbcommon.Header,
		datasetID types.UUID,
		version *api.DatasetVersion,
		comment string,
	) (versionID *types.UUID, ticketID *types.UUID, err error)

	// GetVersion 获取版本详情
	GetVersion(
		ctx context.Context,
		header *pbcommon.Header,
		datasetID types.UUID,
		versionID types.UUID,
	) (*api.DatasetVersion, error)

	// UpdateVersion 更新版本
	UpdateVersion(
		ctx context.Context,
		header *pbcommon.Header,
		datasetID types.UUID,
		versionID types.UUID,
		description *string,
	) error

	// BatchDeleteVersions 批量删除版本
	BatchDeleteVersions(
		ctx context.Context,
		header *pbcommon.Header,
		datasetID types.UUID,
		versionIDs []types.UUID,
		force bool,
	) (*api.BatchDeletionResult, error)

	// ListVersions 列出版本
	ListVersions(
		ctx context.Context,
		header *pbcommon.Header,
		datasetID types.UUID,
		paging types.Paging,
	) (*[]DatasetVersionListItem, int, error)

	// ListVersionFiles 列出版本文件
	ListVersionFiles(
		ctx context.Context,
		header *pbcommon.Header,
		datasetID types.UUID,
		versionID types.UUID,
		paging types.Paging,
		path string,
	) (*[]api.FileInfo, int, error)

	// BatchGetVersions 批量获取版本
	BatchGetVersions(
		ctx context.Context,
		header *pbcommon.Header,
		versionIDs []types.UUID,
	) ([]*api.DatasetVersionBasic, error)

	// VersionComplete 版本完成
	VersionComplete(ctx context.Context, header *pbcommon.Header, datasetID types.UUID, versionID types.UUID) error

	// VersionUpdateStatus 更新版本状态
	VersionUpdateStatus(ctx context.Context, header *pbcommon.Header, datasetID types.UUID, versionID types.UUID) error

	// DeleteTempFiles 删除临时文件
	DeleteTempFiles(
		ctx context.Context,
		header *pbcommon.Header,
		datasetID types.UUID,
		versionID types.UUID,
		fileNames []string,
		deleteAllFiles bool,
	) (*TempFileDeletionResult, error)

	// ShareVersion 分享版本
	ShareVersion(
		ctx context.Context,
		header *pbcommon.Header,
		datasetID types.UUID,
		versionID types.UUID,
		options *ShareVersionOptions,
	) (*ShareVersionResult, error)

	// CheckUploadPrerequisites check upload auth and storage quota
	// Returns true if passed, false otherwise
	CheckUploadPrerequisites(
		ctx context.Context,
		header *pbcommon.Header,
		datasetID types.UUID,
		versionID types.UUID,
		fileSize int64,
	) (bool, error)

	CategorizeVersionsByReferenceCount(
		ctx context.Context,
		versions []*api.DatasetVersion,
		versionIDs []types.UUID,
	) (versionsToDeleteFiles []*api.DatasetVersion, versionsToDeleteLinks []*api.DatasetVersion, err error)

	// GetVersionsByStatus 根据状态获取版本列表（内部接口，worker调用）
	GetVersionsByStatus(
		ctx context.Context,
		statuses []types.DatasetVersionState,
	) ([]*api.VersionWithFormat, error)

	// BatchGetDatasetVersionInfo 批量获取数据集版本信息（内部接口）
	BatchGetDatasetVersionInfo(
		ctx context.Context,
		header *pbcommon.Header,
		datasetIDs []types.UUID,
		versionIDs []types.UUID,
		userID int64,
		mgmtMode bool,
	) ([]*DatasetVersionInfoItem, error)

	UpdateVersionsToDeletingState(
		ctx context.Context,
		datasetID types.UUID,
		versionIDs []types.UUID,
	) error

	// FileSizeCallback 文件大小统计回调处理
	FileSizeCallback(ctx context.Context, request *FileSizeCallbackRequest) error

	// HandleQuotaDeductionForCallback handles quota deduction and status update for callback
	HandleQuotaDeductionForCallback(
		ctx context.Context,
		dataset *api.Dataset,
		version *api.DatasetVersion,
		totalSize int64,
		importMethod types.DatasetImportMethod,
		enforce bool,
		precheck bool,
	) error

	// RegisterQuotaDeductionRetry registers retry handler for quota deduction
	RegisterQuotaDeductionRetry(
		ctx context.Context,
		dataset *api.Dataset,
		version *api.DatasetVersion,
		totalSize int64,
		importMethod types.DatasetImportMethod,
		enforce bool,
		precheck bool,
	)

	// ContinuePreprocessJobSuccess 继续处理预处理任务成功后的逻辑（Size, Quota, Completion）
	ContinuePreprocessJobSuccess(
		ctx context.Context,
		header *pbcommon.Header,
		version *api.DatasetVersion,
	) error

	// CreateDataDirectories creates data directory and soft link directory
	CreateDataDirectories(
		ctx context.Context,
		header *pbcommon.Header,
		datasetID types.UUID,
		versionID types.UUID,
		sourceID types.UUID,
		ownerType types.OwnerType,
	) (createDirResp *workerclient.CreateDirectoryResult, err error)

	CleanupDirectories(
		ctx context.Context,
		header *pbcommon.Header,
		dataPath string,
		softLinkPath string,
	)

	HandleManualCopyQuota(
		ctx context.Context,
		header *pbcommon.Header,
		version *api.DatasetVersion,
	) error

	HandleManualCopyTicket(
		ctx context.Context,
		header *pbcommon.Header,
		version *api.DatasetVersion,
		comment string,
		createDirResp *workerclient.CreateDirectoryResult,
	) (*types.UUID, error)

	HandleSaveAsQuota(
		ctx context.Context,
		header *pbcommon.Header,
		version *api.DatasetVersion,
		dirSizeResp *workerclient.DirectorySizeResult,
	) error

	// CompleteSaveAsProcess completes the save as process
	CompleteSaveAsProcess(
		ctx context.Context,
		header *pbcommon.Header,
		version *api.DatasetVersion,
		requestVersion *api.DatasetVersion,
		createDirResp *workerclient.CreateDirectoryResult,
		dirSizeResp *workerclient.DirectorySizeResult,
	) error

	// HandleAsyncDeletion handles asynchronous deletion of versions
	HandleAsyncDeletion(
		ctx context.Context,
		header *pbcommon.Header,
		versionsToDeleteFiles []*api.DatasetVersion,
		versionsToDeleteLinks []*api.DatasetVersion,
	) error

	CleanupVersionAndDirectories(
		ctx context.Context,
		header *pbcommon.Header,
		version *api.DatasetVersion,
		dataPath string,
		softLinkPath string,
	)

	// HandleShareVersionQuotaDeduction handles quota deduction for the shared version
	HandleShareVersionQuotaDeduction(
		ctx context.Context,
		newDataset *api.Dataset,
		newVersion *api.DatasetVersion,
		originalVersion *api.DatasetVersion,
		header *pbcommon.Header,
		createDirResp *workerclient.CreateDirectoryResult,
		enforce bool,
		precheck bool,
	) error

	// UpdateToAvailableState updates the dataset and version to available state
	UpdateToAvailableState(
		ctx context.Context,
		newDataset *api.Dataset,
		newVersion *api.DatasetVersion,
	) error
}

// PreprocessJobManager 定义预处理任务管理的业务接口
type PreprocessJobManager interface {
	// CreatePreprocessJob 创建预处理任务
	CreatePreprocessJob(ctx context.Context, req *api.PreprocessJob) (*JobCreationResult, error)

	// CreatePreprocessJobWithVersion 创建预处理任务和新版本
	CreatePreprocessJobWithVersion(
		ctx context.Context,
		header *pbcommon.Header,
		req *PreprocessJobCreationRequest,
	) (*JobCreationResult, error)

	// ResumeInitJob 恢复处于Init状态的任务
	ResumeInitJob(ctx context.Context, jobID types.UUID) error

	// GetPreprocessJob 获取预处理任务详情
	GetPreprocessJob(
		ctx context.Context,
		header *pbcommon.Header,
		preprocessID types.UUID,
	) (*PreprocessJobWithNames, error)

	// GetPreprocessJobLite 获取预处理任务详情（无权限检查）
	GetPreprocessJobLite(
		ctx context.Context,
		preprocessID types.UUID,
	) (*api.PreprocessJob, error)

	// BatchGetPreprocessJobLite 批量获取预处理任务详情（无权限检查，仅必要字段）
	BatchGetPreprocessJobLite(
		ctx context.Context,
		ids []types.UUID,
	) ([]*api.PreprocessJob, error)

	// UpdateJobStatus 更新预处理任务状态
	UpdateJobStatus(
		ctx context.Context,
		jobID types.UUID,
		status types.State,
	) error

	// ListPreprocessJobs 获取预处理任务列表
	ListPreprocessJobs(ctx context.Context, req *api.PreprocessJobQueryParams) ([]*PreprocessJobListItem, int64, error)

	// BatchCancelPreprocess 批量取消预处理任务
	BatchCancelPreprocess(
		ctx context.Context,
		header *pbcommon.Header,
		ids []types.UUID,
		projectIDs []types.UUID,
	) (*api.BatchOperationResult, error)

	// BatchDeletePreprocess 批量删除预处理任务
	BatchDeletePreprocess(
		ctx context.Context,
		header *pbcommon.Header,
		ids []types.UUID,
	) (*api.BatchOperationResult, error)

	// CountPreprocessJobs 按数量统计scope内的预处理任务
	CountPreprocessJobs(ctx context.Context, req *api.PreprocessCountParams) (map[string]int64, error)
}
