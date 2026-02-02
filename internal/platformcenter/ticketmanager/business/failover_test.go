package business

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	commonapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/domain"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/ticketmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/ticketmanager/repo"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbdataset "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/datasetmanager"

	_ "github.com/ncruces/go-sqlite3/embed" // import sqlite3 driver

	sqlite "github.com/ncruces/go-sqlite3/gormlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// TestMain 配置日志输出
func TestMain(m *testing.M) {
	logger, _ := zap.NewDevelopment(
		zap.AddCaller(),
		zap.AddStacktrace(zap.WarnLevel),
	)
	zap.ReplaceGlobals(logger)

	code := m.Run()

	_ = logger.Sync()
	os.Exit(code)
}

// createServiceTokenContext 创建包含service token的context用于测试
func createServiceTokenContext() context.Context {
	header := &pbcommon.Header{
		User: &pbcommon.User{
			Id:       commonapi.BuildInUserIDMap[commonapi.ServiceTokenUserName],
			Username: commonapi.ServiceTokenUserName,
		},
		Trace: &pbcommon.Trace{
			Id: types.NewUUID().String(),
		},
	}
	return types.WithHeader(context.Background(), header)
}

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

func newTestFailoverManager(t *testing.T) (*FailoverManager, *gorm.DB, *mockDatasetClient) {
	t.Helper()

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)

	err = db.AutoMigrate(&api.Ticket{}, &api.TicketLog{}, &domain.ModelEntity{}, &domain.ModelRevisionEntity{})
	require.NoError(t, err)

	ticketRepo := repo.NewTicketRepo()
	dsClient := &mockDatasetClient{}
	fm := NewFailoverManager(db, ticketRepo, dsClient, nil)
	return fm, db, dsClient
}

func TestProcessModelFailover(t *testing.T) {
	// 设置环境变量以便 processModelFailover 函数能够获取有效的 service token
	os.Setenv("SERVICE_TOKEN", "test-service-token")
	defer os.Unsetenv("SERVICE_TOKEN")

	fm, db, _ := newTestFailoverManager(t)
	ctx := createServiceTokenContext()

	// Setup test data
	modelID := types.NewUUID()
	revisionID := types.NewUUID()
	ticketID := types.NewUUID()

	// Create a ticket in PROCESSING status
	extraInfo := map[string]interface{}{
		"model_id":   modelID.String(),
		"version_id": revisionID.String(),
		"path":       "/tmp",
		"size":       100,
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

	// Create a model in the database
	model := &domain.ModelEntity{
		BaseModel: types.BaseModel{
			ID:        modelID,
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
		},
		Name:        "Test Model",
		Type:        "LLM",
		Usage:       "CHAT",
		Language:    "EN",
		CreatorID:   1,
		OwnerType:   int32(types.OwnerTypeUser),
		Description: func() *string { s := "Test Model Description"; return &s }(),
		Readme:      "Test Model README",
		State:       "AVAILABLE",
	}
	err = db.Create(model).Error
	require.NoError(t, err)

	// Create a model revision in the database
	revision := &domain.ModelRevisionEntity{
		BaseModel: types.BaseModel{
			ID:        revisionID,
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
		},
		Name:         "v1.0",
		ModelID:      modelID,
		Description:  func() *string { s := "Test Revision Description"; return &s }(),
		State:        string(types.RevisionStateAvailable),
		ImportMethod: string(types.ImportMethodManualUpload),
		Readme:       "Test Revision README",
	}
	err = db.Create(revision).Error
	require.NoError(t, err)

	// Run failover
	fm.processModelFailover(ctx)

	// 添加调试日志
	var allRevisions []domain.ModelRevisionEntity
	err = db.Find(&allRevisions).Error
	require.NoError(t, err)
	t.Logf("Total revisions in DB: %d", len(allRevisions))
	for _, rev := range allRevisions {
		t.Logf("Revision: ID=%s, ModelID=%s, State=%s", rev.ID, rev.ModelID, rev.State)
	}

	// Verify ticket status updated to CLOSE
	var updatedTicket api.Ticket
	err = db.First(&updatedTicket, "id = ?", ticketID).Error
	require.NoError(t, err)
	t.Logf("Ticket %s status: %s (expected: %s)", updatedTicket.ID, updatedTicket.Status, TicketStatusClose.String())
	assert.Equal(t, TicketStatusClose.String(), updatedTicket.Status)
}

func TestProcessModelFailover_Imported(t *testing.T) {
	// 设置环境变量以便 processModelFailover 函数能够获取有效的 service token
	os.Setenv("SERVICE_TOKEN", "test-service-token")
	defer os.Unsetenv("SERVICE_TOKEN")

	fm, db, _ := newTestFailoverManager(t)
	ctx := createServiceTokenContext()

	modelID := types.NewUUID()
	revisionID := types.NewUUID()
	ticketID := types.NewUUID()

	// Create a ticket in PROCESSING status
	extraInfo := map[string]interface{}{
		"model_id":   modelID.String(),
		"version_id": revisionID.String(),
		"path":       "/tmp",
		"size":       100,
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

	// Create a model in the database
	model := &domain.ModelEntity{
		BaseModel: types.BaseModel{
			ID:        modelID,
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
		},
		Name:        "Test Model",
		Type:        "LLM",
		Usage:       "CHAT",
		Language:    "EN",
		CreatorID:   1,
		OwnerType:   int32(types.OwnerTypeUser),
		Description: func() *string { s := "Test Model Description"; return &s }(),
		Readme:      "Test Model README",
		State:       "AVAILABLE",
	}
	err = db.Create(model).Error
	require.NoError(t, err)

	// Create a model revision in the database
	revision := &domain.ModelRevisionEntity{
		BaseModel: types.BaseModel{
			ID:        revisionID,
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
		},
		Name:         "v1.0",
		ModelID:      modelID,
		Description:  func() *string { s := "Test Revision Description"; return &s }(),
		State:        string(types.RevisionStateImported),
		ImportMethod: string(types.ImportMethodManualUpload),
		Readme:       "Test Revision README",
	}
	err = db.Create(revision).Error
	require.NoError(t, err)

	// Run failover
	fm.processModelFailover(ctx)

	// Verify ticket status updated to TO_BE_ACCEPTED
	var updatedTicket api.Ticket
	err = db.First(&updatedTicket, "id = ?", ticketID).Error
	require.NoError(t, err)
	assert.Equal(t, TicketStatusToBeAccepted.String(), updatedTicket.Status)
}

func TestProcessModelFailover_Importing(t *testing.T) {
	// 设置环境变量以便 processModelFailover 函数能够获取有效的 service token
	os.Setenv("SERVICE_TOKEN", "test-service-token")
	defer os.Unsetenv("SERVICE_TOKEN")

	fm, db, _ := newTestFailoverManager(t)
	ctx := createServiceTokenContext()

	modelID := types.NewUUID()
	revisionID := types.NewUUID()
	ticketID := types.NewUUID()

	// Create a ticket in TO_BE_ACCEPTED status (simulating a regression or restart)
	extraInfo := map[string]interface{}{
		"model_id":   modelID.String(),
		"version_id": revisionID.String(),
		"path":       "/tmp",
		"size":       100,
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

	// Create a model in the database
	model := &domain.ModelEntity{
		BaseModel: types.BaseModel{
			ID:        modelID,
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
		},
		Name:        "Test Model",
		Type:        "LLM",
		Usage:       "CHAT",
		Language:    "EN",
		CreatorID:   1,
		OwnerType:   int32(types.OwnerTypeUser),
		Description: func() *string { s := "Test Model Description"; return &s }(),
		Readme:      "Test Model README",
		State:       "AVAILABLE",
	}
	err = db.Create(model).Error
	require.NoError(t, err)

	// Create a model revision in the database
	revision := &domain.ModelRevisionEntity{
		BaseModel: types.BaseModel{
			ID:        revisionID,
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
		},
		Name:         "v1.0",
		ModelID:      modelID,
		Description:  func() *string { s := "Test Revision Description"; return &s }(),
		State:        string(types.RevisionStateImporting),
		ImportMethod: string(types.ImportMethodManualUpload),
		Readme:       "Test Revision README",
	}
	err = db.Create(revision).Error
	require.NoError(t, err)

	// Run failover
	fm.processModelFailover(ctx)

	// Verify ticket status updated to PROCESSING
	var updatedTicket api.Ticket
	err = db.First(&updatedTicket, "id = ?", ticketID).Error
	require.NoError(t, err)
	assert.Equal(t, TicketStatusProcessing.String(), updatedTicket.Status)
}

func TestProcessDatasetFailover(t *testing.T) {
	fm, db, dsClient := newTestFailoverManager(t)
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
