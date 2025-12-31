package business

import (
	"context"
	"encoding/json"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/ticketmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/ticketmanager/repo"
	pbdataset "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/datasetmanager"
	pbmodel "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/modelrepo"

	_ "github.com/ncruces/go-sqlite3/embed" // import sqlite3 driver

	sqlite "github.com/ncruces/go-sqlite3/gormlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// Mock clients
type mockDatasetClient struct {
	pbdataset.DatasetManagerServiceClient
	getVersionsByStatusFunc func(ctx context.Context, in *pbdataset.GetVersionsByStatusRequest, opts ...grpc.CallOption) (*pbdataset.GetVersionsByStatusResponse, error)
}

func (m *mockDatasetClient) GetVersionsByStatus(ctx context.Context, in *pbdataset.GetVersionsByStatusRequest, opts ...grpc.CallOption) (*pbdataset.GetVersionsByStatusResponse, error) {
	if m.getVersionsByStatusFunc != nil {
		return m.getVersionsByStatusFunc(ctx, in, opts...)
	}
	return &pbdataset.GetVersionsByStatusResponse{}, nil
}

type mockModelClient struct {
	pbmodel.ModelServiceClient
	listModelsFunc func(ctx context.Context, in *pbmodel.ListModelsRequest, opts ...grpc.CallOption) (*pbmodel.ListModelsResponse, error)
}

func (m *mockModelClient) ListModels(ctx context.Context, in *pbmodel.ListModelsRequest, opts ...grpc.CallOption) (*pbmodel.ListModelsResponse, error) {
	if m.listModelsFunc != nil {
		return m.listModelsFunc(ctx, in, opts...)
	}
	return &pbmodel.ListModelsResponse{}, nil
}

func newTestFailoverManager(t *testing.T) (*FailoverManager, *gorm.DB, *mockDatasetClient, *mockModelClient) {
	t.Helper()

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)

	err = db.AutoMigrate(&api.Ticket{}, &api.TicketLog{})
	require.NoError(t, err)

	ticketRepo := repo.NewTicketRepo()
	dsClient := &mockDatasetClient{}
	mdClient := &mockModelClient{}

	fm := NewFailoverManager(db, ticketRepo, dsClient, mdClient)
	return fm, db, dsClient, mdClient
}

func TestProcessModelFailover(t *testing.T) {
	fm, db, _, mdClient := newTestFailoverManager(t)
	ctx := context.Background()

	// Setup test data
	modelID := types.NewUUID()
	revisionID := types.NewUUID()
	ticketID := types.NewUUID()

	// Create a ticket in PROCESSING status
	extraInfo := map[string]interface{}{
		"model_id":    modelID.String(),
		"revision_id": revisionID.String(),
		"path":        "/tmp",
		"size":        100,
	}
	extraInfoBytes, _ := json.Marshal(extraInfo)

	ticket := &api.Ticket{
		Title:          "Test Ticket",
		Type:           api.TicketTypeModelImport.String(),
		Status:         TicketStatusProcessing.String(),
		CreatorID:      1,
		OrganizationID: types.NewUUID(),
		ProjectID:      types.NewUUID(),
		ExtraInfo:      datatypes.JSON(extraInfoBytes),
	}
	ticket.ID = ticketID
	err := db.Create(ticket).Error
	require.NoError(t, err)

	// Mock ListModels response
	mdClient.listModelsFunc = func(_ context.Context, _ *pbmodel.ListModelsRequest, _ ...grpc.CallOption) (*pbmodel.ListModelsResponse, error) {
		return &pbmodel.ListModelsResponse{
			Models: []*pbmodel.Model{
				{
					Id:   modelID.String(),
					Name: "Test Model",
					Revisions: []*pbmodel.ModelRevision{
						{
							Id:           revisionID.String(),
							Name:         "v1.0",
							State:        pbmodel.RevisionState_REVISION_AVAILABLE,
							ImportMethod: pbmodel.ImportMethod_MANUAL_UPLOAD,
						},
					},
				},
			},
		}, nil
	}

	// Run failover
	fm.processModelFailover(ctx)

	// Verify ticket status updated to CLOSE
	var updatedTicket api.Ticket
	err = db.First(&updatedTicket, "id = ?", ticketID).Error
	require.NoError(t, err)
	assert.Equal(t, TicketStatusClose.String(), updatedTicket.Status)
}

func TestProcessModelFailover_Imported(t *testing.T) {
	fm, db, _, mdClient := newTestFailoverManager(t)
	ctx := context.Background()

	modelID := types.NewUUID()
	revisionID := types.NewUUID()
	ticketID := types.NewUUID()

	// Create a ticket in PROCESSING status
	extraInfo := map[string]interface{}{
		"model_id":    modelID.String(),
		"revision_id": revisionID.String(),
		"path":        "/tmp",
		"size":        100,
	}
	extraInfoBytes, _ := json.Marshal(extraInfo)

	ticket := &api.Ticket{
		Title:          "Test Ticket",
		Type:           api.TicketTypeModelImport.String(),
		Status:         TicketStatusProcessing.String(),
		CreatorID:      1,
		OrganizationID: types.NewUUID(),
		ProjectID:      types.NewUUID(),
		ExtraInfo:      datatypes.JSON(extraInfoBytes),
	}
	ticket.ID = ticketID
	err := db.Create(ticket).Error
	require.NoError(t, err)

	// Mock ListModels response with IMPORTED state
	mdClient.listModelsFunc = func(_ context.Context, _ *pbmodel.ListModelsRequest, _ ...grpc.CallOption) (*pbmodel.ListModelsResponse, error) {
		return &pbmodel.ListModelsResponse{
			Models: []*pbmodel.Model{
				{
					Id:   modelID.String(),
					Name: "Test Model",
					Revisions: []*pbmodel.ModelRevision{
						{
							Id:           revisionID.String(),
							Name:         "v1.0",
							State:        pbmodel.RevisionState_REVISION_IMPORTED,
							ImportMethod: pbmodel.ImportMethod_MANUAL_UPLOAD,
						},
					},
				},
			},
		}, nil
	}

	// Run failover
	fm.processModelFailover(ctx)

	// Verify ticket status updated to TO_BE_ACCEPTED
	var updatedTicket api.Ticket
	err = db.First(&updatedTicket, "id = ?", ticketID).Error
	require.NoError(t, err)
	assert.Equal(t, TicketStatusToBeAccepted.String(), updatedTicket.Status)
}

func TestProcessModelFailover_Importing(t *testing.T) {
	fm, db, _, mdClient := newTestFailoverManager(t)
	ctx := context.Background()

	modelID := types.NewUUID()
	revisionID := types.NewUUID()
	ticketID := types.NewUUID()

	// Create a ticket in TO_BE_ACCEPTED status (simulating a regression or restart)
	extraInfo := map[string]interface{}{
		"model_id":    modelID.String(),
		"revision_id": revisionID.String(),
		"path":        "/tmp",
		"size":        100,
	}
	extraInfoBytes, _ := json.Marshal(extraInfo)

	ticket := &api.Ticket{
		Title:          "Test Ticket",
		Type:           api.TicketTypeModelImport.String(),
		Status:         TicketStatusToBeAccepted.String(),
		CreatorID:      1,
		OrganizationID: types.NewUUID(),
		ProjectID:      types.NewUUID(),
		ExtraInfo:      datatypes.JSON(extraInfoBytes),
	}
	ticket.ID = ticketID
	err := db.Create(ticket).Error
	require.NoError(t, err)

	// Mock ListModels response with IMPORTING state
	mdClient.listModelsFunc = func(_ context.Context, _ *pbmodel.ListModelsRequest, _ ...grpc.CallOption) (*pbmodel.ListModelsResponse, error) {
		return &pbmodel.ListModelsResponse{
			Models: []*pbmodel.Model{
				{
					Id:   modelID.String(),
					Name: "Test Model",
					Revisions: []*pbmodel.ModelRevision{
						{
							Id:           revisionID.String(),
							Name:         "v1.0",
							State:        pbmodel.RevisionState_REVISION_IMPORTING,
							ImportMethod: pbmodel.ImportMethod_MANUAL_UPLOAD,
						},
					},
				},
			},
		}, nil
	}

	// Run failover
	fm.processModelFailover(ctx)

	// Verify ticket status updated to PROCESSING
	var updatedTicket api.Ticket
	err = db.First(&updatedTicket, "id = ?", ticketID).Error
	require.NoError(t, err)
	assert.Equal(t, TicketStatusProcessing.String(), updatedTicket.Status)
}

func TestProcessDatasetFailover(t *testing.T) {
	fm, db, dsClient, _ := newTestFailoverManager(t)
	ctx := context.Background()

	datasetID := types.NewUUID()
	versionID := types.NewUUID()
	ticketID := types.NewUUID()

	// Create a ticket in PROCESSING status
	extraInfo := map[string]interface{}{
		"dataset_id": datasetID.String(),
		"version_id": versionID.String(),
		"path":       "/tmp",
		"size":       100,
	}
	extraInfoBytes, _ := json.Marshal(extraInfo)

	ticket := &api.Ticket{
		Title:          "Test Ticket",
		Type:           api.TicketTypeDataImport.String(),
		Status:         TicketStatusProcessing.String(),
		CreatorID:      1,
		OrganizationID: types.NewUUID(),
		ProjectID:      types.NewUUID(),
		ExtraInfo:      datatypes.JSON(extraInfoBytes),
	}
	ticket.ID = ticketID
	err := db.Create(ticket).Error
	require.NoError(t, err)

	// Mock GetVersionsByStatus response
	dsClient.getVersionsByStatusFunc = func(_ context.Context, _ *pbdataset.GetVersionsByStatusRequest, _ ...grpc.CallOption) (*pbdataset.GetVersionsByStatusResponse, error) {
		return &pbdataset.GetVersionsByStatusResponse{
			ManualVersions: []*pbdataset.VersionItem{
				{
					DatasetId: datasetID.String(),
					VersionId: versionID.String(),
					Status:    pbdataset.DatasetVersionStatus_VERSION_AVAILABLE,
				},
			},
		}, nil
	}

	// Run failover
	fm.processDatasetFailover(ctx)

	// Verify ticket status updated to CLOSE
	var updatedTicket api.Ticket
	err = db.First(&updatedTicket, "id = ?", ticketID).Error
	require.NoError(t, err)
	assert.Equal(t, TicketStatusClose.String(), updatedTicket.Status)
}
