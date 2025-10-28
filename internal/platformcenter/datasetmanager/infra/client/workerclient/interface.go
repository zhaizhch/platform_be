package workerclient

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
)

// Interface defines the interface for the worker client
type Interface interface {
	// CreateDataDirectories creates data directories for dataset storage
	CreateDataDirectories(
		ctx context.Context,
		h *commonpb.Header,
		sourceID types.UUID,
		softLinkPath string,
	) (*CreateDirectoryResult, error)

	// CleanUpDirectories cleans up data directories
	CleanUpDirectories(
		ctx context.Context,
		h *commonpb.Header,
		dataPath string,
		softLinkPath string,
	) error

	// DeleteDatasetAsync asynchronously deletes dataset versions
	DeleteDatasetAsync(
		ctx context.Context,
		h *commonpb.Header,
		req *AsyncDeleteRequest,
	) error

	// ListFiles lists files in a dataset version directory
	ListFiles(
		ctx context.Context,
		h *commonpb.Header,
		datasetID string,
		versionID string,
		req *ListFilesRequest,
	) (*ListFilesResponse, error)

	// GetDirectorySize gets the size of a directory
	GetDirectorySize(
		ctx context.Context,
		h *commonpb.Header,
		req *GetDirectorySizeRequest,
	) (*DirectorySizeResult, error)
}
