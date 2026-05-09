package internalapi

import (
	"context"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/domain"

	_ "github.com/ncruces/go-sqlite3/embed"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// insertTestModelForDetails 插入测试模型数据（用于详情查询测试）
func insertTestModelForDetails(t *testing.T, db *gorm.DB, modelID types.UUID, name, state string) {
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
		State:       state,
		Readme:      "Test model readme",
		Description: stringPtr("Test model description"),
		Frameworks:  domain.FrameworksJSONB{"pytorch", "tensorflow"},
		Tags:        domain.TagsJSONB{"test", "llm"},
		Specs: domain.SpecsJSONB{
			MaxContextLength: 4096,
		},
		ExtraInfo: domain.ExtraInfoJSONB{
			"version": "1.0",
		},
	}
	err := db.Create(model).Error
	require.NoError(t, err, "Failed to insert model: modelID=%s", modelID.String())
}

// insertTestRevisionForDetails 插入测试版本数据（用于详情查询测试）
func insertTestRevisionForDetails(t *testing.T, db *gorm.DB, revisionID, modelID types.UUID, name, state string) {
	revision := &domain.ModelRevisionEntity{
		BaseModel: types.BaseModel{
			ID: revisionID,
		},
		ModelID:      modelID,
		Name:         name,
		State:        state,
		ImportMethod: "DOWNLOAD",
		Readme:       "Test revision readme",
		Description:  stringPtr("Test revision description"),
		Files:        []byte(`{"file1": "path/to/file1"}`),
		TotalSize:    1024 * 1024, // 1MB
		ExtraInfo:    []byte(`{"source": "huggingface"}`),
	}
	err := db.Create(revision).Error
	require.NoError(
		t,
		err,
		"Failed to insert revision: revisionID=%s, modelID=%s",
		revisionID.String(),
		modelID.String(),
	)

	// 验证数据已插入
	var count int64
	err = db.Model(&domain.ModelRevisionEntity{}).Where("id = ?", revisionID).Count(&count).Error
	require.NoError(t, err, "Failed to count revisions")
	require.Equal(t, int64(1), count, "Revision should be inserted: revisionID=%s", revisionID.String())
}

// stringPtr 返回字符串指针的辅助函数
func stringPtr(s string) *string {
	return &s
}

// TestGetModelRevisionDetails_Success 测试成功获取模型及版本详情（核心正向逻辑）
func TestGetModelRevisionDetails_Success(t *testing.T) {
	ctx := context.Background()
	db := setupTestDB(t)

	// 插入测试数据
	modelID := types.NewUUID()
	revisionID := types.NewUUID()
	insertTestModelForDetails(t, db, modelID, "test-model", "AVAILABLE")
	insertTestRevisionForDetails(t, db, revisionID, modelID, "v1.0", "AVAILABLE")

	// 准备请求
	req := &GetModelRevisionDetailsRequest{
		ModelID:    modelID,
		RevisionID: revisionID,
	}

	// 执行查询
	response, err := GetModelRevisionDetails(ctx, db, req)

	// 验证结果
	require.NoError(t, err)
	require.NotNil(t, response)
	require.NotNil(t, response.Model)
	require.NotNil(t, response.Revision)

	// 验证模型信息
	assert.Equal(t, modelID.String(), response.Model.ID)
	assert.Equal(t, "test-model", response.Model.Name)
	assert.Equal(t, "LLM", string(response.Model.Type))
	require.NotEmpty(t, response.Model.Usages)
	assert.Equal(t, string(types.UsageTextGeneration), string(response.Model.Usages[0]))
	assert.Equal(t, "EN", string(response.Model.Language))
	assert.Equal(t, int64(1), response.Model.CreatorID)
	assert.Equal(t, "AVAILABLE", string(response.Model.State))
	assert.Equal(t, "Test model readme", response.Model.Readme)
	assert.Equal(t, "Test model description", response.Model.Description)

	// 验证版本信息
	assert.Equal(t, revisionID.String(), response.Revision.ID)
	assert.Equal(t, "v1.0", response.Revision.Name)
	assert.Equal(t, modelID.String(), response.Revision.ModelID)
	assert.Equal(t, "AVAILABLE", string(response.Revision.State))
	assert.Equal(t, "DOWNLOAD", string(response.Revision.ImportMethod))
	assert.Equal(t, "Test revision readme", response.Revision.Readme)
	assert.Equal(t, int64(1024*1024), response.Revision.TotalSize)
	assert.NotNil(t, response.Revision.Description)
	if response.Revision.Description != nil {
		assert.Equal(t, "Test revision description", *response.Revision.Description)
	}
}

// TestGetModelRevisionDetails_CompleteData 测试完整数据场景（包含所有字段）
func TestGetModelRevisionDetails_CompleteData(t *testing.T) {
	ctx := context.Background()
	db := setupTestDB(t)

	// 插入完整的测试数据
	modelID := types.NewUUID()
	revisionID := types.NewUUID()

	// 创建包含所有字段的模型
	model := &domain.ModelEntity{
		BaseModel:      types.BaseModel{ID: modelID},
		Name:           "complete-model",
		Category:       string(types.ModelCategoryNLP),
		Type:           string(types.ModelTypeEmbedding),
		Usages:         domain.UsagesJSONB{string(types.UsageFeatureExtraction)},
		Language:       "CN_EN",
		CreatorID:      100,
		OwnerID:        intPtr(200),
		OwnerType:      2,
		Builtin:        true,
		RecommendScore: 100,
		State:          "AVAILABLE",
		Readme:         "Complete model readme",
		Description:    stringPtr("Complete model description"),
		Frameworks:     domain.FrameworksJSONB{"pytorch", "tensorflow", "onnx"},
		Tags:           domain.TagsJSONB{"embedding", "multilingual"},
		Specs: domain.SpecsJSONB{
			EmbeddingDimensions: 768,
			EmbeddingTokens:     512,
		},
		ExtraInfo: domain.ExtraInfoJSONB{
			"license": "apache-2.0",
			"author":  "test",
		},
	}
	err := db.Create(model).Error
	require.NoError(t, err)

	// 创建包含所有字段的版本（不设置 FileMountPath，避免需要配置文件）
	revision := &domain.ModelRevisionEntity{
		BaseModel:    types.BaseModel{ID: revisionID},
		ModelID:      modelID,
		Name:         "v2.0",
		State:        "ALLOCATED",
		ImportMethod: "MANUAL_UPLOAD",
		Readme:       "Complete revision readme",
		Description:  stringPtr("Complete revision description"),
		Files:        []byte(`{"config.json": "path/to/config", "model.bin": "path/to/model"}`),
		TotalSize:    2 * 1024 * 1024, // 2MB
		ExtraInfo:    []byte(`{"uploaded_by": "user123", "checksum": "abc123"}`),
		// 不设置 FileMountPath，避免 mapper 需要配置文件
	}
	err = db.Create(revision).Error
	require.NoError(t, err)

	// 准备请求
	req := &GetModelRevisionDetailsRequest{
		ModelID:    modelID,
		RevisionID: revisionID,
	}

	// 执行查询
	response, err := GetModelRevisionDetails(ctx, db, req)

	// 验证结果
	require.NoError(t, err)
	require.NotNil(t, response)
	require.NotNil(t, response.Model)
	require.NotNil(t, response.Revision)

	// 验证模型完整信息
	assert.Equal(t, modelID.String(), response.Model.ID)
	assert.Equal(t, "complete-model", response.Model.Name)
	assert.Equal(t, string(types.ModelTypeEmbedding), string(response.Model.Type))
	require.NotEmpty(t, response.Model.Usages)
	assert.Equal(t, string(types.UsageFeatureExtraction), string(response.Model.Usages[0]))
	assert.Equal(t, "CN_EN", string(response.Model.Language))
	assert.Equal(t, int64(100), response.Model.CreatorID)
	assert.NotNil(t, response.Model.OwnerID)
	if response.Model.OwnerID != nil {
		assert.Equal(t, int64(200), *response.Model.OwnerID)
	}
	assert.True(t, response.Model.Builtin)
	assert.True(t, response.Model.Recommended)
	assert.Equal(t, "AVAILABLE", string(response.Model.State))

	// 验证版本完整信息
	assert.Equal(t, revisionID.String(), response.Revision.ID)
	assert.Equal(t, "v2.0", response.Revision.Name)
	assert.Equal(t, "ALLOCATED", string(response.Revision.State))
	assert.Equal(t, "MANUAL_UPLOAD", string(response.Revision.ImportMethod))
	assert.Equal(t, int64(2*1024*1024), response.Revision.TotalSize)
	// FileMountPath 可能为空（如果未设置），不进行验证
}

// TestGetModelRevisionDetails_NilRequest 测试 nil 请求
func TestGetModelRevisionDetails_NilRequest(t *testing.T) {
	ctx := context.Background()
	db := setupTestDB(t)

	response, err := GetModelRevisionDetails(ctx, db, nil)

	require.Error(t, err)
	assert.Nil(t, response)
	assert.Contains(t, err.Error(), "request cannot be nil")
}

// TestGetModelRevisionDetails_EmptyModelID 测试空的 model_id
func TestGetModelRevisionDetails_EmptyModelID(t *testing.T) {
	ctx := context.Background()
	db := setupTestDB(t)

	req := &GetModelRevisionDetailsRequest{
		ModelID:    types.UUID{},
		RevisionID: types.NewUUID(),
	}

	response, err := GetModelRevisionDetails(ctx, db, req)

	require.Error(t, err)
	assert.Nil(t, response)
	assert.Contains(t, err.Error(), "model_id cannot be empty")
}

// TestGetModelRevisionDetails_EmptyRevisionID 测试空的 revision_id
func TestGetModelRevisionDetails_EmptyRevisionID(t *testing.T) {
	ctx := context.Background()
	db := setupTestDB(t)

	req := &GetModelRevisionDetailsRequest{
		ModelID:    types.NewUUID(),
		RevisionID: types.UUID{},
	}

	response, err := GetModelRevisionDetails(ctx, db, req)

	require.Error(t, err)
	assert.Nil(t, response)
	assert.Contains(t, err.Error(), "revision_id cannot be empty")
}

// TestGetModelRevisionDetails_RevisionNotFound 测试版本不存在
func TestGetModelRevisionDetails_RevisionNotFound(t *testing.T) {
	ctx := context.Background()
	db := setupTestDB(t)

	modelID := types.NewUUID()
	revisionID := types.NewUUID()
	insertTestModelForDetails(t, db, modelID, "test-model", "AVAILABLE")
	// 不插入版本数据

	req := &GetModelRevisionDetailsRequest{
		ModelID:    modelID,
		RevisionID: revisionID,
	}

	response, err := GetModelRevisionDetails(ctx, db, req)

	require.Error(t, err)
	assert.Nil(t, response)
	assert.Contains(t, err.Error(), "revision not found")
	assert.Contains(t, err.Error(), revisionID.String())
}

// TestGetModelRevisionDetails_ModelNotFound 测试模型不存在
// 注意：由于外键约束，版本必须关联到存在的模型
// 这个测试场景是：版本存在，但关联的模型被删除（软删除）或不存在
// 实际场景：版本存在，但请求的模型ID与版本关联的模型ID不同
func TestGetModelRevisionDetails_ModelNotFound(t *testing.T) {
	ctx := context.Background()
	db := setupTestDB(t)

	requestedModelID := types.NewUUID()
	actualModelID := types.NewUUID()
	revisionID := types.NewUUID()

	// 插入实际模型和版本
	insertTestModelForDetails(t, db, actualModelID, "actual-model", "AVAILABLE")
	insertTestRevisionForDetails(t, db, revisionID, actualModelID, "v1", "AVAILABLE")

	// 请求查询不存在的模型ID
	req := &GetModelRevisionDetailsRequest{
		ModelID:    requestedModelID,
		RevisionID: revisionID,
	}

	response, err := GetModelRevisionDetails(ctx, db, req)

	require.Error(t, err)
	assert.Nil(t, response)
	// 应该先检查版本是否属于指定的模型，如果不属于会提前返回错误
	assert.Contains(t, err.Error(), "does not belong to model")
	assert.Contains(t, err.Error(), requestedModelID.String())
	assert.Contains(t, err.Error(), actualModelID.String())
}

// TestGetModelRevisionDetails_RevisionNotBelongToModel 测试版本不属于指定的模型
func TestGetModelRevisionDetails_RevisionNotBelongToModel(t *testing.T) {
	ctx := context.Background()
	db := setupTestDB(t)

	modelID1 := types.NewUUID()
	modelID2 := types.NewUUID()
	revisionID := types.NewUUID()

	// 插入两个模型
	insertTestModelForDetails(t, db, modelID1, "model-1", "AVAILABLE")
	insertTestModelForDetails(t, db, modelID2, "model-2", "AVAILABLE")

	// 插入版本，但关联到 modelID2
	insertTestRevisionForDetails(t, db, revisionID, modelID2, "v1", "AVAILABLE")

	// 请求查询 modelID1 的版本（但版本实际属于 modelID2）
	req := &GetModelRevisionDetailsRequest{
		ModelID:    modelID1,
		RevisionID: revisionID,
	}

	response, err := GetModelRevisionDetails(ctx, db, req)

	require.Error(t, err)
	assert.Nil(t, response)
	assert.Contains(t, err.Error(), "does not belong to model")
	assert.Contains(t, err.Error(), revisionID.String())
	assert.Contains(t, err.Error(), modelID1.String())
	assert.Contains(t, err.Error(), modelID2.String())
}

// TestGetModelRevisionDetails_ModelIDMismatch 测试模型ID不匹配（双重验证场景）
func TestGetModelRevisionDetails_ModelIDMismatch(t *testing.T) {
	ctx := context.Background()
	db := setupTestDB(t)

	requestedModelID := types.NewUUID()
	actualModelID := types.NewUUID()
	revisionID := types.NewUUID()

	// 插入实际模型
	insertTestModelForDetails(t, db, actualModelID, "actual-model", "AVAILABLE")
	// 插入版本，关联到实际模型
	insertTestRevisionForDetails(t, db, revisionID, actualModelID, "v1", "AVAILABLE")

	// 请求查询不同的模型ID（虽然版本验证会先失败，但测试双重验证逻辑）
	req := &GetModelRevisionDetailsRequest{
		ModelID:    requestedModelID,
		RevisionID: revisionID,
	}

	response, err := GetModelRevisionDetails(ctx, db, req)

	require.Error(t, err)
	assert.Nil(t, response)
	// 应该先被版本验证拦截，返回"does not belong to model"错误
	assert.Contains(t, err.Error(), "does not belong to model")
}

// TestGetModelRevisionDetails_DifferentStates 测试不同状态的模型和版本
func TestGetModelRevisionDetails_DifferentStates(t *testing.T) {
	ctx := context.Background()

	testCases := []struct {
		name          string
		modelState    string
		revisionState string
	}{
		{
			name:          "IMPORTING状态",
			modelState:    "IMPORTING",
			revisionState: "IMPORTING",
		},
		{
			name:          "AVAILABLE状态",
			modelState:    "AVAILABLE",
			revisionState: "AVAILABLE",
		},
		{
			name:          "ALLOCATED状态",
			modelState:    "ALLOCATED",
			revisionState: "ALLOCATED",
		},
		{
			name:          "IMPORTED状态",
			modelState:    "IMPORTED",
			revisionState: "IMPORTED",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			testDB := setupTestDB(t)

			modelID := types.NewUUID()
			revisionID := types.NewUUID()

			insertTestModelForDetails(t, testDB, modelID, "test-model", tc.modelState)
			insertTestRevisionForDetails(t, testDB, revisionID, modelID, "v1", tc.revisionState)

			req := &GetModelRevisionDetailsRequest{
				ModelID:    modelID,
				RevisionID: revisionID,
			}

			response, err := GetModelRevisionDetails(ctx, testDB, req)

			require.NoError(t, err, "Unexpected error for %s", tc.name)
			require.NotNil(t, response)
			require.NotNil(t, response.Model)
			require.NotNil(t, response.Revision)

			assert.Equal(t, tc.modelState, string(response.Model.State))
			assert.Equal(t, tc.revisionState, string(response.Revision.State))
		})
	}
}

// TestGetModelRevisionDetails_MultipleRevisions 测试同一模型有多个版本的情况
func TestGetModelRevisionDetails_MultipleRevisions(t *testing.T) {
	ctx := context.Background()
	db := setupTestDB(t)

	modelID := types.NewUUID()
	revisionID1 := types.NewUUID()
	revisionID2 := types.NewUUID()

	// 插入模型和多个版本
	insertTestModelForDetails(t, db, modelID, "test-model", "AVAILABLE")
	insertTestRevisionForDetails(t, db, revisionID1, modelID, "v1.0", "AVAILABLE")
	insertTestRevisionForDetails(t, db, revisionID2, modelID, "v2.0", "ALLOCATED")

	// 查询第一个版本
	req1 := &GetModelRevisionDetailsRequest{
		ModelID:    modelID,
		RevisionID: revisionID1,
	}

	response1, err1 := GetModelRevisionDetails(ctx, db, req1)
	require.NoError(t, err1)
	require.NotNil(t, response1)
	assert.Equal(t, revisionID1.String(), response1.Revision.ID)
	assert.Equal(t, "v1.0", response1.Revision.Name)

	// 查询第二个版本
	req2 := &GetModelRevisionDetailsRequest{
		ModelID:    modelID,
		RevisionID: revisionID2,
	}

	response2, err2 := GetModelRevisionDetails(ctx, db, req2)
	require.NoError(t, err2)
	require.NotNil(t, response2)
	assert.Equal(t, revisionID2.String(), response2.Revision.ID)
	assert.Equal(t, "v2.0", response2.Revision.Name)
	assert.Equal(t, "ALLOCATED", string(response2.Revision.State))
}

// intPtr 返回整数指针的辅助函数
func intPtr(i int64) *int64 {
	return &i
}
