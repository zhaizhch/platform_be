package business

import (
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/api"

	"gorm.io/datatypes"
)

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
	ScopeType          string `json:"scope_type"`
	ScopeID            string `json:"scope_id"`
	Name               string `json:"name"`
	Description        string `json:"description"`
	VersionName        string `json:"version_name"`
	VersionDescription string `json:"version_description"`
}

// DatasetCreationResult 数据集创建结果
type DatasetCreationResult struct {
	ID        string `json:"id"`
	VersionID string `json:"version_id"`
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
	Dataset  *api.Dataset              `json:"dataset"`
	Versions []*DatasetVersionListItem `json:"versions"`
}

// DatasetVersionListItem 数据集版本摘要
type DatasetVersionListItem struct {
	ID           types.UUID `json:"id"`
	DatasetID    types.UUID `json:"dataset_id"`
	Name         string     `json:"name"`
	TotalSize    int64      `json:"total_size"`
	CreatedAt    string     `json:"created_at"`
	AvailableAt  string     `json:"available_at"`
	UpdatedAt    string     `json:"updated_at"`
	Status       string     `json:"status"`
	ImportMethod string     `json:"import_method"`
	StoragePath  string     `json:"storage_path"`
}

// DatasetUpdateInfo 数据集更新信息
type DatasetUpdateInfo struct {
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Tags        map[string]string `json:"tags"`
}

// DatasetVersionInfo 数据集版本信息
type DatasetVersionInfo struct {
	Name         string `json:"name"`
	Description  string `json:"description"`
	ImportMethod string `json:"import_method"`
	Size         int64  `json:"size"`
	Comment      string `json:"comment"`
}

// DatasetInfo 数据集信息
type DatasetInfo struct {
	Name        string            `json:"name"`
	SourceName  string            `json:"source_name"`
	Description string            `json:"description"`
	Category    string            `json:"category"`
	Format      string            `json:"format"`
	Purpose     string            `json:"purpose"`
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
