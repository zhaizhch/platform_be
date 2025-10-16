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
	sourceID types.UUID,
) (*CompleteUploadResponse, error) {
	// TODO wy:待实现
	_, _, _, _, _ = ctx, h, datasetID, versionID, sourceID
	// 返回一个fake的结果用于测试
	return &CompleteUploadResponse{
		Status:      "success",
		FileCount:   10,
		TotalSize:   1024000, // 1MB
		StoragePath: "/fake/storage/path/" + versionID.String(),
		SoftLink:    "/fake/soft/link/" + versionID.String(),
	}, nil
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
	// TODO wy:添加调用逻辑
	_, _, _, _, _ = ctx, h, datasetID, versionID, request // 等待实际实现

	return nil, nil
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

// CreateDataDirectories creates data directories for dataset storage.
// It takes a source ID and soft link path and returns the storage path and soft link path.
func CreateDataDirectories(
	ctx context.Context,
	h *commonpb.Header,
	sourceID types.UUID,
	softLinkPath string,
) (*CreateDirectoryResult, error) {
	// TODO wy:添加调用逻辑
	_, _, _, _ = ctx, h, sourceID, softLinkPath // 等待实际实现

	// 返回一个fake的结果用于测试
	return &CreateDirectoryResult{
		StoragePath:  "/fake/storage/path/" + sourceID.String(),
		SoftLinkPath: softLinkPath,
	}, nil
}
