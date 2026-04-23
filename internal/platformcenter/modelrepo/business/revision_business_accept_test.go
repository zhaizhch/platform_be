package business

import (
	"context"
	"errors"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	commonerrors "gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/common/util"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/domain"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/infra/clients"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/mapper"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/repo"

	sqlite "github.com/ncruces/go-sqlite3/gormlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func modelUsagePtr(u types.Usage) *string {
	return util.StringPtr(string(u))
}

// mockQuotaManagerClient 用于测试的 mock quota client
type mockQuotaManagerClient struct {
	deductSuccess bool
	deductError   error
}

func (m *mockQuotaManagerClient) DeductStorageQuota(
	ctx context.Context,
	ownerType types.OwnerType,
	ownerID string,
	projectID string,
	assetType string,
	assetID types.UUID,
	size int64,
	force bool,
) (bool, error) {
	// 这些参数是为了实现接口，在 mock 中不需要使用
	_ = ctx
	_ = ownerType
	_ = ownerID
	_ = projectID
	_ = assetType
	_ = assetID
	_ = size
	_ = force

	if m.deductError != nil {
		return false, m.deductError
	}
	return m.deductSuccess, nil
}

func (m *mockQuotaManagerClient) ReleaseStorageQuota(
	ctx context.Context,
	ownerType types.OwnerType,
	ownerID string,
	projectID string,
	assetType string,
	assetID types.UUID,
) error {
	// 这些参数是为了实现接口，在 mock 中不需要使用
	_ = ctx
	_ = ownerType
	_ = ownerID
	_ = projectID
	_ = assetType
	_ = assetID

	return nil
}

func (m *mockQuotaManagerClient) CheckStorageQuota(
	ctx context.Context,
	ownerType types.OwnerType,
	ownerID string,
	projectID string,
	assetType string,
	assetID types.UUID,
	size int64,
) (bool, error) {
	// 这些参数是为了实现接口，在 mock 中不需要使用
	_ = ctx
	_ = ownerType
	_ = ownerID
	_ = projectID
	_ = assetType
	_ = assetID
	_ = size

	return true, nil
}

// newTestRevisionBusiness 使用内存数据库和真实 repo 构造一个用于测试的 ModelRevisionBusiness
func newTestRevisionBusiness(t *testing.T, quotaClient clients.QuotaManagerClient) (*modelRevisionBusiness, *gorm.DB) {
	t.Helper()

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err, "should create in-memory sqlite db")

	// 迁移模型 / 版本 / 源表结构
	err = db.AutoMigrate(
		&domain.ModelEntity{},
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
		nil, // workerClient
		nil, // externalClient
		quotaClient,
		nil, // ticketClient
		nil, // jobClient
	).(*modelRevisionBusiness)

	return biz, db
}

// createValidModelEntity 创建有效的 ModelEntity 用于测试
func createValidModelEntity(
	id types.UUID,
	ownerType types.OwnerType,
	orgID, projectID *types.UUID,
) *domain.ModelEntity {
	return &domain.ModelEntity{
		BaseModel:      types.NewBaseModel(id),
		Name:           "test-model",
		Category:       string(types.ModelCategoryNLP),
		Type:           string(types.ModelTypeLLM),
		Usage:          modelUsagePtr(types.UsageTextGeneration),
		Language:       string(types.LanguageEN),
		CreatorID:      1,
		OwnerType:      int32(ownerType),
		OrganizationID: orgID,
		ProjectID:      projectID,
		Readme:         "test readme",
		State:          string(types.ModelStateImported),
		ClusterID:      nil, // 测试中设为 nil，避免将非 UUID 的 DefaultClusterID 强制解析导致 panic
	}
}

// createValidRevisionEntity 创建有效的 ModelRevisionEntity 用于测试
func createValidRevisionEntity(
	id types.UUID,
	modelID types.UUID,
	state types.RevisionState,
	totalSize int64,
) *domain.ModelRevisionEntity {
	return &domain.ModelRevisionEntity{
		BaseModel:    types.NewBaseModel(id),
		ModelID:      modelID,
		Name:         "v1.0",
		State:        string(state),
		ImportMethod: string(types.ImportMethodManualUpload),
		Readme:       "test readme",
		TotalSize:    totalSize,
	}
}

// TestAcceptRevision_Success 测试 AcceptRevision 成功场景
func TestAcceptRevision_Success(t *testing.T) {
	ctx := context.Background()

	// 创建 mock quota client（成功扣减）
	mockQuotaClient := &mockQuotaManagerClient{
		deductSuccess: true,
		deductError:   nil,
	}

	biz, db := newTestRevisionBusiness(t, mockQuotaClient)

	// 创建测试数据
	modelID := types.NewUUID()
	revisionID := types.NewUUID()
	orgID := types.NewUUID()
	projectID := types.NewUUID()

	// 创建模型
	modelEntity := createValidModelEntity(modelID, types.OwnerTypeProject, &orgID, &projectID)
	require.NoError(t, db.Create(modelEntity).Error)

	// 创建 revision（IMPORTED 状态）
	revisionEntity := createValidRevisionEntity(revisionID, modelID, types.RevisionStateImported, 1024*1024)
	require.NoError(t, db.Create(revisionEntity).Error)

	// 执行 AcceptRevision
	resp, err := biz.AcceptRevision(ctx, revisionID)

	// 验证结果
	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, revisionID.String(), resp.RevisionID)
	assert.Equal(t, modelID.String(), resp.ModelID)
	assert.Equal(t, string(types.RevisionStateImported), resp.OldState)
	assert.Equal(t, string(types.RevisionStateAvailable), resp.NewState)
	assert.Equal(t, int64(1024*1024), resp.QuotaSize)

	// 验证 revision 状态已更新为 AVAILABLE
	var updatedRevision domain.ModelRevisionEntity
	require.NoError(t, db.Where("id = ?", revisionID).First(&updatedRevision).Error)
	assert.Equal(t, string(types.RevisionStateAvailable), updatedRevision.State)

	// 验证 model 状态已更新
	var updatedModel domain.ModelEntity
	require.NoError(t, db.Where("id = ?", modelID).First(&updatedModel).Error)
	assert.Equal(t, string(types.ModelStateAvailable), updatedModel.State)
}

// TestAcceptRevision_QuotaClientNotInitialized 测试 quota client 未初始化的情况
// 注意：AcceptRevision 已简化，不再使用 quota client，所以这个测试验证 revision 不存在的情况
func TestAcceptRevision_QuotaClientNotInitialized(t *testing.T) {
	ctx := context.Background()

	// 创建没有 quota client 的 business（AcceptRevision 不再需要 quota client）
	biz, _ := newTestRevisionBusiness(t, nil)

	revisionID := types.NewUUID()

	// 执行 AcceptRevision（revision 不存在）
	resp, err := biz.AcceptRevision(ctx, revisionID)

	// 验证错误（revision 不存在）
	require.Error(t, err)
	assert.Nil(t, resp)
	rpcErr := &commonerrors.RPCError{}
	require.True(t, errors.As(err, &rpcErr))
	assert.Equal(t, codes.ModelRepoRevisionNotFound, rpcErr.ErrorCode)
	assert.Contains(t, rpcErr.Message, "revision not found")
}

// TestAcceptRevision_RevisionNotFound 测试 revision 不存在的情况
func TestAcceptRevision_RevisionNotFound(t *testing.T) {
	ctx := context.Background()

	mockQuotaClient := &mockQuotaManagerClient{
		deductSuccess: true,
		deductError:   nil,
	}

	biz, _ := newTestRevisionBusiness(t, mockQuotaClient)

	nonExistentRevisionID := types.NewUUID()

	// 执行 AcceptRevision
	resp, err := biz.AcceptRevision(ctx, nonExistentRevisionID)

	// 验证错误
	require.Error(t, err)
	assert.Nil(t, resp)
	rpcErr := &commonerrors.RPCError{}
	require.True(t, errors.As(err, &rpcErr))
	assert.Equal(t, codes.ModelRepoRevisionNotFound, rpcErr.ErrorCode)
}

// TestAcceptRevision_InvalidState 测试 revision 状态不正确的情况
func TestAcceptRevision_InvalidState(t *testing.T) {
	ctx := context.Background()

	mockQuotaClient := &mockQuotaManagerClient{
		deductSuccess: true,
		deductError:   nil,
	}

	biz, db := newTestRevisionBusiness(t, mockQuotaClient)

	// 创建测试数据
	modelID := types.NewUUID()
	revisionID := types.NewUUID()
	orgID := types.NewUUID()
	projectID := types.NewUUID()

	// 创建模型
	modelEntity := createValidModelEntity(modelID, types.OwnerTypeProject, &orgID, &projectID)
	require.NoError(t, db.Create(modelEntity).Error)

	// 创建 revision（AVAILABLE 状态，不应该调用 AcceptRevision）
	revisionEntity := createValidRevisionEntity(revisionID, modelID, types.RevisionStateAvailable, 1024*1024)
	require.NoError(t, db.Create(revisionEntity).Error)

	// 执行 AcceptRevision
	resp, err := biz.AcceptRevision(ctx, revisionID)

	// 验证错误
	require.Error(t, err)
	assert.Nil(t, resp)
	rpcErr := &commonerrors.RPCError{}
	require.True(t, errors.As(err, &rpcErr))
	assert.Equal(t, codes.ModelRepoRevisionStateInvalid, rpcErr.ErrorCode)
	// AcceptRevision 现在只验证状态必须是 IMPORTED，错误消息已更新
	assert.Contains(t, rpcErr.Message, "revision state must be IMPORTED to accept")
}

// TestAcceptRevision_QuotaNotEnough 测试配额不足的情况
// 注意：AcceptRevision 已简化，不再扣减配额（配额已在 CompleteUpload 时扣减），所以这个测试验证成功场景
func TestAcceptRevision_QuotaNotEnough(t *testing.T) {
	ctx := context.Background()

	// 创建 mock quota client（配额不足，但 AcceptRevision 不再使用）
	mockQuotaClient := &mockQuotaManagerClient{
		deductSuccess: false, // 配额不足（但不会被调用）
		deductError:   nil,
	}

	biz, db := newTestRevisionBusiness(t, mockQuotaClient)

	// 创建测试数据
	modelID := types.NewUUID()
	revisionID := types.NewUUID()
	orgID := types.NewUUID()
	projectID := types.NewUUID()

	// 创建模型
	modelEntity := createValidModelEntity(modelID, types.OwnerTypeProject, &orgID, &projectID)
	require.NoError(t, db.Create(modelEntity).Error)

	// 创建 revision（IMPORTED 状态）
	revisionEntity := createValidRevisionEntity(revisionID, modelID, types.RevisionStateImported, 1024*1024)
	require.NoError(t, db.Create(revisionEntity).Error)

	// 执行 AcceptRevision（应该成功，因为不再扣减配额）
	resp, err := biz.AcceptRevision(ctx, revisionID)

	// 验证成功（AcceptRevision 不再扣减配额，所以不会因为配额不足而失败）
	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, revisionID.String(), resp.RevisionID)
	assert.Equal(t, string(types.RevisionStateImported), resp.OldState)
	assert.Equal(t, string(types.RevisionStateAvailable), resp.NewState)

	// 验证 revision 状态已更新为 AVAILABLE
	var updatedRevision domain.ModelRevisionEntity
	require.NoError(t, db.Where("id = ?", revisionID).First(&updatedRevision).Error)
	assert.Equal(t, string(types.RevisionStateAvailable), updatedRevision.State)
}

// TestAcceptRevision_QuotaDeductError 测试配额扣减错误的情况
// 注意：AcceptRevision 已简化，不再扣减配额（配额已在 CompleteUpload 时扣减），所以这个测试验证成功场景
func TestAcceptRevision_QuotaDeductError(t *testing.T) {
	ctx := context.Background()

	// 创建 mock quota client（返回错误，但 AcceptRevision 不再使用）
	expectedError := commonerrors.NewRPCErrorf(codes.ConnectError, "quota service unavailable")
	mockQuotaClient := &mockQuotaManagerClient{
		deductSuccess: false,
		deductError:   expectedError,
	}

	biz, db := newTestRevisionBusiness(t, mockQuotaClient)

	// 创建测试数据
	modelID := types.NewUUID()
	revisionID := types.NewUUID()
	orgID := types.NewUUID()
	projectID := types.NewUUID()

	// 创建模型
	modelEntity := createValidModelEntity(modelID, types.OwnerTypeProject, &orgID, &projectID)
	require.NoError(t, db.Create(modelEntity).Error)

	// 创建 revision（IMPORTED 状态）
	revisionEntity := createValidRevisionEntity(revisionID, modelID, types.RevisionStateImported, 1024*1024)
	require.NoError(t, db.Create(revisionEntity).Error)

	// 执行 AcceptRevision（应该成功，因为不再扣减配额）
	resp, err := biz.AcceptRevision(ctx, revisionID)

	// 验证成功（AcceptRevision 不再扣减配额，所以不会因为配额服务错误而失败）
	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, revisionID.String(), resp.RevisionID)
	assert.Equal(t, string(types.RevisionStateImported), resp.OldState)
	assert.Equal(t, string(types.RevisionStateAvailable), resp.NewState)

	// 验证 revision 状态已更新为 AVAILABLE
	var updatedRevision domain.ModelRevisionEntity
	require.NoError(t, db.Where("id = ?", revisionID).First(&updatedRevision).Error)
	assert.Equal(t, string(types.RevisionStateAvailable), updatedRevision.State)
}

// TestDeductQuotaForAcceptRevision_Success 测试 deductQuotaForAcceptRevision 成功场景
func TestDeductQuotaForAcceptRevision_Success(t *testing.T) {
	ctx := context.Background()

	mockQuotaClient := &mockQuotaManagerClient{
		deductSuccess: true,
		deductError:   nil,
	}

	biz, _ := newTestRevisionBusiness(t, mockQuotaClient)

	revisionID := types.NewUUID()
	quotaSize := int64(1024 * 1024)
	ownerType := types.OwnerTypeProject
	ownerID := "test-owner-id"
	projectID := "test-project-id"

	// 执行扣减配额
	err := biz.deductQuotaForAcceptRevision(ctx, revisionID, quotaSize, ownerType, ownerID, projectID)

	// 验证成功
	assert.NoError(t, err)
}

// TestDeductQuotaForAcceptRevision_QuotaNotEnough 测试配额不足的情况
func TestDeductQuotaForAcceptRevision_QuotaNotEnough(t *testing.T) {
	ctx := context.Background()

	mockQuotaClient := &mockQuotaManagerClient{
		deductSuccess: false,
		deductError:   nil,
	}

	biz, _ := newTestRevisionBusiness(t, mockQuotaClient)

	revisionID := types.NewUUID()
	quotaSize := int64(1024 * 1024)
	ownerType := types.OwnerTypeProject
	ownerID := "test-owner-id"
	projectID := "test-project-id"

	// 执行扣减配额
	err := biz.deductQuotaForAcceptRevision(ctx, revisionID, quotaSize, ownerType, ownerID, projectID)

	// 验证错误
	require.Error(t, err)
	rpcErr := &commonerrors.RPCError{}
	require.True(t, errors.As(err, &rpcErr))
	assert.Equal(t, codes.QuotaNotEnough, rpcErr.ErrorCode)
}

// TestDeductQuotaForAcceptRevision_Error 测试配额扣减错误的情况
func TestDeductQuotaForAcceptRevision_Error(t *testing.T) {
	ctx := context.Background()

	expectedError := commonerrors.NewRPCErrorf(codes.ConnectError, "quota service error")
	mockQuotaClient := &mockQuotaManagerClient{
		deductSuccess: false,
		deductError:   expectedError,
	}

	biz, _ := newTestRevisionBusiness(t, mockQuotaClient)

	revisionID := types.NewUUID()
	quotaSize := int64(1024 * 1024)
	ownerType := types.OwnerTypeProject
	ownerID := "test-owner-id"
	projectID := "test-project-id"

	// 执行扣减配额
	err := biz.deductQuotaForAcceptRevision(ctx, revisionID, quotaSize, ownerType, ownerID, projectID)

	// 验证错误（RPC 错误应该直接返回）
	require.Error(t, err)
	rpcErr := &commonerrors.RPCError{}
	require.True(t, errors.As(err, &rpcErr))
	assert.Equal(t, codes.ConnectError, rpcErr.ErrorCode)
}

// TestUpdateRevisionStateInTransaction_Success 测试 updateRevisionStateInTransaction 成功场景
func TestUpdateRevisionStateInTransaction_Success(t *testing.T) {
	ctx := context.Background()

	mockQuotaClient := &mockQuotaManagerClient{
		deductSuccess: true,
		deductError:   nil,
	}

	biz, db := newTestRevisionBusiness(t, mockQuotaClient)

	// 创建测试数据
	modelID := types.NewUUID()
	revisionID := types.NewUUID()
	orgID := types.NewUUID()
	projectID := types.NewUUID()

	// 创建模型
	modelEntity := createValidModelEntity(modelID, types.OwnerTypeProject, &orgID, &projectID)
	require.NoError(t, db.Create(modelEntity).Error)

	// 创建 revision（IMPORTED 状态）
	revisionEntity := createValidRevisionEntity(revisionID, modelID, types.RevisionStateImported, 1024*1024)
	require.NoError(t, db.Create(revisionEntity).Error)

	// 在事务中执行更新
	var updatedEntity *domain.ModelRevisionEntity
	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var txErr error
		updatedEntity, txErr = biz.updateRevisionStateInTransaction(ctx, tx, revisionID, types.RevisionStateAvailable)
		return txErr
	})

	// 验证成功
	require.NoError(t, err)
	require.NotNil(t, updatedEntity)
	assert.Equal(t, string(types.RevisionStateAvailable), updatedEntity.State)

	// 验证 revision 状态已更新
	var dbRevision domain.ModelRevisionEntity
	require.NoError(t, db.Where("id = ?", revisionID).First(&dbRevision).Error)
	assert.Equal(t, string(types.RevisionStateAvailable), dbRevision.State)

	// 验证 model 状态已更新
	var dbModel domain.ModelEntity
	require.NoError(t, db.Where("id = ?", modelID).First(&dbModel).Error)
	assert.Equal(t, string(types.ModelStateAvailable), dbModel.State)
}

// TestUpdateRevisionStateInTransaction_RevisionNotFound 测试 revision 不存在的情况
func TestUpdateRevisionStateInTransaction_RevisionNotFound(t *testing.T) {
	ctx := context.Background()

	mockQuotaClient := &mockQuotaManagerClient{
		deductSuccess: true,
		deductError:   nil,
	}

	biz, db := newTestRevisionBusiness(t, mockQuotaClient)

	nonExistentRevisionID := types.NewUUID()

	// 在事务中执行更新
	var updatedEntity *domain.ModelRevisionEntity
	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var txErr error
		updatedEntity, txErr = biz.updateRevisionStateInTransaction(
			ctx,
			tx,
			nonExistentRevisionID,
			types.RevisionStateAvailable,
		)
		return txErr
	})

	// 验证错误
	require.Error(t, err)
	assert.Nil(t, updatedEntity)
	rpcErr := &commonerrors.RPCError{}
	require.True(t, errors.As(err, &rpcErr))
	assert.Equal(t, codes.ModelRepoRevisionNotFound, rpcErr.ErrorCode)
}

// TestUpdateRevisionStateInTransaction_InvalidState 测试状态不正确的情况
func TestUpdateRevisionStateInTransaction_InvalidState(t *testing.T) {
	ctx := context.Background()

	mockQuotaClient := &mockQuotaManagerClient{
		deductSuccess: true,
		deductError:   nil,
	}

	biz, db := newTestRevisionBusiness(t, mockQuotaClient)

	// 创建测试数据
	modelID := types.NewUUID()
	revisionID := types.NewUUID()
	orgID := types.NewUUID()
	projectID := types.NewUUID()

	// 创建模型
	modelEntity := createValidModelEntity(modelID, types.OwnerTypeProject, &orgID, &projectID)
	require.NoError(t, db.Create(modelEntity).Error)

	// 创建 revision（AVAILABLE 状态，不应该调用此函数）
	revisionEntity := createValidRevisionEntity(revisionID, modelID, types.RevisionStateAvailable, 1024*1024)
	require.NoError(t, db.Create(revisionEntity).Error)

	// 在事务中执行更新
	var updatedEntity *domain.ModelRevisionEntity
	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var txErr error
		updatedEntity, txErr = biz.updateRevisionStateInTransaction(ctx, tx, revisionID, types.RevisionStateAvailable)
		return txErr
	})

	// 验证错误
	require.Error(t, err)
	assert.Nil(t, updatedEntity)
	rpcErr := &commonerrors.RPCError{}
	require.True(t, errors.As(err, &rpcErr))
	assert.Equal(t, codes.ModelRepoRevisionStateInvalid, rpcErr.ErrorCode)
	assert.Contains(t, rpcErr.Message, "already AVAILABLE")
}
