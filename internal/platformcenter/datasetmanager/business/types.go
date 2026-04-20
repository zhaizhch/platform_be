package business

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/api"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// ShareVersionResult 分享版本结果
type ShareVersionResult struct {
	NewDatasetID types.UUID `json:"new_dataset_id"`
	NewVersionID types.UUID `json:"new_version_id"`
}

// DeleteFailedFile 删除失败文件
type DeleteFailedFile struct {
	FileName string `json:"file_name"`
	Message  string `json:"message"`
}

// TempFileDeletionResult 临时文件删除结果
type TempFileDeletionResult struct {
	AllSuccess bool                `json:"all_success"`
	Failures   []*DeleteFailedFile `json:"failures"`
}

// ShareVersionOptions 分享版本选项
type ShareVersionOptions struct {
	ScopeType          types.OwnerType `json:"scope_type"`
	ScopeID            string          `json:"scope_id"`
	Name               string          `json:"name"`
	Description        *string         `json:"description"`
	VersionName        string          `json:"version_name"`
	VersionDescription *string         `json:"version_description"`
	Tags               datatypes.JSON  `json:"tags"`
}

// DatasetDetail 数据集详细信息
type DatasetDetail struct {
	DatasetItem  *DatasetListItem          `json:"dataset_item"`
	SourceName   string                    `json:"source_name"`
	Description  *string                   `json:"description"`
	Tags         datatypes.JSON            `json:"tags"`
	VersionItems []*DatasetVersionListItem `json:"version_items"`
}

// DatasetListItem 数据集基本信息
type DatasetListItem struct {
	ID               types.UUID        `json:"id"`
	Name             string            `json:"name"`
	CreatorID        int64             `json:"creator_id"`
	CreatorName      string            `json:"creator_name"`
	OrganizationID   types.UUID        `json:"organization_id"`
	OrganizationName string            `json:"organization_name"`
	ProjectID        types.UUID        `json:"project_id"`
	ProjectName      string            `json:"project_name"`
	Ownership        int32             `json:"ownership"`
	Category         string            `json:"category"`
	Format           string            `json:"format"`
	Purpose          string            `json:"purpose"`
	CreatedAt        string            `json:"created_at"`
	UpdatedAt        string            `json:"updated_at"`
	AvailableAt      string            `json:"available_at"`
	Available        bool              `json:"available"`
	SourceName       string            `json:"source_name"`
	Description      string            `json:"description"`
	Tags             map[string]string `json:"tags"`
	IsForAnnotation  bool              `json:"is_for_annotation"` // 是否用于标注
}

// DatasetDetailResult 数据集详情结果
type DatasetDetailResult struct {
	Dataset  *api.Dataset          `json:"dataset"`
	Versions []*api.DatasetVersion `json:"versions"`
}

// DatasetVersionListItem 数据集版本摘要
type DatasetVersionListItem struct {
	ID             types.UUID                `json:"id"`
	DatasetID      types.UUID                `json:"dataset_id"`
	Name           string                    `json:"name"`
	InputSizeBytes int64                     `json:"input_size_bytes"`
	TotalSizeBytes *int64                    `json:"total_size_bytes"`
	CreatedAt      string                    `json:"created_at"`
	AvailableAt    string                    `json:"available_at"`
	UpdatedAt      string                    `json:"updated_at"`
	Status         types.DatasetVersionState `json:"status"`
	ImportMethod   types.DatasetImportMethod `json:"import_method"`
	StoragePath    string                    `json:"storage_path"`
}

// DatasetUpdateInfo 数据集更新信息
type DatasetUpdateInfo struct {
	Name        string            `json:"name"`
	Description *string           `json:"description"`
	Tags        map[string]string `json:"tags"`
}

// JobCreationResult 预处理任务创建结果
type JobCreationResult struct {
	ID        types.UUID `json:"id"`         // 预处理任务id
	VersionID types.UUID `json:"version_id"` // 版本id
}

// PreprocessJobListItem 预处理任务列表项
type PreprocessJobListItem struct {
	api.PreprocessJob

	OrganizationName  string `json:"organization_name"`   // 组织名
	ProjectName       string `json:"project_name"`        // 项目名
	CreatorName       string `json:"creator_name"`        // 创建者用户名
	DatasetName       string `json:"dataset_name"`        // 数据集名
	VersionName       string `json:"version_name"`        // 旧版本名称
	TargetVersionName string `json:"target_version_name"` // 新版本名称
}

// PreprocessJobWithNames 包含名称信息的预处理任务
type PreprocessJobWithNames struct {
	*api.PreprocessJob
	CreatorName       string
	OrganizationName  string
	ProjectName       string
	QueueName         string
	DatasetName       string
	VersionName       string
	TargetVersionName string
}

// DatasetVersionInfoItem 数据集版本信息项（内部接口用）
type DatasetVersionInfoItem struct {
	DatasetID      types.UUID                `json:"dataset_id"`
	DatasetName    string                    `json:"dataset_name"`
	VersionID      types.UUID                `json:"version_id"`
	VersionName    string                    `json:"version_name"`
	Status         types.DatasetVersionState `json:"status"`
	CreatorID      int64                     `json:"creator_id"`
	OrganizationID types.UUID                `json:"organization_id"`
	ProjectID      types.UUID                `json:"project_id"`
}

// UploadRequest contains the information needed for uploading a version file
type UploadRequest struct {
	DatasetID        types.UUID
	VersionID        types.UUID
	UserID           int64
	OriginalFileName string
	FileName         string
	FileSizeBytes    int32 // 文件大小
}

// DatasetVersionQuotaUsage 数据集版本配额使用情况
type DatasetVersionQuotaUsage struct {
	DatasetID      string                    `json:"dataset_id"`
	VersionID      string                    `json:"version_id"`
	OrganizationID string                    `json:"organization_id"`
	ProjectID      string                    `json:"project_id"`
	OwnerID        int64                     `json:"owner_id"`
	OwnerType      types.OwnerType           `json:"owner_type"`
	TotalSize      int64                     `json:"total_size"`
	Status         types.DatasetVersionState `json:"status"`
}

// FileSizeCallbackRequest 文件大小统计回调请求
type FileSizeCallbackRequest struct {
	DatasetID      types.UUID                `json:"dataset_id"`
	VersionID      types.UUID                `json:"version_id"`
	StoragePath    string                    `json:"storage_path"`
	Type           types.DatasetImportMethod `json:"type"` // "MANUAL_UPLOAD" or "PREPROCESS"
	TotalSize      int64                     `json:"total_size"`
	ExpectedFormat string                    `json:"expected_format,omitempty"` // 仅manual_upload方式使用
	DeletedFiles   []string                  `json:"deleted_files,omitempty"`   // 仅manual_upload方式使用
	Timestamp      string                    `json:"timestamp"`
	Status         string                    `json:"status"`
	Error          string                    `json:"error_message"`
}

// PreprocessJobLite 预处理任务精简信息
type PreprocessJobLite struct {
	ID     types.UUID  `json:"id"     gorm:"type:uuid"`
	Status types.State `json:"status" gorm:"type:smallint"`
}

// PreprocessJobCreationContext encapsulates context and parameters for creating a preprocess job and version
type PreprocessJobCreationContext struct {
	Ctx             context.Context
	Req             *PreprocessJobCreationRequest
	OriginalDataset *DatasetDetailResult
	OriginalVersion *api.DatasetVersion
	InputSizeBytes  int64
	PreprocessJobID types.UUID
	SourceID        types.UUID
	InputPath       string
	OutputPath      string
	SoftLinkPath    string
}

// VersionCreationContext encapsulates context and parameters for creating a dataset version
type VersionCreationContext struct {
	Ctx             context.Context
	Tx              *gorm.DB
	Req             *PreprocessJobCreationRequest
	OriginalDataset *DatasetDetailResult
	OriginalVersion *api.DatasetVersion
	VersionSource   *api.DatasetVersionSource
	SoftLink        string
	InputSizeBytes  int64
}

// PreprocessJobCreationTxContext encapsulates context and parameters for creating a preprocess job within a transaction
type PreprocessJobCreationTxContext struct {
	Ctx             context.Context
	Tx              *gorm.DB
	Req             *PreprocessJobCreationRequest
	OriginalDataset *DatasetDetailResult
	NewVersionID    types.UUID
	PreprocessJobID types.UUID
	InputSizeBytes  int64
}

// VersionSourceCreationContext encapsulates context and parameters for creating a version source
type VersionSourceCreationContext struct {
	Ctx        context.Context
	Tx         *gorm.DB
	SourceID   types.UUID
	OutputPath string
}

// PreprocessJobCreationRequest contains all the information needed to create a preprocess job
type PreprocessJobCreationRequest struct {
	UserID            int64
	OrgID             types.UUID
	ProjID            types.UUID
	OriginalDatasetID types.UUID
	OriginalVersionID types.UUID
	// Extracted fields from Request
	VersionName    string
	ComputingQuota *pbcommon.ComputingQuotaItem
	QueueID        types.UUID
	JobName        string
	Description    string
	SizeBytes      int64
	JobDescription string
}

// PreprocessK8sJobCreationContext encapsulates all parameters needed for building a preprocess K8s job
type PreprocessK8sJobCreationContext struct {
	Ctx context.Context
	// Extracted fields from Req
	OrgID             types.UUID
	ProjID            types.UUID
	UserID            int64
	OriginalDatasetID types.UUID
	OriginalVersionID types.UUID
	QueueID           types.UUID
	ComputingQuota    *pbcommon.ComputingQuotaItem
	OriginalDataset   *DatasetDetailResult
	OriginalVersion   *api.DatasetVersion
	PreprocessJobID   types.UUID
	SourceID          types.UUID
	InputPath         string
	OutputPath        string
	SoftLinkPath      string
}

// BriefDatasetListItem 简化版数据集列表项（带版本信息）
type BriefDatasetListItem struct {
	ID             string                        `json:"id"`
	Name           string                        `json:"name"`
	ProjectID      string                        `json:"project_id"`
	OrganizationID string                        `json:"organization_id"`
	Category       string                        `json:"category"`
	Format         string                        `json:"format"`
	Purpose        string                        `json:"purpose"`
	ScopeType      int32                         `json:"scope_type"`
	VersionItems   []BriefDatasetVersionListItem `json:"version_items"`
}

// BriefDatasetVersionListItem 简化版数据集版本摘要
type BriefDatasetVersionListItem struct {
	ID             string                    `json:"id"`
	Name           string                    `json:"name"`
	Status         types.DatasetVersionState `json:"status"`
	TotalSizeBytes *int64                    `json:"total_size_bytes"`
	InputSizeBytes int64                     `json:"input_size_bytes"`
}
