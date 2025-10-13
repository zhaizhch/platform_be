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
