package business

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	commonerrors "gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/api"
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

// mockWorkerClientForCompleteUpload 用于测试的 mock worker client
type mockWorkerClientForCompleteUpload struct {
	responseBody []byte
	err          error
	db           *gorm.DB // 用于模拟 worker 更新数据库
}

// CompleteUpload 模拟 worker 的 CompleteUpload 接口
//
//nolint:nestif // 模拟worker的响应体，需要嵌套if来更新数据库状态
func (m *mockWorkerClientForCompleteUpload) CompleteUpload(
	ctx context.Context,
	_ *common.Header,
	modelID, revisionID *types.UUID,
	readmeFilename string,
) ([]byte, error) {
	_ = ctx
	_ = modelID
	_ = readmeFilename

	if m.err != nil {
		return nil, m.err
	}

	// 如果提供了数据库连接，模拟 worker 更新数据库（更新 revision 状态为 IMPORT_COMMITTING）
	if m.db != nil && revisionID != nil && len(m.responseBody) > 0 {
		var workerResp map[string]interface{}
		if err := json.Unmarshal(m.responseBody, &workerResp); err == nil {
			// 安全地获取 total_size
			var totalSize int64
			if ts, ok := workerResp["total_size"]; ok {
				switch v := ts.(type) {
				case float64:
					totalSize = int64(v)
				case int64:
					totalSize = v
				case int:
					totalSize = int64(v)
				}
			}

			// 更新 revision 状态为 IMPORT_COMMITTING（模拟 worker 的行为）
			m.db.WithContext(ctx).Model(&domain.ModelRevisionEntity{}).
				Where("id = ?", revisionID).
				Updates(map[string]interface{}{
					"state":      string(types.RevisionStateImportCommitting),
					"total_size": totalSize,
				})

			// 更新 source（如果提供了 source_id）
			if sourceIDStr, ok := workerResp["source_id"].(string); ok {
				if sourceID, err := types.ParseUUID(sourceIDStr); err == nil {
					storagePath := ""
					if sp, ok := workerResp["storage_path"].(string); ok {
						storagePath = sp
					}

					m.db.WithContext(ctx).Model(&domain.ModelRevisionSourceEntity{}).
						Where("id = ?", sourceID).
						Updates(map[string]interface{}{
							"file_storage_path": storagePath,
							"total_size":        totalSize,
						})

					// 更新 revision 的 Files 字段（用于 FileCount 计算）
					var fileCount int32
					if fc, ok := workerResp["file_count"]; ok {
						switch v := fc.(type) {
						case float64:
							fileCount = int32(v)
						case int32:
							fileCount = v
						case int:
							fileCount = int32(v)
						}
					}
					if fileCount > 0 {
						filesMap := make(map[string]interface{})
						for i := int32(0); i < fileCount; i++ {
							filesMap[fmt.Sprintf("file%d.txt", i+1)] = map[string]interface{}{}
						}
						if filesBytes, err := json.Marshal(filesMap); err == nil {
							m.db.WithContext(ctx).Model(&domain.ModelRevisionEntity{}).
								Where("id = ?", revisionID).
								Update("files", filesBytes)
						}
					}
				}
			}
		}
	}

	return m.responseBody, nil
}

// 实现其他 WorkerClient 接口方法（测试中不需要，但需要满足接口）
func (m *mockWorkerClientForCompleteUpload) DownloadModel(
	_ context.Context,
	_ *common.Header,
	_, _ *types.UUID,
	_ map[string]interface{},
) error {
	return nil
}

func (m *mockWorkerClientForCompleteUpload) GetDownloadModelSize(
	_ context.Context,
	_ *common.Header,
	_ map[string]interface{},
) (int64, error) {
	return 0, nil
}

func (m *mockWorkerClientForCompleteUpload) GetLocalModelSize(
	_ context.Context,
	_ *common.Header,
	_ string,
) (int64, error) {
	return 0, nil
}

func (m *mockWorkerClientForCompleteUpload) DeleteRevision(
	_ context.Context,
	_ *common.Header,
	_, _ *types.UUID,
) error {
	return nil
}

func (m *mockWorkerClientForCompleteUpload) RedownloadModel(
	_ context.Context,
	_ *common.Header,
	_, _ *types.UUID,
	_ map[string]interface{},
) error {
	return nil
}

func (m *mockWorkerClientForCompleteUpload) StopModel(
	_ context.Context,
	_ *common.Header,
	_, _ *types.UUID,
) error {
	return nil
}

func (m *mockWorkerClientForCompleteUpload) ManualUploadModel(
	_ context.Context,
	_ *common.Header,
	_, _, _ *types.UUID,
) error {
	return nil
}

func (m *mockWorkerClientForCompleteUpload) CopyModel(
	_ context.Context,
	_ *common.Header,
	_, _ *types.UUID,
	_ string,
) error {
	return nil
}

func (m *mockWorkerClientForCompleteUpload) GetDownloadProgress(
	_ context.Context,
	_ *common.Header,
	_, _ *types.UUID,
) (progress float64, currentSize, totalSize int64, err error) {
	return 0.0, 0, 0, nil
}

func (m *mockWorkerClientForCompleteUpload) ShareModel(
	_ context.Context,
	_ *common.Header,
	_, _ *types.UUID,
	_ *types.UUID,
) error {
	return nil
}

// newTestRevisionBusinessWithWorker 使用内存数据库和真实 repo 构造一个用于测试的 ModelRevisionBusiness（包含 worker client）
func newTestRevisionBusinessWithWorker(
	t *testing.T,
	workerClient clients.WorkerClient,
	quotaClient clients.QuotaManagerClient,
) (*modelRevisionBusiness, *gorm.DB) {
	t.Helper()

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err, "should create in-memory sqlite db")

	// 迁移模型 / 版本 / 源表结构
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
		nil, // externalClient
		quotaClient,
		nil, // ticketClient
		nil, // jobClient
	).(*modelRevisionBusiness)

	// 如果 workerClient 是 mockWorkerClientForCompleteUpload，设置 db 引用
	if mockClient, ok := workerClient.(*mockWorkerClientForCompleteUpload); ok {
		mockClient.db = db
	}

	return biz, db
}

// createContextWithHeader 创建包含 header 的 context
func createContextWithHeader(ctx context.Context) context.Context {
	header := &common.Header{
		Token: "test-service-token",
	}
	return types.WithHeader(ctx, header)
}

// TestCompleteUpload_Success 测试 CompleteUpload 成功场景
func TestCompleteUpload_Success(t *testing.T) {
	ctx := createContextWithHeader(context.Background())

	// 创建测试数据
	modelID := types.NewUUID()
	revisionID := types.NewUUID()
	sourceID := types.NewUUID()
	orgID := types.NewUUID()
	projectID := types.NewUUID()

	// 创建 mock worker client（返回成功响应）
	workerResponse := map[string]interface{}{
		"message":      "Manual upload completed successfully",
		"model_id":     modelID.String(),
		"revision_id":  revisionID.String(),
		"source_id":    sourceID.String(),
		"file_count":   2,
		"total_size":   1024 * 1024, // 1MB
		"storage_path": "/opt/platform-assets/model_storage/test",
	}
	responseBody, err := json.Marshal(workerResponse)
	require.NoError(t, err)

	mockWorkerClient := &mockWorkerClientForCompleteUpload{
		responseBody: responseBody,
		err:          nil,
	}

	// 创建 mock quota client（成功扣减）
	mockQuotaClient := &mockQuotaManagerClient{
		deductSuccess: true,
		deductError:   nil,
	}

	biz, db := newTestRevisionBusinessWithWorker(t, mockWorkerClient, mockQuotaClient)

	// 创建模型
	modelEntity := createValidModelEntity(modelID, types.OwnerTypeProject, &orgID, &projectID)
	require.NoError(t, db.Create(modelEntity).Error)

	// 创建 revision（IMPORTING 状态）
	revisionEntity := createValidRevisionEntity(revisionID, modelID, types.RevisionStateImporting, 0)
	require.NoError(t, db.Create(revisionEntity).Error)

	// 创建 source（ModelRevisionSourceEntity 没有 ModelRevisionID 字段，通过 revision 的 SourceID 关联）
	sourceEntity := &domain.ModelRevisionSourceEntity{
		BaseModel:       types.NewBaseModel(sourceID),
		State:           types.RevisionSourceStateCreated,
		FileStoragePath: "",
		TotalSize:       0,
		Files:           []byte("{}"),
	}
	require.NoError(t, db.Create(sourceEntity).Error)

	// 更新 revision 的 SourceID
	revisionEntity.SourceID = &sourceID
	require.NoError(t, db.Save(revisionEntity).Error)

	// 执行 CompleteUpload
	req := &api.CompleteUploadRequest{
		ModelRevisionIdentifier: api.ModelRevisionIdentifier{
			ModelID:    modelID.String(),
			RevisionID: revisionID.String(),
		},
		ReadmeFilename: nil, // 使用默认值
	}
	resp, err := biz.CompleteUpload(ctx, req)

	// 验证结果
	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, workerResponse["message"], resp.Message)
	assert.Equal(t, workerResponse["model_id"], resp.ModelID)
	assert.Equal(t, workerResponse["revision_id"], resp.RevisionID)
	assert.Equal(t, workerResponse["source_id"], resp.SourceID)
	assert.Equal(t, int32(2), resp.FileCount)
	assert.Equal(t, int64(1024*1024), resp.TotalSize)
	assert.Equal(t, workerResponse["storage_path"], resp.StoragePath)

	// 验证 revision 状态已更新为 IMPORTED
	var updatedRevision domain.ModelRevisionEntity
	require.NoError(t, db.Where("id = ?", revisionID).First(&updatedRevision).Error)
	assert.Equal(t, string(types.RevisionStateImported), updatedRevision.State)
	assert.Equal(t, int64(1024*1024), updatedRevision.TotalSize)

	// 验证 source 已更新
	var updatedSource domain.ModelRevisionSourceEntity
	require.NoError(t, db.Where("id = ?", sourceID).First(&updatedSource).Error)
	assert.Equal(t, workerResponse["storage_path"], updatedSource.FileStoragePath)
	assert.Equal(t, int64(1024*1024), updatedSource.TotalSize)
}

// TestCompleteUpload_InvalidRequest 测试无效请求
func TestCompleteUpload_InvalidRequest(t *testing.T) {
	ctx := createContextWithHeader(context.Background())

	mockWorkerClient := &mockWorkerClientForCompleteUpload{}
	mockQuotaClient := &mockQuotaManagerClient{}
	biz, _ := newTestRevisionBusinessWithWorker(t, mockWorkerClient, mockQuotaClient)

	tests := []struct {
		name        string
		req         *api.CompleteUploadRequest
		expectedErr codes.ErrorCode
	}{
		{
			name:        "nil request",
			req:         nil,
			expectedErr: codes.InvalidArguments,
		},
		{
			name: "empty model id",
			req: &api.CompleteUploadRequest{
				ModelRevisionIdentifier: api.ModelRevisionIdentifier{
					ModelID:    "",
					RevisionID: types.NewUUID().String(),
				},
			},
			expectedErr: codes.InvalidArguments,
		},
		{
			name: "empty revision id",
			req: &api.CompleteUploadRequest{
				ModelRevisionIdentifier: api.ModelRevisionIdentifier{
					ModelID:    types.NewUUID().String(),
					RevisionID: "",
				},
			},
			expectedErr: codes.InvalidArguments,
		},
		{
			name: "invalid model id format",
			req: &api.CompleteUploadRequest{
				ModelRevisionIdentifier: api.ModelRevisionIdentifier{
					ModelID:    "invalid-uuid",
					RevisionID: types.NewUUID().String(),
				},
			},
			expectedErr: codes.InvalidArguments,
		},
		{
			name: "invalid revision id format",
			req: &api.CompleteUploadRequest{
				ModelRevisionIdentifier: api.ModelRevisionIdentifier{
					ModelID:    types.NewUUID().String(),
					RevisionID: "invalid-uuid",
				},
			},
			expectedErr: codes.InvalidArguments,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp, err := biz.CompleteUpload(ctx, tt.req)
			require.Error(t, err)
			assert.Nil(t, resp)
			rpcErr := &commonerrors.RPCError{}
			require.True(t, errors.As(err, &rpcErr))
			assert.Equal(t, tt.expectedErr, rpcErr.ErrorCode)
		})
	}
}

// TestCompleteUpload_NoHeader 测试缺少 header 的情况
func TestCompleteUpload_NoHeader(t *testing.T) {
	ctx := context.Background() // 没有 header

	mockWorkerClient := &mockWorkerClientForCompleteUpload{}
	mockQuotaClient := &mockQuotaManagerClient{}
	biz, _ := newTestRevisionBusinessWithWorker(t, mockWorkerClient, mockQuotaClient)

	req := &api.CompleteUploadRequest{
		ModelRevisionIdentifier: api.ModelRevisionIdentifier{
			ModelID:    types.NewUUID().String(),
			RevisionID: types.NewUUID().String(),
		},
	}
	resp, err := biz.CompleteUpload(ctx, req)

	require.Error(t, err)
	assert.Nil(t, resp)
	rpcErr := &commonerrors.RPCError{}
	require.True(t, errors.As(err, &rpcErr))
	assert.Equal(t, codes.InvalidArguments, rpcErr.ErrorCode)
	assert.Contains(t, rpcErr.Message, "failed to get header from context")
}

// TestCompleteUpload_WorkerError 测试 worker 返回错误的情况
func TestCompleteUpload_WorkerError(t *testing.T) {
	ctx := createContextWithHeader(context.Background())

	modelID := types.NewUUID()
	revisionID := types.NewUUID()
	sourceID := types.NewUUID()
	orgID := types.NewUUID()
	projectID := types.NewUUID()

	// 创建 mock worker client（返回错误）
	expectedError := errors.New("worker service unavailable")
	mockWorkerClient := &mockWorkerClientForCompleteUpload{
		err: expectedError,
	}

	mockQuotaClient := &mockQuotaManagerClient{}
	biz, db := newTestRevisionBusinessWithWorker(t, mockWorkerClient, mockQuotaClient)

	// 创建模型和 revision（需要先存在才能测试 worker 错误）
	modelEntity := createValidModelEntity(modelID, types.OwnerTypeProject, &orgID, &projectID)
	require.NoError(t, db.Create(modelEntity).Error)

	revisionEntity := createValidRevisionEntity(revisionID, modelID, types.RevisionStateImporting, 0)
	require.NoError(t, db.Create(revisionEntity).Error)

	sourceEntity := &domain.ModelRevisionSourceEntity{
		BaseModel:       types.NewBaseModel(sourceID),
		State:           types.RevisionSourceStateCreated,
		FileStoragePath: "",
		TotalSize:       0,
		Files:           []byte("{}"),
	}
	require.NoError(t, db.Create(sourceEntity).Error)

	revisionEntity.SourceID = &sourceID
	require.NoError(t, db.Save(revisionEntity).Error)

	req := &api.CompleteUploadRequest{
		ModelRevisionIdentifier: api.ModelRevisionIdentifier{
			ModelID:    modelID.String(),
			RevisionID: revisionID.String(),
		},
	}
	resp, err := biz.CompleteUpload(ctx, req)

	require.Error(t, err)
	assert.Nil(t, resp)
	rpcErr := &commonerrors.RPCError{}
	require.True(t, errors.As(err, &rpcErr))
	assert.Equal(t, codes.ModelRepoRevisionUploadFailed, rpcErr.ErrorCode)
}

// TestCompleteUpload_WorkerEmptyResponse 测试 worker 返回空响应的情况
func TestCompleteUpload_WorkerEmptyResponse(t *testing.T) {
	ctx := createContextWithHeader(context.Background())

	modelID := types.NewUUID()
	revisionID := types.NewUUID()
	sourceID := types.NewUUID()
	orgID := types.NewUUID()
	projectID := types.NewUUID()

	// 创建 mock worker client（返回空响应）
	mockWorkerClient := &mockWorkerClientForCompleteUpload{
		responseBody: []byte{},
		err:          nil,
	}

	mockQuotaClient := &mockQuotaManagerClient{}
	biz, db := newTestRevisionBusinessWithWorker(t, mockWorkerClient, mockQuotaClient)

	// 创建模型和 revision
	modelEntity := createValidModelEntity(modelID, types.OwnerTypeProject, &orgID, &projectID)
	require.NoError(t, db.Create(modelEntity).Error)

	revisionEntity := createValidRevisionEntity(revisionID, modelID, types.RevisionStateImporting, 0)
	require.NoError(t, db.Create(revisionEntity).Error)

	sourceEntity := &domain.ModelRevisionSourceEntity{
		BaseModel:       types.NewBaseModel(sourceID),
		State:           types.RevisionSourceStateCreated,
		FileStoragePath: "",
		TotalSize:       0,
		Files:           []byte("{}"),
	}
	require.NoError(t, db.Create(sourceEntity).Error)

	revisionEntity.SourceID = &sourceID
	require.NoError(t, db.Save(revisionEntity).Error)

	req := &api.CompleteUploadRequest{
		ModelRevisionIdentifier: api.ModelRevisionIdentifier{
			ModelID:    modelID.String(),
			RevisionID: revisionID.String(),
		},
	}
	resp, err := biz.CompleteUpload(ctx, req)

	require.Error(t, err)
	assert.Nil(t, resp)
	rpcErr := &commonerrors.RPCError{}
	require.True(t, errors.As(err, &rpcErr))
	assert.Equal(t, codes.ModelRepoRevisionUploadFailed, rpcErr.ErrorCode)
	assert.Contains(t, rpcErr.Message, "empty response body")
}

// TestCompleteUpload_WorkerInvalidResponse 测试 worker 返回无效 JSON 的情况
func TestCompleteUpload_WorkerInvalidResponse(t *testing.T) {
	ctx := createContextWithHeader(context.Background())

	modelID := types.NewUUID()
	revisionID := types.NewUUID()
	sourceID := types.NewUUID()
	orgID := types.NewUUID()
	projectID := types.NewUUID()

	// 创建 mock worker client（返回无效 JSON）
	mockWorkerClient := &mockWorkerClientForCompleteUpload{
		responseBody: []byte("invalid json"),
		err:          nil,
	}

	mockQuotaClient := &mockQuotaManagerClient{}
	biz, db := newTestRevisionBusinessWithWorker(t, mockWorkerClient, mockQuotaClient)

	// 创建模型和 revision
	modelEntity := createValidModelEntity(modelID, types.OwnerTypeProject, &orgID, &projectID)
	require.NoError(t, db.Create(modelEntity).Error)

	revisionEntity := createValidRevisionEntity(revisionID, modelID, types.RevisionStateImporting, 0)
	require.NoError(t, db.Create(revisionEntity).Error)

	sourceEntity := &domain.ModelRevisionSourceEntity{
		BaseModel:       types.NewBaseModel(sourceID),
		State:           types.RevisionSourceStateCreated,
		FileStoragePath: "",
		TotalSize:       0,
		Files:           []byte("{}"),
	}
	require.NoError(t, db.Create(sourceEntity).Error)

	revisionEntity.SourceID = &sourceID
	require.NoError(t, db.Save(revisionEntity).Error)

	req := &api.CompleteUploadRequest{
		ModelRevisionIdentifier: api.ModelRevisionIdentifier{
			ModelID:    modelID.String(),
			RevisionID: revisionID.String(),
		},
	}
	resp, err := biz.CompleteUpload(ctx, req)

	require.Error(t, err)
	assert.Nil(t, resp)
	rpcErr := &commonerrors.RPCError{}
	require.True(t, errors.As(err, &rpcErr))
	assert.Equal(t, codes.ModelRepoRevisionUploadFailed, rpcErr.ErrorCode)
	assert.Contains(t, rpcErr.Message, "failed to parse worker response")
}

// TestCompleteUpload_WorkerMissingFields 测试 worker 响应缺少必需字段的情况
func TestCompleteUpload_WorkerMissingFields(t *testing.T) {
	ctx := createContextWithHeader(context.Background())

	tests := []struct {
		name           string
		workerResponse map[string]interface{}
		expectedField  string
	}{
		{
			name: "missing model_id",
			workerResponse: map[string]interface{}{
				"revision_id": types.NewUUID().String(),
				"source_id":   types.NewUUID().String(),
			},
			expectedField: "model_id",
		},
		{
			name: "missing revision_id",
			workerResponse: map[string]interface{}{
				"model_id":  types.NewUUID().String(),
				"source_id": types.NewUUID().String(),
			},
			expectedField: "revision_id",
		},
		{
			name: "missing source_id",
			workerResponse: map[string]interface{}{
				"model_id":    types.NewUUID().String(),
				"revision_id": types.NewUUID().String(),
			},
			expectedField: "source_id",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			modelID := types.NewUUID()
			revisionID := types.NewUUID()
			sourceID := types.NewUUID()
			orgID := types.NewUUID()
			projectID := types.NewUUID()

			responseBody, err := json.Marshal(tt.workerResponse)
			require.NoError(t, err)

			mockWorkerClient := &mockWorkerClientForCompleteUpload{
				responseBody: responseBody,
				err:          nil,
			}

			mockQuotaClient := &mockQuotaManagerClient{}
			biz, db := newTestRevisionBusinessWithWorker(t, mockWorkerClient, mockQuotaClient)

			// 创建模型和 revision
			modelEntity := createValidModelEntity(modelID, types.OwnerTypeProject, &orgID, &projectID)
			require.NoError(t, db.Create(modelEntity).Error)

			revisionEntity := createValidRevisionEntity(revisionID, modelID, types.RevisionStateImporting, 0)
			require.NoError(t, db.Create(revisionEntity).Error)

			sourceEntity := &domain.ModelRevisionSourceEntity{
				BaseModel:       types.NewBaseModel(sourceID),
				State:           types.RevisionSourceStateCreated,
				FileStoragePath: "",
				TotalSize:       0,
				Files:           []byte("{}"),
			}
			require.NoError(t, db.Create(sourceEntity).Error)

			revisionEntity.SourceID = &sourceID
			require.NoError(t, db.Save(revisionEntity).Error)

			req := &api.CompleteUploadRequest{
				ModelRevisionIdentifier: api.ModelRevisionIdentifier{
					ModelID:    modelID.String(),
					RevisionID: revisionID.String(),
				},
			}
			resp, err := biz.CompleteUpload(ctx, req)

			require.Error(t, err)
			assert.Nil(t, resp)
			rpcErr := &commonerrors.RPCError{}
			require.True(t, errors.As(err, &rpcErr))
			assert.Equal(t, codes.ModelRepoRevisionUploadFailed, rpcErr.ErrorCode)
			assert.Contains(t, rpcErr.Message, tt.expectedField)
		})
	}
}

// TestCompleteUpload_RevisionNotFound 测试 revision 不存在的情况
func TestCompleteUpload_RevisionNotFound(t *testing.T) {
	ctx := createContextWithHeader(context.Background())

	modelID := types.NewUUID()
	revisionID := types.NewUUID()
	sourceID := types.NewUUID()

	// 创建 mock worker client（返回成功响应）
	workerResponse := map[string]interface{}{
		"model_id":     modelID.String(),
		"revision_id":  revisionID.String(),
		"source_id":    sourceID.String(),
		"total_size":   1024 * 1024,
		"storage_path": "/opt/test",
	}
	responseBody, err := json.Marshal(workerResponse)
	require.NoError(t, err)

	mockWorkerClient := &mockWorkerClientForCompleteUpload{
		responseBody: responseBody,
		err:          nil,
	}

	mockQuotaClient := &mockQuotaManagerClient{}
	biz, _ := newTestRevisionBusinessWithWorker(t, mockWorkerClient, mockQuotaClient)

	req := &api.CompleteUploadRequest{
		ModelRevisionIdentifier: api.ModelRevisionIdentifier{
			ModelID:    modelID.String(),
			RevisionID: revisionID.String(),
		},
	}
	resp, err := biz.CompleteUpload(ctx, req)

	require.Error(t, err)
	assert.Nil(t, resp)
	rpcErr := &commonerrors.RPCError{}
	require.True(t, errors.As(err, &rpcErr))
	assert.Equal(t, codes.ModelRepoRevisionNotFound, rpcErr.ErrorCode)
}

// TestCompleteUpload_InvalidState 测试 revision 状态不正确的情况
func TestCompleteUpload_InvalidState(t *testing.T) {
	ctx := createContextWithHeader(context.Background())

	modelID := types.NewUUID()
	orgID := types.NewUUID()
	projectID := types.NewUUID()

	mockWorkerClient := &mockWorkerClientForCompleteUpload{}
	mockQuotaClient := &mockQuotaManagerClient{}
	biz, db := newTestRevisionBusinessWithWorker(t, mockWorkerClient, mockQuotaClient)

	// 创建模型
	modelEntity := createValidModelEntity(modelID, types.OwnerTypeProject, &orgID, &projectID)
	require.NoError(t, db.Create(modelEntity).Error)

	tests := []struct {
		name        string
		state       types.RevisionState
		expectedErr codes.ErrorCode
		errorMsg    string
	}{
		{
			name:        "AVAILABLE state should return error",
			state:       types.RevisionStateAvailable,
			expectedErr: codes.ModelRepoRevisionStateInvalid,
			errorMsg:    "revision state must be IMPORTING or IMPORT_COMMITTING",
		},
		{
			name:        "CREATED state should return error",
			state:       types.RevisionStateCreated,
			expectedErr: codes.ModelRepoRevisionStateInvalid,
			errorMsg:    "revision state must be IMPORTING or IMPORT_COMMITTING",
		},
		{
			name:        "ALLOCATED state should return error",
			state:       types.RevisionStateAllocated,
			expectedErr: codes.ModelRepoRevisionStateInvalid,
			errorMsg:    "revision state must be IMPORTING or IMPORT_COMMITTING",
		},
		{
			name:        "UNAVAILABLE state should return error",
			state:       types.RevisionStateUnavailable,
			expectedErr: codes.ModelRepoRevisionStateInvalid,
			errorMsg:    "revision state must be IMPORTING or IMPORT_COMMITTING",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// 创建 revision（使用测试状态）
			testRevisionID := types.NewUUID()
			revisionEntity := createValidRevisionEntity(testRevisionID, modelID, tt.state, 0)
			require.NoError(t, db.Create(revisionEntity).Error)

			req := &api.CompleteUploadRequest{
				ModelRevisionIdentifier: api.ModelRevisionIdentifier{
					ModelID:    modelID.String(),
					RevisionID: testRevisionID.String(),
				},
			}
			resp, err := biz.CompleteUpload(ctx, req)

			require.Error(t, err)
			assert.Nil(t, resp)
			rpcErr := &commonerrors.RPCError{}
			require.True(t, errors.As(err, &rpcErr))
			assert.Equal(t, tt.expectedErr, rpcErr.ErrorCode)
			assert.Contains(t, rpcErr.Message, tt.errorMsg)

			// 清理：删除测试数据
			db.Delete(&revisionEntity)
		})
	}
}

// TestCompleteUpload_QuotaServiceError 测试配额服务异常的情况
// 注意：使用 force=true 后，配额不足的情况不会发生（会强制扣减），改为测试服务异常场景
func TestCompleteUpload_QuotaServiceError(t *testing.T) {
	ctx := createContextWithHeader(context.Background())

	modelID := types.NewUUID()
	revisionID := types.NewUUID()
	sourceID := types.NewUUID()
	orgID := types.NewUUID()
	projectID := types.NewUUID()

	// 创建 mock worker client（返回成功响应）
	workerResponse := map[string]interface{}{
		"model_id":     modelID.String(),
		"revision_id":  revisionID.String(),
		"source_id":    sourceID.String(),
		"total_size":   1024 * 1024,
		"storage_path": "/opt/test",
	}
	responseBody, err := json.Marshal(workerResponse)
	require.NoError(t, err)

	mockWorkerClient := &mockWorkerClientForCompleteUpload{
		responseBody: responseBody,
		err:          nil,
	}

	// 创建 mock quota client（返回连接错误）
	// 使用 force=true 后，配额不足的情况不会发生，改为测试服务异常
	expectedError := commonerrors.NewRPCErrorf(codes.ConnectError, "quota service unavailable")
	mockQuotaClient := &mockQuotaManagerClient{
		deductSuccess: false,
		deductError:   expectedError,
	}

	biz, db := newTestRevisionBusinessWithWorker(t, mockWorkerClient, mockQuotaClient)

	// 创建模型
	modelEntity := createValidModelEntity(modelID, types.OwnerTypeProject, &orgID, &projectID)
	require.NoError(t, db.Create(modelEntity).Error)

	// 创建 revision（IMPORTING 状态）
	revisionEntity := createValidRevisionEntity(revisionID, modelID, types.RevisionStateImporting, 0)
	require.NoError(t, db.Create(revisionEntity).Error)

	// 创建 source（ModelRevisionSourceEntity 没有 ModelRevisionID 字段，通过 revision 的 SourceID 关联）
	sourceEntity := &domain.ModelRevisionSourceEntity{
		BaseModel:       types.NewBaseModel(sourceID),
		State:           types.RevisionSourceStateCreated,
		FileStoragePath: "",
		TotalSize:       0,
		Files:           []byte("{}"),
	}
	require.NoError(t, db.Create(sourceEntity).Error)

	// 更新 revision 的 SourceID
	revisionEntity.SourceID = &sourceID
	require.NoError(t, db.Save(revisionEntity).Error)

	// 执行 CompleteUpload
	req := &api.CompleteUploadRequest{
		ModelRevisionIdentifier: api.ModelRevisionIdentifier{
			ModelID:    modelID.String(),
			RevisionID: revisionID.String(),
		},
	}
	resp, err := biz.CompleteUpload(ctx, req)

	// 验证错误（服务异常，不是配额不足）
	require.Error(t, err)
	assert.Nil(t, resp)
	rpcErr := &commonerrors.RPCError{}
	require.True(t, errors.As(err, &rpcErr))
	// 使用 force=true 后，配额不足不会发生，改为验证服务异常
	assert.Equal(t, codes.ConnectError, rpcErr.ErrorCode)

	// 验证 revision 状态保持在 IMPORT_COMMITTING（服务异常，等待重试）
	var updatedRevision domain.ModelRevisionEntity
	require.NoError(t, db.Where("id = ?", revisionID).First(&updatedRevision).Error)
	assert.Equal(t, string(types.RevisionStateImportCommitting), updatedRevision.State)
	assert.Equal(t, int64(1024*1024), updatedRevision.TotalSize)
}

// TestCompleteUpload_QuotaClientNotInitialized 测试 quota client 未初始化的情况
func TestCompleteUpload_QuotaClientNotInitialized(t *testing.T) {
	ctx := createContextWithHeader(context.Background())

	modelID := types.NewUUID()
	revisionID := types.NewUUID()
	sourceID := types.NewUUID()
	orgID := types.NewUUID()
	projectID := types.NewUUID()

	// 创建 mock worker client（返回成功响应）
	workerResponse := map[string]interface{}{
		"model_id":     modelID.String(),
		"revision_id":  revisionID.String(),
		"source_id":    sourceID.String(),
		"total_size":   1024 * 1024,
		"storage_path": "/opt/test",
	}
	responseBody, err := json.Marshal(workerResponse)
	require.NoError(t, err)

	mockWorkerClient := &mockWorkerClientForCompleteUpload{
		responseBody: responseBody,
		err:          nil,
	}

	// 创建没有 quota client 的 business
	biz, db := newTestRevisionBusinessWithWorker(t, mockWorkerClient, nil)

	// 创建模型
	modelEntity := createValidModelEntity(modelID, types.OwnerTypeProject, &orgID, &projectID)
	require.NoError(t, db.Create(modelEntity).Error)

	// 创建 revision（IMPORTING 状态）
	revisionEntity := createValidRevisionEntity(revisionID, modelID, types.RevisionStateImporting, 0)
	require.NoError(t, db.Create(revisionEntity).Error)

	// 创建 source（ModelRevisionSourceEntity 没有 ModelRevisionID 字段，通过 revision 的 SourceID 关联）
	sourceEntity := &domain.ModelRevisionSourceEntity{
		BaseModel:       types.NewBaseModel(sourceID),
		State:           types.RevisionSourceStateCreated,
		FileStoragePath: "",
		TotalSize:       0,
		Files:           []byte("{}"),
	}
	require.NoError(t, db.Create(sourceEntity).Error)

	// 更新 revision 的 SourceID
	revisionEntity.SourceID = &sourceID
	require.NoError(t, db.Save(revisionEntity).Error)

	// 执行 CompleteUpload
	req := &api.CompleteUploadRequest{
		ModelRevisionIdentifier: api.ModelRevisionIdentifier{
			ModelID:    modelID.String(),
			RevisionID: revisionID.String(),
		},
	}
	resp, err := biz.CompleteUpload(ctx, req)

	// 验证错误
	require.Error(t, err)
	assert.Nil(t, resp)
	rpcErr := &commonerrors.RPCError{}
	require.True(t, errors.As(err, &rpcErr))
	assert.Equal(t, codes.ConnectError, rpcErr.ErrorCode)
	assert.Contains(t, rpcErr.Message, "quota client is not initialized")

	// 验证 revision 状态已更新为 IMPORT_COMMITTING（大小已计算，但配额未扣减）
	var updatedRevision domain.ModelRevisionEntity
	require.NoError(t, db.Where("id = ?", revisionID).First(&updatedRevision).Error)
	assert.Equal(t, string(types.RevisionStateImportCommitting), updatedRevision.State)
}

// TestCompleteUpload_QuotaDeductError 测试配额扣减错误的情况
func TestCompleteUpload_QuotaDeductError(t *testing.T) {
	ctx := createContextWithHeader(context.Background())

	modelID := types.NewUUID()
	revisionID := types.NewUUID()
	sourceID := types.NewUUID()
	orgID := types.NewUUID()
	projectID := types.NewUUID()

	// 创建 mock worker client（返回成功响应）
	workerResponse := map[string]interface{}{
		"model_id":     modelID.String(),
		"revision_id":  revisionID.String(),
		"source_id":    sourceID.String(),
		"total_size":   1024 * 1024,
		"storage_path": "/opt/test",
	}
	responseBody, err := json.Marshal(workerResponse)
	require.NoError(t, err)

	mockWorkerClient := &mockWorkerClientForCompleteUpload{
		responseBody: responseBody,
		err:          nil,
	}

	// 创建 mock quota client（返回连接错误）
	expectedError := commonerrors.NewRPCErrorf(codes.ConnectError, "quota service unavailable")
	mockQuotaClient := &mockQuotaManagerClient{
		deductSuccess: false,
		deductError:   expectedError,
	}

	biz, db := newTestRevisionBusinessWithWorker(t, mockWorkerClient, mockQuotaClient)

	// 创建模型
	modelEntity := createValidModelEntity(modelID, types.OwnerTypeProject, &orgID, &projectID)
	require.NoError(t, db.Create(modelEntity).Error)

	// 创建 revision（IMPORTING 状态）
	revisionEntity := createValidRevisionEntity(revisionID, modelID, types.RevisionStateImporting, 0)
	require.NoError(t, db.Create(revisionEntity).Error)

	// 创建 source（ModelRevisionSourceEntity 没有 ModelRevisionID 字段，通过 revision 的 SourceID 关联）
	sourceEntity := &domain.ModelRevisionSourceEntity{
		BaseModel:       types.NewBaseModel(sourceID),
		State:           types.RevisionSourceStateCreated,
		FileStoragePath: "",
		TotalSize:       0,
		Files:           []byte("{}"),
	}
	require.NoError(t, db.Create(sourceEntity).Error)

	// 更新 revision 的 SourceID
	revisionEntity.SourceID = &sourceID
	require.NoError(t, db.Save(revisionEntity).Error)

	// 执行 CompleteUpload
	req := &api.CompleteUploadRequest{
		ModelRevisionIdentifier: api.ModelRevisionIdentifier{
			ModelID:    modelID.String(),
			RevisionID: revisionID.String(),
		},
	}
	resp, err := biz.CompleteUpload(ctx, req)

	// 验证错误（应该返回原始错误码）
	require.Error(t, err)
	assert.Nil(t, resp)
	rpcErr := &commonerrors.RPCError{}
	require.True(t, errors.As(err, &rpcErr))
	assert.Equal(t, codes.ConnectError, rpcErr.ErrorCode)

	// 验证 revision 状态保持在 IMPORT_COMMITTING
	var updatedRevision domain.ModelRevisionEntity
	require.NoError(t, db.Where("id = ?", revisionID).First(&updatedRevision).Error)
	assert.Equal(t, string(types.RevisionStateImportCommitting), updatedRevision.State)
}

// TestCompleteUpload_StateUpdateAfterQuota 测试配额扣减后状态更新失败的情况
func TestCompleteUpload_StateUpdateAfterQuota(t *testing.T) {
	// 这个测试比较复杂，需要模拟数据库更新失败
	// 在实际场景中，这种情况应该很少见，由 Failover 处理
	// 这里只测试正常流程，异常情况由 Failover 测试覆盖
	t.Skip("State update failure after quota deduction is handled by Failover")
}

// TestCompleteUpload_ImportCommittingState 测试 IMPORT_COMMITTING 状态的幂等场景
// 当 revision 卡在 IMPORT_COMMITTING 状态时，会重新调用 worker 重新计算文件，然后继续后续步骤
func TestCompleteUpload_ImportCommittingState(t *testing.T) {
	ctx := createContextWithHeader(context.Background())

	modelID := types.NewUUID()
	revisionID := types.NewUUID()
	sourceID := types.NewUUID()
	orgID := types.NewUUID()
	projectID := types.NewUUID()

	// 准备 worker 响应（模拟重新计算文件后的结果）
	// 注意：文件可能被修改，所以重新计算后可能得到不同的结果
	workerResponse := map[string]interface{}{
		"message":      "Upload completed",
		"model_id":     modelID.String(),
		"revision_id":  revisionID.String(),
		"source_id":    sourceID.String(),
		"file_count":   3,               // 文件数量可能变化（从2个变成3个）
		"total_size":   2 * 1024 * 1024, // 文件大小可能变化（从1MB变成2MB）
		"storage_path": "/opt/platform-assets/model_storage/test_updated",
	}
	responseBody, err := json.Marshal(workerResponse)
	require.NoError(t, err)

	// 创建 mock worker client（会被调用，因为状态是 IMPORT_COMMITTING，需要重新计算文件）
	mockWorkerClient := &mockWorkerClientForCompleteUpload{
		responseBody: responseBody,
		err:          nil,
	}

	// 创建 mock quota client（成功扣减）
	mockQuotaClient := &mockQuotaManagerClient{
		deductSuccess: true,
		deductError:   nil,
	}

	biz, db := newTestRevisionBusinessWithWorker(t, mockWorkerClient, mockQuotaClient)

	// 设置 mock worker client 的 db 引用，以便模拟 worker 更新数据库
	mockWorkerClient.db = db

	// 创建模型
	modelEntity := createValidModelEntity(modelID, types.OwnerTypeProject, &orgID, &projectID)
	require.NoError(t, db.Create(modelEntity).Error)

	// 创建 revision（IMPORT_COMMITTING 状态，模拟 worker 已完成但后续步骤失败）
	// 初始状态：1MB，2个文件
	revisionEntity := createValidRevisionEntity(revisionID, modelID, types.RevisionStateImportCommitting, 1024*1024)
	// 设置 Files 字段（用于 FileCount 计算）
	filesMap := map[string]interface{}{
		"file1.txt": map[string]interface{}{},
		"file2.txt": map[string]interface{}{},
	}
	filesBytes, err := json.Marshal(filesMap)
	require.NoError(t, err)
	revisionEntity.Files = filesBytes
	require.NoError(t, db.Create(revisionEntity).Error)

	// 创建 source（初始状态）
	sourceEntity := &domain.ModelRevisionSourceEntity{
		BaseModel:       types.NewBaseModel(sourceID),
		State:           types.RevisionSourceStateCreated,
		FileStoragePath: "/opt/platform-assets/model_storage/test",
		TotalSize:       1024 * 1024,
		Files:           []byte(`{"file1.txt": {}, "file2.txt": {}}`), // 2个文件
	}
	require.NoError(t, db.Create(sourceEntity).Error)

	// 更新 revision 的 SourceID
	revisionEntity.SourceID = &sourceID
	require.NoError(t, db.Save(revisionEntity).Error)

	// 执行 CompleteUpload（应该重新调用 worker 重新计算文件，然后继续后续步骤）
	req := &api.CompleteUploadRequest{
		ModelRevisionIdentifier: api.ModelRevisionIdentifier{
			ModelID:    modelID.String(),
			RevisionID: revisionID.String(),
		},
	}
	resp, err := biz.CompleteUpload(ctx, req)

	// 验证成功
	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, "Upload completed", resp.Message)
	assert.Equal(t, modelID.String(), resp.ModelID)
	assert.Equal(t, revisionID.String(), resp.RevisionID)
	assert.Equal(t, sourceID.String(), resp.SourceID)
	// 验证文件信息已更新（重新计算后的结果）
	assert.Equal(t, int32(3), resp.FileCount)           // 从2个变成3个
	assert.Equal(t, int64(2*1024*1024), resp.TotalSize) // 从1MB变成2MB
	assert.Equal(t, "/opt/platform-assets/model_storage/test_updated", resp.StoragePath)

	// 验证 revision 状态已更新为 IMPORTED
	var updatedRevision domain.ModelRevisionEntity
	require.NoError(t, db.Where("id = ?", revisionID).First(&updatedRevision).Error)
	assert.Equal(t, string(types.RevisionStateImported), updatedRevision.State)

	// 验证 revision 的文件信息已更新（worker 重新计算后的结果）
	assert.Equal(t, int64(2*1024*1024), updatedRevision.TotalSize) // 已更新为2MB

	// 验证 source 的文件信息已更新
	var updatedSource domain.ModelRevisionSourceEntity
	require.NoError(t, db.Where("id = ?", sourceID).First(&updatedSource).Error)
	assert.Equal(t, int64(2*1024*1024), updatedSource.TotalSize) // 已更新为2MB
	assert.Equal(t, "/opt/platform-assets/model_storage/test_updated", updatedSource.FileStoragePath)
}

// TestCompleteUpload_AvailableState 测试 AVAILABLE 状态应该返回错误
func TestCompleteUpload_AvailableState(t *testing.T) {
	ctx := createContextWithHeader(context.Background())

	modelID := types.NewUUID()
	revisionID := types.NewUUID()
	orgID := types.NewUUID()
	projectID := types.NewUUID()

	mockWorkerClient := &mockWorkerClientForCompleteUpload{}
	mockQuotaClient := &mockQuotaManagerClient{}
	biz, db := newTestRevisionBusinessWithWorker(t, mockWorkerClient, mockQuotaClient)

	// 创建模型
	modelEntity := createValidModelEntity(modelID, types.OwnerTypeProject, &orgID, &projectID)
	require.NoError(t, db.Create(modelEntity).Error)

	// 创建 revision（AVAILABLE 状态）
	revisionEntity := createValidRevisionEntity(revisionID, modelID, types.RevisionStateAvailable, 1024*1024)
	require.NoError(t, db.Create(revisionEntity).Error)

	req := &api.CompleteUploadRequest{
		ModelRevisionIdentifier: api.ModelRevisionIdentifier{
			ModelID:    modelID.String(),
			RevisionID: revisionID.String(),
		},
	}
	resp, err := biz.CompleteUpload(ctx, req)

	// 验证错误
	require.Error(t, err)
	assert.Nil(t, resp)
	rpcErr := &commonerrors.RPCError{}
	require.True(t, errors.As(err, &rpcErr))
	assert.Equal(t, codes.ModelRepoRevisionStateInvalid, rpcErr.ErrorCode)
	assert.Contains(t, rpcErr.Message, "revision state must be IMPORTING or IMPORT_COMMITTING")

	// 验证 revision 状态仍然是 AVAILABLE（未改变）
	var unchangedRevision domain.ModelRevisionEntity
	require.NoError(t, db.Where("id = ?", revisionID).First(&unchangedRevision).Error)
	assert.Equal(t, string(types.RevisionStateAvailable), unchangedRevision.State)
}

// TestCompleteUpload_AlreadyImported 测试 revision 已经是 IMPORTED 状态的情况（幂等）
// CompleteUpload 应该是幂等的，如果已经是 IMPORTED 状态，应该直接返回成功
func TestCompleteUpload_AlreadyImported(t *testing.T) {
	ctx := createContextWithHeader(context.Background())

	modelID := types.NewUUID()
	revisionID := types.NewUUID()
	sourceID := types.NewUUID()
	orgID := types.NewUUID()
	projectID := types.NewUUID()

	// 创建 mock worker client（不会被调用，因为状态是 IMPORTED）
	mockWorkerClient := &mockWorkerClientForCompleteUpload{
		responseBody: nil,
		err:          nil,
	}

	mockQuotaClient := &mockQuotaManagerClient{
		deductSuccess: true,
		deductError:   nil,
	}

	biz, db := newTestRevisionBusinessWithWorker(t, mockWorkerClient, mockQuotaClient)

	// 创建模型
	modelEntity := createValidModelEntity(modelID, types.OwnerTypeProject, &orgID, &projectID)
	require.NoError(t, db.Create(modelEntity).Error)

	// 创建 revision（已经是 IMPORTED 状态）
	revisionEntity := createValidRevisionEntity(revisionID, modelID, types.RevisionStateImported, 1024*1024)
	// 设置 Files 字段（用于 FileCount 计算）
	filesMap := map[string]interface{}{
		"file1.txt": map[string]interface{}{},
		"file2.txt": map[string]interface{}{},
	}
	filesBytes, err := json.Marshal(filesMap)
	require.NoError(t, err)
	revisionEntity.Files = filesBytes
	require.NoError(t, db.Create(revisionEntity).Error)

	// 创建 source
	sourceEntity := &domain.ModelRevisionSourceEntity{
		BaseModel:       types.NewBaseModel(sourceID),
		State:           types.RevisionSourceStateCreated,
		FileStoragePath: "/opt/test",
		TotalSize:       1024 * 1024,
		Files:           []byte(`{"file1.txt": {}, "file2.txt": {}}`), // 2个文件
	}
	require.NoError(t, db.Create(sourceEntity).Error)

	// 更新 revision 的 SourceID
	revisionEntity.SourceID = &sourceID
	require.NoError(t, db.Save(revisionEntity).Error)

	// 执行 CompleteUpload（应该返回成功，幂等操作）
	req := &api.CompleteUploadRequest{
		ModelRevisionIdentifier: api.ModelRevisionIdentifier{
			ModelID:    modelID.String(),
			RevisionID: revisionID.String(),
		},
	}
	resp, err := biz.CompleteUpload(ctx, req)

	// 验证成功（幂等返回）
	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, "Upload already completed", resp.Message)
	assert.Equal(t, modelID.String(), resp.ModelID)
	assert.Equal(t, revisionID.String(), resp.RevisionID)
	assert.Equal(t, sourceID.String(), resp.SourceID)
	assert.Equal(t, int32(2), resp.FileCount) // 从 files 字段解析
	assert.Equal(t, int64(1024*1024), resp.TotalSize)
	assert.Equal(t, "/opt/test", resp.StoragePath)

	// 验证 revision 状态仍然是 IMPORTED（未改变）
	var unchangedRevision domain.ModelRevisionEntity
	require.NoError(t, db.Where("id = ?", revisionID).First(&unchangedRevision).Error)
	assert.Equal(t, string(types.RevisionStateImported), unchangedRevision.State)
}
