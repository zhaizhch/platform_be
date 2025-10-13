// Package mapper provides comprehensive unit tests for model mapper functionality
// Tests cover data conversion between API layer and Domain layer for model entities
// Includes validation of error handling, edge cases, and data integrity
package mapper

import (
	"context"
	"testing"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/domain"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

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
				Usage:          types.UsageTextGeneration,
				Language:       types.LanguageEN,
				ClusterID:      stringPtr("550e8400-e29b-41d4-a716-446655440001"),
				OrganizationID: stringPtr("550e8400-e29b-41d4-a716-446655440002"),
				ProjectID:      stringPtr("550e8400-e29b-41d4-a716-446655440003"),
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
				ClusterID: stringPtr("invalid-uuid"),
			},
			wantErr: true,
			errMsg:  "invalid cluster ID format",
		},
		{
			name: "invalid organization ID format",
			apiModel: &api.Model{
				ID:             "550e8400-e29b-41d4-a716-446655440000",
				Name:           "test-model",
				OrganizationID: stringPtr("invalid-uuid"),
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
				Usage:            types.UsageTextGeneration,
				Language:         types.LanguageEN,
				CreatorID:        12345,
				CreatorName:      "Test Creator",
				ClusterID:        stringPtr("550e8400-e29b-41d4-a716-446655440001"),
				ClusterName:      "Test Cluster",
				OrganizationID:   stringPtr("550e8400-e29b-41d4-a716-446655440002"),
				OrganizationName: "Test Organization",
				ProjectID:        stringPtr("550e8400-e29b-41d4-a716-446655440003"),
				ProjectName:      "Test Project",
				OwnerID:          int64Ptr(67890),
				OwnerName:        "Test Owner",
				OwnerType:        types.OwnerTypeUser,
				CreatedAt:        time.Now(),
				UpdatedAt:        time.Now(),
			},
			wantErr: false,
		},
	}

	mapper := &ModelMapper{}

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
				assert.Equal(t, string(tt.apiModel.Usage), entity.Usage)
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
		Usage:          string(types.UsageTextGeneration),
		Language:       string(types.LanguageEN),
		ClusterID:      &uuid2,
		OrganizationID: &uuid3,
	}

	mapper := &ModelMapper{}
	apiModel, err := mapper.ToAPI(context.Background(), entity)
	require.NoError(t, err)

	// Verify successful conversion and field mapping
	require.NotNil(t, apiModel)
	assert.Equal(t, entity.ID.String(), apiModel.ID) // UUID to string conversion
	assert.Equal(t, entity.Name, apiModel.Name)
	assert.Equal(t, types.ModelType(entity.Type), apiModel.Type) // String to enum conversion
	assert.Equal(t, types.Usage(entity.Usage), apiModel.Usage)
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
					Usage:      types.UsageTextGeneration,
					Language:   types.LanguageEN,
					Frameworks: []string{"pytorch", "tensorflow"},
					Readme:     stringPtr("Test model readme"), // 现在是可选字段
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

	mapper := &ModelMapper{}
	header := &common.Header{
		User: &common.User{
			Id: 12345, // 设置用户ID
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
				assert.Equal(t, string(types.ModelStateImporting), entity.State)
			}
		})
	}
}

func TestModelMapper_UpdateRequestToEntity(t *testing.T) {
	existingEntity := &domain.ModelEntity{
		Name:        "old-name",
		Usage:       "old-usage",
		Builtin:     false,
		Recommended: false,
	}

	updateReq := &api.UpdateModelRequest{
		ModelInfo: &api.UpdateModelInfo{
			Name:  "new-name",
			Usage: "new-usage",
			// Builtin, Recommended 字段在 UpdateModelInfo 中不存在
			Description: stringPtr("new description"),
		},
	}

	mapper := &ModelMapper{}
	err := mapper.UpdateRequestToEntity(updateReq, existingEntity)

	// Verify incremental update was successful
	require.NoError(t, err)
	// Check that provided fields were updated
	assert.Equal(t, "new-name", existingEntity.Name)
	assert.Equal(t, "new-usage", existingEntity.Usage)
	assert.Equal(t, "new description", *existingEntity.Description)
	// Verify that fields not in update request remain unchanged
	assert.Equal(t, false, existingEntity.Builtin)
	assert.Equal(t, false, existingEntity.Recommended)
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

	mapper := &ModelMapper{}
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

	mapper := &ModelMapper{}
	apiModels, err := mapper.ToAPIList(context.Background(), entities)
	require.NoError(t, err)

	require.Len(t, apiModels, 2)
	assert.Equal(t, "model1", apiModels[0].Name)
	assert.Equal(t, "model2", apiModels[1].Name)
}

// stringPtr is a helper function that returns a pointer to the given string
// Used in tests to create optional string field values
func stringPtr(s string) *string {
	return &s
}

func int64Ptr(i int64) *int64 {
	return &i
}
