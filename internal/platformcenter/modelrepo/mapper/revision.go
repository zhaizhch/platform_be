package mapper

import (
	"encoding/json"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/domain"
)

// RevisionMapper is responsible for model revision-related data conversion
// Provides bidirectional conversion functionality between API layer ModelRevision and Domain layer ModelRevisionEntity
// Mainly handles model revision creation, query and list conversion operations
type RevisionMapper struct{}

// NewRevisionMapper creates a new model revision mapper instance
// Returns:
//   - *RevisionMapper: new model revision mapper instance
func NewRevisionMapper() *RevisionMapper {
	return &RevisionMapper{}
}

// ToEntity converts API layer ModelRevision to Domain layer ModelRevisionEntity
// Parameters:
//   - apiRevision: API layer ModelRevision object, can be nil
//
// Returns:
//   - *domain.ModelRevisionEntity: converted Domain layer ModelRevisionEntity object
//   - error: errors during conversion, mainly UUID parsing and JSON serialization errors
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

	// Convert optional string fields
	if apiRevision.FileMountPath != "" {
		entity.FileMountPath = &apiRevision.FileMountPath
	}
	if apiRevision.SaveAsStoragePath != "" {
		entity.SaveAsStoragePath = &apiRevision.SaveAsStoragePath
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
		entity.SourceID = sourceID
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

// ToAPI converts Domain layer ModelRevisionEntity to API layer ModelRevision
// Parameters:
//   - entity: Domain layer ModelRevisionEntity object, can be nil
//
// Returns:
//   - *api.ModelRevision: converted API layer ModelRevision object
//   - error: errors during conversion, mainly JSON deserialization errors
func (m *RevisionMapper) ToAPI(entity *domain.ModelRevisionEntity) (*api.ModelRevision, error) {
	if entity == nil {
		return nil, nil
	}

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
	}

	// Convert UUID fields
	if !entity.ModelID.IsEmpty() {
		apiRevision.ModelID = entity.ModelID.String()
	}
	if !entity.SourceID.IsEmpty() {
		apiRevision.SourceID = entity.SourceID.String()
	}

	// Convert optional string fields
	if entity.FileMountPath != nil {
		apiRevision.FileMountPath = *entity.FileMountPath
	}
	if entity.SaveAsStoragePath != nil {
		apiRevision.SaveAsStoragePath = *entity.SaveAsStoragePath
	}

	// Convert upload_estimated_size field
	if entity.UploadEstimatedSize != nil {
		apiRevision.UploadEstimatedSize = entity.UploadEstimatedSize
	}

	// Convert upload_model_id field
	if entity.UploadModelID != nil {
		apiRevision.UploadModelID = entity.UploadModelID
	}

	// Convert Files
	if len(entity.Files) > 0 {
		var files map[string]interface{}
		if err := json.Unmarshal(entity.Files, &files); err != nil {
			return nil, err
		}
		apiRevision.Files = files
	}

	// Convert ExtraInfo
	if len(entity.ExtraInfo) > 0 {
		var extraInfo map[string]interface{}
		if err := json.Unmarshal(entity.ExtraInfo, &extraInfo); err != nil {
			return nil, err
		}
		apiRevision.ExtraInfo = extraInfo
	}

	// Convert TotalSize field
	apiRevision.TotalSize = entity.TotalSize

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
		State:        string(types.RevisionStateImporting), // Default state is importing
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
	if revisionInfo.FileMountPath != "" {
		entity.FileMountPath = &revisionInfo.FileMountPath
	}
	if revisionInfo.SaveAsStoragePath != "" {
		entity.SaveAsStoragePath = &revisionInfo.SaveAsStoragePath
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
//   - entities: Domain layer ModelRevisionEntity object list, can be nil
//
// Returns:
//   - []*api.ModelRevision: converted API layer ModelRevision object list
//   - error: errors during conversion
func (m *RevisionMapper) ToAPIList(entities []*domain.ModelRevisionEntity) ([]*api.ModelRevision, error) {
	if entities == nil {
		return nil, nil
	}

	apiRevisions := make([]*api.ModelRevision, 0, len(entities))
	for _, entity := range entities {
		apiRevision, err := m.ToAPI(entity)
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
