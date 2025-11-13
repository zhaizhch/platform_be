// Package workerclient provides client functionality for interacting with the worker service
// that handles dataset file uploads and related operations.
package workerclient

import "gitlab.bjuci.io/platform-be/internal/common/types"

// UploadFilesRequest contains the information needed for uploading files to permanent storage
type UploadFilesRequest struct {
	SourceID         types.UUID            `json:"source_id"`          // 最终存储路径ID
	Category         types.DatasetCategory `json:"category"`           // 数据集分类
	Format           types.DatasetFormat   `json:"format"`             // 数据集格式
	OriginalFileName string                `json:"original_file_name"` // nginx存储文件路径名称
	FileName         string                `json:"file_name"`          // 保存文件名称
}

// CreateDataDirRequest represents the request structure for creating data directories
type CreateDataDirRequest struct {
	SourceID     string `json:"source_id"`
	SoftLinkPath string `json:"soft_link_path"`
}

// CleanUpDataDirRequest represents the request structure for cleaning up data directories
type CleanUpDataDirRequest struct {
	DataPath     string `json:"data_path"`
	SoftLinkPath string `json:"soft_link_path"`
}

// ListFilesRequest represents the request structure for listing files in a dataset version
type ListFilesRequest struct {
	StoragePath  string `json:"storage_path,omitempty"`
	RelativePath string `json:"relative_path,omitempty"`
	Page         int    `json:"page"`
	PageSize     int    `json:"page_size"`
	IsCache      bool   `json:"is_cache,omitempty"` // 是否从缓存目录获取文件列表
}

// GetDirectorySizeRequest represents the request structure for getting directory size
type GetDirectorySizeRequest struct {
	StoragePath string `json:"storage_path"`
}

// AsyncDeleteParam represents a single dataset version deletion parameter
type AsyncDeleteParam struct {
	DatasetID string `json:"dataset_id"`
	VersionID string `json:"version_id"`
	SoftLink  string `json:"soft_links_dir,omitempty"`
	FilesDir  string `json:"files_dir,omitempty"`
	IsCache   bool   `json:"is_cache"` // 是否从缓存目录删除
}

// AsyncDeleteRequest represents the request structure for async dataset deletion
type AsyncDeleteRequest struct {
	DeleteParams []AsyncDeleteParam `json:"delete_params"`
	CallbackPath string             `json:"callback_path"`
}

// CompleteUploadRequest represents the request structure for completing dataset upload
type CompleteUploadRequest struct {
	SourceStoragePath string `json:"source_storage_path"`
	SourceID          string `json:"source_id"`
	SoftLinkPath      string `json:"soft_link_path"`
	ImportMethod      string `json:"import_method,omitempty"` // 数据集导入方式
}

// DeleteFilesRequest represents the request structure for deleting files from a dataset version
type DeleteFilesRequest struct {
	FileNames   []string `json:"file_names,omitempty"`
	StoragePath string   `json:"storage_path,omitempty"`
}
