package business

import (
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/api"

	"gorm.io/datatypes"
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
	ID               types.UUID `json:"id"`
	Name             string     `json:"name"`
	CreatorID        int64      `json:"creator_id"`
	CreatorName      string     `json:"creator_name"`
	OrganizationID   types.UUID `json:"organization_id"`
	OrganizationName string     `json:"organization_name"`
	ProjectID        types.UUID `json:"project_id"`
	ProjectName      string     `json:"project_name"`
	Ownership        string     `json:"ownership"`
	Category         string     `json:"category"`
	Format           string     `json:"format"`
	Purpose          string     `json:"purpose"`
	CreatedAt        string     `json:"created_at"`
	UpdatedAt        string     `json:"updated_at"`
	AvailableAt      string     `json:"available_at"`
	Available        bool       `json:"available"`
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
	DatasetName       string
	VersionName       string
	TargetVersionName string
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
}

// PreprocessJobLite 预处理任务精简信息
type PreprocessJobLite struct {
	ID     types.UUID  `json:"id" gorm:"type:uuid"`
	Status types.State `json:"status" gorm:"type:smallint"`
}
