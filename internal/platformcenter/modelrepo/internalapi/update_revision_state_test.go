package internalapi

import (
	"context"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/domain"

	_ "github.com/ncruces/go-sqlite3/embed"

	sqlite "github.com/ncruces/go-sqlite3/gormlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// setupTestDB 创建测试用的内存数据库和表结构
// 使用 AutoMigrate 自动创建表，确保 GORM 正确处理 UUID 类型
func setupTestDB(t *testing.T) *gorm.DB {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)

	// 启用 SQLite 外键约束
	err = db.Exec("PRAGMA foreign_keys = ON").Error
	require.NoError(t, err)

	// 使用 AutoMigrate 自动创建表结构，GORM 会正确处理 UUID 类型
	err = db.AutoMigrate(&domain.ModelEntity{}, &domain.RecommendationEntity{}, &domain.ModelRevisionEntity{})
	require.NoError(t, err)

	return db
}

// TestUpdateRevisionState_NilRequest 测试 nil 请求
func TestUpdateRevisionState_NilRequest(t *testing.T) {
	ctx := context.Background()
	db := setupTestDB(t)

	response, err := UpdateRevisionState(ctx, db, nil)

	require.Error(t, err)
	assert.Nil(t, response)
	assert.Contains(t, err.Error(), "request cannot be nil")
}

// TestUpdateRevisionState_EmptyRevisionID 测试空的 revision ID
func TestUpdateRevisionState_EmptyRevisionID(t *testing.T) {
	ctx := context.Background()
	db := setupTestDB(t)

	req := &UpdateRevisionStateRequest{
		RevisionID: types.UUID{},
		State:      types.RevisionStateAvailable,
	}

	response, err := UpdateRevisionState(ctx, db, req)

	require.Error(t, err)
	assert.Nil(t, response)
	assert.Contains(t, err.Error(), "revision_id cannot be empty")
}

// TestUpdateRevisionState_InvalidState 测试无效的状态
func TestUpdateRevisionState_InvalidState(t *testing.T) {
	ctx := context.Background()
	db := setupTestDB(t)

	revisionID := types.NewUUID()
	req := &UpdateRevisionStateRequest{
		RevisionID: revisionID,
		State:      types.RevisionState("INVALID_STATE"),
	}

	response, err := UpdateRevisionState(ctx, db, req)

	require.Error(t, err)
	assert.Nil(t, response)
	assert.Contains(t, err.Error(), "invalid revision state")
}

// TestUpdateRevisionState_RevisionNotFound 测试 revision 不存在
func TestUpdateRevisionState_RevisionNotFound(t *testing.T) {
	ctx := context.Background()
	db := setupTestDB(t)

	revisionID := types.NewUUID()
	req := &UpdateRevisionStateRequest{
		RevisionID: revisionID,
		State:      types.RevisionStateAvailable,
	}

	response, err := UpdateRevisionState(ctx, db, req)

	require.Error(t, err)
	assert.Nil(t, response)
	assert.Contains(t, err.Error(), "revision not found")
}

// TestUpdateRevisionState_Success 测试成功更新状态
func TestUpdateRevisionState_Success(t *testing.T) {
	ctx := context.Background()
	db := setupTestDB(t)

	// 插入测试数据
	modelID := types.NewUUID()
	revisionID := types.NewUUID()

	// 先创建模型
	model := &domain.ModelEntity{
		BaseModel: types.BaseModel{ID: modelID},
		Name:      "test-model",
		Category:  string(types.ModelCategoryNLP),
		Type:      "LLM",
		Usages:    domain.UsagesJSONB{string(types.UsageTextGeneration)},
		Language:  "EN",
		CreatorID: 0,
		OwnerType: 1,
		State:     "IMPORTING",
		Readme:    "",
	}
	err := db.Create(model).Error
	require.NoError(t, err)

	// 创建版本
	revision := &domain.ModelRevisionEntity{
		BaseModel:    types.BaseModel{ID: revisionID},
		ModelID:      modelID,
		Name:         "v1",
		State:        "IMPORTING",
		ImportMethod: "DOWNLOAD",
		Readme:       "",
		Files:        []byte("{}"),
		TotalSize:    0,
		ExtraInfo:    []byte("{}"),
	}
	err = db.Create(revision).Error
	require.NoError(t, err)

	// 验证数据已插入（使用 UUID 类型查询，与 GORM 存储格式一致）
	var checkRevision domain.ModelRevisionEntity
	err = db.Where("id = ?", revisionID).First(&checkRevision).Error
	require.NoError(t, err, "Revision should be inserted: revisionID=%s", revisionID.String())
	assert.Equal(t, revisionID, checkRevision.ID)
	assert.Equal(t, "IMPORTING", checkRevision.State)

	// 准备请求 - 对于非工单方式（DOWNLOAD），IMPORTING 应该直接转换到 AVAILABLE
	req := &UpdateRevisionStateRequest{
		RevisionID: revisionID,
		State:      types.RevisionStateAvailable,
	}

	// 执行更新
	response, err := UpdateRevisionState(ctx, db, req)

	// 验证结果
	require.NoError(t, err)
	require.NotNil(t, response)
	assert.Equal(t, revisionID, response.RevisionID)
	assert.Equal(t, modelID, response.ModelID)
	assert.Equal(t, types.RevisionStateImporting, response.OldState)
	assert.Equal(t, types.RevisionStateAvailable, response.NewState)

	// 验证数据库中的状态已更新（使用 UUID 类型查询）
	var revisionEntity domain.ModelRevisionEntity
	err = db.Where("id = ?", revisionID).First(&revisionEntity).Error
	require.NoError(t, err)
	assert.Equal(t, "AVAILABLE", revisionEntity.State)
}

// TestUpdateRevisionState_SameState 测试状态相同（跳过更新）
func TestUpdateRevisionState_SameState(t *testing.T) {
	ctx := context.Background()
	db := setupTestDB(t)

	// 插入测试数据
	modelID := types.NewUUID()
	revisionID := types.NewUUID()

	model := &domain.ModelEntity{
		BaseModel: types.BaseModel{ID: modelID},
		Name:      "test-model",
		Category:  string(types.ModelCategoryNLP),
		Type:      "LLM",
		Usages:    domain.UsagesJSONB{string(types.UsageTextGeneration)},
		Language:  "EN",
		CreatorID: 0,
		OwnerType: 1,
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
		TotalSize:    0,
		ExtraInfo:    []byte("{}"),
	}
	err = db.Create(revision).Error
	require.NoError(t, err)

	// 准备请求（状态相同）
	req := &UpdateRevisionStateRequest{
		RevisionID: revisionID,
		State:      types.RevisionStateAvailable,
	}

	// 执行更新
	response, err := UpdateRevisionState(ctx, db, req)

	// 验证结果
	require.NoError(t, err)
	require.NotNil(t, response)
	assert.Equal(t, revisionID, response.RevisionID)
	assert.Equal(t, modelID, response.ModelID)
	assert.Equal(t, types.RevisionStateAvailable, response.OldState)
	assert.Equal(t, types.RevisionStateAvailable, response.NewState)
}

// TestUpdateRevisionState_InvalidStateTransition 测试无效的状态转换
func TestUpdateRevisionState_InvalidStateTransition(t *testing.T) {
	ctx := context.Background()
	db := setupTestDB(t)

	// 插入测试数据 - CREATED 状态不能直接转换到 AVAILABLE
	modelID := types.NewUUID()
	revisionID := types.NewUUID()

	model := &domain.ModelEntity{
		BaseModel: types.BaseModel{ID: modelID},
		Name:      "test-model",
		Category:  string(types.ModelCategoryNLP),
		Type:      "LLM",
		Usages:    domain.UsagesJSONB{string(types.UsageTextGeneration)},
		Language:  "EN",
		CreatorID: 0,
		OwnerType: 1,
		State:     "CREATED",
		Readme:    "",
	}
	err := db.Create(model).Error
	require.NoError(t, err)

	revision := &domain.ModelRevisionEntity{
		BaseModel:    types.BaseModel{ID: revisionID},
		ModelID:      modelID,
		Name:         "v1",
		State:        "CREATED",
		ImportMethod: "DOWNLOAD",
		Readme:       "",
		Files:        []byte("{}"),
		TotalSize:    0,
		ExtraInfo:    []byte("{}"),
	}
	err = db.Create(revision).Error
	require.NoError(t, err)

	// 准备请求 - 尝试从 CREATED 直接转换到 AVAILABLE（不合法）
	req := &UpdateRevisionStateRequest{
		RevisionID: revisionID,
		State:      types.RevisionStateAvailable,
	}

	// 执行更新
	response, err := UpdateRevisionState(ctx, db, req)

	// 验证结果
	require.Error(t, err)
	assert.Nil(t, response)
	assert.Contains(t, err.Error(), "invalid state transition")
}

// TestUpdateRevisionState_ValidStateTransition 测试有效的状态转换
func TestUpdateRevisionState_ValidStateTransition(t *testing.T) {
	ctx := context.Background()

	testCases := []struct {
		name      string
		oldState  types.RevisionState
		newState  types.RevisionState
		shouldErr bool
	}{
		{
			name:      "IMPORTING -> IMPORT_COMMITTING",
			oldState:  types.RevisionStateImporting,
			newState:  types.RevisionStateImportCommitting,
			shouldErr: false,
		},
		{
			name:      "IMPORTING -> IMPORTED (Invalid, removed for non-ticket methods)",
			oldState:  types.RevisionStateImporting,
			newState:  types.RevisionStateImported,
			shouldErr: true,
		},
		{
			name:      "IMPORTED -> AVAILABLE",
			oldState:  types.RevisionStateImported,
			newState:  types.RevisionStateAvailable,
			shouldErr: false,
		},
		{
			name:      "ALLOCATED -> AVAILABLE (Share Model Scenario)",
			oldState:  types.RevisionStateAllocated,
			newState:  types.RevisionStateAvailable,
			shouldErr: false,
		},
		{
			name:      "ALLOCATED -> IMPORTING",
			oldState:  types.RevisionStateAllocated,
			newState:  types.RevisionStateImporting,
			shouldErr: false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// 为每个测试用例创建新的数据库实例
			testDB := setupTestDB(t)

			// 插入测试数据
			modelID := types.NewUUID()
			revisionID := types.NewUUID()

			model := &domain.ModelEntity{
				BaseModel: types.BaseModel{ID: modelID},
				Name:      "test-model",
				Category:  string(types.ModelCategoryNLP),
				Type:      "LLM",
				Usages:    domain.UsagesJSONB{string(types.UsageTextGeneration)},
				Language:  "EN",
				CreatorID: 0,
				OwnerType: 1,
				State:     string(tc.oldState),
				Readme:    "",
			}
			err := testDB.Create(model).Error
			require.NoError(t, err)

			revision := &domain.ModelRevisionEntity{
				BaseModel:    types.BaseModel{ID: revisionID},
				ModelID:      modelID,
				Name:         "v1",
				State:        string(tc.oldState),
				ImportMethod: "DOWNLOAD",
				Readme:       "",
				Files:        []byte("{}"),
				TotalSize:    0,
				ExtraInfo:    []byte("{}"),
			}
			err = testDB.Create(revision).Error
			require.NoError(t, err)

			// 准备请求
			req := &UpdateRevisionStateRequest{
				RevisionID: revisionID,
				State:      tc.newState,
			}

			// 执行更新
			response, err := UpdateRevisionState(ctx, testDB, req)

			if tc.shouldErr {
				require.Error(t, err, "Expected error for %s", tc.name)
				assert.Nil(t, response)
			} else {
				require.NoError(t, err, "Unexpected error for %s: %v", tc.name, err)
				require.NotNil(t, response)
				assert.Equal(t, tc.oldState, response.OldState)
				assert.Equal(t, tc.newState, response.NewState)

				// 验证数据库中的状态已更新（使用 UUID 类型查询）
				var revisionEntity domain.ModelRevisionEntity
				err = testDB.Where("id = ?", revisionID).First(&revisionEntity).Error
				require.NoError(t, err)
				assert.Equal(t, string(tc.newState), revisionEntity.State)
			}
		})
	}
}

// TestUpdateRevisionState_ErrorDetails 测试错误信息包含详细信息
func TestUpdateRevisionState_ErrorDetails(t *testing.T) {
	ctx := context.Background()
	db := setupTestDB(t)

	// 插入测试数据
	modelID := types.NewUUID()
	revisionID := types.NewUUID()

	model := &domain.ModelEntity{
		BaseModel: types.BaseModel{ID: modelID},
		Name:      "test-model",
		Category:  string(types.ModelCategoryNLP),
		Type:      "LLM",
		Usages:    domain.UsagesJSONB{string(types.UsageTextGeneration)},
		Language:  "EN",
		CreatorID: 0,
		OwnerType: 1,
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
		TotalSize:    0,
		ExtraInfo:    []byte("{}"),
	}
	err = db.Create(revision).Error
	require.NoError(t, err)

	// 准备请求 - 尝试无效转换（AVAILABLE 不能转换到 CREATED）
	req := &UpdateRevisionStateRequest{
		RevisionID: revisionID,
		State:      types.RevisionStateCreated,
	}

	// 执行更新
	response, err := UpdateRevisionState(ctx, db, req)

	// 验证结果
	require.Error(t, err)
	assert.Nil(t, response)

	// 验证错误信息包含详细信息（允许的转换列表）
	assert.Contains(t, err.Error(), "invalid state transition")
	assert.Contains(t, err.Error(), "AVAILABLE")
	assert.Contains(t, err.Error(), "CREATED")
	// 错误信息应该包含允许的转换列表
	assert.Contains(t, err.Error(), "allowed transitions")
}

// TestUpdateRevisionState_AllocatedToAvailable 测试 ALLOCATED -> AVAILABLE 转换（分享模型场景）
func TestUpdateRevisionState_AllocatedToAvailable(t *testing.T) {
	ctx := context.Background()
	db := setupTestDB(t)

	// 插入测试数据 - ALLOCATED 状态
	modelID := types.NewUUID()
	revisionID := types.NewUUID()

	model := &domain.ModelEntity{
		BaseModel: types.BaseModel{ID: modelID},
		Name:      "test-model",
		Category:  string(types.ModelCategoryNLP),
		Type:      "LLM",
		Usages:    domain.UsagesJSONB{string(types.UsageTextGeneration)},
		Language:  "EN",
		CreatorID: 0,
		OwnerType: 1,
		State:     "ALLOCATED",
		Readme:    "",
	}
	err := db.Create(model).Error
	require.NoError(t, err)

	revision := &domain.ModelRevisionEntity{
		BaseModel:    types.BaseModel{ID: revisionID},
		ModelID:      modelID,
		Name:         "v1",
		State:        "ALLOCATED",
		ImportMethod: "SHARE", // 分享模型场景
		Readme:       "",
		Files:        []byte("{}"),
		TotalSize:    0,
		ExtraInfo:    []byte("{}"),
	}
	err = db.Create(revision).Error
	require.NoError(t, err)

	// 验证初始状态
	var checkRevision domain.ModelRevisionEntity
	err = db.Where("id = ?", revisionID).First(&checkRevision).Error
	require.NoError(t, err)
	assert.Equal(t, "ALLOCATED", checkRevision.State)

	// 准备请求 - 从 ALLOCATED 转换到 AVAILABLE（分享模型场景）
	req := &UpdateRevisionStateRequest{
		RevisionID: revisionID,
		State:      types.RevisionStateAvailable,
	}

	// 执行更新
	response, err := UpdateRevisionState(ctx, db, req)

	// 验证结果 - 应该成功
	require.NoError(t, err, "ALLOCATED -> AVAILABLE transition should succeed for share model scenario")
	require.NotNil(t, response)
	assert.Equal(t, revisionID, response.RevisionID)
	assert.Equal(t, modelID, response.ModelID)
	assert.Equal(t, types.RevisionStateAllocated, response.OldState)
	assert.Equal(t, types.RevisionStateAvailable, response.NewState)

	// 验证数据库中的状态已更新
	var revisionEntity domain.ModelRevisionEntity
	err = db.Where("id = ?", revisionID).First(&revisionEntity).Error
	require.NoError(t, err)
	assert.Equal(t, "AVAILABLE", revisionEntity.State,
		"Revision state should be updated to AVAILABLE after share model completion")
}

// TestUpdateRevisionState_TransactionRollback 测试事务回滚
func TestUpdateRevisionState_TransactionRollback(t *testing.T) {
	ctx := context.Background()
	db := setupTestDB(t)

	// 插入测试数据
	modelID := types.NewUUID()
	revisionID := types.NewUUID()

	model := &domain.ModelEntity{
		BaseModel: types.BaseModel{ID: modelID},
		Name:      "test-model",
		Category:  string(types.ModelCategoryNLP),
		Type:      "LLM",
		Usages:    domain.UsagesJSONB{string(types.UsageTextGeneration)},
		Language:  "EN",
		CreatorID: 0,
		OwnerType: 1,
		State:     "IMPORTING",
		Readme:    "",
	}
	err := db.Create(model).Error
	require.NoError(t, err)

	revision := &domain.ModelRevisionEntity{
		BaseModel:    types.BaseModel{ID: revisionID},
		ModelID:      modelID,
		Name:         "v1",
		State:        "IMPORTING",
		ImportMethod: "DOWNLOAD",
		Readme:       "",
		Files:        []byte("{}"),
		TotalSize:    0,
		ExtraInfo:    []byte("{}"),
	}
	err = db.Create(revision).Error
	require.NoError(t, err)

	// 准备请求 - 使用无效的状态转换来触发错误
	req := &UpdateRevisionStateRequest{
		RevisionID: revisionID,
		State:      types.RevisionStateCreated, // 从 IMPORTING 不能转换回 CREATED
	}

	// 执行更新
	response, err := UpdateRevisionState(ctx, db, req)

	// 验证结果 - 应该失败
	require.Error(t, err)
	assert.Nil(t, response)

	// 验证数据库中的状态未改变（事务已回滚，使用 UUID 类型查询）
	var revisionEntity domain.ModelRevisionEntity
	err = db.Where("id = ?", revisionID).First(&revisionEntity).Error
	require.NoError(t, err)
	assert.Equal(t, "IMPORTING", revisionEntity.State, "State should not be changed after transaction rollback")
}
