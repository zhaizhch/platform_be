// Package mapper provides data conversion functionality between API layer and Domain layer in model repository
// Main responsibilities:
// - Bidirectional conversion between API layer objects and Domain layer entities
// - Conversion from request objects to entities
// - Batch conversion of list data
// - JSON serialization/deserialization handling
// - UUID field parsing and conversion
package mapper

import (
	"context"
	"encoding/json"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/domain"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	"gorm.io/datatypes"
)

// ModelMapper is responsible for model-related data conversion
// Provides bidirectional conversion functionality between API layer Model and Domain layer ModelEntity
type ModelMapper struct {
	jsonUtils *JSONConversionUtils
}

// NewModelMapper creates a new model mapper instance
// Returns:
//   - *ModelMapper: new model mapper instance
func NewModelMapper() *ModelMapper {
	return &ModelMapper{
		jsonUtils: NewJSONConversionUtils(),
	}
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

	// 防御性检查：确保jsonUtils不为nil
	if m.jsonUtils == nil {
		return nil, errors.NewRPCErrorf(codes.ModelRepoMapperToEntityFailed, "jsonUtils is not initialized")
	}

	// Convert Frameworks from []string to datatypes.JSON
	// 注意：ToEntity没有ctx参数，使用context.Background()，但实际使用中应该传入ctx
	frameworksJSON, err := m.jsonUtils.ConvertStringArrayToJSON(context.Background(), apiModel.Frameworks, "frameworks")
	if err != nil {
		return nil, err
	}

	entity := &domain.ModelEntity{
		Name:        apiModel.Name,
		Type:        string(apiModel.Type),
		Usage:       string(apiModel.Usage),
		Language:    string(apiModel.Language),
		CreatorID:   apiModel.CreatorID,
		Builtin:     apiModel.Builtin,
		Recommended: apiModel.Recommended,
		OwnerID:     apiModel.OwnerID,
		Frameworks:  frameworksJSON,
		Readme:      apiModel.Readme,
		State:       string(apiModel.State),
	}

	// Convert Tags from []string to datatypes.JSON
	// 注意：ToEntity没有ctx参数，使用context.Background()，但实际使用中应该传入ctx
	tagsJSON, err := m.jsonUtils.ConvertStringArrayToJSON(context.Background(), apiModel.Tags, "tags")
	if err != nil {
		return nil, err
	}
	entity.Tags = tagsJSON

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

// convertTagsToJSON 将tags字符串数组转换为JSON格式
// 使用JSONConversionUtils的公共函数，保持代码一致性
func convertTagsToJSON(ctx context.Context, jsonUtils *JSONConversionUtils, tags []string) (datatypes.JSON, error) {
	// 防御性检查：确保jsonUtils不为nil
	if jsonUtils == nil {
		return nil, errors.NewRPCErrorf(codes.ModelRepoMapperToEntityFailed, "jsonUtils cannot be nil")
	}
	return jsonUtils.ConvertStringArrayToJSON(ctx, tags, "tags")
}

// convertTagsFromJSON 将JSON格式的tags转换为字符串数组
// 使用JSONConversionUtils的公共函数，保持代码一致性
func convertTagsFromJSON(
	ctx context.Context,
	jsonUtils *JSONConversionUtils,
	tagsJSON datatypes.JSON,
) ([]string, error) {
	// 防御性检查：确保jsonUtils不为nil
	if jsonUtils == nil {
		return nil, errors.NewRPCErrorf(codes.ModelRepoMapperToAPIFailed, "jsonUtils cannot be nil")
	}
	return jsonUtils.ConvertJSONToStringArray(ctx, tagsJSON, "tags")
}

// convertOptionalUUIDFields converts optional UUID fields from entity to API model
// Parameters:
//   - ctx: context for logging and tracing
//   - entity: source domain entity
//   - apiModel: target API model object
func (m *ModelMapper) convertOptionalUUIDFields(
	ctx context.Context,
	entity *domain.ModelEntity,
	apiModel *api.Model,
) {
	logger := trace.GetLogger(ctx)

	// Convert ClusterID
	if entity.ClusterID != nil {
		clusterIDStr := entity.ClusterID.String()
		apiModel.ClusterID = &clusterIDStr
		logger.Debugw("ModelMapper.convertOptionalUUIDFields: Set ClusterID", "cluster_id", clusterIDStr)
	}

	// Convert OrganizationID
	if entity.OrganizationID != nil {
		orgIDStr := entity.OrganizationID.String()
		apiModel.OrganizationID = &orgIDStr
		logger.Debugw("ModelMapper.convertOptionalUUIDFields: Set OrganizationID", "organization_id", orgIDStr)
	}

	// Convert ProjectID
	if entity.ProjectID != nil {
		projIDStr := entity.ProjectID.String()
		apiModel.ProjectID = &projIDStr
		logger.Debugw("ModelMapper.convertOptionalUUIDFields: Set ProjectID", "project_id", projIDStr)
	}
}

// convertOptionalStringFields converts optional string fields from entity to API model
// Parameters:
//   - ctx: context for logging and tracing
//   - entity: source domain entity
//   - apiModel: target API model object
func (m *ModelMapper) convertOptionalStringFields(
	ctx context.Context,
	entity *domain.ModelEntity,
	apiModel *api.Model,
) {
	logger := trace.GetLogger(ctx)

	// Convert Description
	if entity.Description != nil {
		apiModel.Description = *entity.Description
		logger.Debugw("ModelMapper.convertOptionalStringFields: Set Description", "description", *entity.Description)
	}

	// Convert SourceWebsite
	if entity.SourceWebsite != nil {
		apiModel.SourceWebsite = api.SourceWebsite(*entity.SourceWebsite)
		logger.Debugw(
			"ModelMapper.convertOptionalStringFields: Set SourceWebsite",
			"source_website",
			*entity.SourceWebsite,
		)
	}

	// Convert SourceModelID
	if entity.SourceModelID != nil {
		apiModel.SourceModelID = *entity.SourceModelID
		logger.Debugw(
			"ModelMapper.convertOptionalStringFields: Set SourceModelID",
			"source_model_id",
			*entity.SourceModelID,
		)
	}
}

// convertSpecsJSON converts Specs JSON field from entity to API model
// Parameters:
//   - ctx: context for logging and tracing
//   - entity: source domain entity
//   - apiModel: target API model object
//
// Returns:
//   - error: if JSON unmarshaling fails
func (m *ModelMapper) convertSpecsJSON(
	ctx context.Context,
	entity *domain.ModelEntity,
	apiModel *api.Model,
) error {
	logger := trace.GetLogger(ctx)

	if len(entity.Specs) > 0 {
		logger.Debugw("Unmarshaling specs JSON", "specs_data", string(entity.Specs))

		// 首先解析为Domain层的ModelSpecs结构
		var domainSpecs domain.ModelSpecs
		if err := json.Unmarshal(entity.Specs, &domainSpecs); err != nil {
			logger.Errorw(
				"Failed to unmarshal specs JSON to domain structure",
				"error",
				err,
				"specs_data",
				string(entity.Specs),
			)
			return err
		}

		// 使用SpecsConverter进行结构化转换
		specsConverter := NewSpecsConverter()
		apiSpecs := specsConverter.DomainToAPI(&domainSpecs)

		logger.Debug("Successfully converted specs using SpecsConverter")
		apiModel.Specs = apiSpecs
	} else {
		logger.Debug("No specs data found")
	}

	return nil
}

// convertExtraInfoJSON converts ExtraInfo JSON field from entity to API model
// Parameters:
//   - ctx: context for logging and tracing
//   - entity: source domain entity
//   - apiModel: target API model object
//
// Returns:
//   - error: if JSON unmarshaling fails
func (m *ModelMapper) convertExtraInfoJSON(
	ctx context.Context,
	entity *domain.ModelEntity,
	apiModel *api.Model,
) error {
	extraInfo, err := m.jsonUtils.ConvertJSONToMapSimple(ctx, entity.ExtraInfo, entity.ID.String(), "extra_info")
	if err != nil {
		return err
	}

	if extraInfo != nil {
		apiModel.ExtraInfo = extraInfo
	}

	return nil
}

// ToAPI converts Domain layer ModelEntity to API layer Model
// Parameters:
//   - ctx: context for logging and tracing
//   - entity: Domain layer ModelEntity object, can be nil
//
// Returns:
//   - *api.Model: converted API layer Model object
//   - error: errors during conversion, mainly JSON deserialization errors
func (m *ModelMapper) ToAPI(ctx context.Context, entity *domain.ModelEntity) (*api.Model, error) {
	logger := trace.GetLogger(ctx)
	logger.Info("Starting model entity to API conversion")

	if entity == nil {
		logger.Debug("Entity is nil, returning nil")
		return nil, nil
	}

	logger.Debugw("Converting model entity to API", "model_id", entity.ID.String(), "model_name", entity.Name)

	// Convert Frameworks from datatypes.JSON to []string
	// 防御性检查：确保jsonUtils不为nil
	if m.jsonUtils == nil {
		return nil, errors.NewRPCErrorf(codes.ModelRepoMapperToAPIFailed, "jsonUtils is not initialized")
	}
	frameworks, err := m.jsonUtils.ConvertJSONToStringArray(ctx, entity.Frameworks, "frameworks")
	if err != nil {
		return nil, err
	}

	// Create API model with basic fields
	apiModel := &api.Model{
		ID:          entity.ID.String(),
		CreatedAt:   entity.CreatedAt,
		UpdatedAt:   entity.UpdatedAt,
		Name:        entity.Name,
		Type:        api.ModelType(entity.Type),
		Usage:       api.Usage(entity.Usage),
		Language:    api.Language(entity.Language),
		CreatorID:   entity.CreatorID,
		Builtin:     entity.Builtin,
		Recommended: entity.Recommended,
		OwnerID:     entity.OwnerID,
		OwnerType:   api.OwnerType(entity.OwnerType), // 设置OwnerType字段
		Frameworks:  frameworks,
		Readme:      entity.Readme,
		State:       api.ModelState(entity.State),
	}

	// Convert optional UUID fields
	m.convertOptionalUUIDFields(ctx, entity, apiModel)

	// Convert Tags from datatypes.JSON to []string
	tags, err := convertTagsFromJSON(ctx, m.jsonUtils, entity.Tags)
	if err != nil {
		return nil, err
	}
	apiModel.Tags = tags

	// Convert optional string fields
	m.convertOptionalStringFields(ctx, entity, apiModel)

	// Convert Specs JSON
	if err := m.convertSpecsJSON(ctx, entity, apiModel); err != nil {
		return nil, err
	}

	// Convert ExtraInfo JSON
	if err := m.convertExtraInfoJSON(ctx, entity, apiModel); err != nil {
		return nil, err
	}

	logger.Infow(
		"Successfully completed model entity to API conversion",
		"model_id",
		entity.ID.String(),
		"model_name",
		entity.Name,
	)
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
//   - ctx: context for logging and tracing
//   - entities: Domain layer ModelEntity object list, can be nil
//
// Returns:
//   - []*api.Model: converted API layer Model object list
//   - error: errors during conversion
func (m *ModelMapper) ToAPIList(ctx context.Context, entities []*domain.ModelEntity) ([]*api.Model, error) {
	if entities == nil {
		return nil, nil
	}

	apiModels := make([]*api.Model, 0, len(entities))
	for _, entity := range entities {
		apiModel, err := m.ToAPI(ctx, entity)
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
	if err := m.setHeaderInfo(entity, header, true); err != nil {
		return nil, err
	}

	// Set ClusterID - required field in database
	// Always set ClusterID to platform default for shared models
	platformEntityID, err := types.ParseUUID(types.PlatformEntityID)
	if err != nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "invalid platform entity ID format: %v", err)
	}
	entity.ClusterID = &platformEntityID

	// Set optional fields
	if err := m.setOptionalFields(entity, modelInfo); err != nil {
		return nil, err
	}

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
	// 防御性检查：确保jsonUtils不为nil
	if m.jsonUtils == nil {
		return nil, errors.NewRPCErrorf(codes.ModelRepoMapperToEntityFailed, "jsonUtils is not initialized")
	}
	// 注意：createBaseEntity没有ctx参数，使用context.Background()，但实际使用中应该传入ctx
	frameworksJSON, err := m.jsonUtils.ConvertStringArrayToJSON(
		context.Background(),
		modelInfo.Frameworks,
		"frameworks",
	)
	if err != nil {
		return nil, err
	}

	entity := &domain.ModelEntity{
		BaseModel: types.BaseModel{
			ID:        modelID,
			CreatedAt: now,
			UpdatedAt: now,
		},
		Name:       modelInfo.Name,
		Type:       string(modelInfo.Type),
		Usage:      string(modelInfo.Usage),
		Language:   string(modelInfo.Language),
		Frameworks: frameworksJSON,
		// Set Readme field - handle both nil and empty string cases
		Readme: func() string {
			if modelInfo.Readme != nil {
				return *modelInfo.Readme
			}
			return "" // Default to empty string for not null constraint
		}(),
		// Newly created models default to created state
		// Model state will be updated based on revision states during revision creation
		State: string(types.ModelStateCreated),
	}

	// Debug logging removed - using trace package for logging

	return entity, nil
}

// setHeaderInfo sets organization, project and user information from header
// isCreateModel: 是否为创建模型场景，创建模型时只允许私人模型
func (m *ModelMapper) setHeaderInfo(entity *domain.ModelEntity, header *common.Header, isCreateModel bool) error {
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
	// 设置创建者ID - 用户信息是必需的
	if header.GetUser() == nil || header.GetUser().GetId() <= 0 {
		return errors.NewRPCErrorf(
			codes.ModelRepoMapperToEntityFailed,
			"user information is required in header",
		)
	}
	userID := header.GetUser().GetId()
	entity.CreatorID = userID

	// 设置 OwnerType
	ownerType := m.determineOwnerTypeAndID(orgID, projectID, header.GetUser().GetId())

	// 创建模型时只允许私人模型
	if isCreateModel {
		// 验证是否具备创建私人模型的所有条件
		if orgID.IsEmpty() {
			return errors.NewRPCErrorf(
				codes.InvalidArguments,
				"organization_id is required to create private models",
			)
		}
		if projectID.IsEmpty() {
			return errors.NewRPCErrorf(
				codes.InvalidArguments,
				"project_id is required to create private models",
			)
		}
		if header.GetUser().GetId() <= 0 {
			return errors.NewRPCErrorf(
				codes.InvalidArguments,
				"user_id is required to create private models",
			)
		}

		// 强制设置为私人模型
		ownerType = types.OwnerTypeUser
	}

	entity.OwnerType = int32(ownerType)

	// 只有私人模型才设置OwnerID
	if ownerType == types.OwnerTypeUser && header.GetUser() != nil && header.GetUser().GetId() > 0 {
		userID := header.GetUser().GetId()
		entity.OwnerID = &userID
	}

	return nil
}

// determineOwnerTypeAndID 根据组织ID、项目ID和用户ID确定拥有者类型和ID
// 创建模型时只允许私人模型，需要同时具备organizationID、projectID和userID
func (m *ModelMapper) determineOwnerTypeAndID(organizationID, projectID types.UUID, userID int64) types.OwnerType {
	// 私有模型：同时有组织ID、项目ID和用户ID
	if !organizationID.IsEmpty() && !projectID.IsEmpty() && userID > 0 {
		// 私有模型，OwnerType 为 USER
		return types.OwnerTypeUser
	}

	// 创建模型时只允许私人模型，其他情况返回错误
	// 注意：这里不直接返回错误，而是在setHeaderInfo中验证
	// 这样可以保持函数签名不变，不影响其他调用场景

	// 项目级共享模型：有组织ID和项目ID，但没有用户ID
	if !organizationID.IsEmpty() && !projectID.IsEmpty() && userID == 0 {
		// 项目级共享模型，OwnerType 为 PROJECT
		return types.OwnerTypeProject
	}

	// 组织级共享模型：只有组织ID
	if !organizationID.IsEmpty() && projectID.IsEmpty() {
		// 组织级共享模型，OwnerType 为 ORGANIZATION
		return types.OwnerTypeOrganization
	}

	// 平台级模型：都没有
	// 平台级别的模型，OwnerType 为 Platform
	return types.OwnerTypePlatform
}

// setOptionalFields sets optional string fields
// 注意：此函数没有ctx参数，内部使用context.Background()，但实际使用中应该传入ctx
func (m *ModelMapper) setOptionalFields(entity *domain.ModelEntity, modelInfo *api.ModelInfo) error {
	// 防御性检查：确保参数不为nil
	if entity == nil {
		return errors.NewRPCErrorf(codes.InvalidArguments, "entity cannot be nil")
	}
	if modelInfo == nil {
		return errors.NewRPCErrorf(codes.InvalidArguments, "modelInfo cannot be nil")
	}
	if m.jsonUtils == nil {
		return errors.NewRPCErrorf(codes.ModelRepoMapperToEntityFailed, "jsonUtils is not initialized")
	}

	// 总是设置Description字段，即使为空字符串也要设置
	entity.Description = &modelInfo.Description

	// 设置Tags字段（JSON格式）
	// 注意：setOptionalFields没有ctx参数，使用context.Background()，但实际使用中应该传入ctx
	tagsJSON, err := convertTagsToJSON(context.Background(), m.jsonUtils, modelInfo.Tags)
	if err != nil {
		return err
	}
	entity.Tags = tagsJSON

	if modelInfo.SourceWebsite != "" {
		sourceWebsite := string(modelInfo.SourceWebsite)
		entity.SourceWebsite = &sourceWebsite
	}
	if modelInfo.SourceModelID != "" {
		entity.SourceModelID = &modelInfo.SourceModelID
	}
	return nil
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
//
//nolint:gocyclo // 这里需要根据请求参数更新实体字段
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

	// 防御性检查：确保jsonUtils不为nil
	if m.jsonUtils == nil {
		return errors.NewRPCErrorf(codes.ModelRepoMapperToEntityFailed, "jsonUtils is not initialized")
	}

	// Only update non-empty fields provided in the request, maintaining incremental update semantics
	if updateInfo.Name != "" {
		entity.Name = updateInfo.Name
	}
	// Usage字段：只有当不是空字符串时才更新（空字符串表示不更新）
	if updateInfo.Usage != "" {
		entity.Usage = string(updateInfo.Usage)
	}
	// Language字段：只有当不是空字符串时才更新（空字符串表示不更新）
	if updateInfo.Language != "" {
		entity.Language = string(updateInfo.Language)
	}
	if updateInfo.Frameworks != nil {
		// Convert []string to datatypes.JSON
		// 注意：UpdateRequestToEntity没有ctx参数，使用context.Background()，但实际使用中应该传入ctx
		frameworksJSON, err := m.jsonUtils.ConvertStringArrayToJSON(
			context.Background(),
			updateInfo.Frameworks,
			"frameworks",
		)
		if err != nil {
			return err
		}
		entity.Frameworks = frameworksJSON
	}

	// Convert optional string fields
	if updateInfo.Description != nil {
		entity.Description = updateInfo.Description
	}
	// 处理Tags字段（数组类型）
	if updateInfo.Tags != nil {
		// 如果客户端传递了tags字段，则更新（包括空数组）
		// 注意：UpdateRequestToEntity没有ctx参数，使用context.Background()，但实际使用中应该传入ctx
		tagsJSON, err := convertTagsToJSON(context.Background(), m.jsonUtils, updateInfo.Tags)
		if err != nil {
			return err
		}
		entity.Tags = tagsJSON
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
