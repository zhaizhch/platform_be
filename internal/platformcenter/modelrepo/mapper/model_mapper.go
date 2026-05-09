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
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/domain"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
)

// ModelMapper is responsible for model-related data conversion
// Provides bidirectional conversion functionality between API layer Model and Domain layer ModelEntity
type ModelMapper struct {
	jsonUtils *JSONConversionUtils
}

func apiUsagesToDomain(usages []api.Usage) domain.UsagesJSONB {
	if len(usages) == 0 {
		return domain.UsagesJSONB{}
	}
	out := make([]string, len(usages))
	for i, u := range usages {
		out[i] = string(u)
	}
	return domain.UsagesJSONB(out)
}

func domainUsagesToAPI(usages domain.UsagesJSONB) []api.Usage {
	if len(usages) == 0 {
		return []api.Usage{}
	}
	out := make([]api.Usage, 0, len(usages))
	for _, s := range []string(usages) {
		out = append(out, api.Usage(s))
	}
	return out
}

// NewModelMapper creates a new model mapper instance
// Returns:
//   - *ModelMapper: new model mapper instance
func NewModelMapper() *ModelMapper {
	return &ModelMapper{
		jsonUtils: NewJSONConversionUtils(),
	}
}

func apiRecommendScoreFromRecommendedBool(recommended bool) int32 {
	if recommended {
		return 1
	}
	return 0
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

	// Frameworks, Tags, Specs, ExtraInfo 使用JSONB类型，实现了Valuer接口
	// 直接赋值，Valuer接口会自动序列化为JSON

	entity := &domain.ModelEntity{
		Name:           apiModel.Name,
		Category:       string(apiModel.Category),
		Type:           string(apiModel.Type),
		Usages:         apiUsagesToDomain(apiModel.Usages),
		Language:       string(apiModel.Language),
		CreatorID:      apiModel.CreatorID,
		Builtin:        apiModel.Builtin,
		RecommendScore: apiRecommendScoreFromRecommendedBool(apiModel.Recommended),
		OwnerID:        apiModel.OwnerID,
		Frameworks:     domain.FrameworksJSONB(apiModel.Frameworks), // 直接转换，Valuer会自动序列化
		Readme:         apiModel.Readme,
		State:          string(apiModel.State),
		Tags:           domain.TagsJSONB(apiModel.Tags), // 直接转换，Valuer会自动序列化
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
	m.setJSONFields(entity, apiModel)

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
// 使用JSONB类型，Valuer接口会自动序列化
func (m *ModelMapper) setJSONFields(entity *domain.ModelEntity, apiModel *api.Model) {
	if apiModel.Specs != nil {
		// 直接转换为SpecsJSONB，Valuer接口会自动序列化
		entity.Specs = domain.SpecsJSONB{
			MaxContextLength:    apiModel.Specs.MaxContextLength,
			ModelFamily:         apiModel.Specs.ModelFamily,
			SupportThinking:     apiModel.Specs.SupportThinking,
			EmbeddingDimensions: apiModel.Specs.EmbeddingDimensions,
			EmbeddingTokens:     apiModel.Specs.EmbeddingTokens,
			SchemaVersion: func() string {
				if apiModel.Specs.SchemaVersion != "" {
					return apiModel.Specs.SchemaVersion
				}
				// CV 默认补齐 schema_version
				if inferCategoryFromType(apiModel.Type) == string(types.ModelCategoryCV) {
					return types.DefaultSchemaVersionForCVSpecs()
				}
				return ""
			}(),
		}
	}

	if apiModel.ExtraInfo != nil {
		// 直接转换为ExtraInfoJSONB，Valuer接口会自动序列化
		entity.ExtraInfo = domain.ExtraInfoJSONB(apiModel.ExtraInfo)
	}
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
		apiModel.ClusterID = types.UUIDOptionalStringPtr(entity.ClusterID)
		logger.Debugw("ModelMapper.convertOptionalUUIDFields: Set ClusterID", "cluster_id", entity.ClusterID.String())
	}

	// Convert OrganizationID
	if entity.OrganizationID != nil {
		apiModel.OrganizationID = types.UUIDOptionalStringPtr(entity.OrganizationID)
		logger.Debugw(
			"ModelMapper.convertOptionalUUIDFields: Set OrganizationID",
			"organization_id",
			entity.OrganizationID.String(),
		)
	}

	// Convert ProjectID
	if entity.ProjectID != nil {
		apiModel.ProjectID = types.UUIDOptionalStringPtr(entity.ProjectID)
		logger.Debugw("ModelMapper.convertOptionalUUIDFields: Set ProjectID", "project_id", entity.ProjectID.String())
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

	if entity == nil {
		logger.Debug("Entity is nil, returning nil")
		return nil, nil
	}

	// 性能监控：记录转换耗时
	start := time.Now()
	defer func() {
		duration := time.Since(start)
		// 如果转换时间超过50ms，记录警告日志
		if duration > 50*time.Millisecond {
			logger.Warnw("Model conversion took longer than expected",
				"duration_ms", duration.Milliseconds(),
				"model_id", entity.ID.String(),
				"model_name", entity.Name)
		}
	}()

	logger.Debugw("Converting model entity to API", "model_id", entity.ID.String(), "model_name", entity.Name)

	// Frameworks, Tags, Specs, ExtraInfo 已经在数据库读取时通过Scanner自动解析
	// 直接使用，无需再次解析JSON

	// Create API model with basic fields
	apiModel := &api.Model{
		ID:          entity.ID.String(),
		CreatedAt:   entity.CreatedAt,
		UpdatedAt:   entity.UpdatedAt,
		Name:        entity.Name,
		Category:    types.ModelCategory(entity.Category),
		Type:        api.ModelType(entity.Type),
		Usages:      domainUsagesToAPI(entity.Usages),
		Language:    api.Language(entity.Language),
		CreatorID:   entity.CreatorID,
		Builtin:     entity.Builtin,
		Recommended: entity.RecommendScore != 0,
		OwnerID:     entity.OwnerID,
		OwnerType:   api.OwnerType(entity.OwnerType), // 设置OwnerType字段
		Frameworks:  []string(entity.Frameworks),     // 直接转换，已在Scan时解析
		Readme:      entity.Readme,
		State:       api.ModelState(entity.State),
		Tags:        []string(entity.Tags), // 直接转换，已在Scan时解析
		SystemTags:  []string(entity.SystemTags),
	}

	// Convert optional UUID fields
	m.convertOptionalUUIDFields(ctx, entity, apiModel)

	// Convert optional string fields
	m.convertOptionalStringFields(ctx, entity, apiModel)

	// Convert Specs - 已在Scan时解析为ModelSpecs，直接转换
	if !entity.Specs.IsZero() {
		schemaVersion := entity.Specs.SchemaVersion
		if schemaVersion == "" && inferCategoryFromType(api.ModelType(entity.Type)) == string(types.ModelCategoryCV) {
			schemaVersion = types.DefaultSchemaVersionForCVSpecs()
		}
		apiModel.Specs = &api.ModelSpecs{
			MaxContextLength:    entity.Specs.MaxContextLength,
			ModelFamily:         entity.Specs.ModelFamily,
			SupportThinking:     entity.Specs.SupportThinking,
			EmbeddingDimensions: entity.Specs.EmbeddingDimensions,
			EmbeddingTokens:     entity.Specs.EmbeddingTokens,
			SchemaVersion:       schemaVersion,
		}
	}

	// Convert ExtraInfo - 已在Scan时解析为map[string]interface{}，直接使用
	if len(entity.ExtraInfo) > 0 {
		apiModel.ExtraInfo = map[string]interface{}(entity.ExtraInfo)
	}

	return apiModel, nil
}

// ToAPIListItem converts Domain layer ModelEntity to lightweight API list item.
// This conversion intentionally excludes large fields such as Readme/Specs/ExtraInfo/Revisions.
func (m *ModelMapper) ToAPIListItem(
	ctx context.Context,
	entity *domain.ModelEntity,
) (*api.ModelListItem, error) {
	logger := trace.GetLogger(ctx)
	if entity == nil {
		logger.Debug("Entity is nil, returning nil list item")
		return nil, nil
	}

	item := &api.ModelListItem{
		ID:          entity.ID.String(),
		Name:        entity.Name,
		State:       api.ModelState(entity.State),
		OwnerType:   api.OwnerType(entity.OwnerType),
		Builtin:     entity.Builtin,
		CreatorID:   entity.CreatorID,
		OwnerID:     entity.OwnerID,
		Type:        api.ModelType(entity.Type),
		Usages:      domainUsagesToAPI(entity.Usages),
		Language:    api.Language(entity.Language),
		Recommended: entity.RecommendScore != 0,
		CreatedAt:   entity.CreatedAt,
		UpdatedAt:   entity.UpdatedAt,
		Category:    types.ModelCategory(entity.Category),
		SystemTags:  []string(entity.SystemTags),
	}
	item.OrganizationID = types.UUIDOptionalStringPtr(entity.OrganizationID)
	item.ProjectID = types.UUIDOptionalStringPtr(entity.ProjectID)
	return item, nil
}

// TaxonomyToAPI maps model taxonomy fields from Domain entity to API types (e.g. AvailableModelItem).
func (m *ModelMapper) TaxonomyToAPI(entity *domain.ModelEntity) (types.ModelCategory, api.ModelType, []api.Usage) {
	if entity == nil {
		return "", "", nil
	}
	return types.ModelCategory(entity.Category), api.ModelType(entity.Type), domainUsagesToAPI(entity.Usages)
}

// ToAPIListItems converts Domain layer ModelEntity list to lightweight API list item list.
func (m *ModelMapper) ToAPIListItems(
	ctx context.Context,
	entities []*domain.ModelEntity,
) ([]*api.ModelListItem, error) {
	if entities == nil {
		return nil, nil
	}

	items := make([]*api.ModelListItem, 0, len(entities))
	for _, entity := range entities {
		item, err := m.ToAPIListItem(ctx, entity)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}

	return items, nil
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
	m.setJSONFieldsFromModelInfo(entity, modelInfo)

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

	// Frameworks使用JSONB类型，Valuer接口会自动序列化
	entity := &domain.ModelEntity{
		BaseModel: types.BaseModel{
			ID:        modelID,
			CreatedAt: now,
			UpdatedAt: now,
		},
		Name:       modelInfo.Name,
		Category:   string(modelInfo.Category),
		Type:       string(modelInfo.Type),
		Usages:     apiUsagesToDomain(modelInfo.Usages),
		Language:   string(modelInfo.Language),
		Frameworks: domain.FrameworksJSONB(modelInfo.Frameworks), // 直接转换，Valuer会自动序列化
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

func inferCategoryFromType(modelType api.ModelType) string {
	switch modelType {
	case types.ModelTypeLLM, types.ModelTypeEmbedding, types.ModelTypeRerank, types.ModelTypeNLPOther:
		return string(types.ModelCategoryNLP)
	case types.ModelTypeMLLM, types.ModelTypeMultimodalOther:
		return string(types.ModelCategoryMultimodal)
	case types.ModelTypeImageGeneration,
		types.ModelTypeImageDetection,
		types.ModelTypeImageClassification,
		types.ModelTypeVideoGeneration,
		types.ModelTypeVideoDetection,
		types.ModelTypeVideoClassification,
		types.ModelTypeCVOther:
		return string(types.ModelCategoryCV)
	case types.ModelTypeTTS,
		types.ModelTypeTextToAudio,
		types.ModelTypeASR,
		types.ModelTypeAudioToAudio,
		types.ModelTypeAudioClassification,
		types.ModelTypeVAD,
		types.ModelTypeAudioOther:
		return string(types.ModelCategoryAudio)
	case types.ModelTypeMachineLearning, types.ModelTypeOtherOther:
		return string(types.ModelCategoryOther)
	default:
		return ""
	}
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

	// 总是设置Description字段，即使为空字符串也要设置
	entity.Description = &modelInfo.Description

	// 设置Tags字段（JSONB格式，使用Valuer自动序列化）
	if modelInfo.Tags != nil {
		entity.Tags = domain.TagsJSONB(modelInfo.Tags)
	} else {
		entity.Tags = domain.TagsJSONB{}
	}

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
// 使用JSONB类型，Valuer接口会自动序列化
func (m *ModelMapper) setJSONFieldsFromModelInfo(entity *domain.ModelEntity, modelInfo *api.ModelInfo) {
	// Set Specs field
	if modelInfo.Specs != nil {
		entity.Specs = domain.SpecsJSONB{
			MaxContextLength:    modelInfo.Specs.MaxContextLength,
			ModelFamily:         modelInfo.Specs.ModelFamily,
			SupportThinking:     modelInfo.Specs.SupportThinking,
			EmbeddingDimensions: modelInfo.Specs.EmbeddingDimensions,
			EmbeddingTokens:     modelInfo.Specs.EmbeddingTokens,
		}
	} else {
		// 零值，Valuer会返回{}
		entity.Specs = domain.SpecsJSONB{}
	}

	// Set ExtraInfo field
	if modelInfo.ExtraInfo != nil {
		entity.ExtraInfo = domain.ExtraInfoJSONB(modelInfo.ExtraInfo)
	} else {
		// 零值，Valuer会返回{}
		entity.ExtraInfo = domain.ExtraInfoJSONB{}
	}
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
	// Usages：保持与 tags/frameworks 一致的语义：nil 表示不更新；空切片表示清空（写入 []）；非空覆盖
	if updateInfo.Usages != nil {
		entity.Usages = apiUsagesToDomain(updateInfo.Usages)
	}
	// Language字段：只有当不是空字符串时才更新（空字符串表示不更新）
	if updateInfo.Language != "" {
		entity.Language = string(updateInfo.Language)
	}
	if updateInfo.Frameworks != nil {
		// 直接转换为FrameworksJSONB，Valuer接口会自动序列化
		entity.Frameworks = domain.FrameworksJSONB(updateInfo.Frameworks)
	}

	// Convert optional string fields
	if updateInfo.Description != nil {
		entity.Description = updateInfo.Description
	}
	// 处理Tags字段（数组类型）
	if updateInfo.Tags != nil {
		// 直接转换为TagsJSONB，Valuer接口会自动序列化
		entity.Tags = domain.TagsJSONB(updateInfo.Tags)
	}

	// Automatically update modification timestamp
	entity.UpdatedAt = time.Now()

	// Convert Specs - 使用JSONB类型，Valuer接口会自动序列化
	if updateInfo.Specs != nil {
		entity.Specs = domain.SpecsJSONB{
			MaxContextLength:    updateInfo.Specs.MaxContextLength,
			ModelFamily:         updateInfo.Specs.ModelFamily,
			SupportThinking:     updateInfo.Specs.SupportThinking,
			EmbeddingDimensions: updateInfo.Specs.EmbeddingDimensions,
			EmbeddingTokens:     updateInfo.Specs.EmbeddingTokens,
		}
	}

	// Convert ExtraInfo - 使用JSONB类型，Valuer接口会自动序列化
	if updateInfo.ExtraInfo != nil {
		entity.ExtraInfo = domain.ExtraInfoJSONB(updateInfo.ExtraInfo)
	}

	return nil
}
