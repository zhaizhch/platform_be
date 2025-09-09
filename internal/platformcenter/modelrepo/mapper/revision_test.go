// Package mapper provides comprehensive unit tests for model revision mapper functionality
// Tests cover data conversion between API layer and Domain layer for model revision entities
// Includes validation of JSON serialization, error handling, and edge cases
package mapper

import (
	"testing"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/domain"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestRevisionMapper_ToEntity tests the conversion from API ModelRevision to Domain ModelRevisionEntity
// Validates UUID parsing, field mapping, and error handling for invalid UUID formats
func TestRevisionMapper_ToEntity(t *testing.T) {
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
				Description: stringPtr("Test revision"),
				State:       types.RevisionStateAvailable,
				SourceID:    "550e8400-e29b-41d4-a716-446655440002",
				CreatedAt:   time.Now(),
				UpdatedAt:   time.Now(),
			},
			wantErr: false,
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
		ModelID:     &uuid2,
		Name:        "v1.0.0",
		Description: stringPtr("Test revision"),
		State:       string(types.RevisionStateAvailable),
		SourceID:    &uuid3,
	}

	mapper := &RevisionMapper{}
	apiRevision, err := mapper.ToAPI(entity)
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
					Description:       stringPtr("Test revision"),
					ImportMethod:      types.ImportMethodDownload,
					Readme:            "Test readme",
					FileMountPath:     "/data/models",
					SaveAsStoragePath: "/storage/models",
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
					Description: stringPtr("Test revision"),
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
					Readme:       "Test readme",
				},
			},
			modelID: modelID,
			wantErr: false,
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

			// Validate error cases for required fields
			if tt.wantErr {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.errMsg)
				assert.Nil(t, entity)
			} else if tt.req == nil {
				// Handle nil request gracefully
				require.NoError(t, err)
				assert.Nil(t, entity)
			} else {
				// Validate successful creation
				require.NoError(t, err)
				require.NotNil(t, entity)
				// Verify field mapping from request
				assert.Equal(t, tt.req.Revision.Name, entity.Name)
				assert.Equal(t, tt.req.Revision.Description, entity.Description)
				assert.Equal(t, &tt.modelID, entity.ModelID)
				// Verify default state is set for new revisions
				assert.Equal(t, string(types.RevisionStateImporting), entity.State)
				assert.Equal(t, string(tt.req.Revision.ImportMethod), entity.ImportMethod)
				assert.Equal(t, tt.req.Revision.Readme, entity.Readme)

				// Verify optional string fields are handled correctly
				if tt.req.Revision.FileMountPath != "" {
					require.NotNil(t, entity.FileMountPath)
					assert.Equal(t, tt.req.Revision.FileMountPath, *entity.FileMountPath)
				}

				if tt.req.Revision.SaveAsStoragePath != "" {
					require.NotNil(t, entity.SaveAsStoragePath)
					assert.Equal(t, tt.req.Revision.SaveAsStoragePath, *entity.SaveAsStoragePath)
				}
			}
		})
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
			ModelID:   &uuid2,
			Name:      "v1.0.0",
			State:     string(types.RevisionStateAvailable),
		},
		{
			BaseModel: types.BaseModel{ID: uuid3},
			ModelID:   &uuid2,
			Name:      "v2.0.0",
			State:     string(types.RevisionStateAvailable),
		},
	}

	mapper := &RevisionMapper{}
	apiRevisions, err := mapper.ToAPIList(entities)
	require.NoError(t, err)

	require.Len(t, apiRevisions, 2)
	assert.Equal(t, "v1.0.0", apiRevisions[0].Name)
	assert.Equal(t, "v2.0.0", apiRevisions[1].Name)
	assert.Equal(t, uuid2.String(), apiRevisions[0].ModelID)
	assert.Equal(t, uuid2.String(), apiRevisions[1].ModelID)
}

// TestRevisionMapper_JSONSerialization tests the JSON serialization and deserialization of Files field
// Validates that complex objects are correctly converted to/from JSON byte arrays
func TestRevisionMapper_JSONSerialization(t *testing.T) {
	// Create test data with nested map structure for Files field
	files := map[string]interface{}{
		"model.bin": map[string]interface{}{
			"name": "model.bin",
			"size": 1024,
			"path": "/models/model.bin",
		},
		"config.json": map[string]interface{}{
			"name": "config.json",
			"size": 256,
			"path": "/models/config.json",
		},
	}

	req := &api.CreateModelRevisionRequest{
		Revision: &api.RevisionInfo{
			Name:  "v1.0.0",
			Files: files,
		},
	}

	mapper := &RevisionMapper{}
	modelID := types.MustParseUUID("550e8400-e29b-41d4-a716-446655440000")

	entity, err := mapper.CreateRequestToEntity(req, modelID)
	require.NoError(t, err)
	require.NotNil(t, entity)

	// Verify Files were serialized to JSON bytes
	assert.NotEmpty(t, entity.Files)

	// Test round-trip conversion: Entity -> API -> verify deserialization
	apiRevision, err := mapper.ToAPI(entity)
	require.NoError(t, err)
	require.NotNil(t, apiRevision)
	require.NotNil(t, apiRevision.Files)
	assert.Len(t, apiRevision.Files, 2)

	// Verify model.bin file was correctly deserialized
	modelBin, ok := apiRevision.Files["model.bin"].(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, "model.bin", modelBin["name"])
	assert.Equal(t, float64(1024), modelBin["size"]) // JSON numbers become float64

	// Verify config.json file was correctly deserialized
	configJSON, ok := apiRevision.Files["config.json"].(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, "config.json", configJSON["name"])
	assert.Equal(t, float64(256), configJSON["size"]) // JSON numbers become float64
}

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
	apiRevision, err := mapper.ToAPI(entity)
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
	apiRevision, err = mapper.ToAPI(nil)
	assert.NoError(t, err)
	assert.Nil(t, apiRevision)

	// Test empty entity list
	entities, err := mapper.ToEntityList([]*api.ModelRevision{})
	assert.NoError(t, err)
	assert.Empty(t, entities)

	// Test empty API list
	apiRevisions, err := mapper.ToAPIList([]*domain.ModelRevisionEntity{})
	assert.NoError(t, err)
	assert.Empty(t, apiRevisions)
}

// stringPtr helper function is defined in model_test.go
