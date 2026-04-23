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
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
)

// RevisionMapper is responsible for model revision-related data conversion
// Provides bidirectional conversion functionality between API layer ModelRevision and Domain layer ModelRevisionEntity
// Mainly handles model revision creation, query and list conversion operations
type RevisionMapper struct {
	jsonUtils *JSONConversionUtils
}

// NewRevisionMapper creates a new model revision mapper instance
// Returns:
// NewRevisionMapper creates a new model revision mapper instance
func NewRevisionMapper() *RevisionMapper {
	return &RevisionMapper{
		jsonUtils: NewJSONConversionUtils(),
	}
}

// ToEntity converts API layer ModelRevision to Domain layer ModelRevisionEntity
// Parameters:
//   - apiRevision: API layer ModelRevision object, can be nil
//
// Returns:
//   - *domain.ModelRevisionEntity: converted Domain layer ModelRevisionEntity object
//   - error: errors during conversion, mainly UUID parsing and JSON serialization errors
//
//nolint:gocyclo,funlen // 函数包含复杂的API到Domain实体转换逻辑，包括多个字段的映射和验证，复杂度较高但逻辑清晰
func (m *RevisionMapper) ToEntity(apiRevision *api.ModelRevision) (*domain.ModelRevisionEntity, error) {
	if apiRevision == nil {
		return nil, nil
	}

	entity := &domain.ModelRevisionEntity{
		Name:         apiRevision.Name,
		Description:  apiRevision.Description,
		AvailableAt:  apiRevision.AvailableAt,
		State:        string(apiRevision.State),
		ImportMethod: string(apiRevision.ImportMethod),
		Readme:       apiRevision.Readme,
	}

	// Convert optional string fields with path parsing
	// FileMountPath: 如果传入的是完整路径，解析为相对路径；如果已经是相对路径，直接使用
	if apiRevision.FileMountPath != "" {
		relativePath, err := ParsePathFromAPI(apiRevision.FileMountPath, ModelPathTypeMount)
		if err != nil {
			// 路径解析失败，返回错误
			return nil, errors.NewRPCErrorf(
				codes.InvalidArguments,
				"failed to parse file_mount_path: %v",
				err,
			)
		}
		// 解析成功，使用解析后的相对路径
		entity.FileMountPath = &relativePath
	}
	// SaveAsStoragePath: 如果传入的是完整路径，解析为相对路径；如果已经是相对路径，直接使用
	// saveas_storage_path 一定在 development 目录下，存储相对路径（如 development/xxx）
	if apiRevision.SaveAsStoragePath != "" {
		relativePath, err := ParsePathFromAPI(apiRevision.SaveAsStoragePath, ModelPathTypeSaveAs)
		if err != nil {
			// 路径解析失败，返回错误
			return nil, errors.NewRPCErrorf(
				codes.InvalidArguments,
				"failed to parse saveas_storage_path: %v",
				err,
			)
		}
		// 解析成功，使用解析后的相对路径
		entity.SaveAsStoragePath = &relativePath
	}

	// Set BaseModel fields
	if apiRevision.ID != "" {
		id, err := types.ParseUUID(apiRevision.ID)
		if err != nil {
			return nil, errors.NewRPCErrorf(codes.InvalidArguments, "invalid revision ID format: %v", err)
		}
		entity.ID = id
	}

	// Convert associated UUID fields
	if apiRevision.ModelID != "" {
		modelID, err := types.ParseUUID(apiRevision.ModelID)
		if err != nil {
			return nil, errors.NewRPCErrorf(codes.InvalidArguments, "invalid model ID format: %v", err)
		}
		entity.ModelID = modelID
	}
	if apiRevision.SourceID != "" {
		sourceID, err := types.ParseUUID(apiRevision.SourceID)
		if err != nil {
			return nil, errors.NewRPCErrorf(codes.InvalidArguments, "invalid source ID format: %v", err)
		}
		entity.SourceID = &sourceID
	}
	// Copy timestamp fields directly
	entity.CreatedAt = apiRevision.CreatedAt
	entity.UpdatedAt = apiRevision.UpdatedAt

	// Convert complex objects to JSON byte arrays for storage
	if apiRevision.Files != nil {
		filesBytes, err := json.Marshal(apiRevision.Files)
		if err != nil {
			return nil, err
		}
		entity.Files = filesBytes
	} else {
		// 设置默认空对象，避免验证失败
		entity.Files = []byte("{}")
	}

	if apiRevision.ExtraInfo != nil {
		extraBytes, err := json.Marshal(apiRevision.ExtraInfo)
		if err != nil {
			return nil, err
		}
		entity.ExtraInfo = extraBytes
	} else {
		// 设置默认空对象，避免验证失败
		entity.ExtraInfo = []byte("{}")
	}

	if apiRevision.Conf != nil {
		confBytes, err := json.Marshal(apiRevision.Conf)
		if err != nil {
			return nil, err
		}
		entity.Conf = confBytes
	} else {
		entity.Conf = []byte("{}")
	}

	// Convert TotalSize field
	if apiRevision.TotalSize != 0 {
		entity.TotalSize = apiRevision.TotalSize
	} else {
		// 设置默认值0，避免验证失败
		entity.TotalSize = 0
	}

	// Convert upload_estimated_size field
	if apiRevision.UploadEstimatedSize != nil {
		entity.UploadEstimatedSize = apiRevision.UploadEstimatedSize
	}

	// Convert upload_model_id field
	if apiRevision.UploadModelID != nil {
		entity.UploadModelID = apiRevision.UploadModelID
	}

	return entity, nil
}

// convertUUIDFields converts UUID fields from entity to API revision
// Parameters:
//   - ctx: context for logging and tracing
//   - entity: source domain entity
//   - apiRevision: target API revision object
func (m *RevisionMapper) convertUUIDFields(
	ctx context.Context,
	entity *domain.ModelRevisionEntity,
	apiRevision *api.ModelRevision,
) {
	logger := trace.GetLogger(ctx)

	// Convert ModelID
	if !entity.ModelID.IsEmpty() {
		apiRevision.ModelID = entity.ModelID.String()
		logger.Debugf("RevisionMapper.convertUUIDFields: Set ModelID=%s", apiRevision.ModelID)
	} else {
		logger.Warnf("RevisionMapper.convertUUIDFields: ModelID is empty for revision %s", entity.ID.String())
	}

	// Convert SourceID
	if entity.SourceID != nil && !entity.SourceID.IsEmpty() {
		apiRevision.SourceID = entity.SourceID.String()
		logger.Debugf("RevisionMapper.convertUUIDFields: Set SourceID=%s", apiRevision.SourceID)
	}
}

// convertOptionalStringFields converts optional string fields from entity to API revision
// Parameters:
//   - ctx: context for logging and tracing
//   - entity: source domain entity
//   - apiRevision: target API revision object
func (m *RevisionMapper) convertOptionalStringFields(
	ctx context.Context,
	entity *domain.ModelRevisionEntity,
	apiRevision *api.ModelRevision,
) {
	logger := trace.GetLogger(ctx)

	// Convert FileMountPath: 将相对路径格式化为完整路径（带协议前缀）
	if entity.FileMountPath != nil && *entity.FileMountPath != "" {
		formattedPath := FormatProtocolPathForAPI(*entity.FileMountPath, ModelPathTypeMount)
		apiRevision.FileMountPath = formattedPath
		logger.Debugf(
			"RevisionMapper.convertOptionalStringFields: Set FileMountPath=%s (from relative path: %s)",
			formattedPath,
			*entity.FileMountPath,
		)
	}

	// Convert SaveAsStoragePath: 将相对路径格式化为完整路径（带协议前缀）
	// saveas_storage_path 在 development 目录下，存储相对路径（如 development/xxx）
	if entity.SaveAsStoragePath != nil && *entity.SaveAsStoragePath != "" {
		formattedPath := FormatProtocolPathForAPI(*entity.SaveAsStoragePath, ModelPathTypeSaveAs)
		apiRevision.SaveAsStoragePath = formattedPath
		logger.Debugf(
			"RevisionMapper.convertOptionalStringFields: Set SaveAsStoragePath=%s (from relative path: %s)",
			formattedPath,
			*entity.SaveAsStoragePath,
		)
	}

	// Convert UploadEstimatedSize
	if entity.UploadEstimatedSize != nil {
		apiRevision.UploadEstimatedSize = entity.UploadEstimatedSize
		logger.Debugf(
			"RevisionMapper.convertOptionalStringFields: Set UploadEstimatedSize=%d",
			*entity.UploadEstimatedSize,
		)
	}

	// Convert UploadModelID
	if entity.UploadModelID != nil {
		apiRevision.UploadModelID = entity.UploadModelID
		logger.Debugf("RevisionMapper.convertOptionalStringFields: Set UploadModelID=%s", *entity.UploadModelID)
	}
}

// convertFilesJSON converts Files JSON field from entity to API revision
// Parameters:
//   - ctx: context for logging and tracing
//   - entity: source domain entity
//   - apiRevision: target API revision object
//
// Returns:
//   - error: if JSON unmarshaling fails
func (m *RevisionMapper) convertFilesJSON(
	ctx context.Context,
	entity *domain.ModelRevisionEntity,
	apiRevision *api.ModelRevision,
) error {
	files, err := m.jsonUtils.ConvertJSONToMap(ctx, entity.Files, entity.ID.String(), "files", "file_")
	if err != nil {
		return err
	}

	if files != nil {
		apiRevision.Files = files
	}

	return nil
}

// convertExtraInfoJSON converts ExtraInfo JSON field from entity to API revision
// Parameters:
//   - ctx: context for logging and tracing
//   - entity: source domain entity
//   - apiRevision: target API revision object
//
// Returns:
//   - error: if JSON unmarshaling fails
func (m *RevisionMapper) convertExtraInfoJSON(
	ctx context.Context,
	entity *domain.ModelRevisionEntity,
	apiRevision *api.ModelRevision,
) error {
	extraInfo, err := m.jsonUtils.ConvertJSONToMap(ctx, entity.ExtraInfo, entity.ID.String(), "extra_info", "info_")
	if err != nil {
		return err
	}

	if extraInfo != nil {
		apiRevision.ExtraInfo = extraInfo
	}

	return nil
}

// ToAPI converts Domain layer ModelRevisionEntity to API layer ModelRevision
// Parameters:
//   - ctx: context for logging and tracing
//   - entity: Domain layer ModelRevisionEntity object, can be nil
//
// Returns:
//   - *api.ModelRevision: converted API layer ModelRevision object
//   - error: errors during conversion, mainly JSON deserialization errors
func (m *RevisionMapper) ToAPI(ctx context.Context, entity *domain.ModelRevisionEntity) (*api.ModelRevision, error) {
	logger := trace.GetLogger(ctx)

	if entity == nil {
		logger.Debugf("RevisionMapper.ToAPI: entity is nil, returning nil")
		return nil, nil
	}

	logger.Infof("RevisionMapper.ToAPI: Starting conversion for revision entity ID=%s, Name=%s, ModelID=%s, State=%s",
		entity.ID.String(), entity.Name, entity.ModelID.String(), entity.State)

	// Create basic API revision structure
	apiRevision := &api.ModelRevision{
		ID:           entity.ID.String(),
		Name:         entity.Name,
		Description:  entity.Description,
		CreatedAt:    entity.CreatedAt,
		AvailableAt:  entity.AvailableAt,
		UpdatedAt:    entity.UpdatedAt,
		State:        api.RevisionState(entity.State),
		ImportMethod: api.ImportMethod(entity.ImportMethod),
		Readme:       entity.Readme,
		TotalSize:    entity.TotalSize,
	}

	logger.Infof("RevisionMapper.ToAPI: Created basic API revision structure for ID=%s", apiRevision.ID)

	// Convert UUID fields using helper method
	m.convertUUIDFields(ctx, entity, apiRevision)

	// Convert optional string fields using helper method
	m.convertOptionalStringFields(ctx, entity, apiRevision)

	// Convert Files JSON using helper method
	if err := m.convertFilesJSON(ctx, entity, apiRevision); err != nil {
		return nil, err
	}

	// Convert ExtraInfo JSON using helper method
	if err := m.convertExtraInfoJSON(ctx, entity, apiRevision); err != nil {
		return nil, err
	}

	// Convert Conf JSON (optional)
	conf, err := m.jsonUtils.ConvertJSONToMap(ctx, entity.Conf, entity.ID.String(), "conf", "conf_")
	if err != nil {
		return nil, err
	}
	if conf != nil {
		apiRevision.Conf = conf
	}

	logger.Infof("RevisionMapper.ToAPI: Successfully completed conversion for revision ID=%s, Name=%s, ModelID=%s",
		apiRevision.ID, apiRevision.Name, apiRevision.ModelID)

	return apiRevision, nil
}

// CreateRequestToEntity converts CreateModelRevisionRequest to ModelRevisionEntity
// Used for data conversion when creating new model revisions, sets default state to importing
// and automatically sets creation and update time
// Parameters:
//   - req: create model revision request object, can be nil
//   - modelID: UUID of the parent model
//
// Returns:
//   - *domain.ModelRevisionEntity: converted Domain layer ModelRevisionEntity object
//   - error: errors during conversion, mainly required field validation and JSON serialization errors
func (m *RevisionMapper) CreateRequestToEntity(
	req *api.CreateModelRevisionRequest,
	modelID types.UUID,
) (*domain.ModelRevisionEntity, error) {
	if req == nil || req.Revision == nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "create revision request cannot be nil")
	}

	// Validate required fields
	if req.Revision.Name == "" {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "revision name is required")
	}

	// Generate UUID v7 for the revision ID
	revisionID, err := types.NewRandomUUID()
	if err != nil {
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoMapperToEntityFailed,
			"failed to generate revision ID: %v",
			err,
		)
	}

	revisionInfo := req.Revision
	entity := &domain.ModelRevisionEntity{
		BaseModel: types.BaseModel{
			ID: revisionID,
		},
		Name:         revisionInfo.Name,
		ModelID:      modelID, // Use the provided model ID
		Description:  revisionInfo.Description,
		State:        string(types.RevisionStateCreated), // 初始状态为 CREATED，后续会按流程更新为 ALLOCATED -> IMPORTING -> AVAILABLE
		ImportMethod: string(revisionInfo.ImportMethod),
	}

	// 处理可选的Readme字段
	if revisionInfo.Readme != nil {
		entity.Readme = *revisionInfo.Readme
	} else {
		entity.Readme = "" // 设置默认空字符串
	}

	// Set timestamps
	now := time.Now()
	entity.CreatedAt = now
	entity.UpdatedAt = now

	// No need to set user information from header if available

	// Convert optional string fields
	// FileMountPath is now generated by the server, not provided by the client
	// SaveAsStoragePath: 如果传入的是完整路径，解析为相对路径；如果已经是相对路径，直接使用
	// saveas_storage_path 一定在 development 目录下，存储相对路径（如 development/xxx）
	if revisionInfo.SaveAsStoragePath != "" {
		relativePath, err := ParsePathFromAPI(revisionInfo.SaveAsStoragePath, ModelPathTypeSaveAs)
		if err != nil {
			// 路径解析失败，返回错误
			return nil, errors.NewRPCErrorf(
				codes.InvalidArguments,
				"failed to parse saveas_storage_path: %v",
				err,
			)
		}
		// 解析成功，使用解析后的相对路径
		entity.SaveAsStoragePath = &relativePath
	}

	// Convert upload_estimated_size field
	if revisionInfo.UploadEstimatedSize != nil && *revisionInfo.UploadEstimatedSize > 0 {
		entity.UploadEstimatedSize = revisionInfo.UploadEstimatedSize
	}

	// Convert upload_model_id field
	if revisionInfo.UploadModelID != nil {
		entity.UploadModelID = revisionInfo.UploadModelID
	}

	// Files和TotalSize字段已从API中移除，由服务端管理
	// 设置默认值，避免验证失败
	entity.Files = []byte("{}")
	entity.TotalSize = 0

	// Convert ExtraInfo
	if revisionInfo.ExtraInfo != nil {
		extraBytes, err := json.Marshal(revisionInfo.ExtraInfo)
		if err != nil {
			return nil, err
		}
		entity.ExtraInfo = extraBytes
	} else {
		// 设置默认空对象，避免验证失败
		entity.ExtraInfo = []byte("{}")
	}

	// Convert Conf（可选）
	if revisionInfo.Conf != nil {
		confBytes, err := json.Marshal(revisionInfo.Conf)
		if err != nil {
			return nil, err
		}
		entity.Conf = confBytes
	} else {
		// 默认空对象，避免后续读 conf 时出现 NULL 语义差异
		entity.Conf = []byte("{}")
	}

	return entity, nil
}

// ToEntityList converts API layer ModelRevision list to Domain layer ModelRevisionEntity list
// Parameters:
//   - apiRevisions: API layer ModelRevision object list, can be nil
//
// Returns:
//   - []*domain.ModelRevisionEntity: converted Domain layer ModelRevisionEntity object list
//   - error: errors during conversion
func (m *RevisionMapper) ToEntityList(apiRevisions []*api.ModelRevision) ([]*domain.ModelRevisionEntity, error) {
	if apiRevisions == nil {
		return nil, nil
	}

	entities := make([]*domain.ModelRevisionEntity, 0, len(apiRevisions))
	for _, apiRevision := range apiRevisions {
		entity, err := m.ToEntity(apiRevision)
		if err != nil {
			return nil, err
		}
		entities = append(entities, entity)
	}

	return entities, nil
}

// ToAPIList converts Domain layer ModelRevisionEntity list to API layer ModelRevision list
// Parameters:
//   - ctx: context for logging and tracing
//   - entities: Domain layer ModelRevisionEntity object list, can be nil
//
// Returns:
//   - []*api.ModelRevision: converted API layer ModelRevision object list
//   - error: errors during conversion
func (m *RevisionMapper) ToAPIList(
	ctx context.Context,
	entities []*domain.ModelRevisionEntity,
) ([]*api.ModelRevision, error) {
	if entities == nil {
		return nil, nil
	}

	apiRevisions := make([]*api.ModelRevision, 0, len(entities))
	for _, entity := range entities {
		apiRevision, err := m.ToAPI(ctx, entity)
		if err != nil {
			return nil, err
		}
		apiRevisions = append(apiRevisions, apiRevision)
	}

	return apiRevisions, nil
}

// UpdateRevisionReadmeRequestToEntity applies UpdateModelRevisionReadmeRequest to existing ModelRevisionEntity
// Parameters:
//   - req: API layer UpdateModelRevisionReadmeRequest object, cannot be nil
//   - entity: existing Domain layer ModelRevisionEntity object to be updated, cannot be nil
func (m *RevisionMapper) UpdateRevisionReadmeRequestToEntity(
	req *api.UpdateModelRevisionReadmeRequest,
	entity *domain.ModelRevisionEntity,
) {
	if req == nil || entity == nil {
		return
	}

	// Update Readme field
	entity.Readme = req.Readme

	// Auto-update modification timestamp
	entity.UpdatedAt = time.Now()
}

// ToDomainPagingRequest 将API层的分页请求转换为domain层的分页请求
// 参数:
//   - apiPaging: API层的分页请求，可以为nil
//
// 返回:
//   - *domain.PagingRequest: domain层的分页请求，如果输入为nil则返回nil
func (m *RevisionMapper) ToDomainPagingRequest(apiPaging *pbcommon.PagingRequest) *domain.PagingRequest {
	if apiPaging == nil {
		return nil
	}

	return &domain.PagingRequest{
		Page:     apiPaging.Page,
		PageSize: apiPaging.PageSize,
	}
}

// ToAPIDeleteFailureItem 将domain层的DeleteFailureItem转换为modelrepo/api层的DeleteFailureItem
// 参数:
//   - domainItem: domain层的DeleteFailureItem对象
//
// 返回:
//   - *api.DeleteFailureItem: modelrepo/api层的DeleteFailureItem对象
func (m *RevisionMapper) ToAPIDeleteFailureItem(domainItem *domain.DeleteFailureItem) *api.DeleteFailureItem {
	if domainItem == nil {
		return nil
	}

	return &api.DeleteFailureItem{
		ID:           domainItem.ID,
		ErrorMessage: domainItem.ErrorMessage,
		ErrorCode:    domainItem.ErrorCode,
	}
}

// ToAPIDeleteFailureItems 将domain层的DeleteFailureItem列表转换为modelrepo/api层的DeleteFailureItem列表
// 参数:
//   - domainItems: domain层的DeleteFailureItem列表
//
// 返回:
//   - []*api.DeleteFailureItem: modelrepo/api层的DeleteFailureItem列表
func (m *RevisionMapper) ToAPIDeleteFailureItems(domainItems []*domain.DeleteFailureItem) []*api.DeleteFailureItem {
	if len(domainItems) == 0 {
		return []*api.DeleteFailureItem{}
	}

	apiItems := make([]*api.DeleteFailureItem, 0, len(domainItems))
	for _, domainItem := range domainItems {
		if apiItem := m.ToAPIDeleteFailureItem(domainItem); apiItem != nil {
			apiItems = append(apiItems, apiItem)
		}
	}

	return apiItems
}
