package service

import (
	"context"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/business"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/datasetmanager"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

// MockDatasetManager is a mock implementation of the DatasetManager interface
type MockDatasetManager struct {
	mock.Mock
}

func (m *MockDatasetManager) CreateDataset(ctx context.Context, header *pbcommon.Header, dataset *api.Dataset, version *api.DatasetVersion, comment string) (*business.DatasetCreationResult, error) {
	args := m.Called(ctx, header, dataset, version)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*business.DatasetCreationResult), args.Error(1)
}

// Add placeholder methods to satisfy the DatasetManager interface
func (m *MockDatasetManager) ListDatasets(ctx context.Context, header *pbcommon.Header, paging types.Paging, filter *api.DatasetFilter) (*[]business.DatasetListItem, int64, error) {
	_, _, _, _ = ctx, header, paging, filter
	return nil, 0, nil
}

func (m *MockDatasetManager) GetDataset(ctx context.Context, datasetID types.UUID, includeVersions bool) (*business.DatasetDetailResult, error) {
	_, _, _ = ctx, datasetID, includeVersions
	return nil, nil
}

func (m *MockDatasetManager) UpdateDataset(ctx context.Context, header *pbcommon.Header, datasetID types.UUID, updateInfo *business.DatasetUpdateInfo) error {
	_, _, _, _ = ctx, header, datasetID, updateInfo
	return nil
}

func (m *MockDatasetManager) DeleteDataset(ctx context.Context, datasetID types.UUID, force bool) error {
	_, _, _ = ctx, datasetID, force
	return nil
}

func (m *MockDatasetManager) DeleteDatasetCallback(ctx context.Context, datasetID types.UUID, versionID types.UUID) error {
	_, _, _ = ctx, datasetID, versionID
	return nil
}

func (m *MockDatasetManager) CountDatasets(ctx context.Context, params *api.DatasetCountParams) (*api.DatasetCountResult, error) {
	_, _ = ctx, params
	return nil, nil
}

func (m *MockDatasetManager) DeleteScopedDataset(ctx context.Context, scopeType types.OwnerType, scopeID types.UUID, isRemoveMember bool, userID int64) error {
	_, _, _, _, _ = ctx, scopeType, scopeID, isRemoveMember, userID
	return nil
}

func (m *MockDatasetManager) GetScopedDatasets(
	ctx context.Context,
	scopeType types.OwnerType,
	scopeID types.UUID,
	isRemoveMember bool,
	userID int64,
) ([]*api.Dataset, error) {
	_, _, _, _, _ = ctx, scopeType, scopeID, isRemoveMember, userID
	return nil, nil
}

// Add the missing method to satisfy the DatasetManager interface
func (m *MockDatasetManager) ListBriefDatasetsWithVersions(
	ctx context.Context,
	header *pbcommon.Header,
	tabType pb.TabTypeFilter,
	category pb.DatasetCategory,
) (*[]business.BriefDatasetListItem, int64, error) {
	_, _, _, _ = ctx, header, tabType, category
	return nil, 0, nil
}

func TestDatasetManagerService_CreateDataset(t *testing.T) {
	// Create mock dataset manager
	mockDatasetManager := new(MockDatasetManager)

	// Create service with mock
	service := &DatasetManagerService{
		datasetManager: mockDatasetManager,
	}

	// Prepare test data
	ctx := context.Background()
	request := &pb.CreateDatasetRequest{
		Header: &pbcommon.Header{
			User: &pbcommon.User{
				Id:       123,
				Username: "test-user",
			},
			Context: &pbcommon.Context{
				OrganizationId: "90f5a168-3ecb-ade7-a31b-e94f4d544710",
				ProjectId:      "b68db1c8-eda0-1c59-3eb3-3079dbae0efa",
			},
		},
		Dataset: &pb.DatasetInfo{
			Name:        "test-dataset",
			Description: "Test dataset description",
			Category:    pb.DatasetCategory_LLM_FT,
			Format:      pb.DatasetFormat_ALPACA_FT,
			Purpose:     pbcommon.WorkloadType_TRAINING,
		},
		Version: &pb.VersionInfo{
			Name:         "v1.0",
			Description:  "Initial version",
			ImportMethod: pb.ImportMethod_UPLOAD,
			Size:         1024,
		},
	}

	// Set up expectations
	expectedResult := &business.DatasetCreationResult{
		DatasetID: "7b0f740d-8234-9ee6-627e-c8e15331bc49",
		VersionID: "538d56a1-841b-f481-8ef3-38fe68cfa6f8",
	}
	mockDatasetManager.On("CreateDataset", mock.Anything, mock.AnythingOfType("*common.Header"), mock.Anything, mock.Anything).Return(expectedResult, nil)

	// Call the method under test
	response, err := service.CreateDataset(ctx, request)

	// Verify results
	assert.NoError(t, err)
	assert.NotNil(t, response)
	assert.Equal(t, "7b0f740d-8234-9ee6-627e-c8e15331bc49", response.Id)
	assert.Equal(t, "538d56a1-841b-f481-8ef3-38fe68cfa6f8", response.VersionId)

	// Assert that expectations were met
	mockDatasetManager.AssertExpectations(t)
}
