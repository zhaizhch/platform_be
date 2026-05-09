package business

import (
	"context"
	"sync"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/domain"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/infra/clients"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/mapper"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/repo"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	_ "github.com/ncruces/go-sqlite3/embed" // import sqlite3 driver

	sqlite "github.com/ncruces/go-sqlite3/gormlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// mockWorkerClientForDelete 用于 DeleteModelRevision 测试，记录是否调用了 DeleteRevision
type mockWorkerClientForDelete struct {
	mu                   sync.Mutex
	deleteRevisionCalled bool
	lastModelID          *types.UUID
	lastRevisionID       *types.UUID
}

func (m *mockWorkerClientForDelete) DeleteRevision(
	_ context.Context,
	_ *common.Header,
	modelID, revisionID *types.UUID,
) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.deleteRevisionCalled = true
	m.lastModelID = modelID
	m.lastRevisionID = revisionID
	return nil
}

func (m *mockWorkerClientForDelete) DeleteRevisionCalled() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.deleteRevisionCalled
}

func (m *mockWorkerClientForDelete) Reset() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.deleteRevisionCalled = false
	m.lastModelID = nil
	m.lastRevisionID = nil
}

// 实现 WorkerClient 其他方法（测试中未使用，仅满足接口）
func (m *mockWorkerClientForDelete) DownloadModel(
	_ context.Context, _ *common.Header, _, _ *types.UUID, _ map[string]interface{},
) error {
	return nil
}

func (m *mockWorkerClientForDelete) GetDownloadModelSize(
	_ context.Context, _ *common.Header, _ map[string]interface{},
) (int64, error) {
	return 0, nil
}

func (m *mockWorkerClientForDelete) GetLocalModelSize(
	_ context.Context, _ *common.Header, _ string,
) (int64, error) {
	return 0, nil
}

func (m *mockWorkerClientForDelete) RedownloadModel(
	_ context.Context, _ *common.Header, _, _ *types.UUID, _ map[string]interface{},
) error {
	return nil
}

func (m *mockWorkerClientForDelete) StopModel(
	_ context.Context, _ *common.Header, _, _ *types.UUID,
) error {
	return nil
}

func (m *mockWorkerClientForDelete) ManualUploadModel(
	_ context.Context, _ *common.Header, _, _, _ *types.UUID,
) error {
	return nil
}

func (m *mockWorkerClientForDelete) CopyModel(
	_ context.Context, _ *common.Header, _, _ *types.UUID, _ string,
) error {
	return nil
}

func (m *mockWorkerClientForDelete) GetDownloadProgress(
	_ context.Context, _ *common.Header, _, _ *types.UUID,
) (float64, int64, int64, error) {
	return 0, 0, 0, nil
}

func (m *mockWorkerClientForDelete) ShareModel(
	_ context.Context, _ *common.Header, _, _ *types.UUID, _ *types.UUID,
) error {
	return nil
}

func (m *mockWorkerClientForDelete) CompleteUpload(
	_ context.Context, _ *common.Header, _, _ *types.UUID, _ string,
) ([]byte, error) {
	return nil, nil
}

var _ clients.WorkerClient = (*mockWorkerClientForDelete)(nil)

// newTestRevisionBusinessForDelete 构造用于删除测试的 ModelRevisionBusiness（含 mock worker，无 externalClient）
func newTestRevisionBusinessForDelete(
	t *testing.T,
	workerClient clients.WorkerClient,
	quotaClient clients.QuotaManagerClient,
) (*modelRevisionBusiness, *gorm.DB) {
	t.Helper()

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err, "should create in-memory sqlite db")

	err = db.AutoMigrate(
		&domain.ModelEntity{},
		&domain.RecommendationEntity{},
		&domain.ModelRevisionEntity{},
		&domain.ModelRevisionSourceEntity{},
	)
	require.NoError(t, err, "should migrate schema")

	modelRepo := repo.NewModelRepo(db)
	revisionRepo := repo.NewModelRevisionRepo(db)
	revisionMapper := mapper.NewRevisionMapper()
	modelMapper := mapper.NewModelMapper()

	biz := NewModelRevisionBusiness(
		revisionRepo,
		modelRepo,
		revisionMapper,
		modelMapper,
		db,
		workerClient,
		nil, // externalClient：使用 OwnerTypeUser + 匹配的 header 即可通过权限
		quotaClient,
		nil,
		nil,
	).(*modelRevisionBusiness)

	return biz, db
}

// createContextWithHeaderForDelete 创建带 User 与 Context 的 context，使 OwnerTypeUser 模型通过归属与删除权限检查（无需 externalClient）
func createContextWithHeaderForDelete(ctx context.Context, userID int64, orgID, projectID types.UUID) context.Context {
	header := &common.Header{
		Token: "test-token",
		User:  &common.User{Id: userID},
		Context: &common.Context{
			OrganizationId: orgID.String(),
			ProjectId:      projectID.String(),
		},
	}
	return types.WithHeader(ctx, header)
}

// TestDeleteModelRevision_NeedsWorkerCleanup_States 验证需要 Worker 清理的状态在删除时会调用 Worker DeleteRevision
func TestDeleteModelRevision_NeedsWorkerCleanup_States(t *testing.T) {
	statesNeedingWorker := []types.RevisionState{
		types.RevisionStateAllocated,
		types.RevisionStateImporting,
		types.RevisionStateImportCommitting,
		types.RevisionStateImported,
		types.RevisionStateAvailable,
		types.RevisionStateUnavailable,
	}

	for _, state := range statesNeedingWorker {
		t.Run(string(state), func(t *testing.T) {
			mockWorker := &mockWorkerClientForDelete{}
			mockQuota := &mockQuotaManagerClient{deductSuccess: true, deductError: nil}
			biz, db := newTestRevisionBusinessForDelete(t, mockWorker, mockQuota)
			ctx := context.Background()

			modelID := types.NewUUID()
			revisionID := types.NewUUID()
			orgID := types.NewUUID()
			projectID := types.NewUUID()
			userID := int64(12345)

			ctx = createContextWithHeaderForDelete(ctx, userID, orgID, projectID)

			modelEntity := createValidModelEntity(modelID, types.OwnerTypeUser, &orgID, &projectID)
			modelEntity.OwnerID = &userID
			modelEntity.CreatorID = userID
			require.NoError(t, db.Create(modelEntity).Error)

			revisionEntity := createValidRevisionEntity(revisionID, modelID, state, 1024*1024)
			require.NoError(t, db.Create(revisionEntity).Error)

			err := biz.DeleteModelRevision(ctx, revisionID.String(), true)
			require.NoError(t, err)

			assert.True(t, mockWorker.DeleteRevisionCalled(),
				"state %s should trigger Worker DeleteRevision", state)
		})
	}
}

// TestDeleteModelRevision_NoWorkerCleanup_States 验证不需要 Worker 清理的状态在删除时不会调用 Worker DeleteRevision
func TestDeleteModelRevision_NoWorkerCleanup_States(t *testing.T) {
	statesNoWorker := []types.RevisionState{
		types.RevisionStateCreated,
		types.RevisionStateAllocating,
	}

	for _, state := range statesNoWorker {
		t.Run(string(state), func(t *testing.T) {
			mockWorker := &mockWorkerClientForDelete{}
			mockQuota := &mockQuotaManagerClient{deductSuccess: true, deductError: nil}
			biz, db := newTestRevisionBusinessForDelete(t, mockWorker, mockQuota)
			ctx := context.Background()

			modelID := types.NewUUID()
			revisionID := types.NewUUID()
			orgID := types.NewUUID()
			projectID := types.NewUUID()
			userID := int64(12345)

			ctx = createContextWithHeaderForDelete(ctx, userID, orgID, projectID)

			modelEntity := createValidModelEntity(modelID, types.OwnerTypeUser, &orgID, &projectID)
			modelEntity.OwnerID = &userID
			modelEntity.CreatorID = userID
			require.NoError(t, db.Create(modelEntity).Error)

			revisionEntity := createValidRevisionEntity(revisionID, modelID, state, 0)
			require.NoError(t, db.Create(revisionEntity).Error)

			err := biz.DeleteModelRevision(ctx, revisionID.String(), true)
			require.NoError(t, err)

			assert.False(t, mockWorker.DeleteRevisionCalled(),
				"state %s should NOT trigger Worker DeleteRevision", state)
		})
	}
}
