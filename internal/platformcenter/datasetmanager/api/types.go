package api

import (
	"time"

	"gorm.io/datatypes"
)

// PagingRequest 分页请求
type PagingRequest struct {
	PageSize int32  `json:"page_size"`
	Page     int32  `json:"page"`
	Sort     string `json:"sort"`
	Order    string `json:"order"`
}

// DatasetFilter 数据集过滤条件
type DatasetFilter struct {
	Name       *string  `json:"name"`
	Category   []string `json:"category"`
	Format     []string `json:"format"`
	Available  *bool    `json:"available"`
	Ownerships []string `json:"ownerships"`
}

// DatasetCountResult 数据集统计结果
type DatasetCountResult struct {
	Stats map[string]int32 `json:"stats"`
	Total int32            `json:"total"`
}

// ScopedDeletionResult 范围删除结果
type ScopedDeletionResult struct {
	AllSuccess bool             `json:"all_success"`
	Failures   []*FailedVersion `json:"failures"`
}

// FailedVersion 失败的版本信息
type FailedVersion struct {
	VersionID string `json:"version_id"`
	DatasetID string `json:"dataset_id"`
	Message   string `json:"message"`
}

// BatchDeletionResult 批量删除结果
type BatchDeletionResult struct {
	AllSuccess bool                 `json:"all_success"`
	Failures   []*DeleteFailureItem `json:"failures"`
}

// DeleteFailureItem 删除失败项
type DeleteFailureItem struct {
	ID      string `json:"id"`
	Message string `json:"message"`
}

// PagingInfo 分页信息
type PagingInfo struct {
	PageSize int32 `json:"page_size"`
	Page     int32 `json:"page"`
	Total    int32 `json:"total"`
}

type DatasetVersionMini struct {
	ID          string  `json:"id"`           // 版本ID
	DatasetID   string  `json:"dataset_id"`   // 数据集ID
	Status      string  `json:"status"`       // 状态
	StoragePath *string `json:"storage_path"` // 存储路径
}

// DatasetListItem 数据集基本信息
type DatasetListItem struct {
	ID               string     `json:"id"`
	Name             string     `json:"name"`
	CreatorID        int64      `json:"creator_id"`
	CreatorName      string     `json:"creator_name"`
	OrganizationID   *string    `json:"organization_id"`
	OrganizationName *string    `json:"organization_name"`
	ProjectID        *string    `json:"project_id"`
	ProjectName      *string    `json:"project_name"`
	Ownership        string     `json:"ownership"`
	Category         string     `json:"category"`
	Format           string     `json:"format"`
	Type             string     `json:"type"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
	AvailableAt      *time.Time `json:"available_at"`
	Available        bool       `json:"available"`
}

// DatasetVersionListItem 数据集版本摘要
type DatasetVersionListItem struct {
	ID           string     `json:"id"`
	DatasetID    string     `json:"dataset_id"`
	Name         string     `json:"name"`
	TotalSize    int64      `json:"total_size"`
	CreatedAt    time.Time  `json:"created_at"`
	AvailableAt  *time.Time `json:"available_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
	Status       string     `json:"status"`
	ImportMethod string     `json:"import_method"`
	StoragePath  *string    `json:"storage_path"`
}

// DatasetDetail 数据集详细信息
type DatasetDetail struct {
	DatasetItem  *DatasetListItem          `json:"dataset_item"`
	SourceName   string                    `json:"source_name"`
	Description  *string                   `json:"description"`
	Tags         datatypes.JSON            `json:"tags"`
	VersionItems []*DatasetVersionListItem `json:"version_items"`
}

// FileInfo 文件信息
type FileInfo struct {
	Name       string    `json:"name"`
	Size       int64     `json:"size"`
	CreatedAt  time.Time `json:"created_at"`
	ModifiedAt time.Time `json:"modified_at"`
	IsDir      bool      `json:"is_dir"`
}

// VersionFileListResult 版本文件列表结果
type VersionFileListResult struct {
	Paging *PagingInfo `json:"paging"`
	Files  []*FileInfo `json:"files"`
	Path   string      `json:"path"`
}
