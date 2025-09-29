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
