package internalapi

import (
	"context"
	stderrors "errors"
	"testing"
	"time"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/domain"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	_ "github.com/ncruces/go-sqlite3/embed"

	sqlite "github.com/ncruces/go-sqlite3/gormlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// setupTestDB 创建测试用的内存数据库和表结构
func setupTestDBForRevisions(t *testing.T) *gorm.DB {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)

	// 启用 SQLite 外键约束
	err = db.Exec("PRAGMA foreign_keys = ON").Error
	require.NoError(t, err)

	// 使用 AutoMigrate 自动创建表结构
	err = db.AutoMigrate(&domain.ModelEntity{}, &domain.RecommendationEntity{}, &domain.ModelRevisionEntity{})
	require.NoError(t, err)

	return db
}

// createServiceTokenContext 创建包含service token的context
func createServiceTokenContext() context.Context {
	header := &pbcommon.Header{
		User: &pbcommon.User{
			Id:       api.BuildInUserIDMap[api.ServiceTokenUserName],
			Username: api.ServiceTokenUserName,
		},
		Trace: &pbcommon.Trace{
			Id: types.NewUUID().String(),
		},
	}
	return types.WithHeader(context.Background(), header)
}

// createNonServiceTokenContext 创建包含非service token的context
func createNonServiceTokenContext() context.Context {
	header := &pbcommon.Header{
		User: &pbcommon.User{
			Id:       100,
			Username: "normal-user",
		},
		Trace: &pbcommon.Trace{
			Id: types.NewUUID().String(),
		},
	}
	return types.WithHeader(context.Background(), header)
}

// insertTestRevision 插入测试revision数据
func insertTestRevision(
	t *testing.T,
	db *gorm.DB,
	revisionID, modelID types.UUID,
	name, state string,
	importMethod types.ImportMethod,
	createdAt time.Time,
) {
	revision := &domain.ModelRevisionEntity{
		BaseModel: types.BaseModel{
			ID:        revisionID,
			CreatedAt: createdAt,
			UpdatedAt: createdAt,
		},
		ModelID:      modelID,
		Name:         name,
		State:        state,
		ImportMethod: string(importMethod),
		Readme:       "Test revision readme",
		Files:        []byte(`{}`),
		TotalSize:    1024,
		ExtraInfo:    []byte(`{}`),
	}
	err := db.Create(revision).Error
	require.NoError(t, err, "Failed to insert revision: revisionID=%s", revisionID.String())
}

// insertTestModel 插入测试model数据
//
//nolint:unparam // name 参数保留以保持函数灵活性，虽然当前测试都使用 "test-model"
func insertTestModel(t *testing.T, db *gorm.DB, modelID types.UUID, name string) {
	desc := "Test model description"
	model := &domain.ModelEntity{
		BaseModel: types.BaseModel{
			ID: modelID,
		},
		Name:        name,
		Category:    string(types.ModelCategoryNLP),
		Type:        "LLM",
		Usages:      domain.UsagesJSONB{string(types.UsageTextGeneration)},
		Language:    "EN",
		CreatorID:   1,
		OwnerType:   1,
		State:       "AVAILABLE",
		Readme:      "Test model readme",
		Description: &desc,
	}
	err := db.Create(model).Error
	require.NoError(t, err, "Failed to insert model: modelID=%s", modelID.String())
}

// TestListRevisions_Success 测试成功查询revision列表
func TestListRevisions_Success(t *testing.T) {
	ctx := createServiceTokenContext()
	db := setupTestDBForRevisions(t)

	// 创建测试数据
	modelID := types.NewUUID()
	insertTestModel(t, db, modelID, "test-model")

	now := time.Now()
	revisionID1 := types.NewUUID()
	revisionID2 := types.NewUUID()
	revisionID3 := types.NewUUID()

	// 创建过去5分钟内的revision
	insertTestRevision(
		t,
		db,
		revisionID1,
		modelID,
		"v1.0",
		string(types.RevisionStateImporting),
		types.ImportMethodDownload,
		now.Add(-3*time.Minute),
	)
	insertTestRevision(
		t,
		db,
		revisionID2,
		modelID,
		"v2.0",
		string(types.RevisionStateAvailable),
		types.ImportMethodManualUpload,
		now.Add(-2*time.Minute),
	)
	// 创建过去15分钟的revision（不在10分钟范围内）
	insertTestRevision(
		t,
		db,
		revisionID3,
		modelID,
		"v3.0",
		string(types.RevisionStateAvailable),
		types.ImportMethodDownload,
		now.Add(-15*time.Minute),
	)

	// 准备请求：查询过去10分钟内创建的，状态为importing和available的revision
	req := &ListRevisionsRequest{
		ImportMethod: nil, // 不限制导入方法
		States: []types.RevisionState{
			types.RevisionStateImporting,
			types.RevisionStateAvailable,
		},
		TimeInterval: 10 * time.Minute,
	}

	// 执行查询
	response, err := ListRevisions(ctx, db, req)

	// 验证结果
	require.NoError(t, err)
	require.NotNil(t, response)
	require.NotNil(t, response.Revisions)
	assert.Equal(t, 2, len(response.Revisions))

	// 验证返回的revision ID
	returnedIDs := make(map[string]bool)
	for _, rev := range response.Revisions {
		returnedIDs[rev.ID.String()] = true
	}
	assert.True(t, returnedIDs[revisionID1.String()], "Revision 1 should be returned")
	assert.True(t, returnedIDs[revisionID2.String()], "Revision 2 should be returned")
	assert.False(t, returnedIDs[revisionID3.String()], "Revision 3 should not be returned (outside time range)")

	// 验证返回的字段
	for _, rev := range response.Revisions {
		assert.NotEmpty(t, rev.ID)
		assert.NotEmpty(t, rev.State)
		assert.False(t, rev.CreatedAt.IsZero())
	}
}

// TestListRevisions_WithImportMethod 测试按导入方法过滤
func TestListRevisions_WithImportMethod(t *testing.T) {
	ctx := createServiceTokenContext()
	db := setupTestDBForRevisions(t)

	modelID := types.NewUUID()
	insertTestModel(t, db, modelID, "test-model")

	now := time.Now()
	revisionID1 := types.NewUUID()
	revisionID2 := types.NewUUID()

	// 创建不同导入方法的revision
	insertTestRevision(
		t,
		db,
		revisionID1,
		modelID,
		"v1.0",
		string(types.RevisionStateImporting),
		types.ImportMethodDownload,
		now.Add(-5*time.Minute),
	)
	insertTestRevision(
		t,
		db,
		revisionID2,
		modelID,
		"v2.0",
		string(types.RevisionStateImporting),
		types.ImportMethodManualUpload,
		now.Add(-3*time.Minute),
	)

	// 只查询DOWNLOAD方法的
	req := &ListRevisionsRequest{
		ImportMethod: func() *types.ImportMethod {
			m := types.ImportMethodDownload
			return &m
		}(),
		States:       []types.RevisionState{types.RevisionStateImporting},
		TimeInterval: 10 * time.Minute,
	}

	response, err := ListRevisions(ctx, db, req)

	require.NoError(t, err)
	require.NotNil(t, response)
	assert.Equal(t, 1, len(response.Revisions))
	assert.Equal(t, revisionID1.String(), response.Revisions[0].ID.String())
}

// TestListRevisions_WithMultipleStates 测试多状态过滤
func TestListRevisions_WithMultipleStates(t *testing.T) {
	ctx := createServiceTokenContext()
	db := setupTestDBForRevisions(t)

	modelID := types.NewUUID()
	insertTestModel(t, db, modelID, "test-model")

	now := time.Now()
	revisionID1 := types.NewUUID()
	revisionID2 := types.NewUUID()
	revisionID3 := types.NewUUID()

	// 创建不同状态的revision
	insertTestRevision(
		t,
		db,
		revisionID1,
		modelID,
		"v1.0",
		string(types.RevisionStateImporting),
		types.ImportMethodDownload,
		now.Add(-5*time.Minute),
	)
	insertTestRevision(
		t,
		db,
		revisionID2,
		modelID,
		"v2.0",
		string(types.RevisionStateImportCommitting),
		types.ImportMethodDownload,
		now.Add(-4*time.Minute),
	)
	insertTestRevision(
		t,
		db,
		revisionID3,
		modelID,
		"v3.0",
		string(types.RevisionStateAvailable),
		types.ImportMethodDownload,
		now.Add(-3*time.Minute),
	)

	// 查询多个状态
	req := &ListRevisionsRequest{
		ImportMethod: nil,
		States: []types.RevisionState{
			types.RevisionStateImporting,
			types.RevisionStateImportCommitting,
			types.RevisionStateAvailable,
		},
		TimeInterval: 10 * time.Minute,
	}

	response, err := ListRevisions(ctx, db, req)

	require.NoError(t, err)
	require.NotNil(t, response)
	assert.Equal(t, 3, len(response.Revisions))
}

// TestListRevisions_EmptyResult 测试空结果
func TestListRevisions_EmptyResult(t *testing.T) {
	ctx := createServiceTokenContext()
	db := setupTestDBForRevisions(t)

	// 查询不存在的状态
	req := &ListRevisionsRequest{
		ImportMethod: nil,
		States:       []types.RevisionState{types.RevisionStateDeleting},
		TimeInterval: 10 * time.Minute,
	}

	response, err := ListRevisions(ctx, db, req)

	require.NoError(t, err)
	require.NotNil(t, response)
	require.NotNil(t, response.Revisions)
	assert.Equal(t, 0, len(response.Revisions))
}

// TestListRevisions_FilterSoftDeleted 测试过滤软删除的revision
func TestListRevisions_FilterSoftDeleted(t *testing.T) {
	ctx := createServiceTokenContext()
	db := setupTestDBForRevisions(t)

	modelID := types.NewUUID()
	insertTestModel(t, db, modelID, "test-model")

	now := time.Now()
	revisionID1 := types.NewUUID()
	revisionID2 := types.NewUUID()

	// 创建未删除的revision
	insertTestRevision(
		t,
		db,
		revisionID1,
		modelID,
		"v1.0",
		string(types.RevisionStateAvailable),
		types.ImportMethodDownload,
		now.Add(-5*time.Minute),
	)

	// 创建已软删除的revision
	revision2 := &domain.ModelRevisionEntity{
		BaseModel: types.BaseModel{
			ID:        revisionID2,
			CreatedAt: now.Add(-4 * time.Minute),
			UpdatedAt: now,
			DeletedAt: gorm.DeletedAt{
				Time:  now,
				Valid: true,
			},
		},
		ModelID:      modelID,
		Name:         "v2.0",
		State:        string(types.RevisionStateAvailable),
		ImportMethod: string(types.ImportMethodDownload),
		Readme:       "Test revision readme",
		Files:        []byte(`{}`),
		TotalSize:    1024,
		ExtraInfo:    []byte(`{}`),
	}
	err := db.Create(revision2).Error
	require.NoError(t, err)

	req := &ListRevisionsRequest{
		ImportMethod: nil,
		States:       []types.RevisionState{types.RevisionStateAvailable},
		TimeInterval: 10 * time.Minute,
	}

	response, err := ListRevisions(ctx, db, req)

	require.NoError(t, err)
	require.NotNil(t, response)
	assert.Equal(t, 1, len(response.Revisions))
	assert.Equal(t, revisionID1.String(), response.Revisions[0].ID.String())
}

// TestListRevisions_TimeRangeFilter 测试时间范围过滤
func TestListRevisions_TimeRangeFilter(t *testing.T) {
	ctx := createServiceTokenContext()
	db := setupTestDBForRevisions(t)

	modelID := types.NewUUID()
	insertTestModel(t, db, modelID, "test-model")

	now := time.Now()
	revisionID1 := types.NewUUID()
	revisionID2 := types.NewUUID()
	revisionID3 := types.NewUUID()

	// 创建不同时间的revision
	insertTestRevision(
		t,
		db,
		revisionID1,
		modelID,
		"v1.0",
		string(types.RevisionStateAvailable),
		types.ImportMethodDownload,
		now.Add(-5*time.Minute),
	)
	insertTestRevision(
		t,
		db,
		revisionID2,
		modelID,
		"v2.0",
		string(types.RevisionStateAvailable),
		types.ImportMethodDownload,
		now.Add(-8*time.Minute),
	)
	insertTestRevision(
		t,
		db,
		revisionID3,
		modelID,
		"v3.0",
		string(types.RevisionStateAvailable),
		types.ImportMethodDownload,
		now.Add(-15*time.Minute),
	)

	// 查询过去10分钟内的
	req := &ListRevisionsRequest{
		ImportMethod: nil,
		States:       []types.RevisionState{types.RevisionStateAvailable},
		TimeInterval: 10 * time.Minute,
	}

	response, err := ListRevisions(ctx, db, req)

	require.NoError(t, err)
	require.NotNil(t, response)
	assert.Equal(t, 2, len(response.Revisions))

	returnedIDs := make(map[string]bool)
	for _, rev := range response.Revisions {
		returnedIDs[rev.ID.String()] = true
	}
	assert.True(t, returnedIDs[revisionID1.String()])
	assert.True(t, returnedIDs[revisionID2.String()])
	assert.False(t, returnedIDs[revisionID3.String()])
}

// TestListRevisions_DuplicateStates 测试重复状态去重
func TestListRevisions_DuplicateStates(t *testing.T) {
	ctx := createServiceTokenContext()
	db := setupTestDBForRevisions(t)

	modelID := types.NewUUID()
	insertTestModel(t, db, modelID, "test-model")

	now := time.Now()
	revisionID1 := types.NewUUID()
	insertTestRevision(
		t,
		db,
		revisionID1,
		modelID,
		"v1.0",
		string(types.RevisionStateImporting),
		types.ImportMethodDownload,
		now.Add(-5*time.Minute),
	)

	// 请求中包含重复的状态
	req := &ListRevisionsRequest{
		ImportMethod: nil,
		States: []types.RevisionState{
			types.RevisionStateImporting,
			types.RevisionStateImporting, // 重复
			types.RevisionStateImporting, // 重复
		},
		TimeInterval: 10 * time.Minute,
	}

	response, err := ListRevisions(ctx, db, req)

	require.NoError(t, err)
	require.NotNil(t, response)
	assert.Equal(t, 1, len(response.Revisions))
}

// TestListRevisions_NilRequest 测试nil请求
func TestListRevisions_NilRequest(t *testing.T) {
	ctx := createServiceTokenContext()
	db := setupTestDBForRevisions(t)

	response, err := ListRevisions(ctx, db, nil)

	require.Error(t, err)
	assert.Nil(t, response)
	var rpcErr *errors.RPCError
	ok := stderrors.As(err, &rpcErr)
	require.True(t, ok)
	assert.Equal(t, codes.InvalidArguments, rpcErr.ErrorCode)
	assert.Contains(t, err.Error(), "request cannot be nil")
}

// TestListRevisions_InvalidTimeInterval 测试无效的时间间隔
func TestListRevisions_InvalidTimeInterval(t *testing.T) {
	ctx := createServiceTokenContext()
	db := setupTestDBForRevisions(t)

	testCases := []struct {
		name          string
		timeInterval  time.Duration
		expectedError string
	}{
		{
			name:          "零时间间隔",
			timeInterval:  0,
			expectedError: "time_interval must be greater than 0",
		},
		{
			name:          "负时间间隔",
			timeInterval:  -1 * time.Minute,
			expectedError: "time_interval must be greater than 0",
		},
		{
			name:          "超过30天",
			timeInterval:  31 * 24 * time.Hour,
			expectedError: "time_interval must be less than or equal to 30 days",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			req := &ListRevisionsRequest{
				ImportMethod: nil,
				States:       []types.RevisionState{types.RevisionStateAvailable},
				TimeInterval: tc.timeInterval,
			}

			response, err := ListRevisions(ctx, db, req)

			require.Error(t, err)
			assert.Nil(t, response)
			var rpcErr *errors.RPCError
			ok := stderrors.As(err, &rpcErr)
			require.True(t, ok)
			assert.Equal(t, codes.InvalidArguments, rpcErr.ErrorCode)
			assert.Contains(t, err.Error(), tc.expectedError)
		})
	}
}

// TestListRevisions_InvalidImportMethod 测试无效的导入方法
func TestListRevisions_InvalidImportMethod(t *testing.T) {
	ctx := createServiceTokenContext()
	db := setupTestDBForRevisions(t)

	invalidMethod := types.ImportMethodUnspecified
	req := &ListRevisionsRequest{
		ImportMethod: &invalidMethod,
		States:       []types.RevisionState{types.RevisionStateAvailable},
		TimeInterval: 10 * time.Minute,
	}

	response, err := ListRevisions(ctx, db, req)

	require.Error(t, err)
	assert.Nil(t, response)
	var rpcErr *errors.RPCError
	ok := stderrors.As(err, &rpcErr)
	require.True(t, ok)
	assert.Equal(t, codes.InvalidArguments, rpcErr.ErrorCode)
	assert.Contains(t, err.Error(), "invalid import_method")
}

// TestListRevisions_InvalidState 测试无效的状态
func TestListRevisions_InvalidState(t *testing.T) {
	ctx := createServiceTokenContext()
	db := setupTestDBForRevisions(t)

	// 使用一个无效的状态值（虽然类型系统会阻止，但测试边界情况）
	invalidState := types.RevisionState("INVALID_STATE")
	req := &ListRevisionsRequest{
		ImportMethod: nil,
		States:       []types.RevisionState{invalidState},
		TimeInterval: 10 * time.Minute,
	}

	response, err := ListRevisions(ctx, db, req)

	require.Error(t, err)
	assert.Nil(t, response)
	var rpcErr *errors.RPCError
	ok := stderrors.As(err, &rpcErr)
	require.True(t, ok)
	assert.Equal(t, codes.InvalidArguments, rpcErr.ErrorCode)
	assert.Contains(t, err.Error(), "invalid state")
}

// TestListRevisions_NoHeader 测试没有header的情况
func TestListRevisions_NoHeader(t *testing.T) {
	ctx := context.Background() // 没有header的context
	db := setupTestDBForRevisions(t)

	req := &ListRevisionsRequest{
		ImportMethod: nil,
		States:       []types.RevisionState{types.RevisionStateAvailable},
		TimeInterval: 10 * time.Minute,
	}

	response, err := ListRevisions(ctx, db, req)

	require.Error(t, err)
	assert.Nil(t, response)
	var rpcErr *errors.RPCError
	ok := stderrors.As(err, &rpcErr)
	require.True(t, ok)
	assert.Equal(t, codes.InvalidArguments, rpcErr.ErrorCode)
	assert.Contains(t, err.Error(), "failed to get header from context")
}

// TestListRevisions_NonServiceToken 测试非service token的情况
func TestListRevisions_NonServiceToken(t *testing.T) {
	ctx := createNonServiceTokenContext()
	db := setupTestDBForRevisions(t)

	req := &ListRevisionsRequest{
		ImportMethod: nil,
		States:       []types.RevisionState{types.RevisionStateAvailable},
		TimeInterval: 10 * time.Minute,
	}

	response, err := ListRevisions(ctx, db, req)

	require.Error(t, err)
	assert.Nil(t, response)
	var rpcErr *errors.RPCError
	ok := stderrors.As(err, &rpcErr)
	require.True(t, ok)
	assert.Equal(t, codes.PermissionDenied, rpcErr.ErrorCode)
	assert.Contains(t, err.Error(), "requires service token authentication")
}

// TestListRevisions_AllFilters 测试所有过滤条件组合
func TestListRevisions_AllFilters(t *testing.T) {
	ctx := createServiceTokenContext()
	db := setupTestDBForRevisions(t)

	modelID := types.NewUUID()
	insertTestModel(t, db, modelID, "test-model")

	now := time.Now()
	revisionID1 := types.NewUUID()
	revisionID2 := types.NewUUID()
	revisionID3 := types.NewUUID()

	// 创建符合所有条件的revision
	insertTestRevision(
		t,
		db,
		revisionID1,
		modelID,
		"v1.0",
		string(types.RevisionStateImporting),
		types.ImportMethodDownload,
		now.Add(-5*time.Minute),
	)

	// 不符合导入方法条件
	insertTestRevision(
		t,
		db,
		revisionID2,
		modelID,
		"v2.0",
		string(types.RevisionStateImporting),
		types.ImportMethodManualUpload,
		now.Add(-4*time.Minute),
	)

	// 不符合状态条件
	insertTestRevision(
		t,
		db,
		revisionID3,
		modelID,
		"v3.0",
		string(types.RevisionStateAvailable),
		types.ImportMethodDownload,
		now.Add(-3*time.Minute),
	)

	// 查询：DOWNLOAD方法，IMPORTING状态，过去10分钟
	importMethod := types.ImportMethodDownload
	req := &ListRevisionsRequest{
		ImportMethod: &importMethod,
		States:       []types.RevisionState{types.RevisionStateImporting},
		TimeInterval: 10 * time.Minute,
	}

	response, err := ListRevisions(ctx, db, req)

	require.NoError(t, err)
	require.NotNil(t, response)
	assert.Equal(t, 1, len(response.Revisions))
	assert.Equal(t, revisionID1.String(), response.Revisions[0].ID.String())
}

// TestListRevisions_OrderByCreatedAt 测试按创建时间倒序排列
func TestListRevisions_OrderByCreatedAt(t *testing.T) {
	ctx := createServiceTokenContext()
	db := setupTestDBForRevisions(t)

	modelID := types.NewUUID()
	insertTestModel(t, db, modelID, "test-model")

	now := time.Now()
	revisionID1 := types.NewUUID()
	revisionID2 := types.NewUUID()
	revisionID3 := types.NewUUID()

	// 创建不同时间的revision
	insertTestRevision(
		t,
		db,
		revisionID1,
		modelID,
		"v1.0",
		string(types.RevisionStateAvailable),
		types.ImportMethodDownload,
		now.Add(-5*time.Minute),
	)
	insertTestRevision(
		t,
		db,
		revisionID2,
		modelID,
		"v2.0",
		string(types.RevisionStateAvailable),
		types.ImportMethodDownload,
		now.Add(-3*time.Minute),
	)
	insertTestRevision(
		t,
		db,
		revisionID3,
		modelID,
		"v3.0",
		string(types.RevisionStateAvailable),
		types.ImportMethodDownload,
		now.Add(-1*time.Minute),
	)

	req := &ListRevisionsRequest{
		ImportMethod: nil,
		States:       []types.RevisionState{types.RevisionStateAvailable},
		TimeInterval: 10 * time.Minute,
	}

	response, err := ListRevisions(ctx, db, req)

	require.NoError(t, err)
	require.NotNil(t, response)
	assert.Equal(t, 3, len(response.Revisions))

	// 验证按创建时间倒序排列（最新的在前）
	assert.Equal(t, revisionID3.String(), response.Revisions[0].ID.String())
	assert.Equal(t, revisionID2.String(), response.Revisions[1].ID.String())
	assert.Equal(t, revisionID1.String(), response.Revisions[2].ID.String())

	// 验证时间顺序
	assert.True(t, response.Revisions[0].CreatedAt.After(response.Revisions[1].CreatedAt))
	assert.True(t, response.Revisions[1].CreatedAt.After(response.Revisions[2].CreatedAt))
}

// TestListRevisions_ResponseFields 测试响应字段完整性
func TestListRevisions_ResponseFields(t *testing.T) {
	ctx := createServiceTokenContext()
	db := setupTestDBForRevisions(t)

	modelID := types.NewUUID()
	insertTestModel(t, db, modelID, "test-model")

	now := time.Now()
	revisionID := types.NewUUID()
	insertTestRevision(
		t,
		db,
		revisionID,
		modelID,
		"v1.0",
		string(types.RevisionStateAvailable),
		types.ImportMethodDownload,
		now.Add(-5*time.Minute),
	)

	req := &ListRevisionsRequest{
		ImportMethod: nil,
		States:       []types.RevisionState{types.RevisionStateAvailable},
		TimeInterval: 10 * time.Minute,
	}

	response, err := ListRevisions(ctx, db, req)

	require.NoError(t, err)
	require.NotNil(t, response)
	require.Equal(t, 1, len(response.Revisions))

	rev := response.Revisions[0]
	assert.Equal(t, revisionID.String(), rev.ID.String())
	assert.Equal(t, string(types.RevisionStateAvailable), rev.State)
	assert.False(t, rev.CreatedAt.IsZero())
}
