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
	"time"

	internalapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/domain"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	"go.uber.org/zap"
	"gorm.io/datatypes"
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

	// Convert Frameworks from []string to datatypes.JSON
	frameworksJSON, err := m.convertFrameworksToJSON(apiModel.Frameworks)
	if err != nil {
		return nil, err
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
		Frameworks:  frameworksJSON,
		Readme:      apiModel.Readme,
		State:       string(apiModel.State),
	}

	// Set BaseModel fields
	if err := m.setBaseModelFields(entity, apiModel); err != nil {
		return nil, err
	}

	// Convert optional UUID fields
	if err := m.setOptionalUUIDFields(entity, apiModel); err != nil {
		return nil, err
	}

	// Convert optional string fields
	m.setOptionalStringFields(entity, apiModel)

	// Convert complex objects to JSON byte arrays for storage
	if err := m.setJSONFields(entity, apiModel); err != nil {
		return nil, err
	}

	return entity, nil
}

// convertFrameworksToJSON converts frameworks from []string to datatypes.JSON
func (m *ModelMapper) convertFrameworksToJSON(frameworks []string) (datatypes.JSON, error) {
	var frameworksJSON datatypes.JSON
	if frameworks != nil {
		frameworksBytes, err := json.Marshal(frameworks)
		if err != nil {
			return nil, errors.NewRPCErrorf(
				codes.ModelRepoMapperToEntityFailed,
				"failed to marshal frameworks: %v",
				err,
			)
		}
		frameworksJSON = datatypes.JSON(frameworksBytes)
	} else {
		// Default to empty array
		frameworksJSON = datatypes.JSON([]byte("[]"))
	}
	return frameworksJSON, nil
}

// setBaseModelFields sets the BaseModel fields (ID, CreatedAt, UpdatedAt)
func (m *ModelMapper) setBaseModelFields(entity *domain.ModelEntity, apiModel *api.Model) error {
	if apiModel.ID != "" {
		id, err := types.ParseUUID(apiModel.ID)
		if err != nil {
			return errors.NewRPCErrorf(codes.InvalidArguments, "invalid model ID format: %v", err)
		}
		entity.ID = id
	}
	// Directly copy timestamp fields
	entity.CreatedAt = apiModel.CreatedAt
	entity.UpdatedAt = apiModel.UpdatedAt
	return nil
}

// setOptionalUUIDFields sets optional UUID fields (ClusterID, OrganizationID, ProjectID)
func (m *ModelMapper) setOptionalUUIDFields(entity *domain.ModelEntity, apiModel *api.Model) error {
	// Convert optional UUID fields
	if apiModel.ClusterID != nil && *apiModel.ClusterID != "" {
		clusterID, err := types.ParseUUID(*apiModel.ClusterID)
		if err != nil {
			return errors.NewRPCErrorf(codes.InvalidArguments, "invalid cluster ID format: %v", err)
		}
		entity.ClusterID = &clusterID
	}

	if apiModel.OrganizationID != nil {
		orgID, err := types.ParseUUID(*apiModel.OrganizationID)
		if err != nil {
			return errors.NewRPCErrorf(codes.InvalidArguments, "invalid organization ID format: %v", err)
		}
		entity.OrganizationID = &orgID
	}

	if apiModel.ProjectID != nil {
		projID, err := types.ParseUUID(*apiModel.ProjectID)
		if err != nil {
			return errors.NewRPCErrorf(codes.InvalidArguments, "invalid project ID format: %v", err)
		}
		entity.ProjectID = &projID
	}

	return nil
}

// setOptionalStringFields sets optional string fields (Description, SourceWebsite, SourceModelID)
func (m *ModelMapper) setOptionalStringFields(entity *domain.ModelEntity, apiModel *api.Model) {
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
}

// setJSONFields sets JSON fields (Specs and ExtraInfo)
func (m *ModelMapper) setJSONFields(entity *domain.ModelEntity, apiModel *api.Model) error {
	if apiModel.Specs != nil {
		specsBytes, err := json.Marshal(apiModel.Specs)
		if err != nil {
			return err
		}
		entity.Specs = specsBytes
	}

	if apiModel.ExtraInfo != nil {
		extraBytes, err := json.Marshal(apiModel.ExtraInfo)
		if err != nil {
			return err
		}
		entity.ExtraInfo = extraBytes
	}

	return nil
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

	// Convert Frameworks from datatypes.JSON to []string
	var frameworks []string
	if len(entity.Frameworks) > 0 && string(entity.Frameworks) != "null" {
		if err := json.Unmarshal(entity.Frameworks, &frameworks); err != nil {
			return nil, errors.NewRPCErrorf(
				codes.ModelRepoMapperToAPIFailed,
				"failed to unmarshal frameworks: %v",
				err,
			)
		}
	} else {
		frameworks = []string{}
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
		Frameworks:  frameworks,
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
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "create model request cannot be nil")
	}
	if req.ModelInfo == nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "model info cannot be nil")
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

	// Set ClusterID - required field in database
	// TODO: This should be extracted from header or context, for now using a default
	if entity.ClusterID == nil {
		platformEntityID, err := types.ParseUUID(internalapi.PlatformEntityID)
		if err != nil {
			return nil, errors.NewRPCErrorf(codes.InvalidArguments, "invalid platform entity ID format: %v", err)
		}
		entity.ClusterID = &platformEntityID
	}

	// Set optional fields
	m.setOptionalFields(entity, modelInfo)

	// Set JSON fields
	if err := m.setJSONFieldsFromModelInfo(entity, modelInfo); err != nil {
		return nil, err
	}

	return entity, nil
}

// createBaseEntity creates the base entity with required fields
func (m *ModelMapper) createBaseEntity(modelInfo *api.ModelInfo) (*domain.ModelEntity, error) {
	// Generate UUID v7 for the model ID
	modelID, err := types.NewRandomUUID()
	if err != nil {
		return nil, errors.NewRPCErrorf(codes.ModelRepoMapperToEntityFailed, "failed to generate model ID: %v", err)
	}

	now := time.Now()

	// Convert Frameworks from []string to datatypes.JSON
	var frameworksJSON datatypes.JSON
	if modelInfo.Frameworks != nil {
		frameworksBytes, err := json.Marshal(modelInfo.Frameworks)
		if err != nil {
			return nil, errors.NewRPCErrorf(
				codes.ModelRepoMapperToEntityFailed,
				"failed to marshal frameworks: %v",
				err,
			)
		}
		frameworksJSON = datatypes.JSON(frameworksBytes)
	} else {
		// Default to empty array
		frameworksJSON = datatypes.JSON([]byte("[]"))
	}

	entity := &domain.ModelEntity{
		BaseModel: types.BaseModel{
			ID:        modelID,
			CreatedAt: now,
			UpdatedAt: now,
		},
		Name:       modelInfo.Name,
		Type:       string(modelInfo.Type),
		Usage:      modelInfo.Usage,
		Language:   string(modelInfo.Language),
		Frameworks: frameworksJSON,
		// Set Readme field - handle both nil and empty string cases
		Readme: func() string {
			if modelInfo.Readme != nil {
				return *modelInfo.Readme
			}
			return "" // Default to empty string for not null constraint
		}(),
		// Newly created models default to importing state
		State: string(types.ModelStateImporting),
	}

	zap.S().Debugf("Created entity with Frameworks: %+v", string(entity.Frameworks))
	zap.S().Debugf("Created entity details: ID=%s, Name=%s, Type=%s, Language=%s, State=%s, Readme length=%d",
		entity.ID.String(), entity.Name, entity.Type, entity.Language, entity.State, len(entity.Readme))

	return entity, nil
}

// setHeaderInfo sets organization, project and user information from header
func (m *ModelMapper) setHeaderInfo(entity *domain.ModelEntity, header *common.Header) error {
	if header == nil {
		return nil
	}

	orgID, projectID, err := types.ExtractOrgAndProjectIDs(header)
	if err != nil {
		return errors.NewRPCErrorf(
			codes.ModelRepoMapperToEntityFailed,
			"failed to extract organization and project IDs from header: %v",
			err,
		)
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
	} else {
		// 设置默认的创建者ID，避免数据库约束错误
		entity.CreatorID = 1            // 默认用户ID
		entity.OwnerID = &[]int64{1}[0] // 默认拥有者ID
	}

	// 设置 OwnerType
	ownerType := m.determineOwnerTypeAndID(orgID, projectID, header.GetUser().GetId())
	entity.OwnerType = int32(ownerType)

	return nil
}

// determineOwnerTypeAndID 根据组织ID、项目ID和用户ID确定拥有者类型和ID
func (m *ModelMapper) determineOwnerTypeAndID(organizationID, projectID types.UUID, userID int64) types.OwnerType {
	// 优先级：项目 > 组织 > 用户 > 平台  // TODO: 这里需要根据实际情况调整
	if !projectID.IsEmpty() {
		// 项目级别的模型，OwnerType 为 PROJECT
		return types.OwnerTypeProject
	} else if !organizationID.IsEmpty() {
		// 组织级别的模型，OwnerType 为 ORGANIZATION
		return types.OwnerTypeOrganization
	} else if userID > 0 {
		// 个人模型，OwnerType 为 USER
		return types.OwnerTypeUser
	}
	// 平台级别的模型，OwnerType 为 Platform
	return types.OwnerTypePlatform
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
func (m *ModelMapper) setJSONFieldsFromModelInfo(entity *domain.ModelEntity, modelInfo *api.ModelInfo) error {
	// Set Specs field
	if modelInfo.Specs != nil {
		specsBytes, err := json.Marshal(modelInfo.Specs)
		if err != nil {
			return err
		}
		entity.Specs = datatypes.JSON(specsBytes)
	} else {
		// Set default empty object for specs
		entity.Specs = datatypes.JSON([]byte("{}"))
	}

	// Set ExtraInfo field
	if modelInfo.ExtraInfo != nil {
		extraBytes, err := json.Marshal(modelInfo.ExtraInfo)
		if err != nil {
			return err
		}
		entity.ExtraInfo = datatypes.JSON(extraBytes)
	} else {
		// Set default empty object for extra_info
		entity.ExtraInfo = datatypes.JSON([]byte("{}"))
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
		return errors.NewRPCErrorf(codes.InvalidArguments, "update model request cannot be nil")
	}
	if entity == nil {
		return errors.NewRPCErrorf(codes.InvalidArguments, "model entity cannot be nil")
	}
	if req.ModelInfo == nil {
		return errors.NewRPCErrorf(codes.InvalidArguments, "model info cannot be nil")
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
		// Convert []string to datatypes.JSON
		frameworksBytes, err := json.Marshal(updateInfo.Frameworks)
		if err != nil {
			return errors.NewRPCErrorf(codes.ModelRepoMapperToEntityFailed, "failed to marshal frameworks: %v", err)
		}
		entity.Frameworks = datatypes.JSON(frameworksBytes)
	}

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
