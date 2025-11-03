package workerclient

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
)

// FakeWorkerInstance is the global instance of the fake worker client
var FakeWorkerInstance *FakeWorkerClient

func init() {
	FakeWorkerInstance = build()
}

func build() *FakeWorkerClient {
	return &FakeWorkerClient{
		CreateDataDirectoriesCalls: make([]CreateDataDirectoriesCall, 0),
		CleanUpDirectoriesCalls:    make([]CleanUpDirectoriesCall, 0),
		DeleteDatasetAsyncCalls:    make([]DeleteDatasetAsyncCall, 0),
		ListFilesCalls:             make([]ListFilesCall, 0),
		GetDirectorySizeCalls:      make([]GetDirectorySizeCall, 0),
	}
}

// Ensure FakeWorkerClient implements WorkerClientInterface
var _ Interface = &FakeWorkerClient{}

// CreateDataDirectoriesCall represents a call to CreateDataDirectories
type CreateDataDirectoriesCall struct {
	Ctx          context.Context
	Header       *commonpb.Header
	SourceID     types.UUID
	SoftLinkPath string
}

// CleanUpDirectoriesCall represents a call to CleanUpDirectories
type CleanUpDirectoriesCall struct {
	Ctx          context.Context
	Header       *commonpb.Header
	DataPath     string
	SoftLinkPath string
}

// DeleteDatasetAsyncCall represents a call to DeleteDatasetAsync
type DeleteDatasetAsyncCall struct {
	Ctx    context.Context
	Header *commonpb.Header
	Req    *AsyncDeleteRequest
}

// ListFilesCall represents a call to ListFiles
type ListFilesCall struct {
	Ctx       context.Context
	Header    *commonpb.Header
	DatasetID string
	VersionID string
	Req       *ListFilesRequest
}

// GetDirectorySizeCall represents a call to GetDirectorySize
type GetDirectorySizeCall struct {
	Ctx    context.Context
	Header *commonpb.Header
	Req    *GetDirectorySizeRequest
}

// FakeWorkerClient implements a fake worker client for testing purposes
type FakeWorkerClient struct {
	// Call tracking
	CreateDataDirectoriesCalls []CreateDataDirectoriesCall
	CleanUpDirectoriesCalls    []CleanUpDirectoriesCall
	DeleteDatasetAsyncCalls    []DeleteDatasetAsyncCall
	ListFilesCalls             []ListFilesCall
	GetDirectorySizeCalls      []GetDirectorySizeCall

	// Mock responses
	CreateDataDirectoriesResult *CreateDirectoryResult
	CreateDataDirectoriesError  error
	CleanUpDirectoriesError     error
	DeleteDatasetAsyncError     error
	ListFilesResult             *ListFilesResponse
	ListFilesError              error
	GetDirectorySizeResult      *DirectorySizeResult
	GetDirectorySizeError       error
}

// CreateDataDirectories creates data directories for dataset storage
func (fwc *FakeWorkerClient) CreateDataDirectories(
	ctx context.Context,
	h *commonpb.Header,
	sourceID types.UUID,
	softLinkPath string,
) (*CreateDirectoryResult, error) {
	// Record the call
	fwc.CreateDataDirectoriesCalls = append(fwc.CreateDataDirectoriesCalls, CreateDataDirectoriesCall{
		Ctx:          ctx,
		Header:       h,
		SourceID:     sourceID,
		SoftLinkPath: softLinkPath,
	})

	// Return mock response or error
	if fwc.CreateDataDirectoriesError != nil {
		return nil, fwc.CreateDataDirectoriesError
	}

	if fwc.CreateDataDirectoriesResult != nil {
		return fwc.CreateDataDirectoriesResult, nil
	}

	// Default response
	return &CreateDirectoryResult{
		StoragePath:  "pvc://dataset-worker-pvc:platform-assets/datasets/fake-dataset-id",
		SoftLinkPath: "pvc://dataset-worker-pvc:platform-assets/dataset-targets/fake-soft-link",
	}, nil
}

// CleanUpDirectories cleans up data directories
func (fwc *FakeWorkerClient) CleanUpDirectories(
	ctx context.Context,
	h *commonpb.Header,
	dataPath string,
	softLinkPath string,
) error {
	// Record the call
	fwc.CleanUpDirectoriesCalls = append(fwc.CleanUpDirectoriesCalls, CleanUpDirectoriesCall{
		Ctx:          ctx,
		Header:       h,
		DataPath:     dataPath,
		SoftLinkPath: softLinkPath,
	})

	// Return mock error if set
	return fwc.CleanUpDirectoriesError
}

// DeleteDatasetAsync asynchronously deletes dataset versions
func (fwc *FakeWorkerClient) DeleteDatasetAsync(
	ctx context.Context,
	h *commonpb.Header,
	req *AsyncDeleteRequest,
) error {
	// Record the call
	fwc.DeleteDatasetAsyncCalls = append(fwc.DeleteDatasetAsyncCalls, DeleteDatasetAsyncCall{
		Ctx:    ctx,
		Header: h,
		Req:    req,
	})

	// Return mock error if set
	return fwc.DeleteDatasetAsyncError
}

// ListFiles lists files in a dataset version directory
func (fwc *FakeWorkerClient) ListFiles(
	ctx context.Context,
	h *commonpb.Header,
	datasetID string,
	versionID string,
	req *ListFilesRequest,
) (*ListFilesResponse, error) {
	// Record the call
	fwc.ListFilesCalls = append(fwc.ListFilesCalls, ListFilesCall{
		Ctx:       ctx,
		Header:    h,
		DatasetID: datasetID,
		VersionID: versionID,
		Req:       req,
	})

	// Return mock response or error
	if fwc.ListFilesError != nil {
		return nil, fwc.ListFilesError
	}

	if fwc.ListFilesResult != nil {
		return fwc.ListFilesResult, nil
	}

	// Default response
	return &ListFilesResponse{
		Files: FileList{
			&FileInfo{
				Name:       "test-file.txt",
				Type:       FileTypeFile,
				Size:       1024,
				CreatedAt:  "2023-01-01T00:00:00Z",
				ModifiedAt: "2023-01-01T00:00:00Z",
			},
			&FileInfo{
				Name:       "test-directory",
				Type:       FileTypeDirectory,
				Size:       0,
				CreatedAt:  "2023-01-01T00:00:00Z",
				ModifiedAt: "2023-01-01T00:00:00Z",
			},
		},
		Total:     2,
		TotalSize: 1024,
		Status:    "success",
	}, nil
}

// GetDirectorySize gets the size of a directory
func (fwc *FakeWorkerClient) GetDirectorySize(
	ctx context.Context,
	h *commonpb.Header,
	req *GetDirectorySizeRequest,
) (*DirectorySizeResult, error) {
	// Record the call
	fwc.GetDirectorySizeCalls = append(fwc.GetDirectorySizeCalls, GetDirectorySizeCall{
		Ctx:    ctx,
		Header: h,
		Req:    req,
	})

	// Return mock response or error
	if fwc.GetDirectorySizeError != nil {
		return nil, fwc.GetDirectorySizeError
	}

	if fwc.GetDirectorySizeResult != nil {
		return fwc.GetDirectorySizeResult, nil
	}

	// Default response
	return &DirectorySizeResult{
		FileCount: 5,
		TotalSize: 10240,
		Files: FileList{
			&FileInfo{
				Name:       "file1.txt",
				Type:       FileTypeFile,
				Size:       1024,
				CreatedAt:  "2023-01-01T00:00:00Z",
				ModifiedAt: "2023-01-01T00:00:00Z",
			},
			&FileInfo{
				Name:       "file2.txt",
				Type:       FileTypeFile,
				Size:       2048,
				CreatedAt:  "2023-01-01T00:00:00Z",
				ModifiedAt: "2023-01-01T00:00:00Z",
			},
		},
	}, nil
}
