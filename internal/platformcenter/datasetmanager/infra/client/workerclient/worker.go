package workerclient

import (
	"context"
	"fmt"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
)

func CompleteUpload(ctx context.Context, h *commonpb.Header, datasetID types.UUID, versionID types.UUID) (*CompleteUploadResponse, error) {
	// TODO
	_, _, _, _ = ctx, h, datasetID, versionID // 等待实际实现

	// Fake implementation for testing
	return &CompleteUploadResponse{
		Status:      "success",
		FileCount:   5,
		TotalSize:   1024000, // 1MB
		StoragePath: fmt.Sprintf("/data/datasets/%s/versions/%s", datasetID.String(), versionID.String()),
		SoftLink:    fmt.Sprintf("/links/datasets/%s/versions/%s", datasetID.String(), versionID.String()),
	}, nil
}

func UploadFiles(ctx context.Context, h *commonpb.Header, datasetID types.UUID, versionID types.UUID, request UploadFilesRequest) (*UploadFilesResult, error) {
	// TODO
	_, _, _, _, _ = ctx, h, datasetID, versionID, request // 等待实际实现

	// Fake implementation for testing
	now := time.Now().Format(time.RFC3339)

	return &UploadFilesResult{
		Status: "success",
		Summary: UploadSummary{
			Total:     3,
			Success:   3,
			Failed:    0,
			TotalSize: 512000, // 500KB
		},
		SuccessFiles: FileList{
			&FileInfo{
				Name:       request.FileName,
				Size:       256000, // 250KB
				CreatedAt:  now,
				ModifiedAt: now,
			},
			&FileInfo{
				Name:       "metadata.json",
				Size:       128000, // 125KB
				CreatedAt:  now,
				ModifiedAt: now,
			},
			&FileInfo{
				Name:       "README.md",
				Size:       128000, // 125KB
				CreatedAt:  now,
				ModifiedAt: now,
			},
		},
		FailedFiles: []InvalidFile{},
		StoragePath: fmt.Sprintf("/tmp/uploads/%s/%s", datasetID.String(), versionID.String()),
	}, nil
}
