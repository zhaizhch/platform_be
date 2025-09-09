// Package mapper provides data conversion functionality between API layer and Domain layer in model repository
// Main responsibilities:
// - Bidirectional conversion between API layer objects and Domain layer entities
// - Conversion from request objects to entities
// - Batch conversion of list data
// - JSON serialization/deserialization handling
// - UUID field parsing and conversion
package mapper

import (
	"encoding/json"
	"fmt"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/domain"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
)

// ModelMapper is responsible for model-related data conversion
// Provides bidirectional conversion functionality between API layer Model and Domain layer ModelEntity
type ModelMapper struct{}

// NewModelMapper creates a new model mapper instance
// Returns:
//   - *ModelMapper: new model mapper instance
func NewModelMapper() *ModelMapper {
	return &ModelMapper{}
}

// ToEntity converts API layer Model to Domain layer ModelEntity
// Parameters:
//   - apiModel: API layer Model object, can be nil
//
// Returns:
//   - *domain.ModelEntity: converted Domain layer ModelEntity object
//   - error: errors during conversion, mainly UUID parsing errors
func (m *ModelMapper) ToEntity(apiModel *api.Model) (*domain.ModelEntity, error) {
	if apiModel == nil {
		return nil, nil
	}

	entity := &domain.ModelEntity{
		Name:        apiModel.Name,
		Type:        string(apiModel.Type),
		Usage:       apiModel.Usage,
		Language:    string(apiModel.Language),
		CreatorID:   apiModel.CreatorID,
		Builtin:     apiModel.Builtin,
		Recommended: apiModel.Recommended,
		OwnerID:     apiModel.OwnerID,
		Frameworks:  apiModel.Frameworks,
		Readme:      apiModel.Readme,
		State:       string(apiModel.State),
	}

	// Set BaseModel fields
	if apiModel.ID != "" {
		id, err := types.ParseUUID(apiModel.ID)
		if err != nil {
			return nil, fmt.Errorf("invalid model ID format: %w", err)
		}
		entity.ID = id
	}
	// Directly copy timestamp fields
	entity.CreatedAt = apiModel.CreatedAt
	entity.UpdatedAt = apiModel.UpdatedAt

	// Convert optional UUID fields
	if apiModel.ClusterID != nil && *apiModel.ClusterID != "" {
		clusterID, err := types.ParseUUID(*apiModel.ClusterID)
		if err != nil {
			return nil, fmt.Errorf("invalid cluster ID format: %w", err)
		}
		entity.ClusterID = &clusterID
	}
	// Convert optional UUID fields
	if apiModel.OrganizationID != nil {
		orgID, err := types.ParseUUID(*apiModel.OrganizationID)
		if err != nil {
			return nil, fmt.Errorf("invalid organization ID format: %w", err)
		}
		entity.OrganizationID = &orgID
	}
	if apiModel.ProjectID != nil {
		projID, err := types.ParseUUID(*apiModel.ProjectID)
		if err != nil {
			return nil, fmt.Errorf("invalid project ID format: %w", err)
		}
		entity.ProjectID = &projID
	}

	// Convert optional string fields
	if apiModel.Description != "" {
		entity.Description = &apiModel.Description
	}
	if apiModel.SourceWebsite != "" {
		sourceWebsite := string(apiModel.SourceWebsite)
		entity.SourceWebsite = &sourceWebsite
	}
	if apiModel.SourceModelID != "" {
		entity.SourceModelID = &apiModel.SourceModelID
	}

	// Convert complex objects to JSON byte arrays for storage
	if apiModel.Specs != nil {
		specsBytes, err := json.Marshal(apiModel.Specs)
		if err != nil {
			return nil, err
		}
		entity.Specs = specsBytes
	}

	if apiModel.ExtraInfo != nil {
		extraBytes, err := json.Marshal(apiModel.ExtraInfo)
		if err != nil {
			return nil, err
		}
		entity.ExtraInfo = extraBytes
	}

	return entity, nil
}

// ToAPI converts Domain layer ModelEntity to API layer Model
// Parameters:
//   - entity: Domain layer ModelEntity object, can be nil
//
// Returns:
//   - *api.Model: converted API layer Model object
//   - error: errors during conversion, mainly JSON deserialization errors
func (m *ModelMapper) ToAPI(entity *domain.ModelEntity) (*api.Model, error) {
	if entity == nil {
		return nil, nil
	}

	apiModel := &api.Model{
		ID:          entity.ID.String(),
		CreatedAt:   entity.CreatedAt,
		UpdatedAt:   entity.UpdatedAt,
		Name:        entity.Name,
		Type:        api.ModelType(entity.Type),
		Usage:       entity.Usage,
		Language:    api.Language(entity.Language),
		CreatorID:   entity.CreatorID,
		Builtin:     entity.Builtin,
		Recommended: entity.Recommended,
		OwnerID:     entity.OwnerID,
		Frameworks:  entity.Frameworks,
		Readme:      entity.Readme,
		State:       api.ModelState(entity.State),
	}

	// Convert optional UUID fields
	if entity.ClusterID != nil {
		clusterIDStr := entity.ClusterID.String()
		apiModel.ClusterID = &clusterIDStr
	}
	if entity.OrganizationID != nil {
		orgIDStr := entity.OrganizationID.String()
		apiModel.OrganizationID = &orgIDStr
	}
	if entity.ProjectID != nil {
		projIDStr := entity.ProjectID.String()
		apiModel.ProjectID = &projIDStr
	}

	// Convert optional string fields
	if entity.Description != nil {
		apiModel.Description = *entity.Description
	}
	if entity.SourceWebsite != nil {
		apiModel.SourceWebsite = api.SourceWebsite(*entity.SourceWebsite)
	}
	if entity.SourceModelID != nil {
		apiModel.SourceModelID = *entity.SourceModelID
	}

	// Convert Specs
	if len(entity.Specs) > 0 {
		var specs api.ModelSpecs
		if err := json.Unmarshal(entity.Specs, &specs); err != nil {
			return nil, err
		}
		apiModel.Specs = &specs
	}

	// Convert ExtraInfo
	if len(entity.ExtraInfo) > 0 {
		var extraInfo map[string]interface{}
		if err := json.Unmarshal(entity.ExtraInfo, &extraInfo); err != nil {
			return nil, err
		}
		apiModel.ExtraInfo = extraInfo
	}

	return apiModel, nil
}

// ToEntityList converts API layer Model list to Domain layer ModelEntity list
// Parameters:
//   - apiModels: API layer Model object list, can be nil
//
// Returns:
//   - []*domain.ModelEntity: converted Domain layer ModelEntity object list
//   - error: errors during conversion
func (m *ModelMapper) ToEntityList(apiModels []*api.Model) ([]*domain.ModelEntity, error) {
	if apiModels == nil {
		return nil, nil
	}

	entities := make([]*domain.ModelEntity, 0, len(apiModels))
	for _, apiModel := range apiModels {
		entity, err := m.ToEntity(apiModel)
		if err != nil {
			return nil, err
		}
		entities = append(entities, entity)
	}

	return entities, nil
}

// ToAPIList converts Domain layer ModelEntity list to API layer Model list
// Parameters:
//   - entities: Domain layer ModelEntity object list, can be nil
//
// Returns:
//   - []*api.Model: converted API layer Model object list
//   - error: errors during conversion
func (m *ModelMapper) ToAPIList(entities []*domain.ModelEntity) ([]*api.Model, error) {
	if entities == nil {
		return nil, nil
	}

	apiModels := make([]*api.Model, 0, len(entities))
	for _, entity := range entities {
		apiModel, err := m.ToAPI(entity)
		if err != nil {
			return nil, err
		}
		apiModels = append(apiModels, apiModel)
	}

	return apiModels, nil
}

// CreateRequestToEntity converts CreateModelRequest to ModelEntity
// Used for data conversion when creating new models, sets default state to importing and automatically sets creation and update time
// Parameters:
//   - req: create model request object, can be nil
//   - header: request header containing organization and project information
//
// Returns:
//   - *domain.ModelEntity: converted Domain layer ModelEntity object
//   - error: errors during conversion, mainly UUID parsing and JSON serialization errors
func (m *ModelMapper) CreateRequestToEntity(
	req *api.CreateModelRequest,
	header *common.Header,
) (*domain.ModelEntity, error) {
	if req == nil {
		return nil, fmt.Errorf("create model request cannot be nil")
	}
	if req.ModelInfo == nil {
		return nil, fmt.Errorf("model info cannot be nil")
	}

	modelInfo := req.ModelInfo
	entity, err := m.createBaseEntity(modelInfo)
	if err != nil {
		return nil, err
	}

	// Set header information
	if err := m.setHeaderInfo(entity, header); err != nil {
		return nil, err
	}

	// Set UUID fields from request
	if err := m.setUUIDFields(entity, modelInfo); err != nil {
		return nil, err
	}

	// Set optional fields
	m.setOptionalFields(entity, modelInfo)

	// Set JSON fields
	if err := m.setJSONFields(entity, modelInfo); err != nil {
		return nil, err
	}

	return entity, nil
}

// createBaseEntity creates the base entity with required fields
func (m *ModelMapper) createBaseEntity(modelInfo *api.ModelInfo) (*domain.ModelEntity, error) {
	// Generate UUID v7 for the model ID
	modelID, err := types.NewRandomUUID()
	if err != nil {
		return nil, fmt.Errorf("failed to generate model ID: %w", err)
	}

	now := time.Now()
	return &domain.ModelEntity{
		BaseModel: types.BaseModel{
			ID:        modelID,
			CreatedAt: now,
			UpdatedAt: now,
		},
		Name:       modelInfo.Name,
		Type:       string(modelInfo.Type),
		Usage:      modelInfo.Usage,
		Language:   string(modelInfo.Language),
		Frameworks: modelInfo.Frameworks,
		// Readme is handled by separate update interface
		// Newly created models default to importing state
		State: string(types.ModelStateImporting),
	}, nil
}

// setHeaderInfo sets organization, project and user information from header
func (m *ModelMapper) setHeaderInfo(entity *domain.ModelEntity, header *common.Header) error {
	if header == nil {
		return nil
	}

	orgID, projectID, err := types.ExtractOrgAndProjectIDs(header)
	if err != nil {
		return fmt.Errorf("failed to extract organization and project IDs from header: %w", err)
	}

	if !orgID.IsEmpty() {
		entity.OrganizationID = &orgID
	}
	if !projectID.IsEmpty() {
		entity.ProjectID = &projectID
	}
	if header.GetUser() != nil && header.GetUser().GetId() > 0 {
		userID := header.GetUser().GetId()
		entity.CreatorID = userID
		entity.OwnerID = &userID
	}

	return nil
}

// setUUIDFields sets UUID fields from request
func (m *ModelMapper) setUUIDFields(entity *domain.ModelEntity, modelInfo *api.ModelInfo) error {
	if modelInfo.ClusterID != nil && *modelInfo.ClusterID != "" {
		clusterID, err := types.ParseUUID(*modelInfo.ClusterID)
		if err != nil {
			return fmt.Errorf("invalid cluster ID format: %w", err)
		}
		entity.ClusterID = &clusterID
	}
	if modelInfo.OrganizationID != nil {
		orgID, err := types.ParseUUID(*modelInfo.OrganizationID)
		if err != nil {
			return fmt.Errorf("invalid organization ID format: %w", err)
		}
		entity.OrganizationID = &orgID
	}
	if modelInfo.ProjectID != nil {
		projID, err := types.ParseUUID(*modelInfo.ProjectID)
		if err != nil {
			return fmt.Errorf("invalid project ID format: %w", err)
		}
		entity.ProjectID = &projID
	}
	return nil
}

// setOptionalFields sets optional string fields
func (m *ModelMapper) setOptionalFields(entity *domain.ModelEntity, modelInfo *api.ModelInfo) {
	if modelInfo.Description != "" {
		entity.Description = &modelInfo.Description
	}
	if modelInfo.SourceWebsite != "" {
		sourceWebsite := string(modelInfo.SourceWebsite)
		entity.SourceWebsite = &sourceWebsite
	}
	if modelInfo.SourceModelID != "" {
		entity.SourceModelID = &modelInfo.SourceModelID
	}
}

// setJSONFields sets JSON fields (Specs and ExtraInfo)
func (m *ModelMapper) setJSONFields(entity *domain.ModelEntity, modelInfo *api.ModelInfo) error {
	if modelInfo.Specs != nil {
		specsBytes, err := json.Marshal(modelInfo.Specs)
		if err != nil {
			return err
		}
		entity.Specs = specsBytes
	}

	if modelInfo.ExtraInfo != nil {
		extraBytes, err := json.Marshal(modelInfo.ExtraInfo)
		if err != nil {
			return err
		}
		entity.ExtraInfo = extraBytes
	}

	return nil
}

// UpdateRequestToEntity applies UpdateModelRequest to existing ModelEntity
// Only updates non-empty fields provided in the request, automatically updates UpdatedAt timestamp
// Parameters:
//   - req: update model request object, can be nil
//   - entity: Domain layer ModelEntity object to be updated, can be nil
//
// Returns:
//   - error: errors during update, mainly JSON serialization errors
func (m *ModelMapper) UpdateRequestToEntity(req *api.UpdateModelRequest, entity *domain.ModelEntity) error {
	if req == nil {
		return fmt.Errorf("update model request cannot be nil")
	}
	if entity == nil {
		return fmt.Errorf("model entity cannot be nil")
	}
	if req.ModelInfo == nil {
		return fmt.Errorf("model info cannot be nil")
	}

	updateInfo := req.ModelInfo

	// Only update non-empty fields provided in the request, maintaining incremental update semantics
	if updateInfo.Name != "" {
		entity.Name = updateInfo.Name
	}
	if updateInfo.Usage != "" {
		entity.Usage = updateInfo.Usage
	}
	if updateInfo.Language != "" {
		entity.Language = string(updateInfo.Language)
	}
	if updateInfo.Frameworks != nil {
		entity.Frameworks = updateInfo.Frameworks
	}
	// Note: Readme Builtin and Recommended fields do not exist in UpdateModelInfo
	// These fields need to be updated separately through other APIs

	// Convert optional string fields
	if updateInfo.Description != nil {
		entity.Description = updateInfo.Description
	}

	// Automatically update modification timestamp
	entity.UpdatedAt = time.Now()

	// Convert Specs
	if updateInfo.Specs != nil {
		specsBytes, err := json.Marshal(updateInfo.Specs)
		if err != nil {
			return err
		}
		entity.Specs = specsBytes
	}

	// Convert ExtraInfo
	if updateInfo.ExtraInfo != nil {
		extraBytes, err := json.Marshal(updateInfo.ExtraInfo)
		if err != nil {
			return err
		}
		entity.ExtraInfo = extraBytes
	}

	return nil
}

// UpdateReadmeRequestToEntity applies UpdateModelReadmeRequest to existing ModelEntity
// Only updates the readme field and automatically updates UpdatedAt timestamp
// Parameters:
//   - req: update model readme request object, can be nil
//   - entity: Domain layer ModelEntity object to be updated, can be nil
//
// Returns:
//   - error: errors during update
func (m *ModelMapper) UpdateReadmeRequestToEntity(req *api.UpdateModelReadmeRequest, entity *domain.ModelEntity) error {
	if req == nil {
		return fmt.Errorf("update model readme request cannot be nil")
	}
	if entity == nil {
		return fmt.Errorf("model entity cannot be nil")
	}

	// Update readme field
	entity.Readme = req.Readme

	// Automatically update modification timestamp
	entity.UpdatedAt = time.Now()

	return nil
}
