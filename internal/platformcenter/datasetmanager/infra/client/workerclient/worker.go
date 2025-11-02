package workerclient

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
)

// CompleteUpload completes the dataset file upload process and returns
// information about the uploaded files including status, file count, total size,
// storage path and soft link.
func CompleteUpload(
	ctx context.Context,
	h *commonpb.Header,
	datasetID types.UUID,
	versionID types.UUID,
	sourceStoragePath string,
	sourceID string,
	softLinkPath string,
) (*CompleteUploadResponse, error) {
	// Create a new worker client with default configuration
	client := NewWorkerClient("")

	// Create the request
	req := &CompleteUploadRequest{
		SourceStoragePath: sourceStoragePath,
		SourceID:          sourceID,
		SoftLinkPath:      softLinkPath,
	}

	// Call the client method
	return client.CompleteUpload(ctx, h, datasetID.String(), versionID.String(), req)
}

// GetDirectorySize gets the size information of a directory including file count and total size.
// It returns a DirectorySizeResult with the file count, total size and file list.
func GetDirectorySize(
	ctx context.Context,
	h *commonpb.Header,
	storagePath string,
) (*DirectorySizeResult, error) {
	// TODO wy:添加调用逻辑
	_, _, _ = ctx, h, storagePath // 等待实际实现

	// 返回一个fake的结果用于测试
	return &DirectorySizeResult{
		FileCount: 1,
		TotalSize: 102400, // 100KB
		Files: FileList{
			&FileInfo{
				Name:       "file1.txt",
				Type:       FileTypeFile,
				Size:       102400, // 100KB
				CreatedAt:  "2023-01-01T00:00:00Z",
				ModifiedAt: "2023-01-01T00:00:00Z",
			},
		},
	}, nil
}

// ListFiles lists files in a dataset version directory and returns the result
// including file list, pagination information and total size.
func ListFiles(
	ctx context.Context,
	h *commonpb.Header,
	datasetID string,
	versionID string,
	request *ListFilesRequest,
) (*ListFilesResponse, error) {
	// Create a new worker client with default configuration
	client := NewWorkerClient("")

	// Call the client method
	return client.ListFiles(ctx, h, datasetID, versionID, request)
}

// UploadFiles uploads dataset files based on the provided request information
// and returns the result including status, summary of uploaded files, list of
// successful and failed files, and storage path.
func UploadFiles(
	ctx context.Context,
	h *commonpb.Header,
	datasetID types.UUID,
	versionID types.UUID,
	request *UploadFilesRequest,
) (*UploadFilesResult, error) {
	// Call the provider method
	return UploadFilesWithProvider(ctx, h, datasetID.String(), versionID.String(), request)
}

// DeleteFiles deletes files from a dataset version directory
// and returns the result including status, summary of deleted files,
// and current statistics.
func DeleteFiles(
	ctx context.Context,
	h *commonpb.Header,
	datasetID types.UUID,
	versionID types.UUID,
	request *DeleteFilesRequest,
) (*DeleteFilesResult, error) {
	// Call the provider method
	return DeleteFilesWithProvider(ctx, h, datasetID.String(), versionID.String(), request)
}
