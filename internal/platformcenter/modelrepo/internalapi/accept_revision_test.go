package internalapi

import (
	"context"
	"errors"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	commonerrors "gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/domain"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/infra/clients"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// mockQuotaManagerClient 用于测试的 QuotaManagerClient mock 实现
type mockQuotaManagerClient struct {
	deductStorageQuotaSuccess bool
	deductStorageQuotaError   error
}

// 确保 mockQuotaManagerClient 实现了 QuotaManagerClient 接口
var _ clients.QuotaManagerClient = (*mockQuotaManagerClient)(nil)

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
	_ = ctx
	_ = ownerType
	_ = ownerID
	_ = projectID
	_ = assetType
	_ = assetID
	_ = size
	_ = force
	if m.deductStorageQuotaError != nil {
		return false, m.deductStorageQuotaError
	}
	return m.deductStorageQuotaSuccess, nil
}

func (m *mockQuotaManagerClient) ReleaseStorageQuota(
	ctx context.Context,
	ownerType types.OwnerType,
	ownerID string,
	projectID string,
	assetType string,
	assetID types.UUID,
) error {
	_ = ctx
	_ = ownerType
	_ = ownerID
	_ = projectID
	_ = assetType
	_ = assetID
	return nil
}

func (m *mockQuotaManagerClient) GetStorageQuotaUsage(
	ctx context.Context,
	ownerType types.OwnerType,
	ownerID string,
	projectID string,
) (int64, error) {
	_ = ctx
	_ = ownerType
	_ = ownerID
	_ = projectID
	return 0, nil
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
	_ = ctx
	_ = ownerType
	_ = ownerID
	_ = projectID
	_ = assetType
	_ = assetID
	_ = size
	return true, nil
}

// setupMockQuotaClient 设置 mock quota client 用于测试
func setupMockQuotaClient(_ *testing.T, mockClient clients.QuotaManagerClient) func() {
	originalCreateFunc := createQuotaClientFunc
	createQuotaClientFunc = func(_ context.Context) (clients.QuotaManagerClient, error) {
		return mockClient, nil
	}
	return func() {
		createQuotaClientFunc = originalCreateFunc
	}
}

// TestAcceptRevision_NilRequest 测试 nil 请求
func TestAcceptRevision_NilRequest(t *testing.T) {
	ctx := context.Background()
	db := setupTestDB(t)
	mockQuotaClient := &mockQuotaManagerClient{}
	defer setupMockQuotaClient(t, mockQuotaClient)()

	response, err := AcceptRevision(ctx, db, nil)

	require.Error(t, err)
	assert.Nil(t, response)
	assert.Contains(t, err.Error(), "request cannot be nil")
}

// TestAcceptRevision_EmptyRevisionID 测试空的 revision ID
func TestAcceptRevision_EmptyRevisionID(t *testing.T) {
	ctx := context.Background()
	db := setupTestDB(t)
	mockQuotaClient := &mockQuotaManagerClient{}
	defer setupMockQuotaClient(t, mockQuotaClient)()

	req := &AcceptRevisionRequest{
		RevisionID: types.UUID{},
	}

	response, err := AcceptRevision(ctx, db, req)

	require.Error(t, err)
	assert.Nil(t, response)
	assert.Contains(t, err.Error(), "revision_id cannot be empty")
}

// TestAcceptRevision_NilQuotaClient 测试 nil quota client（已移除，因为现在内部创建）
// 这个测试不再需要，因为 quotaClient 现在在内部创建

// TestAcceptRevision_RevisionNotFound 测试 revision 不存在
func TestAcceptRevision_RevisionNotFound(t *testing.T) {
	ctx := context.Background()
	db := setupTestDB(t)
	mockQuotaClient := &mockQuotaManagerClient{}
	defer setupMockQuotaClient(t, mockQuotaClient)()

	req := &AcceptRevisionRequest{
		RevisionID: types.NewUUID(),
	}

	response, err := AcceptRevision(ctx, db, req)

	require.Error(t, err)
	assert.Nil(t, response)
	assert.Contains(t, err.Error(), "revision not found")
}

// TestAcceptRevision_StateNotImported 测试状态不是 IMPORTED
func TestAcceptRevision_StateNotImported(t *testing.T) {
	ctx := context.Background()
	db := setupTestDB(t)
	mockQuotaClient := &mockQuotaManagerClient{}
	defer setupMockQuotaClient(t, mockQuotaClient)()

	// 插入测试数据
	modelID := types.NewUUID()
	revisionID := types.NewUUID()

	model := &domain.ModelEntity{
		BaseModel: types.BaseModel{ID: modelID},
		Name:      "test-model",
		Type:      "LLM",
		Usage:     "GENERAL",
		Language:  "EN",
		CreatorID: 0,
		OwnerType: int32(types.OwnerTypePlatform),
		State:     "AVAILABLE",
		Readme:    "",
	}
	err := db.Create(model).Error
	require.NoError(t, err)

	revision := &domain.ModelRevisionEntity{
		BaseModel:    types.BaseModel{ID: revisionID},
		ModelID:      modelID,
		Name:         "v1",
		State:        "AVAILABLE", // 不是 IMPORTED
		ImportMethod: "DOWNLOAD",
		Readme:       "",
		Files:        []byte("{}"),
		TotalSize:    1024 * 1024, // 1MB
		ExtraInfo:    []byte("{}"),
	}
	err = db.Create(revision).Error
	require.NoError(t, err)

	req := &AcceptRevisionRequest{
		RevisionID: revisionID,
	}

	response, err := AcceptRevision(ctx, db, req)

	require.Error(t, err)
	assert.Nil(t, response)
	assert.Contains(t, err.Error(), "revision state is already AVAILABLE")
}

// TestAcceptRevision_StateAlreadyAvailable 测试状态已经是 AVAILABLE
func TestAcceptRevision_StateAlreadyAvailable(t *testing.T) {
	ctx := context.Background()
	db := setupTestDB(t)
	mockQuotaClient := &mockQuotaManagerClient{}
	defer setupMockQuotaClient(t, mockQuotaClient)()

	// 插入测试数据
	modelID := types.NewUUID()
	revisionID := types.NewUUID()

	model := &domain.ModelEntity{
		BaseModel: types.BaseModel{ID: modelID},
		Name:      "test-model",
		Type:      "LLM",
		Usage:     "GENERAL",
		Language:  "EN",
		CreatorID: 0,
		OwnerType: int32(types.OwnerTypePlatform),
		State:     "AVAILABLE",
		Readme:    "",
	}
	err := db.Create(model).Error
	require.NoError(t, err)

	revision := &domain.ModelRevisionEntity{
		BaseModel:    types.BaseModel{ID: revisionID},
		ModelID:      modelID,
		Name:         "v1",
		State:        "AVAILABLE",
		ImportMethod: "DOWNLOAD",
		Readme:       "",
		Files:        []byte("{}"),
		TotalSize:    1024 * 1024,
		ExtraInfo:    []byte("{}"),
	}
	err = db.Create(revision).Error
	require.NoError(t, err)

	req := &AcceptRevisionRequest{
		RevisionID: revisionID,
	}

	response, err := AcceptRevision(ctx, db, req)

	require.Error(t, err)
	assert.Nil(t, response)
	assert.Contains(t, err.Error(), "revision state is already AVAILABLE")
}

// TestAcceptRevision_TotalSizeZero 测试 TotalSize 为 0
func TestAcceptRevision_TotalSizeZero(t *testing.T) {
	ctx := context.Background()
	db := setupTestDB(t)
	mockQuotaClient := &mockQuotaManagerClient{}
	defer setupMockQuotaClient(t, mockQuotaClient)()

	// 插入测试数据
	modelID := types.NewUUID()
	revisionID := types.NewUUID()

	model := &domain.ModelEntity{
		BaseModel: types.BaseModel{ID: modelID},
		Name:      "test-model",
		Type:      "LLM",
		Usage:     "GENERAL",
		Language:  "EN",
		CreatorID: 0,
		OwnerType: int32(types.OwnerTypePlatform),
		State:     "IMPORTING",
		Readme:    "",
	}
	err := db.Create(model).Error
	require.NoError(t, err)

	revision := &domain.ModelRevisionEntity{
		BaseModel:    types.BaseModel{ID: revisionID},
		ModelID:      modelID,
		Name:         "v1",
		State:        "IMPORTED",
		ImportMethod: "DOWNLOAD",
		Readme:       "",
		Files:        []byte("{}"),
		TotalSize:    0, // TotalSize 为 0
		ExtraInfo:    []byte("{}"),
	}
	err = db.Create(revision).Error
	require.NoError(t, err)

	req := &AcceptRevisionRequest{
		RevisionID: revisionID,
	}

	response, err := AcceptRevision(ctx, db, req)

	require.Error(t, err)
	assert.Nil(t, response)
	assert.Contains(t, err.Error(), "total_size must be greater than 0")
}

// TestAcceptRevision_QuotaDeductionError 测试配额扣减错误
func TestAcceptRevision_QuotaDeductionError(t *testing.T) {
	ctx := context.Background()
	db := setupTestDB(t)
	mockQuotaClient := &mockQuotaManagerClient{
		deductStorageQuotaError: errors.New("quota service unavailable"),
	}
	defer setupMockQuotaClient(t, mockQuotaClient)()

	// 插入测试数据
	modelID := types.NewUUID()
	revisionID := types.NewUUID()

	model := &domain.ModelEntity{
		BaseModel: types.BaseModel{ID: modelID},
		Name:      "test-model",
		Type:      "LLM",
		Usage:     "GENERAL",
		Language:  "EN",
		CreatorID: 0,
		OwnerType: int32(types.OwnerTypePlatform),
		State:     "IMPORTING",
		Readme:    "",
	}
	err := db.Create(model).Error
	require.NoError(t, err)

	revision := &domain.ModelRevisionEntity{
		BaseModel:    types.BaseModel{ID: revisionID},
		ModelID:      modelID,
		Name:         "v1",
		State:        "IMPORTED",
		ImportMethod: "DOWNLOAD",
		Readme:       "",
		Files:        []byte("{}"),
		TotalSize:    1024 * 1024, // 1MB
		ExtraInfo:    []byte("{}"),
	}
	err = db.Create(revision).Error
	require.NoError(t, err)

	req := &AcceptRevisionRequest{
		RevisionID: revisionID,
	}

	response, err := AcceptRevision(ctx, db, req)

	require.Error(t, err)
	assert.Nil(t, response)
	assert.Contains(t, err.Error(), "failed to deduct storage quota")
}

// TestAcceptRevision_InsufficientQuota 测试配额不足
func TestAcceptRevision_InsufficientQuota(t *testing.T) {
	ctx := context.Background()
	db := setupTestDB(t)
	mockQuotaClient := &mockQuotaManagerClient{
		deductStorageQuotaSuccess: false, // 配额不足
	}
	defer setupMockQuotaClient(t, mockQuotaClient)()

	// 插入测试数据
	modelID := types.NewUUID()
	revisionID := types.NewUUID()

	model := &domain.ModelEntity{
		BaseModel: types.BaseModel{ID: modelID},
		Name:      "test-model",
		Type:      "LLM",
		Usage:     "GENERAL",
		Language:  "EN",
		CreatorID: 0,
		OwnerType: int32(types.OwnerTypePlatform),
		State:     "IMPORTING",
		Readme:    "",
	}
	err := db.Create(model).Error
	require.NoError(t, err)

	revision := &domain.ModelRevisionEntity{
		BaseModel:    types.BaseModel{ID: revisionID},
		ModelID:      modelID,
		Name:         "v1",
		State:        "IMPORTED",
		ImportMethod: "DOWNLOAD",
		Readme:       "",
		Files:        []byte("{}"),
		TotalSize:    1024 * 1024, // 1MB
		ExtraInfo:    []byte("{}"),
	}
	err = db.Create(revision).Error
	require.NoError(t, err)

	req := &AcceptRevisionRequest{
		RevisionID: revisionID,
	}

	response, err := AcceptRevision(ctx, db, req)

	require.Error(t, err)
	assert.Nil(t, response)
	// 检查是否是 QuotaNotEnough 错误
	rpcErr := commonerrors.AsRPCError(err)
	require.NotNil(t, rpcErr, "错误应该是 RPCError 类型")
	assert.Equal(t, codes.QuotaNotEnough, rpcErr.ErrorCode)
	assert.Contains(t, err.Error(), "insufficient storage quota")
}

// TestAcceptRevision_Success 测试成功验收
func TestAcceptRevision_Success(t *testing.T) {
	ctx := context.Background()
	db := setupTestDB(t)
	mockQuotaClient := &mockQuotaManagerClient{
		deductStorageQuotaSuccess: true,
	}
	defer setupMockQuotaClient(t, mockQuotaClient)()

	// 插入测试数据
	modelID := types.NewUUID()
	revisionID := types.NewUUID()
	quotaSize := int64(1024 * 1024) // 1MB

	model := &domain.ModelEntity{
		BaseModel: types.BaseModel{ID: modelID},
		Name:      "test-model",
		Type:      "LLM",
		Usage:     "GENERAL",
		Language:  "EN",
		CreatorID: 0,
		OwnerType: int32(types.OwnerTypePlatform),
		State:     "IMPORTING",
		Readme:    "",
	}
	err := db.Create(model).Error
	require.NoError(t, err)

	revision := &domain.ModelRevisionEntity{
		BaseModel:    types.BaseModel{ID: revisionID},
		ModelID:      modelID,
		Name:         "v1",
		State:        "IMPORTED",
		ImportMethod: "DOWNLOAD",
		Readme:       "",
		Files:        []byte("{}"),
		TotalSize:    quotaSize,
		ExtraInfo:    []byte("{}"),
	}
	err = db.Create(revision).Error
	require.NoError(t, err)

	req := &AcceptRevisionRequest{
		RevisionID: revisionID,
	}

	response, err := AcceptRevision(ctx, db, req)

	require.NoError(t, err)
	require.NotNil(t, response)
	assert.Equal(t, revisionID, response.RevisionID)
	assert.Equal(t, modelID, response.ModelID)
	assert.Equal(t, types.RevisionStateImported, response.OldState)
	assert.Equal(t, types.RevisionStateAvailable, response.NewState)
	assert.Equal(t, quotaSize, response.QuotaSize)

	// 验证数据库中的状态已更新
	var revisionEntity domain.ModelRevisionEntity
	err = db.Where("id = ?", revisionID).First(&revisionEntity).Error
	require.NoError(t, err)
	assert.Equal(t, "AVAILABLE", revisionEntity.State)
}

// TestAcceptRevision_UserModel 测试用户级模型的配额扣减
func TestAcceptRevision_UserModel(t *testing.T) {
	ctx := context.Background()
	db := setupTestDB(t)
	mockQuotaClient := &mockQuotaManagerClient{
		deductStorageQuotaSuccess: true,
	}
	defer setupMockQuotaClient(t, mockQuotaClient)()

	// 插入测试数据
	modelID := types.NewUUID()
	revisionID := types.NewUUID()
	projectID := types.NewUUID()
	userID := int64(12345)
	quotaSize := int64(2 * 1024 * 1024) // 2MB

	model := &domain.ModelEntity{
		BaseModel: types.BaseModel{ID: modelID},
		Name:      "test-model",
		Type:      "LLM",
		Usage:     "GENERAL",
		Language:  "EN",
		CreatorID: 0,
		OwnerType: int32(types.OwnerTypeUser),
		OwnerID:   &userID,
		ProjectID: &projectID,
		State:     "IMPORTING",
		Readme:    "",
	}
	err := db.Create(model).Error
	require.NoError(t, err)

	revision := &domain.ModelRevisionEntity{
		BaseModel:    types.BaseModel{ID: revisionID},
		ModelID:      modelID,
		Name:         "v1",
		State:        "IMPORTED",
		ImportMethod: "DOWNLOAD",
		Readme:       "",
		Files:        []byte("{}"),
		TotalSize:    quotaSize,
		ExtraInfo:    []byte("{}"),
	}
	err = db.Create(revision).Error
	require.NoError(t, err)

	req := &AcceptRevisionRequest{
		RevisionID: revisionID,
	}

	response, err := AcceptRevision(ctx, db, req)

	require.NoError(t, err)
	require.NotNil(t, response)
	assert.Equal(t, revisionID, response.RevisionID)
	assert.Equal(t, modelID, response.ModelID)
	assert.Equal(t, types.RevisionStateImported, response.OldState)
	assert.Equal(t, types.RevisionStateAvailable, response.NewState)
	assert.Equal(t, quotaSize, response.QuotaSize)
}

// TestAcceptRevision_OrganizationModel 测试组织级模型的配额扣减
func TestAcceptRevision_OrganizationModel(t *testing.T) {
	ctx := context.Background()
	db := setupTestDB(t)
	mockQuotaClient := &mockQuotaManagerClient{
		deductStorageQuotaSuccess: true,
	}
	defer setupMockQuotaClient(t, mockQuotaClient)()

	// 插入测试数据
	modelID := types.NewUUID()
	revisionID := types.NewUUID()
	orgID := types.NewUUID()
	quotaSize := int64(3 * 1024 * 1024) // 3MB

	model := &domain.ModelEntity{
		BaseModel:      types.BaseModel{ID: modelID},
		Name:           "test-model",
		Type:           "LLM",
		Usage:          "GENERAL",
		Language:       "EN",
		CreatorID:      0,
		OwnerType:      int32(types.OwnerTypeOrganization),
		OrganizationID: &orgID,
		State:          "IMPORTING",
		Readme:         "",
	}
	err := db.Create(model).Error
	require.NoError(t, err)

	revision := &domain.ModelRevisionEntity{
		BaseModel:    types.BaseModel{ID: revisionID},
		ModelID:      modelID,
		Name:         "v1",
		State:        "IMPORTED",
		ImportMethod: "DOWNLOAD",
		Readme:       "",
		Files:        []byte("{}"),
		TotalSize:    quotaSize,
		ExtraInfo:    []byte("{}"),
	}
	err = db.Create(revision).Error
	require.NoError(t, err)

	req := &AcceptRevisionRequest{
		RevisionID: revisionID,
	}

	response, err := AcceptRevision(ctx, db, req)

	require.NoError(t, err)
	require.NotNil(t, response)
	assert.Equal(t, revisionID, response.RevisionID)
	assert.Equal(t, modelID, response.ModelID)
	assert.Equal(t, types.RevisionStateImported, response.OldState)
	assert.Equal(t, types.RevisionStateAvailable, response.NewState)
	assert.Equal(t, quotaSize, response.QuotaSize)
}

// TestAcceptRevision_ModelNotFound 测试模型不存在
func TestAcceptRevision_ModelNotFound(t *testing.T) {
	ctx := context.Background()
	db := setupTestDB(t)
	mockQuotaClient := &mockQuotaManagerClient{}
	defer setupMockQuotaClient(t, mockQuotaClient)()

	// 插入测试数据（只有 revision，没有 model）
	// 注意：由于 SQLite 外键约束，不能直接创建没有对应 model 的 revision
	// 所以先创建一个 revision，然后删除对应的 model
	revisionID := types.NewUUID()
	modelID := types.NewUUID()

	// 先创建 model 和 revision
	model := &domain.ModelEntity{
		BaseModel: types.BaseModel{ID: modelID},
		Name:      "test-model",
		Type:      "LLM",
		Usage:     "GENERAL",
		Language:  "EN",
		CreatorID: 0,
		OwnerType: int32(types.OwnerTypePlatform),
		State:     "IMPORTING",
		Readme:    "",
	}
	err := db.Create(model).Error
	require.NoError(t, err)

	revision := &domain.ModelRevisionEntity{
		BaseModel:    types.BaseModel{ID: revisionID},
		ModelID:      modelID,
		Name:         "v1",
		State:        "IMPORTED",
		ImportMethod: "DOWNLOAD",
		Readme:       "",
		Files:        []byte("{}"),
		TotalSize:    1024 * 1024,
		ExtraInfo:    []byte("{}"),
	}
	err = db.Create(revision).Error
	require.NoError(t, err)

	// 删除 model，使 revision 指向不存在的 model
	err = db.Delete(model).Error
	require.NoError(t, err)

	req := &AcceptRevisionRequest{
		RevisionID: revisionID,
	}

	response, err := AcceptRevision(ctx, db, req)

	require.Error(t, err)
	assert.Nil(t, response)
	assert.Contains(t, err.Error(), "model not found")
}

// TestAcceptRevision_ProjectModel 测试项目级模型的配额扣减
func TestAcceptRevision_ProjectModel(t *testing.T) {
	ctx := context.Background()
	db := setupTestDB(t)
	mockQuotaClient := &mockQuotaManagerClient{
		deductStorageQuotaSuccess: true,
	}
	defer setupMockQuotaClient(t, mockQuotaClient)()

	// 插入测试数据
	modelID := types.NewUUID()
	revisionID := types.NewUUID()
	projectID := types.NewUUID()
	quotaSize := int64(4 * 1024 * 1024) // 4MB

	model := &domain.ModelEntity{
		BaseModel: types.BaseModel{ID: modelID},
		Name:      "test-model",
		Type:      "LLM",
		Usage:     "GENERAL",
		Language:  "EN",
		CreatorID: 0,
		OwnerType: int32(types.OwnerTypeProject),
		ProjectID: &projectID,
		State:     "IMPORTING",
		Readme:    "",
	}
	err := db.Create(model).Error
	require.NoError(t, err)

	revision := &domain.ModelRevisionEntity{
		BaseModel:    types.BaseModel{ID: revisionID},
		ModelID:      modelID,
		Name:         "v1",
		State:        "IMPORTED",
		ImportMethod: "DOWNLOAD",
		Readme:       "",
		Files:        []byte("{}"),
		TotalSize:    quotaSize,
		ExtraInfo:    []byte("{}"),
	}
	err = db.Create(revision).Error
	require.NoError(t, err)

	req := &AcceptRevisionRequest{
		RevisionID: revisionID,
	}

	response, err := AcceptRevision(ctx, db, req)

	require.NoError(t, err)
	require.NotNil(t, response)
	assert.Equal(t, revisionID, response.RevisionID)
	assert.Equal(t, modelID, response.ModelID)
	assert.Equal(t, types.RevisionStateImported, response.OldState)
	assert.Equal(t, types.RevisionStateAvailable, response.NewState)
	assert.Equal(t, quotaSize, response.QuotaSize)
}

// TestAcceptRevision_StateChangedInTransaction 测试状态在事务内被其他进程修改的场景
func TestAcceptRevision_StateChangedInTransaction(t *testing.T) {
	ctx := context.Background()
	db := setupTestDB(t)
	mockQuotaClient := &mockQuotaManagerClient{
		deductStorageQuotaSuccess: true,
	}
	defer setupMockQuotaClient(t, mockQuotaClient)()

	// 插入测试数据
	modelID := types.NewUUID()
	revisionID := types.NewUUID()
	quotaSize := int64(1024 * 1024) // 1MB

	model := &domain.ModelEntity{
		BaseModel: types.BaseModel{ID: modelID},
		Name:      "test-model",
		Type:      "LLM",
		Usage:     "GENERAL",
		Language:  "EN",
		CreatorID: 0,
		OwnerType: int32(types.OwnerTypePlatform),
		State:     "IMPORTING",
		Readme:    "",
	}
	err := db.Create(model).Error
	require.NoError(t, err)

	revision := &domain.ModelRevisionEntity{
		BaseModel:    types.BaseModel{ID: revisionID},
		ModelID:      modelID,
		Name:         "v1",
		State:        "IMPORTED",
		ImportMethod: "DOWNLOAD",
		Readme:       "",
		Files:        []byte("{}"),
		TotalSize:    quotaSize,
		ExtraInfo:    []byte("{}"),
	}
	err = db.Create(revision).Error
	require.NoError(t, err)

	// 在另一个事务中修改状态，模拟并发场景
	err = db.Transaction(func(tx *gorm.DB) error {
		return tx.Model(&domain.ModelRevisionEntity{}).
			Where("id = ?", revisionID).
			Update("state", "AVAILABLE").Error
	})
	require.NoError(t, err)

	req := &AcceptRevisionRequest{
		RevisionID: revisionID,
	}

	response, err := AcceptRevision(ctx, db, req)

	// 应该返回错误，因为状态已经被其他进程修改为 AVAILABLE
	require.Error(t, err)
	assert.Nil(t, response)
	assert.Contains(t, err.Error(), "revision state is already AVAILABLE")
}

// TestAcceptRevision_InvalidOwnerType 测试无效的 OwnerType
func TestAcceptRevision_InvalidOwnerType(t *testing.T) {
	ctx := context.Background()
	db := setupTestDB(t)
	mockQuotaClient := &mockQuotaManagerClient{
		deductStorageQuotaSuccess: true,
	}
	defer setupMockQuotaClient(t, mockQuotaClient)()

	// 插入测试数据
	modelID := types.NewUUID()
	revisionID := types.NewUUID()
	quotaSize := int64(1024 * 1024) // 1MB

	model := &domain.ModelEntity{
		BaseModel: types.BaseModel{ID: modelID},
		Name:      "test-model",
		Type:      "LLM",
		Usage:     "GENERAL",
		Language:  "EN",
		CreatorID: 0,
		OwnerType: 99, // 无效的 OwnerType
		State:     "IMPORTING",
		Readme:    "",
	}
	err := db.Create(model).Error
	require.NoError(t, err)

	revision := &domain.ModelRevisionEntity{
		BaseModel:    types.BaseModel{ID: revisionID},
		ModelID:      modelID,
		Name:         "v1",
		State:        "IMPORTED",
		ImportMethod: "DOWNLOAD",
		Readme:       "",
		Files:        []byte("{}"),
		TotalSize:    quotaSize,
		ExtraInfo:    []byte("{}"),
	}
	err = db.Create(revision).Error
	require.NoError(t, err)

	req := &AcceptRevisionRequest{
		RevisionID: revisionID,
	}

	response, err := AcceptRevision(ctx, db, req)

	// 应该返回错误，因为 OwnerType 无效
	require.Error(t, err)
	assert.Nil(t, response)
	assert.Contains(t, err.Error(), "unsupported owner type")
}

// TestAcceptRevision_MissingOwnerInfo 测试缺少拥有者信息的场景
func TestAcceptRevision_MissingOwnerInfo(t *testing.T) {
	ctx := context.Background()
	mockQuotaClient := &mockQuotaManagerClient{
		deductStorageQuotaSuccess: true,
	}
	defer setupMockQuotaClient(t, mockQuotaClient)()

	testCases := []struct {
		name      string
		ownerType int32
		setupFunc func(*domain.ModelEntity)
	}{
		{
			name:      "Organization model missing OrganizationID",
			ownerType: int32(types.OwnerTypeOrganization),
			setupFunc: func(m *domain.ModelEntity) {
				m.OrganizationID = nil
			},
		},
		{
			name:      "Project model missing ProjectID",
			ownerType: int32(types.OwnerTypeProject),
			setupFunc: func(m *domain.ModelEntity) {
				m.ProjectID = nil
			},
		},
		{
			name:      "User model missing OwnerID",
			ownerType: int32(types.OwnerTypeUser),
			setupFunc: func(m *domain.ModelEntity) {
				m.OwnerID = nil
				projectID := types.NewUUID()
				m.ProjectID = &projectID
			},
		},
		{
			name:      "User model missing ProjectID",
			ownerType: int32(types.OwnerTypeUser),
			setupFunc: func(m *domain.ModelEntity) {
				userID := int64(12345)
				m.OwnerID = &userID
				m.ProjectID = nil
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// 为每个测试用例创建新的数据库实例
			testDB := setupTestDB(t)
			defer setupMockQuotaClient(t, mockQuotaClient)()

			modelID := types.NewUUID()
			revisionID := types.NewUUID()
			quotaSize := int64(1024 * 1024) // 1MB

			model := &domain.ModelEntity{
				BaseModel: types.BaseModel{ID: modelID},
				Name:      "test-model",
				Type:      "LLM",
				Usage:     "GENERAL",
				Language:  "EN",
				CreatorID: 0,
				OwnerType: tc.ownerType,
				State:     "IMPORTING",
				Readme:    "",
			}
			tc.setupFunc(model)
			err := testDB.Create(model).Error
			require.NoError(t, err)

			revision := &domain.ModelRevisionEntity{
				BaseModel:    types.BaseModel{ID: revisionID},
				ModelID:      modelID,
				Name:         "v1",
				State:        "IMPORTED",
				ImportMethod: "DOWNLOAD",
				Readme:       "",
				Files:        []byte("{}"),
				TotalSize:    quotaSize,
				ExtraInfo:    []byte("{}"),
			}
			err = testDB.Create(revision).Error
			require.NoError(t, err)

			req := &AcceptRevisionRequest{
				RevisionID: revisionID,
			}

			response, err := AcceptRevision(ctx, testDB, req)

			// 应该返回错误，因为缺少必要的拥有者信息
			require.Error(t, err)
			assert.Nil(t, response)
		})
	}
}
