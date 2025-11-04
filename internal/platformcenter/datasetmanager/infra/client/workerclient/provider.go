package workerclient

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/env"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
)

// Provider defines the interface for getting worker clients
type Provider interface {
	GetWorkerClient() Interface
}

// workerClientProvider implements Provider
type workerClientProvider struct {
	useFake bool
	client  Interface
}

// NewWorkerClientProvider creates a new worker client provider
func NewWorkerClientProvider(useFake bool, workerEndpoint string) Provider {
	provider := &workerClientProvider{
		useFake: useFake,
	}

	if useFake {
		provider.client = FakeWorkerInstance
	} else {
		if workerEndpoint == "" {
			workerEndpoint = env.GetEnvOrDefault("WORKER_SERVICE_URL", "http://localhost:8081")
		}
		provider.client = NewWorkerClient(workerEndpoint)
	}

	return provider
}

// GetWorkerClient returns the appropriate worker client based on configuration
func (wcp *workerClientProvider) GetWorkerClient() Interface {
	return wcp.client
}

// Global provider instance
var globalProvider Provider

// InitializeProvider initializes the global worker client provider
func InitializeProvider(useFake bool, workerEndpoint string) {
	globalProvider = NewWorkerClientProvider(useFake, workerEndpoint)
}

// GetWorkerClient returns the appropriate worker client based on the global configuration
func GetWorkerClient() Interface {
	if globalProvider == nil {
		// Default to a real client if not initialized
		baseURL := env.GetEnvOrDefault("WORKER_SERVICE_URL", "http://localhost:8081")
		return NewWorkerClient(baseURL)
	}
	return globalProvider.GetWorkerClient()
}

// CreateDataDirectoriesWithProvider creates data directories for dataset storage
func CreateDataDirectoriesWithProvider(
	ctx context.Context,
	h *commonpb.Header,
	sourceID types.UUID,
	softLinkPath string,
) (*CreateDirectoryResult, error) {
	client := GetWorkerClient()
	return client.CreateDataDirectories(ctx, h, sourceID, softLinkPath)
}

// CleanUpDirectoriesWithProvider cleans up data directories
func CleanUpDirectoriesWithProvider(
	ctx context.Context,
	h *commonpb.Header,
	dataPath string,
	softLinkPath string,
) error {
	client := GetWorkerClient()
	return client.CleanUpDirectories(ctx, h, dataPath, softLinkPath)
}

// DeleteDatasetAsyncWithProvider asynchronously deletes dataset versions
func DeleteDatasetAsyncWithProvider(
	ctx context.Context,
	h *commonpb.Header,
	req *AsyncDeleteRequest,
) error {
	client := GetWorkerClient()
	return client.DeleteDatasetAsync(ctx, h, req)
}

// ListFilesWithProvider lists files in a dataset version directory
func ListFilesWithProvider(
	ctx context.Context,
	h *commonpb.Header,
	datasetID string,
	versionID string,
	req *ListFilesRequest,
) (*ListFilesResponse, error) {
	client := GetWorkerClient()
	return client.ListFiles(ctx, h, datasetID, versionID, req)
}

// GetDirectorySizeWithProvider gets the size of a directory
func GetDirectorySizeWithProvider(
	ctx context.Context,
	h *commonpb.Header,
	req *GetDirectorySizeRequest,
) (*DirectorySizeResult, error) {
	client := GetWorkerClient()
	return client.GetDirectorySize(ctx, h, req)
}

// CompleteUploadWithProvider completes the dataset upload process
func CompleteUploadWithProvider(
	ctx context.Context,
	h *commonpb.Header,
	datasetID string,
	versionID string,
	req *CompleteUploadRequest,
) (*CompleteUploadResponse, error) {
	client := GetWorkerClient()
	return client.CompleteUpload(ctx, h, datasetID, versionID, req)
}

// UploadFilesWithProvider uploads dataset files based on the provided request information
func UploadFilesWithProvider(
	ctx context.Context,
	h *commonpb.Header,
	datasetID string,
	versionID string,
	req *UploadFilesRequest,
) (*UploadFilesResult, error) {
	client := GetWorkerClient()
	return client.UploadFiles(ctx, h, datasetID, versionID, req)
}

// DeleteFilesWithProvider deletes files from a dataset version directory
func DeleteFilesWithProvider(
	ctx context.Context,
	h *commonpb.Header,
	datasetID string,
	versionID string,
	req *DeleteFilesRequest,
) (*DeleteFilesResult, error) {
	client := GetWorkerClient()
	return client.DeleteFiles(ctx, h, datasetID, versionID, req)
}
