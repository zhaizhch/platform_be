// Package mapper provides comprehensive unit tests for model mapper functionality
// Tests cover data conversion between API layer and Domain layer for model entities
// Includes validation of error handling, edge cases, and data integrity
package mapper

import (
	"context"
	"testing"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/common/util"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/domain"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestModelMapper_ToEntity_CVSchemaVersionDefault(t *testing.T) {
	ctx := context.Background()
	mapper := NewModelMapper()

	apiModel := &api.Model{
		ID:       "550e8400-e29b-41d4-a716-446655440000",
		Name:     "cv-model",
		Type:     types.ModelTypeImageClassification,
		Language: types.LanguageEN,
		Specs:    &api.ModelSpecs{
			// SchemaVersion 留空，期望 CV 默认补齐为 1.0
		},
	}

	entity, err := mapper.ToEntity(apiModel)
	require.NoError(t, err)
	require.NotNil(t, entity)

	// 通过 JSONB 结构读取 schema_version
	require.Equal(t, types.DefaultSchemaVersionForCVSpecs(), entity.Specs.SchemaVersion)

	// 再走一次 ToAPI，确保读出一致
	apiOut, err := mapper.ToAPI(ctx, entity)
	require.NoError(t, err)
	require.NotNil(t, apiOut)
	require.NotNil(t, apiOut.Specs)
	require.Equal(t, types.DefaultSchemaVersionForCVSpecs(), apiOut.Specs.SchemaVersion)
}

// TestModelMapper_ToEntity tests the conversion from API Model to Domain ModelEntity
// Validates UUID parsing, field mapping, and error handling for invalid inputs
func TestModelMapper_ToEntity(t *testing.T) {
	tests := []struct {
		name     string
		apiModel *api.Model
		wantErr  bool
		errMsg   string
	}{
		{
			name: "valid model conversion",
			apiModel: &api.Model{
				ID:             "550e8400-e29b-41d4-a716-446655440000",
				Name:           "test-model",
				Type:           types.ModelTypeLLM,
				Usages:         []api.Usage{types.UsageTextGeneration},
				Language:       types.LanguageEN,
				ClusterID:      util.Ptr("550e8400-e29b-41d4-a716-446655440001"),
				OrganizationID: util.Ptr("550e8400-e29b-41d4-a716-446655440002"),
				ProjectID:      util.Ptr("550e8400-e29b-41d4-a716-446655440003"),
				CreatedAt:      time.Now(),
				UpdatedAt:      time.Now(),
			},
			wantErr: false,
		},
		{
			name: "invalid model ID format",
			apiModel: &api.Model{
				ID:   "invalid-uuid",
				Name: "test-model",
			},
			wantErr: true,
			errMsg:  "invalid model ID format",
		},
		{
			name: "invalid cluster ID format",
			apiModel: &api.Model{
				ID:        "550e8400-e29b-41d4-a716-446655440000",
				Name:      "test-model",
				ClusterID: util.Ptr("invalid-uuid"),
			},
			wantErr: true,
			errMsg:  "invalid cluster ID format",
		},
		{
			name: "invalid organization ID format",
			apiModel: &api.Model{
				ID:             "550e8400-e29b-41d4-a716-446655440000",
				Name:           "test-model",
				OrganizationID: util.Ptr("invalid-uuid"),
			},
			wantErr: true,
			errMsg:  "invalid organization ID format",
		},
		{
			name: "model with name fields",
			apiModel: &api.Model{
				ID:               "550e8400-e29b-41d4-a716-446655440000",
				Name:             "test-model",
				Type:             types.ModelTypeLLM,
				Usages:           []api.Usage{types.UsageTextGeneration},
				Language:         types.LanguageEN,
				CreatorID:        12345,
				CreatorName:      "Test Creator",
				ClusterID:        util.Ptr("550e8400-e29b-41d4-a716-446655440001"),
				ClusterName:      "Test Cluster",
				OrganizationID:   util.Ptr("550e8400-e29b-41d4-a716-446655440002"),
				OrganizationName: "Test Organization",
				ProjectID:        util.Ptr("550e8400-e29b-41d4-a716-446655440003"),
				ProjectName:      "Test Project",
				OwnerID:          util.Ptr(int64(67890)),
				OwnerName:        "Test Owner",
				OwnerType:        types.OwnerTypeUser,
				CreatedAt:        time.Now(),
				UpdatedAt:        time.Now(),
			},
			wantErr: false,
		},
	}

	mapper := NewModelMapper()

	// Run test cases with different input scenarios
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			entity, err := mapper.ToEntity(tt.apiModel)

			// Validate error cases
			if tt.wantErr {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.errMsg)
				assert.Nil(t, entity)
			} else {
				// Validate successful conversion
				require.NoError(t, err)
				require.NotNil(t, entity)
				// Verify field mapping correctness
				assert.Equal(t, tt.apiModel.Name, entity.Name)
				assert.Equal(t, string(tt.apiModel.Type), entity.Type)
				wantUsages := make([]string, 0, len(tt.apiModel.Usages))
				for _, u := range tt.apiModel.Usages {
					wantUsages = append(wantUsages, string(u))
				}
				assert.Equal(t, wantUsages, []string(entity.Usages))
				assert.Equal(t, string(tt.apiModel.Language), entity.Language)

				// Verify basic field mapping (name fields are handled at API layer, not domain layer)
				// Name fields like CreatorName, OrganizationName, etc. are populated by the business layer
				// and are not stored in the domain entity
			}
		})
	}
}

// TestModelMapper_ToAPI tests the conversion from Domain ModelEntity to API Model
// Verifies correct field mapping and UUID string conversion
func TestModelMapper_ToAPI(t *testing.T) {
	uuid1 := types.MustParseUUID("550e8400-e29b-41d4-a716-446655440000")
	uuid2 := types.MustParseUUID("550e8400-e29b-41d4-a716-446655440001")
	uuid3 := types.MustParseUUID("550e8400-e29b-41d4-a716-446655440002")

	entity := &domain.ModelEntity{
		BaseModel: types.BaseModel{
			ID:        uuid1,
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
		},
		Name:           "test-model",
		Type:           string(types.ModelTypeLLM),
		Usages:         domain.UsagesJSONB{string(types.UsageTextGeneration)},
		Language:       string(types.LanguageEN),
		ClusterID:      &uuid2,
		OrganizationID: &uuid3,
	}

	mapper := NewModelMapper()
	apiModel, err := mapper.ToAPI(context.Background(), entity)
	require.NoError(t, err)

	// Verify successful conversion and field mapping
	require.NotNil(t, apiModel)
	assert.Equal(t, entity.ID.String(), apiModel.ID) // UUID to string conversion
	assert.Equal(t, entity.Name, apiModel.Name)
	assert.Equal(t, types.ModelType(entity.Type), apiModel.Type) // String to enum conversion
	assert.Equal(t, []api.Usage{types.UsageTextGeneration}, apiModel.Usages)
	assert.Equal(t, types.Language(entity.Language), apiModel.Language)       // String to enum conversion
	assert.Equal(t, entity.ClusterID.String(), *apiModel.ClusterID)           // UUID to string conversion
	assert.Equal(t, entity.OrganizationID.String(), *apiModel.OrganizationID) // Optional UUID field
}

// TestModelMapper_CreateRequestToEntity tests the conversion from CreateModelRequest to ModelEntity
// Validates field mapping, default state setting, and error handling for invalid UUIDs
func TestModelMapper_CreateRequestToEntity(t *testing.T) {
	tests := []struct {
		name    string
		req     *api.CreateModelRequest
		wantErr bool
		errMsg  string
	}{
		{
			name: "valid create request",
			req: &api.CreateModelRequest{
				ModelInfo: &api.ModelInfo{
					Name:       "test-model",
					Type:       types.ModelTypeLLM,
					Usages:     []api.Usage{types.UsageTextGeneration},
					Language:   types.LanguageEN,
					Frameworks: []string{"pytorch", "tensorflow"},
					Readme:     util.Ptr("Test model readme"), // 现在是可选字段
				},
			},
			wantErr: false,
		},
		{
			name:    "nil request",
			req:     nil,
			wantErr: true,
			errMsg:  "create model request cannot be nil",
		},
		{
			name: "nil model info",
			req: &api.CreateModelRequest{
				ModelInfo: nil,
			},
			wantErr: true,
			errMsg:  "model info cannot be nil",
		},
	}

	mapper := NewModelMapper()
	header := &common.Header{
		User: &common.User{
			Id: 12345, // 设置用户ID
		},
		Context: &common.Context{
			OrganizationId: "550e8400-e29b-41d4-a716-446655440002", // 设置组织ID
			ProjectId:      "550e8400-e29b-41d4-a716-446655440003", // 设置项目ID
		},
	}

	// Test different create request scenarios
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			entity, err := mapper.CreateRequestToEntity(tt.req, header)

			// Validate error cases
			if tt.wantErr {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.errMsg)
				assert.Nil(t, entity)
			} else {
				// Validate successful creation
				require.NoError(t, err)
				require.NotNil(t, entity)
				// Verify field mapping from request
				assert.Equal(t, tt.req.ModelInfo.Name, entity.Name)
				assert.Equal(t, string(tt.req.ModelInfo.Type), entity.Type)
				// Verify default state is set for new models
				// Newly created models default to CREATED state, will be updated based on revision states
				assert.Equal(t, string(types.ModelStateCreated), entity.State)
			}
		})
	}
}

func TestModelMapper_UpdateRequestToEntity(t *testing.T) {
	existingEntity := &domain.ModelEntity{
		Name:           "old-name",
		Usages:         domain.UsagesJSONB{"old-usage"},
		Builtin:        false,
		RecommendScore: 0,
	}

	updateReq := &api.UpdateModelRequest{
		ModelInfo: &api.UpdateModelInfo{
			Name:   "new-name",
			Usages: []api.Usage{"new-usage"},
			// Builtin, Recommended 字段在 UpdateModelInfo 中不存在
			Description: util.Ptr("new description"),
		},
	}

	mapper := NewModelMapper()
	err := mapper.UpdateRequestToEntity(updateReq, existingEntity)

	// Verify incremental update was successful
	require.NoError(t, err)
	// Check that provided fields were updated
	assert.Equal(t, "new-name", existingEntity.Name)
	assert.Equal(t, domain.UsagesJSONB{"new-usage"}, existingEntity.Usages)
	assert.Equal(t, "new description", *existingEntity.Description)
	// Verify that fields not in update request remain unchanged
	assert.Equal(t, false, existingEntity.Builtin)
	assert.Equal(t, int32(0), existingEntity.RecommendScore)
}

// TestModelMapper_ToEntityList tests the batch conversion from API Model list to Domain ModelEntity list
// Validates list processing and maintains order consistency
func TestModelMapper_ToEntityList(t *testing.T) {
	apiModels := []*api.Model{
		{
			ID:   "550e8400-e29b-41d4-a716-446655440000",
			Name: "model1",
			Type: types.ModelTypeLLM,
		},
		{
			ID:   "550e8400-e29b-41d4-a716-446655440001",
			Name: "model2",
			Type: types.ModelTypeMLLM,
		},
	}

	mapper := NewModelMapper()
	entities, err := mapper.ToEntityList(apiModels)

	require.NoError(t, err)
	require.Len(t, entities, 2)
	assert.Equal(t, "model1", entities[0].Name)
	assert.Equal(t, "model2", entities[1].Name)
}

// TestModelMapper_ToAPIList tests the batch conversion from Domain ModelEntity list to API Model list
// Verifies list processing and field mapping consistency
func TestModelMapper_ToAPIList(t *testing.T) {
	uuid1 := types.MustParseUUID("550e8400-e29b-41d4-a716-446655440000")
	uuid2 := types.MustParseUUID("550e8400-e29b-41d4-a716-446655440001")

	entities := []*domain.ModelEntity{
		{
			BaseModel: types.BaseModel{ID: uuid1},
			Name:      "model1",
			Type:      string(types.ModelTypeLLM),
		},
		{
			BaseModel: types.BaseModel{ID: uuid2},
			Name:      "model2",
			Type:      string(types.ModelTypeMLLM),
		},
	}

	mapper := NewModelMapper()
	apiModels, err := mapper.ToAPIList(context.Background(), entities)
	require.NoError(t, err)

	require.Len(t, apiModels, 2)
	assert.Equal(t, "model1", apiModels[0].Name)
	assert.Equal(t, "model2", apiModels[1].Name)
}

// TestModelMapper_ConvertSpecsJSON tests the conversion of specs JSON data
// Validates that different types of model specifications are correctly parsed
func TestModelMapper_ConvertSpecsJSON(t *testing.T) {
	tests := []struct {
		name           string
		specsJSON      string
		expectedType   string
		expectedFields map[string]interface{}
	}{
		{
			name:         "LLM model specs",
			specsJSON:    `{"max_context_length": 32768, "model_family": "Qwen", "support_thinking": true}`,
			expectedType: "LLM",
			expectedFields: map[string]interface{}{
				"max_context_length": float64(32768),
				"model_family":       "Qwen",
				"support_thinking":   true,
			},
		},
		{
			name:         "MLLM model specs (using LLM parameters)",
			specsJSON:    `{"max_context_length": 16384, "model_family": "GPT-4V", "support_thinking": true}`,
			expectedType: "LLM",
			expectedFields: map[string]interface{}{
				"max_context_length": float64(16384),
				"model_family":       "GPT-4V",
				"support_thinking":   true,
			},
		},
		{
			name:         "Embedding model specs",
			specsJSON:    `{"embedding_dimensions": 1024, "embedding_tokens": 8192}`,
			expectedType: "Embedding",
			expectedFields: map[string]interface{}{
				"embedding_dimensions": float64(1024),
				"embedding_tokens":     float64(8192),
			},
		},
		{
			name:           "Image model specs - 不再支持OtherSpecs",
			specsJSON:      `{"ImageModel": "ViT", "MaxImageSize": 224, "PatchSize": 16}`,
			expectedType:   "None",
			expectedFields: nil,
		},
		{
			name:           "Audio model specs - 不再支持OtherSpecs",
			specsJSON:      `{"AudioModel": "Whisper", "MaxAudioLength": 30, "SupportedLanguages": 99}`,
			expectedType:   "None",
			expectedFields: nil,
		},
		{
			name:           "Custom model specs - 不再支持OtherSpecs",
			specsJSON:      `{"CustomField1": "value1", "CustomField2": 123, "CustomField3": true}`,
			expectedType:   "None",
			expectedFields: nil,
		},
		{
			name:           "Empty specs - 不再支持OtherSpecs",
			specsJSON:      `{}`,
			expectedType:   "None",
			expectedFields: nil,
		},
	}

	mapper := NewModelMapper()
	ctx := context.Background()

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// 使用 Scan 方法初始化 SpecsJSONB（模拟数据库读取）
			var specs domain.SpecsJSONB
			err := specs.Scan([]byte(tt.specsJSON))
			require.NoError(t, err)

			// Create a test entity with specs (已通过 Scan 解析)
			entity := &domain.ModelEntity{
				BaseModel: types.BaseModel{
					ID:        types.MustParseUUID("550e8400-e29b-41d4-a716-446655440000"),
					CreatedAt: time.Now(),
					UpdatedAt: time.Now(),
				},
				Name:  "test-model",
				Type:  string(types.ModelTypeLLM),
				Specs: specs,
			}

			// Test the ToAPI function (现在直接使用已解析的 Specs)
			apiModel, err := mapper.ToAPI(ctx, entity)
			require.NoError(t, err)
			require.NotNil(t, apiModel)

			// Verify specs were parsed correctly
			if tt.expectedType == "None" {
				// 空 specs 或零值 specs，apiModel.Specs 应该为 nil
				if apiModel.Specs == nil {
					return // 测试通过
				}
				// 如果 specs 不为 nil，检查是否为零值
				if apiModel.Specs.MaxContextLength == 0 &&
					apiModel.Specs.ModelFamily == "" &&
					!apiModel.Specs.SupportThinking &&
					apiModel.Specs.EmbeddingDimensions == 0 &&
					apiModel.Specs.EmbeddingTokens == 0 {
					return // 测试通过
				}
			}
			require.NotNil(t, apiModel.Specs)

			switch tt.expectedType {
			case "LLM":
				require.NotNil(t, apiModel.Specs)
				assert.Equal(
					t,
					int32(tt.expectedFields["max_context_length"].(float64)),
					apiModel.Specs.MaxContextLength,
				)
				assert.Equal(t, tt.expectedFields["model_family"], apiModel.Specs.ModelFamily)
				assert.Equal(t, tt.expectedFields["support_thinking"], apiModel.Specs.SupportThinking)
				// 验证Embedding字段为空
				assert.Equal(t, int32(0), apiModel.Specs.EmbeddingDimensions)
				assert.Equal(t, int32(0), apiModel.Specs.EmbeddingTokens)

			case "Embedding":
				require.NotNil(t, apiModel.Specs)
				assert.Equal(
					t,
					int32(tt.expectedFields["embedding_dimensions"].(float64)),
					apiModel.Specs.EmbeddingDimensions,
				)
				assert.Equal(
					t,
					int32(tt.expectedFields["embedding_tokens"].(float64)),
					apiModel.Specs.EmbeddingTokens,
				)
				// 验证LLM字段为空
				assert.Equal(t, int32(0), apiModel.Specs.MaxContextLength)
				assert.Equal(t, "", apiModel.Specs.ModelFamily)
				assert.Equal(t, false, apiModel.Specs.SupportThinking)

			case "None":
				// 不再支持OtherSpecs，所有字段都应该为空值
				assert.Equal(t, int32(0), apiModel.Specs.MaxContextLength)
				assert.Equal(t, "", apiModel.Specs.ModelFamily)
				assert.Equal(t, false, apiModel.Specs.SupportThinking)
				assert.Equal(t, int32(0), apiModel.Specs.EmbeddingDimensions)
				assert.Equal(t, int32(0), apiModel.Specs.EmbeddingTokens)
			}
		})
	}
}

// TestModelMapper_ConvertSpecsJSON_Empty tests the handling of empty specs
func TestModelMapper_ConvertSpecsJSON_Empty(t *testing.T) {
	mapper := NewModelMapper()
	ctx := context.Background()

	// 测试 Scanner 处理空 specs
	var specs domain.SpecsJSONB
	err := specs.Scan([]byte{})
	require.NoError(t, err)

	// Test with empty specs (已通过 Scanner 解析)
	entity := &domain.ModelEntity{
		BaseModel: types.BaseModel{
			ID:        types.MustParseUUID("550e8400-e29b-41d4-a716-446655440000"),
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
		},
		Name:  "test-model",
		Type:  string(types.ModelTypeLLM),
		Specs: specs,
	}

	apiModel, err := mapper.ToAPI(ctx, entity)
	require.NoError(t, err)

	// Should not set specs when empty (IsZero 返回 true)
	assert.Nil(t, apiModel.Specs)
}

// TestModelMapper_ConvertSpecsJSON_InvalidJSON tests the handling of invalid JSON
func TestModelMapper_ConvertSpecsJSON_InvalidJSON(t *testing.T) {
	// 测试 Scanner 处理无效 JSON
	var specs domain.SpecsJSONB
	err := specs.Scan([]byte(`{"invalid": json}`))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid character")
}
