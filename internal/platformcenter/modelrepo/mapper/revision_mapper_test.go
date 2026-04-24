// Package mapper provides comprehensive unit tests for model revision mapper functionality
// Tests cover data conversion between API layer and Domain layer for model revision entities
// Includes validation of JSON serialization, error handling, and edge cases
package mapper

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/common/util"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/domain"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestRevisionMapper_ToEntity tests the conversion from API ModelRevision to Domain ModelRevisionEntity
// Validates UUID parsing, field mapping, and error handling for invalid UUID formats
func TestRevisionMapper_ToEntity(t *testing.T) {
	setupTestConfig(t)
	tests := []struct {
		name        string
		apiRevision *api.ModelRevision
		wantErr     bool
		errMsg      string
	}{
		{
			name: "valid revision conversion",
			apiRevision: &api.ModelRevision{
				ID:          "550e8400-e29b-41d4-a716-446655440000",
				ModelID:     "550e8400-e29b-41d4-a716-446655440001",
				Name:        "v1.0.0",
				Description: util.Ptr("Test revision"),
				State:       types.RevisionStateAvailable,
				SourceID:    "550e8400-e29b-41d4-a716-446655440002",
				CreatedAt:   time.Now(),
				UpdatedAt:   time.Now(),
			},
			wantErr: false,
		},
		{
			name: "invalid file_mount_path format",
			apiRevision: &api.ModelRevision{
				ID:            "550e8400-e29b-41d4-a716-446655440000",
				ModelID:       "550e8400-e29b-41d4-a716-446655440001",
				Name:          "v1.0.0",
				FileMountPath: "invalid-path",
			},
			wantErr: true,
			errMsg:  "failed to parse file_mount_path",
		},
		{
			name: "invalid saveas_storage_path format",
			apiRevision: &api.ModelRevision{
				ID:                "550e8400-e29b-41d4-a716-446655440000",
				ModelID:           "550e8400-e29b-41d4-a716-446655440001",
				Name:              "v1.0.0",
				SaveAsStoragePath: "invalid-path",
			},
			wantErr: true,
			errMsg:  "failed to parse saveas_storage_path",
		},
		{
			name: "invalid revision ID format",
			apiRevision: &api.ModelRevision{
				ID:      "invalid-uuid",
				ModelID: "550e8400-e29b-41d4-a716-446655440001",
				Name:    "v1.0.0",
			},
			wantErr: true,
			errMsg:  "invalid revision ID format",
		},
		{
			name: "invalid model ID format",
			apiRevision: &api.ModelRevision{
				ID:      "550e8400-e29b-41d4-a716-446655440000",
				ModelID: "invalid-uuid",
				Name:    "v1.0.0",
			},
			wantErr: true,
			errMsg:  "invalid model ID format",
		},
		{
			name: "invalid source ID format",
			apiRevision: &api.ModelRevision{
				ID:       "550e8400-e29b-41d4-a716-446655440000",
				ModelID:  "550e8400-e29b-41d4-a716-446655440001",
				Name:     "v1.0.0",
				SourceID: "invalid-uuid",
			},
			wantErr: true,
			errMsg:  "invalid source ID format",
		},
	}

	mapper := &RevisionMapper{}

	// Run test cases with different UUID validation scenarios
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			entity, err := mapper.ToEntity(tt.apiRevision)

			// Validate error cases for invalid UUIDs
			if tt.wantErr {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.errMsg)
				assert.Nil(t, entity)
			} else {
				// Validate successful conversion
				require.NoError(t, err)
				require.NotNil(t, entity)
				// Verify field mapping correctness
				assert.Equal(t, tt.apiRevision.Name, entity.Name)
				assert.Equal(t, tt.apiRevision.Description, entity.Description)
				assert.Equal(t, string(tt.apiRevision.State), entity.State)
			}
		})
	}
}

// TestRevisionMapper_ToAPI tests the conversion from Domain ModelRevisionEntity to API ModelRevision
// Verifies correct field mapping and UUID string conversion
func TestRevisionMapper_ToAPI(t *testing.T) {
	uuid1 := types.MustParseUUID("550e8400-e29b-41d4-a716-446655440000")
	uuid2 := types.MustParseUUID("550e8400-e29b-41d4-a716-446655440001")
	uuid3 := types.MustParseUUID("550e8400-e29b-41d4-a716-446655440002")

	entity := &domain.ModelRevisionEntity{
		BaseModel: types.BaseModel{
			ID:        uuid1,
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
		},
		ModelID:     uuid2,
		Name:        "v1.0.0",
		Description: util.Ptr("Test revision"),
		State:       string(types.RevisionStateAvailable),
		SourceID:    &uuid3,
	}

	mapper := &RevisionMapper{}
	apiRevision, err := mapper.ToAPI(context.Background(), entity)
	require.NoError(t, err)

	// Verify successful conversion and field mapping
	require.NotNil(t, apiRevision)
	assert.Equal(t, entity.ID.String(), apiRevision.ID)           // UUID to string conversion
	assert.Equal(t, entity.ModelID.String(), apiRevision.ModelID) // UUID to string conversion
	assert.Equal(t, entity.Name, apiRevision.Name)
	assert.Equal(t, entity.Description, apiRevision.Description)
	assert.Equal(t, api.RevisionState(entity.State), apiRevision.State) // String to enum conversion
	assert.Equal(t, entity.SourceID.String(), apiRevision.SourceID)     // UUID to string conversion
}

// TestRevisionMapper_CreateRequestToEntity tests the conversion from CreateModelRevisionRequest to ModelRevisionEntity
// Validates field mapping, default state setting, required field validation, and optional field handling
func TestRevisionMapper_CreateRequestToEntity(t *testing.T) {
	setupTestConfig(t)
	modelID := types.MustParseUUID("550e8400-e29b-41d4-a716-446655440000")

	tests := []struct {
		name    string
		req     *api.CreateModelRevisionRequest
		modelID types.UUID
		wantErr bool
		errMsg  string
	}{
		{
			name: "valid create request",
			req: &api.CreateModelRevisionRequest{
				Revision: &api.RevisionInfo{
					Name:              "v1.0.0",
					Description:       util.Ptr("Test revision"),
					ImportMethod:      types.ImportMethodDownload,
					Readme:            util.Ptr("Test readme"), // 现在是可选字段
					SaveAsStoragePath: "hostpath://" + types.GetSharefsRoot() + "/" + types.PlatformDevelopmentDir + "/existing-model",
					// FileMountPath 字段已删除，由服务端自动生成
					// SourceID 字段在 RevisionInfo 中不存在
				},
			},
			modelID: modelID,
			wantErr: false,
		},
		{
			name: "missing revision name",
			req: &api.CreateModelRevisionRequest{
				Revision: &api.RevisionInfo{
					Description: util.Ptr("Test revision"),
				},
			},
			modelID: modelID,
			wantErr: true,
			errMsg:  "revision name is required",
		},
		{
			name: "valid request without optional fields",
			req: &api.CreateModelRevisionRequest{
				Revision: &api.RevisionInfo{
					Name:         "v1.0.0",
					ImportMethod: types.ImportMethodDownload,
					// Readme 现在是可选字段，不设置
				},
			},
			modelID: modelID,
			wantErr: false,
		},
		{
			name: "request with file_mount_path should be ignored",
			req: &api.CreateModelRevisionRequest{
				Revision: &api.RevisionInfo{
					Name:                "v1.0.0",
					ImportMethod:        types.ImportMethodManualUpload,
					Readme:              util.Ptr("Test readme"),
					SaveAsStoragePath:   "hostpath://" + types.GetSharefsRoot() + "/" + types.PlatformDevelopmentDir + "/existing-model",
					UploadEstimatedSize: util.Ptr(int64(1000000)),
					UploadModelID:       util.Ptr("test/test-model"),
					// FileMountPath 字段已删除，即使提供也应该被忽略
				},
			},
			modelID: modelID,
			wantErr: false,
		},
		{
			name: "invalid saveas_storage_path format",
			req: &api.CreateModelRevisionRequest{
				Revision: &api.RevisionInfo{
					Name:              "v1.0.0",
					ImportMethod:      types.ImportMethodSaveAs,
					SaveAsStoragePath: "invalid-path",
				},
			},
			modelID: modelID,
			wantErr: true,
			errMsg:  "failed to parse saveas_storage_path",
		},
		{
			name:    "nil request",
			req:     nil,
			modelID: modelID,
			wantErr: true,
			errMsg:  "create revision request cannot be nil",
		},
	}

	mapper := &RevisionMapper{}

	// Test different create request scenarios including validation
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			entity, err := mapper.CreateRequestToEntity(tt.req, tt.modelID)

			// Validate test case based on expected outcome
			validateTestCase(t, tt, entity, err)
		})
	}
}

// validateTestCase 验证测试用例结果
// 将复杂的测试验证逻辑提取为独立函数，减少嵌套复杂度
func validateTestCase(t *testing.T, tt struct {
	name    string
	req     *api.CreateModelRevisionRequest
	modelID types.UUID
	wantErr bool
	errMsg  string
}, entity *domain.ModelRevisionEntity, err error,
) {
	if tt.wantErr {
		require.Error(t, err)
		assert.Contains(t, err.Error(), tt.errMsg)
		assert.Nil(t, entity)
		return
	}

	if tt.req == nil {
		// Handle nil request gracefully
		require.NoError(t, err)
		assert.Nil(t, entity)
		return
	}

	// Validate successful creation
	require.NoError(t, err)
	require.NotNil(t, entity)

	// Verify field mapping from request
	assert.Equal(t, tt.req.Revision.Name, entity.Name)
	assert.Equal(t, tt.req.Revision.Description, entity.Description)
	assert.Equal(t, tt.modelID, entity.ModelID)

	// Verify default state is set for new revisions
	// Initial state is CREATED, will be updated to ALLOCATED -> IMPORTING -> AVAILABLE during workflow
	assert.Equal(t, string(types.RevisionStateCreated), entity.State)
	assert.Equal(t, string(tt.req.Revision.ImportMethod), entity.ImportMethod)

	// Verify optional Readme field is handled correctly
	if tt.req.Revision.Readme != nil {
		assert.Equal(t, *tt.req.Revision.Readme, entity.Readme)
	} else {
		assert.Equal(t, "", entity.Readme) // 默认为空字符串
	}

	// Verify optional string fields are handled correctly
	// FileMountPath is now generated by the server, not provided by the client
	if tt.req.Revision.SaveAsStoragePath != "" {
		require.NotNil(t, entity.SaveAsStoragePath)
		// SaveAsStoragePath 应该被解析为相对路径（如 development/xxx）
		// 验证路径格式是否正确（应该以 development/ 开头）
		assert.True(t,
			strings.HasPrefix(*entity.SaveAsStoragePath, types.PlatformDevelopmentDir+"/") ||
				*entity.SaveAsStoragePath == types.PlatformDevelopmentDir,
			"SaveAsStoragePath should be a relative path starting with %s", types.PlatformDevelopmentDir,
		)
	}

	// Verify FileMountPath is not set from client input (should be nil or empty)
	// This ensures the field is generated by the server, not provided by the client
	if tt.name == "request with file_mount_path should be ignored" {
		// FileMountPath should not be set from client input
		assert.Nil(t, entity.FileMountPath, "FileMountPath should not be set from client input")
	}
}

// TestRevisionMapper_ToEntityList tests the batch conversion from API ModelRevision list to Domain ModelRevisionEntity list
// Validates list processing and maintains order consistency
func TestRevisionMapper_ToEntityList(t *testing.T) {
	apiRevisions := []*api.ModelRevision{
		{
			ID:      "550e8400-e29b-41d4-a716-446655440000",
			ModelID: "550e8400-e29b-41d4-a716-446655440001",
			Name:    "v1.0.0",
			State:   types.RevisionStateAvailable,
		},
		{
			ID:      "550e8400-e29b-41d4-a716-446655440002",
			ModelID: "550e8400-e29b-41d4-a716-446655440001",
			Name:    "v2.0.0",
			State:   types.RevisionStateAvailable,
		},
	}

	mapper := &RevisionMapper{}
	entities, err := mapper.ToEntityList(apiRevisions)

	require.NoError(t, err)
	require.Len(t, entities, 2)
	assert.Equal(t, "v1.0.0", entities[0].Name)
	assert.Equal(t, "v2.0.0", entities[1].Name)
}

// TestRevisionMapper_ToAPIList tests the batch conversion from Domain ModelRevisionEntity list to API ModelRevision list
// Verifies list processing and field mapping consistency
func TestRevisionMapper_ToAPIList(t *testing.T) {
	uuid1 := types.MustParseUUID("550e8400-e29b-41d4-a716-446655440000")
	uuid2 := types.MustParseUUID("550e8400-e29b-41d4-a716-446655440001")
	uuid3 := types.MustParseUUID("550e8400-e29b-41d4-a716-446655440002")

	entities := []*domain.ModelRevisionEntity{
		{
			BaseModel: types.BaseModel{ID: uuid1},
			ModelID:   uuid2,
			Name:      "v1.0.0",
			State:     string(types.RevisionStateAvailable),
		},
		{
			BaseModel: types.BaseModel{ID: uuid3},
			ModelID:   uuid2,
			Name:      "v2.0.0",
			State:     string(types.RevisionStateAvailable),
		},
	}

	mapper := &RevisionMapper{}
	apiRevisions, err := mapper.ToAPIList(context.Background(), entities)
	require.NoError(t, err)

	require.Len(t, apiRevisions, 2)
	assert.Equal(t, "v1.0.0", apiRevisions[0].Name)
	assert.Equal(t, "v2.0.0", apiRevisions[1].Name)
	assert.Equal(t, uuid2.String(), apiRevisions[0].ModelID)
	assert.Equal(t, uuid2.String(), apiRevisions[1].ModelID)
}

// TestRevisionMapper_JSONSerialization 已移除，因为Files字段已从API中删除
// Files字段现在由服务端管理，不再接受客户端输入

// TestRevisionMapper_ExtraInfoSerialization tests the JSON serialization and deserialization of ExtraInfo field
// Validates that nested maps and complex data structures are correctly handled
func TestRevisionMapper_ExtraInfoSerialization(t *testing.T) {
	// Test ExtraInfo JSON serialization/deserialization
	extraInfo := map[string]interface{}{
		"framework": "pytorch",
		"version":   "1.9.0",
		"metrics": map[string]float64{
			"accuracy": 0.95,
			"f1_score": 0.92,
		},
	}

	req := &api.CreateModelRevisionRequest{
		Revision: &api.RevisionInfo{
			Name:      "v1.0.0",
			ExtraInfo: extraInfo,
		},
	}

	mapper := &RevisionMapper{}
	modelID := types.MustParseUUID("550e8400-e29b-41d4-a716-446655440000")

	entity, err := mapper.CreateRequestToEntity(req, modelID)
	require.NoError(t, err)
	require.NotNil(t, entity)

	// Verify ExtraInfo JSON was serialized
	assert.NotEmpty(t, entity.ExtraInfo)

	// Convert back to API and verify ExtraInfo is deserialized correctly
	apiRevision, err := mapper.ToAPI(context.Background(), entity)
	require.NoError(t, err)
	require.NotNil(t, apiRevision)
	require.NotNil(t, apiRevision.ExtraInfo)
	assert.Equal(t, "pytorch", apiRevision.ExtraInfo["framework"])
	assert.Equal(t, "1.9.0", apiRevision.ExtraInfo["version"])

	// Check nested map
	metrics, ok := apiRevision.ExtraInfo["metrics"].(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, 0.95, metrics["accuracy"])
	assert.Equal(t, 0.92, metrics["f1_score"])
}

func TestRevisionMapper_CreateRequestToEntity_ConfSerialization(t *testing.T) {
	setupTestConfig(t)

	modelID := types.MustParseUUID("550e8400-e29b-41d4-a716-446655440000")
	req := &api.CreateModelRevisionRequest{
		Revision: &api.RevisionInfo{
			Name:         "v1.0.0",
			ImportMethod: types.ImportMethodShare,
			Conf: map[string]interface{}{
				"format": "hf",
				"nested": map[string]interface{}{
					"a": float64(1),
					"b": "x",
				},
				"arr": []interface{}{"x", float64(2)},
			},
		},
	}

	mapper := &RevisionMapper{}
	entity, err := mapper.CreateRequestToEntity(req, modelID)
	require.NoError(t, err)
	require.NotNil(t, entity)

	// entity.Conf should be a JSON object and include our fields.
	require.NotEmpty(t, entity.Conf)
	var got map[string]interface{}
	require.NoError(t, json.Unmarshal(entity.Conf, &got))
	assert.Equal(t, "hf", got["format"])
	require.NotNil(t, got["nested"])
	nested, ok := got["nested"].(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, float64(1), nested["a"])
	assert.Equal(t, "x", nested["b"])
}

// TestRevisionMapper_EdgeCases tests various edge cases and boundary conditions
// Includes nil inputs, empty objects, and empty lists to ensure robust error handling
func TestRevisionMapper_EdgeCases(t *testing.T) {
	mapper := &RevisionMapper{}

	// Test nil input
	entity, err := mapper.ToEntity(nil)
	assert.NoError(t, err)
	assert.Nil(t, entity)

	// Test empty API revision
	apiRevision := &api.ModelRevision{}
	entity, err = mapper.ToEntity(apiRevision)
	assert.NoError(t, err) // Empty revision is valid, just has empty fields
	assert.NotNil(t, entity)

	// Test nil entity
	apiRevision, err = mapper.ToAPI(context.Background(), nil)
	assert.NoError(t, err)
	assert.Nil(t, apiRevision)

	// Test empty entity list
	entities, err := mapper.ToEntityList([]*api.ModelRevision{})
	assert.NoError(t, err)
	assert.Empty(t, entities)

	// Test empty API list
	apiRevisions, err := mapper.ToAPIList(context.Background(), []*domain.ModelRevisionEntity{})
	assert.NoError(t, err)
	assert.Empty(t, apiRevisions)

	// Test nil API list
	apiRevisions, err = mapper.ToAPIList(context.Background(), nil)
	assert.NoError(t, err)
	assert.Empty(t, apiRevisions)
}

// stringPtr and int64Ptr helper functions are defined in model_test.go
