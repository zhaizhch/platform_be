// Package workerclient provides client functionality for interacting with the worker service
// that handles dataset file uploads and related operations.
package workerclient

import "gitlab.bjuci.io/platform-be/internal/common/types"

// UploadFilesRequest contains the information needed for uploading files to permanent storage
type UploadFilesRequest struct {
	SourceID         types.UUID            // 最终存储路径ID
	Category         types.DatasetCategory // 数据集分类
	Format           types.DatasetFormat   // 数据集格式
	OriginalFileName string                // nginx存储文件路径名称
	FileName         string                // 保存文件名称
	FileSizeBytes    int32                 // 文件大小(bytes)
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
}

// GetDirectorySizeRequest represents the request structure for getting directory size
type GetDirectorySizeRequest struct {
	StoragePath string `json:"storage_path"`
}

// AsyncDeleteParam represents a single dataset version deletion parameter
type AsyncDeleteParam struct {
	DatasetID string `json:"datasetid"`
	VersionID string `json:"versionid"`
	SoftLink  string `json:"soft_link,omitempty"`
	FilesDir  string `json:"files_dir,omitempty"`
}

// AsyncDeleteRequest represents the request structure for async dataset deletion
type AsyncDeleteRequest struct {
	DeleteParams []AsyncDeleteParam `json:"delete_params"`
	CallbackPath string             `json:"callback_path"`
}
