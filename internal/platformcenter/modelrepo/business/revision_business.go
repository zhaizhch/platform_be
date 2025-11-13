package business

import (
	"context"
	stderrors "errors"
	"fmt"
	"strings"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/domain"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/infra/clients"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/mapper"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/repo"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	"gorm.io/gorm"
)

// modelRevisionBusiness 模型版本业务逻辑实现
type modelRevisionBusiness struct {
	revisionRepo   repo.ModelRevisionRepo
	revisionMapper *mapper.RevisionMapper
	modelRepo      repo.ModelRepo
	modelMapper    *mapper.ModelMapper
	db             *gorm.DB
	workerClient   clients.WorkerClient
	externalClient clients.ExternalClient
	quotaClient    clients.QuotaManagerClient  // 配额管理客户端，用于配额扣除和释放
	ticketClient   clients.TicketManagerClient // 工单管理客户端，用于创建工单
}

// NewModelRevisionBusiness 创建模型版本业务逻辑实例
// 参数:
//   - revisionRepo: 模型版本数据访问层接口
//   - modelRepo: 模型数据访问层接口
//   - revisionMapper: 版本数据映射器
//   - modelMapper: 模型数据映射器
//   - db: GORM数据库连接实例
//   - workerClient: Worker客户端，用于文件操作
//   - externalClient: 外部服务客户端，用于访问ProjectManager和IAM服务
//   - quotaClient: 配额管理客户端，用于配额扣除和释放
//   - ticketClient: 工单管理客户端，用于创建工单
//
// 返回:
//   - ModelRevisionBusiness: 模型版本业务逻辑接口实现
func NewModelRevisionBusiness(
	revisionRepo repo.ModelRevisionRepo,
	modelRepo repo.ModelRepo,
	revisionMapper *mapper.RevisionMapper,
	modelMapper *mapper.ModelMapper,
	db *gorm.DB,
	workerClient clients.WorkerClient,
	externalClient clients.ExternalClient,
	quotaClient clients.QuotaManagerClient,
	ticketClient clients.TicketManagerClient,
) ModelRevisionBusiness {
	return &modelRevisionBusiness{
		revisionRepo:   revisionRepo,
		modelRepo:      modelRepo,
		revisionMapper: revisionMapper,
		modelMapper:    modelMapper,
		db:             db,
		workerClient:   workerClient,
		externalClient: externalClient,
		quotaClient:    quotaClient,
		ticketClient:   ticketClient,
	}
}

// validateCreateRevisionRequest 验证创建版本请求的基本参数
// 包括请求参数、模型ID、版本名称唯一性、导入方法相关字段等
func (b *modelRevisionBusiness) validateCreateRevisionRequest(
	ctx context.Context,
	req *api.CreateModelRevisionRequest,
	modelUUID types.UUID,
) error {
	if req == nil {
		return errors.NewRPCErrorf(codes.InvalidArguments, "create model revision request is nil")
	}
	if req.ModelID == "" {
		return errors.NewRPCErrorf(codes.InvalidArguments, "model id is empty")
	}

	// 验证版本名称在模型内部唯一性
	if req.Revision != nil && req.Revision.Name != "" {
		if err := validateRevisionNameUniqueness(ctx, b.revisionRepo, b.db, modelUUID, req.Revision.Name); err != nil {
			return err
		}
	}

	// 验证Manual upload时upload_estimated_size字段必须存在且格式正确
	if req.Revision != nil && req.Revision.ImportMethod == types.ImportMethodManualUpload {
		if req.Revision.UploadEstimatedSize == nil {
			return errors.NewRPCErrorf(
				codes.InvalidArguments,
				"upload_estimated_size is required for manual upload",
			)
		}

		if *req.Revision.UploadEstimatedSize <= 0 {
			return errors.NewRPCErrorf(
				codes.InvalidArguments,
				"upload_estimated_size must be greater than 0, got: %d",
				*req.Revision.UploadEstimatedSize,
			)
		}

		// 验证Manual upload时upload_model_id字段必须存在且格式正确
		if req.Revision.UploadModelID == nil {
			return errors.NewRPCErrorf(
				codes.InvalidArguments,
				"upload_model_id is required for manual upload",
			)
		}

		if *req.Revision.UploadModelID == "" {
			return errors.NewRPCErrorf(
				codes.InvalidArguments,
				"upload_model_id cannot be empty for manual upload",
			)
		}
	}

	return nil
}

// validateModelForRevisionCreation 验证模型是否允许创建版本
// 包括模型存在性、权限检查、模型类型检查等
func (b *modelRevisionBusiness) validateModelForRevisionCreation(
	ctx context.Context,
	modelUUID types.UUID,
	userID int64,
	currentOrgUUID, currentProjectUUID types.UUID,
	inManagementMode bool,
) (*domain.ModelEntity, error) {
	// 需要先获取模型信息来确定共享级别
	modelEntity, err := b.modelRepo.GetModelByID(ctx, nil, &modelUUID)
	if err != nil {
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"failed to get model information: %v",
			err,
		)
	}

	// 检查模型是否可以创建新版本
	canCreate, err := CanCreateRevision(modelEntity)
	if err != nil {
		return nil, err
	}
	if !canCreate {
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoRevisionShareNotAllowed,
			"shared models cannot create new revisions",
		)
	}

	// 检查模型是否属于当前组织或项目
	if err := CheckModelBelongsTo(modelEntity, userID, currentOrgUUID, currentProjectUUID, inManagementMode); err != nil {
		return nil, errors.NewRPCErrorf(codes.PermissionDenied, "model does not belong to your organization or project")
	}

	// 检查创建版本的用户是否是模型所有者
	if modelEntity.OwnerID != nil && *modelEntity.OwnerID != userID {
		return nil, errors.NewRPCErrorf(codes.PermissionDenied, "you are not the owner of the model")
	}

	return modelEntity, nil
}

// buildRevisionEntityFromRequest 根据请求构建版本实体
// 包括实体转换、验证、UUID生成等
// 这是一个可复用的方法，供CreateModel和CreateModelRevision共同使用
func (b *modelRevisionBusiness) buildRevisionEntityFromRequest(
	req *api.CreateModelRevisionRequest,
	modelUUID types.UUID,
) (*domain.ModelRevisionEntity, error) {
	// 将API请求转换为Domain实体
	entity, mapperErr := b.revisionMapper.CreateRequestToEntity(req, modelUUID)
	if mapperErr != nil {
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoRevisionCreateFailed,
			"failed to convert request to entity: %v",
			mapperErr,
		)
	}
	if entity == nil {
		return nil, errors.NewRPCErrorf(codes.ModelRepoRevisionCreateFailed, "entity is nil")
	}

	// 验证实体的TotalSize和Files字段
	if validationErr := domain.ValidateModelRevisionEntity(entity); validationErr != nil {
		if domain.IsValidationError(validationErr) {
			return nil, errors.NewRPCErrorf(
				codes.InvalidArguments,
				"validation failed: %v",
				validationErr,
			)
		}
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoRevisionCreateFailed,
			"validation error: %v",
			validationErr,
		)
	}

	// 生成UUID
	entity.ID = types.NewUUID()

	return entity, nil
}

// createModelRevision 创建模型版本的核心逻辑
// 包含版本创建和导入方法处理，供CreateModel和CreateModelRevision共同使用
//
//nolint:funlen // 函数长度较长，但逻辑清晰，无需拆分
func (b *modelRevisionBusiness) createModelRevision(
	ctx context.Context,
	tx *gorm.DB,
	req *api.CreateModelRevisionRequest,
	modelUUID types.UUID,
	modelEntity *domain.ModelEntity,
	revisionEntity *domain.ModelRevisionEntity,
	header *common.Header,
) (*api.CreateModelRevisionResponse, error) {
	// 根据模型的归属关系生成FileMountPath
	mountPath, mountPathErr := b.generateMountPathFromModel(modelEntity, modelUUID, revisionEntity.ID)
	if mountPathErr != nil {
		trace.GetLogger(ctx).Errorw("Failed to generate mount path",
			"org_id", modelEntity.OrganizationID,
			"project_id", modelEntity.ProjectID,
			"error", mountPathErr,
		)
		return nil, mountPathErr
	}

	// 设置FileMountPath
	revisionEntity.FileMountPath = &mountPath
	trace.GetLogger(ctx).Debugf("Generated FileMountPath: %s", mountPath)

	// 只有 MANUAL_UPLOAD 方式才需要提前创建 source
	// DOWNLOAD 和 SAVE_AS 方式的 source 会在 worker 中创建
	if req.Revision.ImportMethod == types.ImportMethodManualUpload {
		// 创建ModelRevisionSourceEntity
		sourceEntity, createSourceErr := b.createRevisionSourceFromRequest(ctx, tx, req)
		if createSourceErr != nil {
			// MANUAL_UPLOAD 方式下，source 创建失败应该报错
			return nil, errors.NewRPCErrorf(
				codes.ModelRepoRevisionManualUploadFailed,
				"failed to create revision source for manual upload: %v",
				createSourceErr,
			)
		}
		trace.GetLogger(ctx).Debugf("Creating source entity with ID: %s", sourceEntity.ID.String())
		if createSourceDBErr := tx.Create(sourceEntity).Error; createSourceDBErr != nil {
			// MANUAL_UPLOAD 方式下，source 数据库创建失败应该报错
			return nil, errors.NewRPCErrorf(
				codes.ModelRepoRevisionManualUploadFailed,
				"failed to create revision source in database for manual upload: %v",
				createSourceDBErr,
			)
		}
		trace.GetLogger(ctx).Debugf("Source entity created successfully with ID: %s", sourceEntity.ID.String())

		// 设置source_id
		revisionEntity.SourceID = &sourceEntity.ID
		trace.GetLogger(ctx).Debugf("Set entity.SourceID to: %s", revisionEntity.SourceID.String())
	} else {
		// DOWNLOAD 和 SAVE_AS 方式：source 会在 worker 中创建，此时 source_id 为 nil
		revisionEntity.SourceID = nil
		trace.GetLogger(ctx).Debugf("Source will be created by worker, SourceID is nil for import method: %s", req.Revision.ImportMethod)
	}

	// 创建模型版本
	trace.GetLogger(ctx).Debugf("Creating revision entity with SourceID: %v", revisionEntity.SourceID)
	if createRevisionDBErr := tx.Create(revisionEntity).Error; createRevisionDBErr != nil {
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoRevisionCreateFailed,
			"failed to create model revision: %v",
			createRevisionDBErr,
		)
	}
	trace.GetLogger(ctx).Debug("Revision entity created successfully")

	// 处理导入方法（配额扣除、worker调用、工单系统）
	// 注意：这里在事务内调用，需要确保所有数据库操作都使用同一个事务
	trace.GetLogger(ctx).
		Debugf("Handling import method for revision: %s, model: %s", revisionEntity.ID.String(), modelUUID.String())
	importResult, handleImportErr := b.handleImportMethodForRevision(
		ctx,
		tx,
		header,
		req,
		modelUUID,
		revisionEntity.ID,
		modelEntity,
	)
	if handleImportErr != nil {
		// 导入方法处理失败，根据具体导入方式返回相应错误码
		switch req.Revision.ImportMethod {
		case types.ImportMethodDownload:
			return nil, errors.NewRPCErrorf(
				codes.ModelRepoRevisionDownloadFailed,
				"failed to handle download method: %v",
				handleImportErr,
			)
		case types.ImportMethodManualUpload:
			return nil, errors.NewRPCErrorf(
				codes.ModelRepoRevisionManualUploadFailed,
				"failed to handle manual upload method: %v",
				handleImportErr,
			)
		case types.ImportMethodSaveAs:
			return nil, errors.NewRPCErrorf(
				codes.ModelRepoRevisionSaveAsFailed,
				"failed to handle save as method: %v",
				handleImportErr,
			)
		default:
			return nil, errors.NewRPCErrorf(
				codes.ModelRepoRevisionCreateFailed,
				"failed to handle import method: %v",
				handleImportErr,
			)
		}
	}

	// 构造响应
	response := &api.CreateModelRevisionResponse{
		RevisionID: revisionEntity.ID.String(),
	}
	// 如果是ManualUpload方式，设置工单ID
	if req.Revision.ImportMethod == types.ImportMethodManualUpload && importResult != nil &&
		importResult.TicketID != "" {
		ticketID := importResult.TicketID
		response.TicketID = &ticketID
	}

	return response, nil
}

// CreateModelRevision 创建模型版本
// 对外接口，包含所有步骤（包括模型存在性验证等）
//

func (b *modelRevisionBusiness) CreateModelRevision(
	ctx context.Context,
	req *api.CreateModelRevisionRequest,
) (*api.CreateModelRevisionResponse, error) {
	// 获取用户信息和管理模式
	header, ok := types.HeaderFromContext(ctx)
	if !ok {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "failed to get header from context")
	}

	// 解析模型UUID
	modelUUID, parseUUIDErr := types.ParseUUID(req.ModelID)
	if parseUUIDErr != nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "invalid model id: %v", parseUUIDErr)
	}

	// 1. 验证请求参数
	if err := b.validateCreateRevisionRequest(ctx, req, modelUUID); err != nil {
		return nil, err
	}

	// 2. 获取模型信息
	modelEntity, err := b.modelRepo.GetModelByID(ctx, b.db, &modelUUID)
	if err != nil {
		if stderrors.Is(err, domain.ErrEntityNotFound) {
			return nil, errors.NewRPCErrorf(codes.ModelRepoModelNotFound, "model not found")
		}
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"failed to get model information: %v",
			err,
		)
	}

	// 3. 验证模型权限和类型（确保用户可以创建版本）
	userID, currentOrgUUID, currentProjectUUID, _ := types.GetHeaderInfo(header)
	inManagementMode := false
	if header.Context != nil {
		inManagementMode = header.Context.GetInManagementMode()
	}

	// 调用权限验证函数，确保所有必要的检查都被执行
	validatedModelEntity, validationErr := b.validateModelForRevisionCreation(
		ctx,
		modelUUID,
		userID,
		currentOrgUUID,
		currentProjectUUID,
		inManagementMode,
	)
	if validationErr != nil {
		return nil, validationErr
	}

	// 使用验证后的模型实体（确保数据一致性）
	modelEntity = validatedModelEntity

	// 4. 转换请求为实体
	revisionEntity, err := b.buildRevisionEntityFromRequest(req, modelUUID)
	if err != nil {
		return nil, err
	}

	// 5. 创建版本（核心逻辑，包含导入方法处理）
	// 在事务中创建版本
	var response *api.CreateModelRevisionResponse
	transactionErr := b.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var createErr error
		response, createErr = b.createModelRevision(ctx, tx, req, modelUUID, modelEntity, revisionEntity, header)
		return createErr
	})
	if transactionErr != nil {
		return nil, transactionErr
	}

	// 直接返回响应
	return response, nil
}

// buildMountPathByEntity 根据实体信息构建挂载路径
func (b *modelRevisionBusiness) buildMountPathByEntity(
	orgID, projectID *types.UUID,
	ownerID *int64,
	modelUUID, revisionID types.UUID,
) (string, error) {
	if orgID == nil && projectID == nil {
		// 平台级共享模型
		return BuildPlatformModelMountPath(modelUUID, revisionID)
	}
	if orgID != nil && projectID == nil {
		// 组织级共享模型
		return BuildOrganizationModelMountPath(*orgID, modelUUID, revisionID)
	}
	// orgID != nil && projectID != nil
	if ownerID != nil && *ownerID > 0 {
		// 私人模型
		return BuildPrivateModelMountPath(*orgID, *projectID, modelUUID, revisionID, *ownerID)
	}
	// 项目级共享模型
	return BuildProjectModelMountPath(*orgID, *projectID, modelUUID, revisionID)
}

// generateMountPathFromModel 根据模型实体生成挂载路径（相对路径）
// 返回相对路径，例如 "models/cluster_id/org_id/proj_id/user_id/model_id/revision_id"
func (b *modelRevisionBusiness) generateMountPathFromModel(
	modelEntity *domain.ModelEntity,
	modelUUID, revisionID types.UUID,
) (string, error) {
	orgID := modelEntity.OrganizationID
	projectID := modelEntity.ProjectID

	// 验证参数组合
	if orgID == nil && projectID != nil {
		// orgID == nil && projectID != nil, 报错
		return "", errors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"invalid organization and project information for mount path generation",
		)
	}

	// 构建绝对路径
	entityPath, err := b.buildMountPathByEntity(orgID, projectID, modelEntity.OwnerID, modelUUID, revisionID)
	if err != nil {
		return "", err
	}

	// 从绝对路径中提取相对路径
	// entityPath 格式: /public/platform-assets/models/1/...
	// 需要去掉 GetAssetsMountPoint() 前缀，得到 models/1/...
	assetsMountPoint := types.GetAssetsMountPoint()
	if assetsMountPoint != "" && strings.HasPrefix(entityPath, assetsMountPoint) {
		// 去掉 mountPoint 前缀，得到 models/1/...
		relativePath := strings.TrimPrefix(entityPath, assetsMountPoint)
		// 去掉开头的斜杠
		relativePath = strings.TrimPrefix(relativePath, "/")
		return relativePath, nil
	}

	// 如果路径格式不符合预期，返回错误
	return "", errors.NewRPCErrorf(
		codes.ModelRepoFailOnDBOperations,
		"failed to extract relative path from absolute path: %s (mountPoint: %s)",
		entityPath,
		assetsMountPoint,
	)
}

// GetModelRevision 根据ID获取模型版本
func (b *modelRevisionBusiness) GetModelRevision(
	ctx context.Context,
	req *api.GetModelRevisionRequest,
) (*api.GetModelRevisionResponse, error) {
	if req == nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "get model revision request is nil")
	}
	if req.RevisionID == "" {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "revision id is empty")
	}
	if req.ModelID == "" {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "model id is empty")
	}

	// 获取用户信息和管理模式
	header, ok := types.HeaderFromContext(ctx)
	if !ok {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "failed to get header from context")
	}
	userID, currentOrgUUID, currentProjectUUID, _ := types.GetHeaderInfo(header)
	inManagementMode := false
	if header.Context != nil { // TODO: 这里需要修改为从header中获取inManagementMode
		inManagementMode = header.Context.GetInManagementMode()
	}

	// 解析UUID
	revisionUUID, parseRevisionUUIDErr := types.ParseUUID(req.RevisionID)
	if parseRevisionUUIDErr != nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "invalid revision id: %v", parseRevisionUUIDErr)
	}

	modelUUID, parseModelUUIDErr := types.ParseUUID(req.ModelID)
	if parseModelUUIDErr != nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "invalid model id: %v", parseModelUUIDErr)
	}

	// 调用Repository层获取模型版本
	entity, getRevisionErr := b.revisionRepo.GetModelRevisionByID(ctx, b.db, &revisionUUID)
	if getRevisionErr != nil {
		if stderrors.Is(getRevisionErr, domain.ErrEntityNotFound) {
			return nil, errors.NewRPCErrorf(codes.ModelRepoRevisionNotFound, "model revision not found")
		}
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoRevisionGetFailed,
			"failed to get model revision: %v",
			getRevisionErr,
		)
	}

	// 验证revision是否属于指定的model
	if entity.ModelID != modelUUID {
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoRevisionNotFound,
			"revision %s does not belong to model %s",
			req.RevisionID,
			req.ModelID,
		)
	}

	modelEntity, err := b.modelRepo.GetModelByID(ctx, nil, &modelUUID)
	if err != nil {
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"failed to get model information: %v",
			err,
		)
	}

	// 检查模型是否属于当前组织或项目
	if err := CheckModelBelongsTo(modelEntity, userID, currentOrgUUID, currentProjectUUID, inManagementMode); err != nil {
		return nil, errors.NewRPCErrorf(codes.PermissionDenied, "model does not belong to your organization or project")
	}

	// 检查权限
	if err := checkModelAccessPermission(ctx, modelEntity, userID, currentOrgUUID, currentProjectUUID, inManagementMode, b.externalClient); err != nil {
		return nil, errors.NewRPCErrorf(codes.PermissionDenied, "model does not have permission to access")
	}

	// 将Domain实体转换为API响应
	apiRevision, mapperErr := b.revisionMapper.ToAPI(ctx, entity)
	if mapperErr != nil {
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoMapperToAPIFailed,
			"failed to convert entity to api: %v",
			mapperErr,
		)
	}

	return &api.GetModelRevisionResponse{
		Revision: apiRevision,
	}, nil
}

// ListModelRevisions 列出模型版本
func (b *modelRevisionBusiness) ListModelRevisions(
	ctx context.Context,
	req *api.ListModelRevisionsRequest,
) (*api.ListModelRevisionsResponse, error) {
	if req == nil {
		req = &api.ListModelRevisionsRequest{}
	}

	// 解析模型ID
	modelUUID, parseErr := types.ParseUUID(req.ModelID)
	if parseErr != nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "invalid model id: %v", parseErr)
	}

	// 获取用户信息和管理模式
	header, ok := types.HeaderFromContext(ctx)
	if !ok {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "failed to get header from context")
	}
	userID, currentOrgUUID, currentProjectUUID, _ := types.GetHeaderInfo(header)
	inManagementMode := false
	if header.Context != nil {
		inManagementMode = header.Context.GetInManagementMode()
	}

	// 转换分页参数
	paging := b.revisionMapper.ToDomainPagingRequest(req.Paging)

	// 调用Repository层列出模型版本
	entities, listRevisionsErr := b.revisionRepo.ListModelRevisions(ctx, b.db, &modelUUID, paging)
	if listRevisionsErr != nil {
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoRevisionListFailed,
			"failed to list model revisions: %v",
			listRevisionsErr,
		)
	}

	modelEntity, err := b.modelRepo.GetModelByID(ctx, nil, &modelUUID)
	if err != nil {
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"failed to get model information: %v",
			err,
		)
	}

	// 检查模型是否属于当前组织或项目
	if err := CheckModelBelongsTo(modelEntity, userID, currentOrgUUID, currentProjectUUID, inManagementMode); err != nil {
		return nil, errors.NewRPCErrorf(codes.PermissionDenied, "model does not belong to your organization or project")
	}

	// 检查权限
	if err := checkModelAccessPermission(ctx, modelEntity, userID, currentOrgUUID, currentProjectUUID, inManagementMode, b.externalClient); err != nil {
		return nil, errors.NewRPCErrorf(codes.PermissionDenied, "model does not have permission to access")
	}

	// 将Domain实体列表转换为API响应
	apiRevisions, mapperErr := b.revisionMapper.ToAPIList(ctx, entities)
	if mapperErr != nil {
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoMapperToAPIFailed,
			"failed to convert entities to api: %v",
			mapperErr,
		)
	}

	// 构建分页信息
	var pagingInfo *common.PagingInfo
	if req.Paging != nil {
		pagingInfo = &common.PagingInfo{
			Page:     req.Paging.Page,
			PageSize: req.Paging.PageSize,
		}
	}

	return &api.ListModelRevisionsResponse{
		Paging:    pagingInfo,
		Revisions: apiRevisions,
	}, nil
}

// DeleteModelRevision 删除模型版本 - 实现增强的删除逻辑
// 包含权限验证、事务处理、文件清理、配额释放和模型删除等完整流程
//
//nolint:gocyclo,funlen // 函数包含复杂的版本删除逻辑，包括权限检查和文件清理，复杂度较高但逻辑清晰
func (b *modelRevisionBusiness) DeleteModelRevision(ctx context.Context, id string) error {
	if id == "" {
		return errors.NewRPCErrorf(codes.InvalidArguments, "revision id is empty")
	}

	// 获取用户信息和管理模式
	header, ok := types.HeaderFromContext(ctx)
	if !ok {
		return errors.NewRPCErrorf(codes.InvalidArguments, "failed to get header from context")
	}
	userID, currentOrgUUID, currentProjectUUID, _ := types.GetHeaderInfo(header)
	inManagementMode := false
	if header.Context != nil { // TODO: 这里需要修改为从header中获取inManagementMode
		inManagementMode = header.Context.GetInManagementMode()
	}

	// 解析UUID
	uuid, parseUUIDErr := types.ParseUUID(id)
	if parseUUIDErr != nil {
		return errors.NewRPCErrorf(codes.InvalidArguments, "invalid revision id: %v", parseUUIDErr)
	}

	// 第一步：获取模型版本信息
	revision, getErr := b.revisionRepo.GetModelRevisionByID(ctx, b.db, &uuid)
	if getErr != nil {
		if stderrors.Is(getErr, gorm.ErrRecordNotFound) {
			return errors.NewRPCErrorf(codes.ModelRepoRevisionNotFound, "model revision not found")
		}
		return errors.NewRPCErrorf(
			codes.ModelRepoRevisionGetFailed,
			"failed to get model revision: %v",
			getErr,
		)
	}

	// 第二步：获取模型信息
	model, getModelErr := b.modelRepo.GetModelByID(ctx, b.db, &revision.ModelID)
	if getModelErr != nil {
		if stderrors.Is(getModelErr, gorm.ErrRecordNotFound) {
			return errors.NewRPCErrorf(codes.ModelRepoModelNotFound, "model not found")
		}
		return errors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"failed to get model: %v",
			getModelErr,
		)
	}

	// 第三步：验证权限
	// 验证模型属于当前组织或项目
	if ownershipErr := CheckModelBelongsTo(model, userID, currentOrgUUID, currentProjectUUID, inManagementMode); ownershipErr != nil {
		return ownershipErr
	}
	// 检查权限
	if err := checkModelDeletePermission(ctx, model, userID, currentOrgUUID, currentProjectUUID, inManagementMode, b.externalClient); err != nil {
		return errors.NewRPCErrorf(codes.PermissionDenied, "model does not have permission to delete")
	}

	// 第四步：在事务中执行删除操作
	var isLastRevision bool
	var shouldDeleteModel bool

	txErr := b.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 4.1: 标记版本状态为 Deleting
		if updateStateErr := b.revisionRepo.UpdateRevisionState(ctx, tx, uuid, types.RevisionStateDeleting); updateStateErr != nil {
			trace.GetLogger(ctx).Errorw("failed to update revision state to deleting",
				"revision_id", id,
				"error", updateStateErr)
			return errors.NewRPCErrorf(
				codes.ModelRepoRevisionDeleteFailed,
				"failed to update revision state to deleting: %v",
				updateStateErr,
			)
		}

		// 4.2: 检查是否为最后一个版本
		remainingRevisions, countErr := b.countRemainingRevisions(ctx, tx, &revision.ModelID, &uuid)
		if countErr != nil {
			return errors.NewRPCErrorf(
				codes.ModelRepoFailOnDBOperations,
				"failed to count remaining revisions: %v",
				countErr,
			)
		}

		isLastRevision = remainingRevisions == 0
		shouldDeleteModel = isLastRevision

		// 4.3: 调用 worker 接口 unmount 文件
		unmountErr := b.unmountModelWithRetry(ctx, revision)
		if unmountErr != nil {
			return errors.NewRPCErrorf(
				codes.ModelRepoRevisionDeleteFailed,
				"failed to unmount model files: %v",
				unmountErr,
			)
		}

		// 4.4: 处理孤儿源数据 - 标记没有 revision 的 source 为 deleting
		trace.GetLogger(ctx).Infof("DeleteModelRevision: Step 4.4 - Processing orphaned sources")
		orphanedSourceIDs, orphanErr := b.revisionRepo.GetOrphanedSourceIDs(ctx, tx)
		if orphanErr != nil {
			trace.GetLogger(ctx).Errorf("DeleteModelRevision: failed to get orphaned sources: %v", orphanErr)
			// 不返回错误，继续删除流程
		} else {
			b.processOrphanedSourcesInRevision(ctx, tx, orphanedSourceIDs)
		}

		// 4.5: 删除版本记录
		if deleteRevisionErr := b.revisionRepo.DeleteModelRevision(ctx, tx, &uuid); deleteRevisionErr != nil {
			return errors.NewRPCErrorf(
				codes.ModelRepoRevisionDeleteFailed,
				"failed to delete model revision from database: %v",
				deleteRevisionErr,
			)
		}

		// 4.6: 释放配额（TODO项）
		// TODO: 实现配额释放逻辑
		// 需要根据模型的组织/项目/用户信息释放相应的存储配额
		// 配额释放应该包括：
		// 1. 计算版本占用的存储空间大小
		// 2. 根据模型的所有者类型（组织/项目/用户）释放对应配额
		// 3. 更新配额使用情况统计
		// 4. 记录配额释放日志
		trace.GetLogger(ctx).Infof("DeleteModelRevision: TODO - release quota for revision %s", id)

		// 4.7: 如果是最后一个版本，删除模型
		if shouldDeleteModel {
			trace.GetLogger(ctx).Infof("DeleteModelRevision: Step 4.7 - Deleting model (last revision)")
			if deleteModelErr := b.modelRepo.DeleteModel(ctx, tx, &revision.ModelID); deleteModelErr != nil {
				return errors.NewRPCErrorf(
					codes.ModelRepoModelDeleteFailed,
					"failed to delete model: %v",
					deleteModelErr,
				)
			}
			trace.GetLogger(ctx).Infof("DeleteModelRevision: Successfully deleted model %s", revision.ModelID.String())
		}

		return nil
	})

	if txErr != nil {
		return txErr
	}

	// 第五阶段：删除源文件（参考batchDeleteModelsInProjects）
	trace.GetLogger(ctx).Infof("DeleteModelRevision: Step 5 - Deleting source files for revision %s", id)
	if deleteSourceErr := b.deleteSourceFiles(ctx, revision); deleteSourceErr != nil {
		trace.GetLogger(ctx).Warnw("failed to delete source files, but continuing with revision deletion",
			"revision_id", id,
			"error", deleteSourceErr)
		// 不返回错误，继续删除流程
	} else {
		trace.GetLogger(ctx).Infof("DeleteModelRevision: Successfully deleted source files for revision %s", id)
	}

	// 第六阶段：删除源数据库记录（参考batchDeleteModelsInProjects）
	// 注意：这里需要处理孤儿源数据的最终删除
	// 由于孤儿源数据在事务中已经标记为deleting，这里需要最终删除
	// TODO: 实现孤儿源数据的最终删除逻辑
	trace.GetLogger(ctx).Infof("DeleteModelRevision: TODO - implement final deletion of orphaned sources")

	trace.GetLogger(ctx).Infow("model revision deleted successfully",
		"revision_id", id,
		"was_last_revision", isLastRevision,
		"model_deleted", shouldDeleteModel)

	return nil
}

// countRemainingRevisions 统计剩余版本数量
// 排除当前要删除的版本，统计模型下还有多少个其他版本
func (b *modelRevisionBusiness) countRemainingRevisions(
	ctx context.Context,
	tx *gorm.DB,
	modelID, excludeRevisionID *types.UUID,
) (int, error) {
	// 构建查询条件：排除当前要删除的版本
	query := tx.WithContext(ctx).Where("model_id = ? AND id != ?", modelID, excludeRevisionID)

	var count int64
	if err := query.Model(&domain.ModelRevisionEntity{}).Count(&count).Error; err != nil {
		return 0, fmt.Errorf("failed to count remaining revisions: %w", err)
	}

	return int(count), nil
}

// deleteSourceFiles 删除源文件
// 调用 worker 接口删除 source 对应的文件
func (b *modelRevisionBusiness) deleteSourceFiles(
	ctx context.Context,
	revision *domain.ModelRevisionEntity,
) error {
	_ = ctx
	_ = revision
	// TODO: 调用 worker 接口删除 source 对应的文件
	return nil
}

// GetFileStoragePathByModelAndRevision 根据模型ID和版本ID获取文件存储路径
func (b *modelRevisionBusiness) GetFileStoragePathByModelAndRevision(
	ctx context.Context,
	modelID, revisionID string,
) (string, error) {
	// 参数验证
	if modelID == "" {
		return "", errors.NewRPCErrorf(codes.InvalidArguments, "model ID is required")
	}
	if revisionID == "" {
		return "", errors.NewRPCErrorf(codes.InvalidArguments, "revision ID is required")
	}

	// 转换字符串ID为UUID
	modelUUID, parseModelUUIDErr := types.ParseUUID(modelID)
	if parseModelUUIDErr != nil {
		return "", errors.NewRPCErrorf(codes.InvalidArguments, "invalid model ID format: %v", parseModelUUIDErr)
	}

	revisionUUID, parseRevisionUUIDErr := types.ParseUUID(revisionID)
	if parseRevisionUUIDErr != nil {
		return "", errors.NewRPCErrorf(codes.InvalidArguments, "invalid revision ID format: %v", parseRevisionUUIDErr)
	}

	// TODO: 验证模型属于当前组织或项目

	// 调用Repository层获取文件存储路径， TODO 先获取完整revision，判断模型是否属于当前组织或项目
	fileStoragePath, getStoragePathErr := b.revisionRepo.GetFileStoragePathByModelAndRevision(
		ctx,
		b.db,
		modelUUID,
		revisionUUID,
	)
	if getStoragePathErr != nil {
		return "", errors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"failed to get file storage path: %v",
			getStoragePathErr,
		)
	}

	return fileStoragePath, nil
}

// BatchDeleteModelRevisions 批量删除模型版本
func (b *modelRevisionBusiness) BatchDeleteModelRevisions(
	ctx context.Context,
	req *api.BatchDeleteModelRevisionsRequest,
) (*api.BatchDeleteModelRevisionsResponse, error) {
	if req == nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "batch delete model revisions request is nil")
	}

	if len(req.RevisionIDs) == 0 {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "revision ids list is empty")
	}

	var failures []*api.DeleteFailureItem
	allSuccess := true

	for _, revisionID := range req.RevisionIDs { // TODO: 如果都是同一个模型的版本，权限检查只需要做一次
		if err := b.DeleteModelRevision(ctx, revisionID); err != nil {
			allSuccess = false
			failures = append(failures, &api.DeleteFailureItem{
				ID:           revisionID,
				ErrorMessage: err.Error(),
			})
		}
	}

	return &api.BatchDeleteModelRevisionsResponse{
		BatchOperationResponse: api.BatchOperationResponse{
			AllSuccess: allSuccess,
			Failures:   failures,
		},
	}, nil
}

// ShareModelRevision 分享模型版本
//
//nolint:gocyclo,funlen // 函数包含复杂的分享逻辑，包括权限检查和项目设置，复杂度较高但逻辑清晰
func (b *modelRevisionBusiness) ShareModelRevision(
	ctx context.Context,
	req *api.ShareModelRevisionRequest,
) (*api.ShareModelRevisionResponse, error) {
	if req == nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "share model revision request is nil")
	}

	if req.ModelID == "" {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "model id is empty")
	}
	if req.RevisionID == "" {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "revision id is empty")
	}
	// 获取用户信息和管理模式
	header, ok := types.HeaderFromContext(ctx)
	if !ok {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "failed to get header from context")
	}
	userID, currentOrgUUID, currentProjectUUID, _ := types.GetHeaderInfo(header)
	inManagementMode := false
	if header.Context != nil { // TODO: 这里需要修改为从header中获取inManagementMode
		inManagementMode = header.Context.GetInManagementMode()
	}

	// 验证分享范围
	switch req.ShareScope {
	case "":
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "share scope is empty")
	case types.UserLevel:
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "user share scope is not allowed")
	case types.ProjectLevel, types.OrganizationLevel:
		if req.ScopeID == nil || *req.ScopeID == "" {
			return nil, errors.NewRPCErrorf(
				codes.InvalidArguments,
				"scope_id is required when share_scope is project or organization",
			)
		}
	case types.PlatformLevel:
		if req.ScopeID != nil && *req.ScopeID != "" {
			return nil, errors.NewRPCErrorf(codes.InvalidArguments, "scope_id is not allowed for public share")
		}
	}

	// 开启事务
	tx := b.db.Begin()
	if tx.Error != nil {
		return nil, errors.NewRPCErrorf(codes.UnknownInternalError, "failed to begin transaction: %v", tx.Error)
	}
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
			panic(r)
		}
	}()

	// 1. 获取源模型和版本信息
	sourceModelID, parseModelUUIDErr := types.ParseUUID(req.ModelID)
	if parseModelUUIDErr != nil {
		tx.Rollback()
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "invalid model id: %v", parseModelUUIDErr)
	}
	sourceRevisionID, parseRevisionUUIDErr := types.ParseUUID(req.RevisionID)
	if parseRevisionUUIDErr != nil {
		tx.Rollback()
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "invalid revision id: %v", parseRevisionUUIDErr)
	}

	// 获取源模型信息
	sourceModel, getSourceModelErr := b.modelRepo.GetModelByID(ctx, tx, &sourceModelID)
	if getSourceModelErr != nil {
		tx.Rollback()
		if stderrors.Is(getSourceModelErr, domain.ErrEntityNotFound) {
			return nil, errors.NewRPCErrorf(codes.ModelRepoModelNotFound, "source model not found")
		}
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"failed to get source model: %v",
			getSourceModelErr,
		)
	}

	// 获取源版本信息
	sourceRevision, getSourceRevisionErr := b.revisionRepo.GetModelRevisionByID(ctx, tx, &sourceRevisionID)
	if getSourceRevisionErr != nil {
		tx.Rollback()
		if stderrors.Is(getSourceRevisionErr, domain.ErrEntityNotFound) {
			return nil, errors.NewRPCErrorf(codes.ModelRepoRevisionNotFound, "source revision not found")
		}
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"failed to get source revision: %v",
			getSourceRevisionErr,
		)
	}

	// 验证模型版本权限属于当前组织或项目
	if err := CheckModelBelongsTo(sourceModel, userID, currentOrgUUID, currentProjectUUID, inManagementMode); err != nil {
		return nil, errors.NewRPCErrorf(codes.PermissionDenied, "model does not belong to your organization or project")
	}
	// 检查源区域模型权限
	if err := checkModelAccessPermission(ctx, sourceModel, userID, currentOrgUUID, currentProjectUUID, inManagementMode, b.externalClient); err != nil {
		return nil, errors.NewRPCErrorf(codes.PermissionDenied, "model does not have permission to access")
	}
	// 检查目标区域模型权限
	if err := checkModelShareToRegionPermission(ctx, req.ShareScope, req.ScopeID, userID, b.externalClient); err != nil {
		return nil, errors.NewRPCErrorf(codes.PermissionDenied, "model does not have permission to share to region")
	}

	// 验证版本状态 - 只有available状态的版本才能分享
	if sourceRevision.State != string(types.RevisionStateAvailable) {
		tx.Rollback()
		return nil, errors.NewRPCErrorf(
			codes.InvalidArguments,
			"only available revisions can be shared, current revision state is %s",
			sourceRevision.State,
		)
	}

	// 验证分享范围规则
	if err := b.validateShareScopeRules(sourceModel, req.ShareScope, req.ScopeID); err != nil {
		tx.Rollback()
		return nil, err
	}

	// 2. 创建新模型
	// 首先从源模型复制所有信息作为基础
	sourceModelAPI, convertSourceModelErr := b.modelMapper.ToAPI(ctx, sourceModel)
	if convertSourceModelErr != nil {
		tx.Rollback()
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoRevisionShareFailed,
			"failed to convert source model to API: %v",
			convertSourceModelErr,
		)
	}

	// 创建新模型信息，默认从源模型复制所有字段
	newModelInfo := &api.ModelInfo{
		Name:          sourceModelAPI.Name,
		Type:          sourceModelAPI.Type,
		Usage:         sourceModelAPI.Usage,
		Language:      sourceModelAPI.Language,
		Frameworks:    sourceModelAPI.Frameworks,
		Readme:        &sourceModelAPI.Readme,
		SourceWebsite: sourceModelAPI.SourceWebsite, // 保留原始来源网站
		SourceModelID: sourceModelAPI.SourceModelID, // 继承原模型的SourceModelID
		Description:   sourceModelAPI.Description,
		Specs:         sourceModelAPI.Specs,
		ExtraInfo:     sourceModelAPI.ExtraInfo,
	}

	// Debug: 记录从源模型复制的Specs信息
	trace.GetLogger(ctx).Debugw("Copied specs from source model",
		"SourceModelAPI.Specs", sourceModelAPI.Specs,
		"NewModelInfo.Specs", newModelInfo.Specs)
	if sourceModelAPI.Specs != nil {
		trace.GetLogger(ctx).Debugw("Source model specs details",
			"MaxContextLength", sourceModelAPI.Specs.MaxContextLength,
			"ModelFamily", sourceModelAPI.Specs.ModelFamily,
			"SupportThinking", sourceModelAPI.Specs.SupportThinking,
			"EmbeddingDimensions", sourceModelAPI.Specs.EmbeddingDimensions,
			"EmbeddingTokens", sourceModelAPI.Specs.EmbeddingTokens)
	}

	// 如果请求中提供了模型信息，则覆盖相应字段
	if req.ModelInfo != nil {
		if req.ModelInfo.Name != "" {
			newModelInfo.Name = req.ModelInfo.Name
		}
		if req.ModelInfo.Description != "" {
			newModelInfo.Description = req.ModelInfo.Description
		}
		if req.ModelInfo.Readme != nil {
			newModelInfo.Readme = req.ModelInfo.Readme
		}
		// 其他字段保持从源模型复制的值
	}

	// 设置ClusterID - 分享模型需要设置集群ID
	platformEntityID, err := types.ParseUUID(types.PlatformEntityID)
	if err != nil {
		tx.Rollback()
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "invalid platform entity ID format: %v", err)
	}
	platformEntityIDStr := platformEntityID.String()

	// 创建完整的Model对象用于转换
	// 安全处理Readme字段，避免空指针解引用
	var readme string
	if newModelInfo.Readme != nil {
		readme = *newModelInfo.Readme
	}

	// 根据分享范围预先设置OwnerType
	var ownerType api.OwnerType
	switch req.ShareScope {
	case types.OrganizationLevel:
		ownerType = types.OwnerTypeOrganization
	case types.ProjectLevel:
		ownerType = types.OwnerTypeProject
	case types.PlatformLevel:
		ownerType = types.OwnerTypePlatform
	default:
		// 不支持的分享范围，这里不应该到达
		tx.Rollback()
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoRevisionShareScopeInvalid,
			"unsupported share scope: %s",
			req.ShareScope,
		)
	}

	newModel := &api.Model{
		Name:        newModelInfo.Name,
		Type:        newModelInfo.Type,
		Usage:       newModelInfo.Usage,
		Language:    newModelInfo.Language,
		Frameworks:  newModelInfo.Frameworks,
		Description: newModelInfo.Description,
		State:       types.ModelStateAvailable, // 分享模型初始状态为AVAILABLE
		Builtin:     false,
		Recommended: false,
		ClusterID:   &platformEntityIDStr,
		OwnerType:   ownerType, // 设置OwnerType字段
		// 分享模型的OwnerID应该为空（共享模型没有个人拥有者）
		// OwnerID: nil, // 共享模型没有个人拥有者
		SourceWebsite: newModelInfo.SourceWebsite,
		SourceModelID: newModelInfo.SourceModelID,
		Specs:         newModelInfo.Specs,
		ExtraInfo:     newModelInfo.ExtraInfo,
		Readme:        readme, // 安全解引用*string为string
	}

	// 转换为Domain实体并创建新模型
	newModelEntity, convertModelEntityErr := b.modelMapper.ToEntity(newModel)
	if convertModelEntityErr != nil {
		tx.Rollback()
		return nil, errors.NewRPCErrorf(
			codes.UnknownInternalError,
			"failed to convert model info to entity: %v",
			convertModelEntityErr,
		)
	}

	// 设置ClusterID - 分享模型需要设置集群ID
	newModelEntity.ClusterID = &platformEntityID

	// 验证新模型的Specs - 确保分享后的模型规格信息有效
	trace.GetLogger(ctx).
		Infof("Validating model specs for shared model: Type=%s, Specs=%+v", newModelInfo.Type, newModelInfo.Specs)
	if newModelInfo.Specs != nil {
		trace.GetLogger(ctx).
			Infof("Model specs details: MaxContextLength=%d, ModelFamily=%s, SupportThinking=%t, EmbeddingDimensions=%d, EmbeddingTokens=%d",
				newModelInfo.Specs.MaxContextLength, newModelInfo.Specs.ModelFamily, newModelInfo.Specs.SupportThinking,
				newModelInfo.Specs.EmbeddingDimensions, newModelInfo.Specs.EmbeddingTokens)
	}
	if err := api.ValidateModelSpecs(newModelInfo.Specs, newModelInfo.Type); err != nil {
		tx.Rollback()
		return nil, errors.NewRPCErrorf(
			codes.InvalidParams,
			"invalid model specs for shared model: %v",
			err,
		)
	}

	// 根据分享范围设置 domain 实体的 OwnerType 和相关ID字段
	switch req.ShareScope {
	case types.OrganizationLevel:
		if req.ScopeID != nil {
			// 组织级别分享
			newModelEntity.OwnerType = int32(types.OwnerTypeOrganization)
			// 设置组织ID
			orgID, parseOrgIDErr := types.ParseUUID(*req.ScopeID)
			if parseOrgIDErr != nil {
				tx.Rollback()
				return nil, errors.NewRPCErrorf(codes.InvalidArguments, "invalid organization id: %v", parseOrgIDErr)
			}
			newModelEntity.OrganizationID = &orgID
		} else {
			tx.Rollback()
			return nil, errors.NewRPCErrorf(codes.InvalidArguments, "scope_id is required for organization share")
		}
	case types.ProjectLevel:
		if err := b.setupProjectShare(ctx, tx, req, newModelEntity); err != nil {
			return nil, err
		}
	case types.PlatformLevel:
		// 公开分享，设置为平台级别
		newModelEntity.OwnerType = int32(types.OwnerTypePlatform)
		// 平台级别分享不需要设置OrganizationID和ProjectID
	default:
		// 不支持的分享范围，私人用户不可以作为分享目标
		tx.Rollback()
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "unsupported share scope: %s", req.ShareScope)
	}

	createdModel, createModelErr := b.modelRepo.CreateModel(ctx, tx, newModelEntity)
	if createModelErr != nil {
		tx.Rollback()
		// 检查是否是唯一约束冲突
		if uniquenessErr := HandleModelNameUniquenessError(createModelErr, newModelEntity.Name); uniquenessErr != nil {
			return nil, uniquenessErr
		}
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoModelCreateFailed,
			"failed to create new model: %v",
			createModelErr,
		)
	}

	// 3. 创建新版本（复制源版本）
	newRevisionID, generateRevisionIDErr := types.NewRandomUUID()
	if generateRevisionIDErr != nil {
		tx.Rollback()
		return nil, errors.NewRPCErrorf(
			codes.UnknownInternalError,
			"failed to generate revision id: %v",
			generateRevisionIDErr,
		)
	}

	// 获取当前时间作为创建时间
	now := time.Now()

	// 复制源版本信息，确保所有字段都被正确设置
	newRevision := &domain.ModelRevisionEntity{
		BaseModel: types.BaseModel{
			ID:        newRevisionID,
			CreatedAt: now, // 使用当前时间作为创建时间
			UpdatedAt: now, // 使用当前时间作为更新时间
		},
		// 基本信息字段（必填）
		ModelID:     createdModel.ID,
		Name:        sourceRevision.Name,
		Description: sourceRevision.Description,

		// 时间和状态字段
		AvailableAt: &now, // 分享模型版本创建时立即可用
		State:       sourceRevision.State,

		// 导入相关字段（必填）
		ImportMethod: sourceRevision.ImportMethod,
		SourceID:     sourceRevision.SourceID,

		// 路径相关字段（可选）
		FileMountPath:     sourceRevision.FileMountPath,
		SaveAsStoragePath: sourceRevision.SaveAsStoragePath,

		// 文件和存储字段（必填）
		Readme:    sourceRevision.Readme,
		Files:     sourceRevision.Files,
		TotalSize: sourceRevision.TotalSize, // 复制源版本的TotalSize

		// 上传相关字段（可选）
		UploadEstimatedSize: sourceRevision.UploadEstimatedSize,
		UploadModelID:       sourceRevision.UploadModelID,

		// JSON存储字段
		ExtraInfo: sourceRevision.ExtraInfo,
	}

	// 如果请求中指定了新的版本名称或描述，使用新的值
	if req.RevisionName != nil {
		newRevision.Name = *req.RevisionName
		// 验证新版本名称在目标模型中的唯一性
		if err := validateRevisionNameUniqueness(ctx, b.revisionRepo, b.db, createdModel.ID, newRevision.Name); err != nil {
			tx.Rollback()
			return nil, err
		}
	}
	if req.RevisionDescription != nil {
		newRevision.Description = req.RevisionDescription
	}

	createdRevision, createRevisionErr := b.revisionRepo.CreateModelRevision(ctx, tx, newRevision)
	if createRevisionErr != nil {
		tx.Rollback()
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoRevisionShareFailed,
			"failed to create new revision: %v",
			createRevisionErr,
		)
	}

	// 提交事务
	if commitTransactionErr := tx.Commit().Error; commitTransactionErr != nil {
		return nil, errors.NewRPCErrorf(
			codes.UnknownInternalError,
			"failed to commit transaction: %v",
			commitTransactionErr,
		)
	}

	return &api.ShareModelRevisionResponse{
		NewModelID:    createdModel.ID.String(),
		NewRevisionID: createdRevision.ID.String(),
	}, nil
}

// RedownloadRevision 重新下载版本
//
//nolint:gocyclo,funlen // 函数包含复杂的版本重新下载逻辑，包括状态检查和下载处理，复杂度较高但逻辑清晰
func (b *modelRevisionBusiness) RedownloadRevision(ctx context.Context, req *api.RedownloadRevisionRequest) error {
	if req == nil {
		return errors.NewRPCErrorf(codes.InvalidArguments, "redownload revision request is nil")
	}

	if req.ModelID == "" {
		return errors.NewRPCErrorf(codes.InvalidArguments, "model id is empty")
	}
	if req.RevisionID == "" {
		return errors.NewRPCErrorf(codes.InvalidArguments, "revision id is empty")
	}

	// 解析UUID并验证格式
	revisionUUID, parseRevisionUUIDErr := types.ParseUUID(req.RevisionID)
	if parseRevisionUUIDErr != nil {
		return errors.NewRPCErrorf(codes.InvalidArguments, "invalid revision id: %v", parseRevisionUUIDErr)
	}

	modelUUID, parseModelUUIDErr := types.ParseUUID(req.ModelID)
	if parseModelUUIDErr != nil {
		return errors.NewRPCErrorf(codes.InvalidArguments, "invalid model id: %v", parseModelUUIDErr)
	}

	// 检查模型版本是否存在
	entity, getRevisionErr := b.revisionRepo.GetModelRevisionByID(ctx, b.db, &revisionUUID)
	if getRevisionErr != nil {
		if stderrors.Is(getRevisionErr, domain.ErrEntityNotFound) {
			return errors.NewRPCErrorf(codes.ModelRepoRevisionNotFound, "model revision not found")
		}
		return errors.NewRPCErrorf(
			codes.ModelRepoRevisionGetFailed,
			"failed to get model revision: %v",
			getRevisionErr,
		)
	}

	// 验证revision是否属于指定的model
	if entity.ModelID != modelUUID {
		return errors.NewRPCErrorf(
			codes.ModelRepoRevisionNotFound,
			"revision %s does not belong to model %s",
			req.RevisionID,
			req.ModelID,
		)
	}

	// 检查版本状态
	if entity.State == string(types.RevisionStateAvailable) {
		return errors.NewRPCErrorf(
			codes.ModelRepoRevisionStateInvalid,
			"revision is already available, cannot redownload revision",
		)
	}
	if entity.State == string(types.RevisionStateImporting) {
		return errors.NewRPCErrorf(
			codes.ModelRepoRevisionStateInvalid,
			"revision is currently importing, cannot redownload revision",
		)
	}
	if entity.State == string(types.RevisionStateDeleting) {
		return errors.NewRPCErrorf(
			codes.ModelRepoRevisionStateInvalid,
			"revision is currently being deleted, cannot redownload revision",
		)
	}

	// 获取用户信息和管理模式
	header, ok := types.HeaderFromContext(ctx)
	if !ok {
		return errors.NewRPCErrorf(codes.InvalidArguments, "failed to get header from context")
	}
	userID, currentOrgUUID, currentProjectUUID, _ := types.GetHeaderInfo(header)
	inManagementMode := false
	if header.Context != nil {
		inManagementMode = header.Context.GetInManagementMode()
	}

	// 获取模型信息以进行权限检查
	modelEntity, getModelErr := b.modelRepo.GetModelByID(ctx, b.db, &modelUUID)
	if getModelErr != nil {
		if stderrors.Is(getModelErr, domain.ErrEntityNotFound) {
			return errors.NewRPCErrorf(codes.ModelRepoModelNotFound, "model not found")
		}
		return errors.NewRPCErrorf(codes.ModelRepoFailOnDBOperations, "failed to get model: %v", getModelErr)
	}

	// 检查模型版本更新权限
	if err := checkModelUpdatePermission(ctx, modelEntity, userID, currentOrgUUID, currentProjectUUID, inManagementMode, b.externalClient); err != nil {
		return err
	}

	// 验证版本状态：只有失败的版本才能重新下载
	if entity.State != string(types.RevisionStateUnavailable) {
		return errors.NewRPCErrorf(
			codes.ModelRepoRevisionStateInvalid,
			"revision state must be UNAVAILABLE to redownload, current state: %s",
			entity.State,
		)
	}

	// 验证模型状态：模型不能是下载中或删除中
	if modelEntity.State == string(types.RevisionStateImporting) {
		return errors.NewRPCErrorf(
			codes.ModelRepoRevisionStateInvalid,
			"model is currently importing, cannot redownload revision",
		)
	}
	if modelEntity.State == string(types.RevisionStateDeleting) {
		return errors.NewRPCErrorf(
			codes.ModelRepoRevisionStateInvalid,
			"model is currently being deleted, cannot redownload revision",
		)
	}

	// 在事务中执行重新下载操作
	txErr := b.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 1. 更新版本状态为IMPORTING
		updateStateErr := b.revisionRepo.UpdateRevisionState(
			ctx,
			tx,
			revisionUUID,
			types.RevisionStateImporting,
		)
		if updateStateErr != nil {
			return errors.NewRPCErrorf(
				codes.ModelRepoFailOnDBOperations,
				"failed to update revision state to IMPORTING: %v",
				updateStateErr,
			)
		}

		// 2. 根据版本状态变化更新模型状态
		// 使用专门的函数来处理模型状态更新逻辑
		updateModelStateErr := b.updateModelStateBasedOnRevisions(ctx, tx, modelUUID)
		if updateModelStateErr != nil {
			// 如果更新模型状态失败，记录警告但不中断流程
			trace.GetLogger(ctx).Warnf("failed to update model state based on revisions: %v", updateModelStateErr)
		}

		// 3. 调用workerClient进行下载
		// 这里需要根据实际的worker服务接口来实现下载逻辑
		// TODO: 取消注释并实现实际的worker客户端调用
		// workerClientErr := b.workerClient.DownloadModel(ctx, header, &modelUUID, &revisionUUID, entity.ImportMethod, sourceInfo)
		// if workerClientErr != nil {
		// 	// 如果worker调用失败，需要回滚状态
		// 	rollbackErr := b.revisionRepo.UpdateRevisionState(
		// 		ctx,
		// 		tx,
		// 		revisionUUID,
		// 		types.RevisionStateUnavailable,
		// 	)
		// 	if rollbackErr != nil {
		// 		trace.GetLogger(ctx).Errorf("failed to rollback revision state: %v", rollbackErr)
		// 	}
		// 	return errors.NewRPCErrorf(
		// 		codes.ModelRepoFailOnDBOperations,
		// 		"failed to call worker client for download: %v",
		// 		workerClientErr,
		// 	)
		// }

		// 临时实现：记录日志并模拟成功调用
		// 实际实现时应该取消注释下面的代码并实现worker客户端调用
		trace.GetLogger(ctx).
			Infof("TODO: Calling worker client for download - modelID=%s, revisionID=%s, importMethod=%s",
				modelUUID.String(), revisionUUID.String(), entity.ImportMethod)

		return nil
	})

	if txErr != nil {
		return txErr
	}

	trace.GetLogger(ctx).Infof("RedownloadRevision completed successfully: modelID=%s, revisionID=%s",
		req.ModelID, req.RevisionID)

	return nil
}

// createRevisionSource 创建模型版本源实体
// 注意：此方法仅用于 MANUAL_UPLOAD 方式
// DOWNLOAD 和 SAVE_AS 方式的 source 会在 worker 中创建
func (b *modelRevisionBusiness) createRevisionSourceFromRequest(
	ctx context.Context,
	tx *gorm.DB,
	req *api.CreateModelRevisionRequest,
) (*domain.ModelRevisionSourceEntity, error) {
	_ = ctx
	_ = tx

	if req == nil || req.Revision == nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "revision info is required")
	}

	revision := req.Revision
	importMethod := revision.ImportMethod

	// 只处理 MANUAL_UPLOAD 方式
	if importMethod != types.ImportMethodManualUpload {
		return nil, errors.NewRPCErrorf(
			codes.InvalidArguments,
			"createRevisionSourceFromRequest should only be called for MANUAL_UPLOAD method, got: %s",
			importMethod,
		)
	}

	now := time.Now()
	sourceID := types.NewUUID()
	sourceEntity := &domain.ModelRevisionSourceEntity{
		BaseModel: types.BaseModel{
			ID:        sourceID,
			CreatedAt: now,
			UpdatedAt: now,
		},
		// 手动上传方式：使用 BuildUploadModelStoragePath
		FileStoragePath: BuildUploadModelStoragePath(sourceID),
		State:           types.RevisionSourceStateCreated,
		// Files和TotalSize字段已从API中移除，现在由服务端管理
		// 设置默认值
		Files:     []byte("{}"),
		TotalSize: 0,
	}

	// 验证源实体
	if validateSourceEntityErr := domain.ValidateModelRevisionSourceEntity(sourceEntity); validateSourceEntityErr != nil {
		// MANUAL_UPLOAD 方式下，source 验证失败应该报错
		if domain.IsValidationError(validateSourceEntityErr) {
			return nil, errors.NewRPCErrorf(
				codes.ModelRepoRevisionManualUploadFailed,
				"source entity validation failed for manual upload: %v",
				validateSourceEntityErr,
			)
		}
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoRevisionManualUploadFailed,
			"source entity validation error for manual upload: %v",
			validateSourceEntityErr,
		)
	}

	return sourceEntity, nil
}

// setupProjectShare 设置项目级别分享
// 将复杂的项目分享逻辑提取为独立方法，减少嵌套复杂度
func (b *modelRevisionBusiness) setupProjectShare(
	ctx context.Context,
	tx *gorm.DB,
	req *api.ShareModelRevisionRequest,
	newModelEntity *domain.ModelEntity,
) error {
	if req.ScopeID == nil {
		tx.Rollback()
		return errors.NewRPCErrorf(codes.InvalidArguments, "scope_id is required for project share")
	}

	// 项目级别分享
	newModelEntity.OwnerType = int32(types.OwnerTypeProject)

	// 设置项目ID
	projectID, parseProjectIDErr := types.ParseUUID(*req.ScopeID)
	if parseProjectIDErr != nil {
		tx.Rollback()
		return errors.NewRPCErrorf(codes.InvalidArguments, "invalid project id: %v", parseProjectIDErr)
	}
	newModelEntity.ProjectID = &projectID

	// 项目级别分享需要设置OrganizationID（通过ExternalClient获取）
	projects, err := b.externalClient.GetProjectsWithIDs(ctx, []types.UUID{projectID})
	if err != nil {
		tx.Rollback()
		return errors.NewRPCErrorf(codes.InvalidArguments, "failed to get project organization: %v", err)
	}
	if len(projects) == 0 {
		tx.Rollback()
		return errors.NewRPCErrorf(codes.InvalidArguments, "project not found: %s", projectID.String())
	}

	// 从项目信息中获取组织ID
	if !projects[0].ParentID.IsEmpty() {
		newModelEntity.OrganizationID = &projects[0].ParentID
	}

	return nil
}

// UpdateModelRevisionReadme 更新模型版本README
//
//nolint:gocyclo // 函数包含复杂的README更新逻辑，包括权限检查和内容验证，复杂度较高但逻辑清晰
func (b *modelRevisionBusiness) UpdateModelRevisionReadme(
	ctx context.Context,
	req *api.UpdateModelRevisionReadmeRequest,
) error {
	if req == nil {
		return errors.NewRPCErrorf(codes.InvalidArguments, "update model revision readme request is nil")
	}
	if req.ModelID == "" {
		return errors.NewRPCErrorf(codes.InvalidArguments, "model id is empty")
	}
	if req.RevisionID == "" {
		return errors.NewRPCErrorf(codes.InvalidArguments, "revision id is empty")
	}

	// 解析模型UUID
	modelUUID, parseModelUUIDErr := types.ParseUUID(req.ModelID)
	if parseModelUUIDErr != nil {
		return errors.NewRPCErrorf(codes.InvalidArguments, "invalid model id: %v", parseModelUUIDErr)
	}

	// 解析版本UUID
	revisionUUID, parseRevisionUUIDErr := types.ParseUUID(req.RevisionID)
	if parseRevisionUUIDErr != nil {
		return errors.NewRPCErrorf(codes.InvalidArguments, "invalid revision id: %v", parseRevisionUUIDErr)
	}

	// 获取用户信息和管理模式
	header, ok := types.HeaderFromContext(ctx)
	if !ok {
		return errors.NewRPCErrorf(codes.InvalidArguments, "failed to get header from context")
	}
	userID, currentOrgUUID, currentProjectUUID, _ := types.GetHeaderInfo(header)
	inManagementMode := false
	if header.Context != nil {
		inManagementMode = header.Context.GetInManagementMode()
	}

	// 获取现有的模型版本
	existingRevision, getRevisionErr := b.revisionRepo.GetModelRevisionByID(ctx, b.db, &revisionUUID)
	if getRevisionErr != nil {
		if stderrors.Is(getRevisionErr, domain.ErrEntityNotFound) {
			return errors.NewRPCErrorf(codes.ModelRepoRevisionNotFound, "model revision not found")
		}
		return errors.NewRPCErrorf(codes.UnknownInternalError, "failed to get model revision: %v", getRevisionErr)
	}

	// 验证版本是否属于指定的模型
	if existingRevision.ModelID != modelUUID {
		return errors.NewRPCErrorf(codes.InvalidArguments, "revision does not belong to the specified model")
	}

	// 获取模型信息以进行权限检查
	modelEntity, getModelErr := b.modelRepo.GetModelByID(ctx, b.db, &modelUUID)
	if getModelErr != nil {
		if stderrors.Is(getModelErr, domain.ErrEntityNotFound) {
			return errors.NewRPCErrorf(codes.ModelRepoModelNotFound, "model not found")
		}
		return errors.NewRPCErrorf(codes.ModelRepoFailOnDBOperations, "failed to get model: %v", getModelErr)
	}

	// 检查模型版本更新权限
	if err := checkModelUpdatePermission(ctx, modelEntity, userID, currentOrgUUID, currentProjectUUID, inManagementMode, b.externalClient); err != nil {
		return err
	}

	// 应用README更新请求到现有实体
	b.revisionMapper.UpdateRevisionReadmeRequestToEntity(req, existingRevision)

	// 调用Repository层更新模型版本
	_, updateRevisionErr := b.revisionRepo.UpdateModelRevision(ctx, b.db, existingRevision)
	if updateRevisionErr != nil {
		return errors.NewRPCErrorf(codes.UnknownInternalError, "failed to update model revision: %v", updateRevisionErr)
	}

	// 检查当前revision是否为模型的最新版本，如果是则同步更新模型的readme
	latestRevision, getLatestErr := b.revisionRepo.GetLatestModelRevision(ctx, b.db, &modelUUID)
	if getLatestErr != nil {
		// 如果获取最新版本失败，记录错误但不影响revision更新
		trace.GetLogger(ctx).Warnf("failed to get latest revision for model %s: %v", modelUUID, getLatestErr)
	} else if latestRevision != nil && latestRevision.ID == revisionUUID {
		// 当前revision是最新版本，同步更新模型的readme
		modelEntity.Readme = existingRevision.Readme
		_, updateModelErr := b.modelRepo.UpdateModel(ctx, b.db, modelEntity)
		if updateModelErr != nil {
			// 如果模型readme更新失败，记录错误但不影响revision更新
			trace.GetLogger(ctx).Warnf("failed to sync model readme for model %s: %v", modelUUID, updateModelErr)
		} else {
			trace.GetLogger(ctx).Infof("successfully synced model readme for model %s from latest revision %s", modelUUID, revisionUUID)
		}
	}

	return nil
}

// BatchGetModelRevisionQuotaUsages 获取全量模型版本配额占用情况
// 返回所有已分配配额的模型版本的配额占用情况
// 参数:
//   - ctx: 请求上下文
//
// 返回:
//   - *api.BatchGetModelRevisionQuotaUsagesResponse: 配额占用情况响应
//   - error: 查询失败时的错误信息
func (b *modelRevisionBusiness) BatchGetModelRevisionQuotaUsages(
	ctx context.Context,
) (*api.BatchGetModelRevisionQuotaUsagesResponse, error) {
	// 构建查询条件，只查询已分配配额的版本
	conditions := make(map[string]interface{})

	// 添加状态过滤条件：只查询已分配配额的版本
	// 包括 AVAILABLE、IMPORTING、ALLOCATED、UNAVAILABLE 和 DELETING 状态的版本
	// 注意：CREATED 状态不包含在内，因为 CREATED 状态表示刚创建但尚未分配存储配额
	// UNAVAILABLE 状态也需要包含，因为可能是从 AVAILABLE 状态转换而来，配额尚未释放
	conditions["states"] = []string{
		string(types.RevisionStateAvailable),
		string(types.RevisionStateImporting),
		string(types.RevisionStateAllocated),
		string(types.RevisionStateUnavailable),
		string(types.RevisionStateDeleting),
	}

	// 调用Repository层查询配额占用情况
	quotaUsages, err := b.revisionRepo.BatchGetModelRevisionQuotaUsages(ctx, b.db, conditions)
	if err != nil {
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"failed to get model revision quota usage: %v",
			err,
		)
	}

	// 直接返回，无需转换（因为都是 domain.ModelRevisionQuotaUsage 类型）
	return &api.BatchGetModelRevisionQuotaUsagesResponse{
		QuotaUsages: quotaUsages,
	}, nil
}

// BatchGetModelRevisionPaths 批量查询模型版本路径信息
// 根据版本ID列表批量查询模型版本的基本信息，包括模型ID、版本ID和文件挂载路径
//
// 业务流程:
// 1. 参数验证 - 验证请求参数的完整性和有效性
// 2. 数据查询 - 调用Repository层进行批量查询
// 3. 数据转换 - 将Domain实体转换为API响应格式
// 4. 结果处理 - 区分找到和未找到的版本ID
//
// 参数:
//   - ctx: 请求上下文
//   - req: 批量查询请求，包含版本ID列表
//
// 返回:
//   - *api.BatchPreCheckRevisionInfoResponse: 批量查询响应，包含版本信息列表和未找到的ID列表
//   - error: 查询失败时的错误信息
//
//nolint:funlen // 函数长度较长，但逻辑清晰，无需拆分
func (b *modelRevisionBusiness) BatchPreCheckRevisionInfo(
	ctx context.Context,
	req *api.BatchPreCheckRevisionInfoRequest,
) (*api.BatchPreCheckRevisionInfoResponse, error) {
	if req == nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "batch get model revision info request is nil")
	}

	if len(req.RevisionIDs) == 0 {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "revision ids list is empty")
	}

	// 获取用户信息进行权限检查
	header, ok := types.HeaderFromContext(ctx)
	if !ok {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "failed to get header from context")
	}

	userID, orgUUID, projectUUID, traceID := types.GetHeaderInfo(header)

	// 设置trace信息
	ctx = trace.SetTraceInfo(ctx, traceID, userID)

	trace.GetLogger(ctx).Infof("BatchPreCheckRevisionInfo: userID=%d, orgID=%s, projectID=%s, revisionCount=%d",
		userID, orgUUID.String(), projectUUID.String(), len(req.RevisionIDs))

	// 先获取版本对应的模型信息（按OwnerType分类）
	modelInfosByOwnerType, err := b.revisionRepo.GetModelInfosInGroupByRevisionIDs(ctx, b.db, req.RevisionIDs)
	if err != nil {
		trace.GetLogger(ctx).Errorf("Failed to get model infos for revisions: %v", err)
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"failed to get model infos for revisions: %v",
			err,
		)
	}

	totalModels := len(modelInfosByOwnerType.UserModels) + len(modelInfosByOwnerType.ProjectModels) +
		len(modelInfosByOwnerType.OrganizationModels) + len(modelInfosByOwnerType.PlatformModels)
	trace.GetLogger(ctx).Infof("Found %d models for %d revisions (User:%d, Project:%d, Org:%d, Platform:%d)",
		totalModels, len(req.RevisionIDs),
		len(modelInfosByOwnerType.UserModels), len(modelInfosByOwnerType.ProjectModels),
		len(modelInfosByOwnerType.OrganizationModels), len(modelInfosByOwnerType.PlatformModels))

	// 按不同OwnerType批量检查权限
	if err := batchCheckModelPermissionsBasedOnOwnertype(ctx, modelInfosByOwnerType, userID, orgUUID, projectUUID, domain.PermissionViewSharedModel, b.externalClient); err != nil {
		trace.GetLogger(ctx).Errorf("Permission check failed: %v", err)
		return nil, err
	}

	trace.GetLogger(ctx).Infof("Permission check passed for %d models", totalModels)

	// 调用Repository层进行批量查询
	revisionInfos, err := b.revisionRepo.BatchPreCheckRevisionInfo(ctx, b.db, req.RevisionIDs, req.IncludeModel)
	if err != nil {
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoRevisionGetFailed,
			"failed to batch precheck model revision info: %v",
			err,
		)
	}

	// 检查所有版本状态，如果有任意个不是Available，则返回失败
	var unavailableRevisions []string
	var unavailableDetails []string
	for _, info := range revisionInfos {
		if info.State != string(types.RevisionStateAvailable) {
			unavailableRevisions = append(unavailableRevisions, info.RevisionID)
			unavailableDetails = append(
				unavailableDetails,
				fmt.Sprintf("RevisionID=%s, State=%s", info.RevisionID, info.State),
			)
		}
	}

	// 如果有不可用的版本，返回失败
	if len(unavailableRevisions) > 0 {
		trace.GetLogger(ctx).Warnf("Precheck failed: %d revisions are not available", len(unavailableRevisions))
		trace.GetLogger(ctx).Warnf("Unavailable revision IDs: %v", unavailableRevisions)
		trace.GetLogger(ctx).Warnf("Unavailable revision details: %v", unavailableDetails)
		return &api.BatchPreCheckRevisionInfoResponse{
			RevisionInfos: []*domain.ModelRevisionInfo{},
			Success:       false,
		}, nil
	}

	trace.GetLogger(ctx).Infof("All %d revisions are available, precheck passed", len(revisionInfos))

	// 将相对路径格式化为带 hostpath 前缀的完整路径
	apiRevisionInfos := make([]*domain.ModelRevisionInfo, len(revisionInfos))
	for i, info := range revisionInfos {
		// 将 FileMountPath 从相对路径格式化为带协议前缀的完整路径
		var formattedFileMountPath string
		if info.FileMountPath != "" {
			formattedFileMountPath = mapper.FormatProtocolPathForAPI(info.FileMountPath, mapper.ModelPathTypeMount)
		}
		apiRevisionInfos[i] = &domain.ModelRevisionInfo{
			RevisionID:    info.RevisionID,
			ModelID:       info.ModelID,
			FileMountPath: formattedFileMountPath,
			State:         info.State,
			SourceName:    info.SourceName,
			ModelType:     info.ModelType,
			ModelUsage:    info.ModelUsage,
			ModelLanguage: info.ModelLanguage,
			ModelSpecs:    info.ModelSpecs,
		}
	}

	return &api.BatchPreCheckRevisionInfoResponse{
		RevisionInfos: apiRevisionInfos,
		Success:       true,
	}, nil
}

// GetDB 获取数据库连接
func (b *modelRevisionBusiness) GetDB() *gorm.DB {
	return b.db
}

// updateModelStateBasedOnRevisions 根据模型的所有版本状态更新模型状态
// 这个函数实现了版本状态和模型状态的关系逻辑
//
// 状态关系规则:
// 1. 如果模型有任何一个版本是AVAILABLE → 模型状态应该是AVAILABLE
// 2. 如果没有AVAILABLE，模型有任何一个版本是IMPORTING → 模型状态应该是IMPORTING
// 3. 如果没有AVAILABLE和IMPORTING，模型有任何版本是UNAVAILABLE → 模型状态应该是UNAVAILABLE
// 4. 如果模型所有版本都是DELETING → 模型状态应该是DELETING
//
// 参数:
//   - ctx: 上下文
//   - tx: 数据库事务
//   - modelID: 模型ID
//
// 返回:
//   - error: 更新失败时的错误信息
//
//nolint:gocyclo,nestif // 函数复杂度较高，但状态判断逻辑需要多个条件分支，逻辑清晰
func (b *modelRevisionBusiness) updateModelStateBasedOnRevisions(
	ctx context.Context,
	tx *gorm.DB,
	modelID types.UUID,
) error {
	// 通过repo层获取模型的所有版本状态
	revisionStates, err := b.revisionRepo.GetModelRevisionStates(ctx, tx, modelID)
	if err != nil {
		return fmt.Errorf("failed to get revision states: %w", err)
	}

	// 如果没有版本，保持模型当前状态不变
	if len(revisionStates) == 0 {
		trace.GetLogger(ctx).Infof("no active revisions found for model %s, keeping current model state", modelID)
		return nil
	}

	// 根据版本状态确定模型状态
	var newModelState types.ModelState

	// 统计各种状态的版本数量
	hasAvailable := false
	hasImporting := false
	hasUnavailable := false
	hasAllocated := false
	hasCreated := false
	hasDeleting := false
	deletingCount := 0
	totalCount := len(revisionStates)
	var unknownStates []string // 记录未知状态，用于错误报告

	for _, state := range revisionStates {
		switch state {
		case string(types.RevisionStateCreated):
			hasCreated = true
		case string(types.RevisionStateAllocated):
			hasAllocated = true
		case string(types.RevisionStateImporting):
			hasImporting = true
		case string(types.RevisionStateAvailable):
			hasAvailable = true
		case string(types.RevisionStateUnavailable):
			hasUnavailable = true
		case string(types.RevisionStateDeleting):
			hasDeleting = true
			deletingCount++
		default:
			// 记录未知状态
			if state == "" {
				unknownStates = append(unknownStates, "(empty)")
			} else {
				unknownStates = append(unknownStates, state)
			}
		}
	}

	// 如果存在未知状态，报错
	if len(unknownStates) > 0 {
		return fmt.Errorf(
			"model %s has revisions with unknown states: %v (revision states: %v)",
			modelID, unknownStates, revisionStates,
		)
	}

	// 按优先级确定模型状态（从高到低）：
	// 1. AVAILABLE - 最高优先级，表示有可用版本
	// 2. IMPORTING - 第二优先级，因为 IMPORTING 状态都是在 ALLOCATED 之后的
	// 3. ALLOCATED - 第三优先级，表示已分配配额但尚未开始导入
	// 4. CREATED - 第四优先级，比 UNAVAILABLE 高，表示刚创建但尚未分配配额
	// 5. UNAVAILABLE - 第五优先级，表示不可用状态
	// 6. DELETING - 最低优先级，只有当所有版本都是 DELETING 时才使用
	if hasAvailable {
		newModelState = types.ModelStateAvailable
	} else if hasImporting {
		// IMPORTING 优先级高于 ALLOCATED，因为 IMPORTING 状态都是在 ALLOCATED 之后的
		newModelState = types.ModelStateImporting
	} else if hasAllocated {
		newModelState = types.ModelStateAllocated
	} else if hasCreated {
		// CREATED 优先级高于 UNAVAILABLE
		newModelState = types.ModelStateCreated
	} else if hasUnavailable {
		newModelState = types.ModelStateUnavailable
	} else if hasDeleting && deletingCount == totalCount {
		// 只有当所有版本都是 DELETING 时，模型状态才是 DELETING
		newModelState = types.ModelStateDeleting
	} else {
		// 如果所有条件都不满足，说明数据异常，应该报错而不是设置为 UNAVAILABLE（会占用配额）
		return fmt.Errorf(
			"cannot determine model state for model %s: no valid revision states found (revision states: %v, hasAvailable=%v, hasImporting=%v, hasAllocated=%v, hasCreated=%v, hasUnavailable=%v, hasDeleting=%v, deletingCount=%d, totalCount=%d)",
			modelID, revisionStates, hasAvailable, hasImporting, hasAllocated, hasCreated, hasUnavailable, hasDeleting, deletingCount, totalCount,
		)
	}

	// 通过repo层更新模型状态
	err = b.modelRepo.UpdateModelState(ctx, tx, modelID, newModelState)
	if err != nil {
		return fmt.Errorf("failed to update model state to %s: %w", newModelState, err)
	}

	trace.GetLogger(ctx).Infof("updated model %s state to %s based on revision states: %v",
		modelID, newModelState, revisionStates)

	return nil
}

// validateShareScopeRules 验证分享范围规则
// 规则：
// 1. 源空间和目标空间不能相同
// 2. 只能往更大的范围分享（平台 > 组织 > 项目）
// 3. 平台共享模型不能分享
// 4. 组织共享模型不能往项目层级分享
func (b *modelRevisionBusiness) validateShareScopeRules(
	sourceModel *domain.ModelEntity,
	targetShareScope string,
	targetScopeID *string,
) error {
	// 确定源模型的分享范围
	sourceScope := b.determineSourceModelScope(sourceModel)

	// 确定目标分享范围
	targetScope := b.determineTargetShareScope(targetShareScope)

	// 规则1: 源空间和目标空间不能相同
	if b.isSameScope(sourceModel, targetShareScope, targetScopeID) {
		return errors.NewRPCErrorf(
			codes.ModelRepoRevisionShareScopeInvalid,
			"cannot share to the same scope: source and target scopes are identical",
		)
	}

	// 规则2: 平台级别模型不能分享
	if sourceScope == types.PlatformLevel {
		return errors.NewRPCErrorf(
			codes.ModelRepoRevisionShareNotAllowed,
			"platform level models cannot be shared",
		)
	}

	// 规则3: 任何模型不能分享到用户级别
	if targetScope == types.UserLevel {
		return errors.NewRPCErrorf(
			codes.ModelRepoRevisionShareNotAllowed,
			"models cannot be shared to user level",
		)
	}

	// 规则4: 只能往平级或更大范围分享，如果平级则目标区域ID不能与原模型ID相同
	if !b.isValidShareDirection(sourceScope, targetScope, sourceModel, targetScopeID) {
		return errors.NewRPCErrorf(
			codes.ModelRepoRevisionShareDirectionInvalid,
			"invalid share direction: cannot share from %s to %s. Only sharing to same or larger scopes is allowed, and target scope ID must be different from source",
			sourceScope,
			targetScope,
		)
	}

	return nil
}

// determineSourceModelScope 确定源模型的分享范围
func (b *modelRevisionBusiness) determineSourceModelScope(sourceModel *domain.ModelEntity) string {
	// 根据OwnerType和ID字段确定源模型的分享范围
	switch sourceModel.OwnerType {
	case int32(types.OwnerTypePlatform):
		return types.PlatformLevel // 平台级别对应公开分享
	case int32(types.OwnerTypeOrganization):
		return types.OrganizationLevel
	case int32(types.OwnerTypeProject):
		return types.ProjectLevel
	case int32(types.OwnerTypeUser):
		return types.UserLevel
	default:
		return types.UnknownLevel
	}
}

// determineTargetShareScope 确定目标分享范围
func (b *modelRevisionBusiness) determineTargetShareScope(shareScope string) string {
	switch shareScope {
	case types.PlatformLevel:
		return types.PlatformLevel
	case types.OrganizationLevel:
		return types.OrganizationLevel
	case types.ProjectLevel:
		return types.ProjectLevel
	default:
		return types.UnknownLevel
	}
}

// isValidShareDirection 验证分享方向是否有效
// 有效的分享方向：user -> project -> organization -> platform
// 可以往平级或更大范围分享，但不能往更小范围分享
// 如果平级，目标区域ID不能与原模型的ID相同
// 注意：平台级模型不能被共享，用户级不会作为目标
func (b *modelRevisionBusiness) isValidShareDirection(
	sourceScope, targetScope string,
	sourceModel *domain.ModelEntity,
	targetScopeID *string,
) bool {
	// 定义分享范围层级（数字越大，范围越大）
	// 用户级别只能作为源，不能作为目标
	scopeLevels := map[string]int{
		types.UserLevel:         1,
		types.ProjectLevel:      2,
		types.OrganizationLevel: 3,
		types.PlatformLevel:     4,
	}

	sourceLevel, sourceExists := scopeLevels[sourceScope]
	targetLevel, targetExists := scopeLevels[targetScope]

	// 如果范围未知，不允许分享
	if !sourceExists || !targetExists {
		return false
	}

	// 如果是平级分享，检查目标区域ID是否与原模型ID不同
	if targetLevel == sourceLevel {
		if targetLevel == 1 || sourceLevel == 4 {
			return false
		}
		return b.isDifferentScopeID(sourceModel, targetScope, targetScopeID)
	}

	// 否则，目标范围必须大于源范围
	return targetLevel > sourceLevel
}

// isDifferentScopeID 检查目标区域ID是否与原模型ID不同
// 用于平级分享时的ID比较
func (b *modelRevisionBusiness) isDifferentScopeID(
	sourceModel *domain.ModelEntity,
	targetScope string,
	targetScopeID *string,
) bool {
	if targetScopeID == nil {
		return true // 如果没有目标ID，认为不同
	}

	targetID, parseErr := types.ParseUUID(*targetScopeID)
	if parseErr != nil {
		return true // 如果解析失败，认为不同
	}

	// 根据源模型类型和目标分享范围进行比较
	switch targetScope {
	case types.ProjectLevel:
		// 项目级分享：比较项目ID
		if sourceModel.ProjectID != nil {
			return *sourceModel.ProjectID != targetID
		}
		return true // 源模型没有项目ID，认为不同

	case types.OrganizationLevel:
		// 组织级分享：比较组织ID
		if sourceModel.OrganizationID != nil {
			return *sourceModel.OrganizationID != targetID
		}
		return true // 源模型没有组织ID，认为不同

	default:
		return true // 未知范围，认为不同
	}
}

// isSameScope 判断源模型和目标分享范围是否相同
// 通过比较具体的组织ID、项目ID来判断，而不是仅仅比较分享级别
func (b *modelRevisionBusiness) isSameScope(
	sourceModel *domain.ModelEntity,
	targetShareScope string,
	targetScopeID *string,
) bool {
	// 如果目标分享范围是公开分享，源模型也必须是平台级别
	if targetShareScope == types.PlatformLevel {
		return sourceModel.OwnerType == int32(types.OwnerTypePlatform)
	}

	// 如果目标分享范围是组织级别
	if targetShareScope == types.OrganizationLevel {
		// 源模型必须是组织级别，且组织ID相同
		if sourceModel.OwnerType != int32(types.OwnerTypeOrganization) {
			return false
		}
		if targetScopeID == nil || sourceModel.OrganizationID == nil {
			return false
		}
		return sourceModel.OrganizationID.String() == *targetScopeID
	}

	// 如果目标分享范围是项目级别
	if targetShareScope == types.ProjectLevel {
		// 源模型必须是项目级别，且项目ID相同
		if sourceModel.OwnerType != int32(types.OwnerTypeProject) {
			return false
		}
		if targetScopeID == nil || sourceModel.ProjectID == nil {
			return false
		}
		return sourceModel.ProjectID.String() == *targetScopeID
	}

	return false
}

// processOrphanedSourcesInRevision 处理版本删除中的孤儿源数据
func (b *modelRevisionBusiness) processOrphanedSourcesInRevision(
	ctx context.Context,
	tx *gorm.DB,
	orphanedSourceIDs []string,
) {
	trace.GetLogger(ctx).
		Infof("processOrphanedSourcesInRevision: Found %d orphaned sources: %v", len(orphanedSourceIDs), orphanedSourceIDs)
	if len(orphanedSourceIDs) == 0 {
		return
	}

	// 只标记 source 为 deleting，不删除 job（job 在真正删除 source 时删除）
	markSourceErr := b.revisionRepo.BatchMarkSourcesAsState(
		ctx,
		tx,
		orphanedSourceIDs,
		types.RevisionSourceStateDeleting,
	)
	if markSourceErr != nil {
		trace.GetLogger(ctx).
			Errorf("processOrphanedSourcesInRevision: failed to mark orphaned sources as deleting: %v", markSourceErr)

		// 不返回错误，继续删除流程
	} else {
		trace.GetLogger(ctx).Infof("processOrphanedSourcesInRevision: marked %d orphaned sources as deleting", len(orphanedSourceIDs))
	}
}

// ImportMethodResult 导入方法处理结果，包含实际使用的存储大小和工单ID
type ImportMethodResult struct {
	ActualSize int64  // 实际使用的存储大小（字节）
	TicketID   string // 工单ID（仅ManualUpload时返回）
}

// handleImportMethodForRevision 处理版本创建后的导入方法
// 根据不同的导入方式进行相应的业务处理（下载、复制、另存为）
// 包括配额扣除、worker调用、工单系统等
//
// 业务逻辑:
// 1. Download模式: 获取模型大小 → 扣除配额 → 启动异步下载任务
// 2. ManualUpload模式: 使用预估大小 → 扣除配额 → 对接工单系统
// 3. SaveAs模式: 获取本地模型大小 → 扣除配额 → 启动异步复制任务
//
// 参数:
//   - ctx: 上下文
//   - header: 请求头信息
//   - req: 创建版本请求
//   - modelID: 模型ID
//   - revisionID: 版本ID
//
// 返回:
//   - actualSize: 实际使用的存储大小（字节）
//   - error: 处理失败时的错误信息
func (b *modelRevisionBusiness) handleImportMethodForRevision(
	ctx context.Context,
	tx *gorm.DB,
	header *common.Header,
	req *api.CreateModelRevisionRequest,
	modelID, revisionID types.UUID,
	modelEntity *domain.ModelEntity,
) (*ImportMethodResult, error) {
	// 根据用户选择的导入方法执行相应的处理逻辑
	switch req.Revision.ImportMethod {
	case types.ImportMethodDownload:
		// Download: 获取模型大小，扣除配额，启动异步下载任务
		actualSize, err := b.handleDownloadMethodForRevision(ctx, tx, header, req, modelID, revisionID, modelEntity)
		if err != nil {
			return nil, err
		}
		return &ImportMethodResult{ActualSize: actualSize}, nil
	case types.ImportMethodManualUpload:
		// ManualUpload: 使用预估大小，扣除配额，对接工单系统
		actualSize, ticketID, err := b.handleManualUploadMethodForRevision(
			ctx,
			header,
			req,
			modelID,
			revisionID,
			modelEntity,
		)
		if err != nil {
			return nil, err
		}
		return &ImportMethodResult{ActualSize: actualSize, TicketID: ticketID}, nil
	case types.ImportMethodSaveAs:
		// SaveAs: 获取本地模型大小，扣除配额，复制文件到平台管理目录
		actualSize, err := b.handleSaveAsMethodForRevision(ctx, header, req, modelID, revisionID, modelEntity)
		if err != nil {
			return nil, err
		}
		return &ImportMethodResult{ActualSize: actualSize}, nil
	default:
		// 不支持的导入方法
		return nil, errors.NewRPCErrorf(
			codes.InvalidArguments,
			"unsupported import method: %v",
			req.Revision.ImportMethod,
		)
	}
}

// handleDownloadMethodForRevision 处理版本创建后的下载导入方法
// 实现从外部平台（HuggingFace、ModelScope等）下载模型文件的完整流程
//
// 业务流程:
// 1. 验证模型源信息完整性（source_website、source_model_id）
// 2. 构造源信息映射，包含网站、模型ID、版本信息
// 3. 调用worker获取下载模型的实际大小
// 4. 验证模型大小有效性（必须大于0）
// 5. 扣除存储配额（如果配额不足则失败）
// 6. 调用worker启动异步下载任务
// 7. 如果下载任务启动失败，释放已扣除的配额
//
// 错误处理:
// - 源信息不完整: 返回InvalidArguments错误
// - 模型大小获取失败: 返回RevisionCreateFailed错误
// - 配额不足: 返回RevisionCreateFailed错误
// - 下载任务启动失败: 释放配额并返回DownloadFailed错误
//
// 参数:
//   - ctx: 上下文
//   - header: 请求头信息
//   - req: 创建版本请求
//   - modelID: 模型ID
//   - revisionID: 版本ID
//
// 返回:
//   - actualSize: 实际下载的模型大小（字节）
//   - error: 处理失败时的错误信息
func (b *modelRevisionBusiness) handleDownloadMethodForRevision(
	ctx context.Context,
	tx *gorm.DB,
	header *common.Header,
	req *api.CreateModelRevisionRequest,
	modelID, revisionID types.UUID,
	modelEntity *domain.ModelEntity,
) (int64, error) {
	_ = tx

	// 使用传入的模型实体，避免重复查询
	trace.GetLogger(ctx).Debugf("Using provided model entity for download method: modelID=%s", modelID.String())
	if modelEntity == nil {
		return 0, errors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"model entity is required for download method",
		)
	}

	// 验证下载源信息的完整性
	if modelEntity.SourceWebsite == nil || *modelEntity.SourceWebsite == "" ||
		modelEntity.SourceModelID == nil || *modelEntity.SourceModelID == "" {
		return 0, errors.NewRPCErrorf(
			codes.InvalidArguments,
			"source_website and source_model_id are required for download method",
		)
	}

	// 构造源信息
	sourceInfo := map[string]interface{}{
		"source_website":  *modelEntity.SourceWebsite,
		"source_model_id": *modelEntity.SourceModelID,
		"source_version":  req.Revision.SourceVersion,
	}

	// 1. 调用worker获取下载模型的大小
	trace.GetLogger(ctx).Infof("Getting download model size for source: %+v", sourceInfo)
	actualSize, err := b.workerClient.GetDownloadModelSize(ctx, header, sourceInfo)
	if err != nil {
		return 0, errors.NewRPCErrorf(
			codes.ModelRepoRevisionCreateFailed,
			"failed to get download model size: %v",
			err,
		)
	}

	trace.GetLogger(ctx).
		Infof("Download model size obtained: %d bytes (%.2f MB)", actualSize, float64(actualSize)/(1024*1024))

	if actualSize <= 0 {
		return 0, errors.NewRPCErrorf(
			codes.ModelRepoRevisionCreateFailed,
			"invalid model size: %d",
			actualSize,
		)
	}

	// 2. 扣除存储配额（配额管理客户端必须配置）
	if b.quotaClient == nil {
		return 0, errors.NewRPCErrorf(
			codes.ModelRepoRevisionCreateFailed,
			"quota client is not configured, cannot deduct storage quota",
		)
	}

	// 扣除存储配额
	if err := b.deductQuotaForRevision(ctx, revisionID, actualSize, modelEntity); err != nil {
		return 0, err
	}

	// 3. 调用worker启动下载任务
	err = b.workerClient.DownloadModel(
		ctx,
		header,
		&modelID,
		&revisionID,
		string(types.ImportMethodDownload),
		sourceInfo,
	)
	if err != nil {
		// 下载任务启动失败，需要释放已扣除的配额
		if b.quotaClient != nil {
			if releaseErr := b.releaseQuotaForRevision(ctx, revisionID, modelEntity); releaseErr != nil {
				trace.GetLogger(ctx).
					Errorf("Failed to release storage quota after download task failure: %v", releaseErr)
			}
		}
		return 0, errors.NewRPCErrorf(
			codes.ModelRepoRevisionDownloadFailed,
			"failed to start download task: %v",
			err,
		)
	}

	// 下载任务已启动，返回实际大小
	return actualSize, nil
}

// handleManualUploadMethodForRevision 处理版本创建后的手动上传导入方法
// 实现手动上传模型文件的完整流程，通过模型导入工单系统进行异步处理
//
// 业务流程:
// 1. 验证upload_estimated_size字段存在且有效（必须大于0）
// 2. 使用预估大小扣除存储配额（如果配额不足则失败）
// 3. 对接工单系统创建模型导入工单
// 4. 如果工单创建失败，释放已扣除的配额
//
// 注意事项:
// - 手动上传使用预估大小进行配额扣除，实际大小可能不同
// - 模型导入工单系统负责处理实际的文件上传和验证
// - 上传完成后需要更新实际的文件大小和配额使用情况
//
// 错误处理:
// - 预估大小缺失或无效: 返回InvalidArguments错误
// - 配额不足: 返回RevisionCreateFailed错误
// - 工单创建失败: 释放配额并返回相应错误
//
// 参数:
//   - ctx: 上下文
//   - header: 请求头信息
//   - req: 创建版本请求
//   - modelID: 模型ID
//   - revisionID: 版本ID
//
// 返回:
//   - actualSize: 预估的模型大小（字节）
//   - ticketID: 工单ID
//   - error: 处理失败时的错误信息
func (b *modelRevisionBusiness) handleManualUploadMethodForRevision(
	ctx context.Context,
	header *common.Header,
	req *api.CreateModelRevisionRequest,
	modelID, revisionID types.UUID,
	modelEntity *domain.ModelEntity,
) (int64, string, error) {
	_ = header
	_ = modelID
	_ = revisionID

	// 验证Manual upload时upload_estimated_size字段必须存在且格式正确
	if req.Revision.UploadEstimatedSize == nil {
		return 0, "", errors.NewRPCErrorf(
			codes.InvalidArguments,
			"upload_estimated_size is required for manual upload",
		)
	}

	estimatedSize := *req.Revision.UploadEstimatedSize
	if estimatedSize <= 0 {
		return 0, "", errors.NewRPCErrorf(
			codes.InvalidArguments,
			"upload_estimated_size must be greater than 0, got: %d",
			estimatedSize,
		)
	}

	// 扣除存储配额（配额管理客户端必须配置）
	if b.quotaClient == nil {
		return 0, "", errors.NewRPCErrorf(
			codes.ModelRepoRevisionCreateFailed,
			"quota client is not configured, cannot deduct storage quota",
		)
	}

	// 扣除存储配额
	if err := b.deductQuotaForRevision(ctx, revisionID, estimatedSize, modelEntity); err != nil {
		return 0, "", err
	}

	// 对接工单系统，创建工单
	if b.ticketClient == nil {
		// 工单客户端未配置，释放已扣除的配额
		if releaseErr := b.releaseQuotaForRevision(ctx, revisionID, modelEntity); releaseErr != nil {
			trace.GetLogger(ctx).
				Errorf("Failed to release storage quota after ticket client unavailable: %v", releaseErr)
		}
		return 0, "", errors.NewRPCErrorf(
			codes.ModelRepoRevisionCreateFailed,
			"ticket client is not configured, cannot create import ticket",
		)
	}

	// 构造工单标题和描述
	title := fmt.Sprintf("模型导入工单 - %s", modelEntity.Name)

	// 处理UploadModelID，可能为nil
	uploadModelID := ""
	if req.Revision.UploadModelID != nil {
		uploadModelID = *req.Revision.UploadModelID
	}

	description := fmt.Sprintf("模型ID: %s\n版本ID: %s\n预估大小: %d bytes (%.2f MB)\n上传模型ID: %s",
		modelID.String(), revisionID.String(), estimatedSize, float64(estimatedSize)/(1024*1024), uploadModelID)
	comment := "通过手动上传方式创建模型版本"

	// 构造文件路径（使用软链接路径）
	filePath := fmt.Sprintf("/models/%s/%s", modelID.String(), revisionID.String())

	// 创建模型导入工单
	ticketID, err := b.ticketClient.CreateModelImportTicket(
		ctx,
		header,
		modelID,
		revisionID,
		filePath,
		estimatedSize,
		title,
		description,
		comment,
	)
	if err != nil {
		// 工单创建失败，释放已扣除的配额
		if releaseErr := b.releaseQuotaForRevision(ctx, revisionID, modelEntity); releaseErr != nil {
			trace.GetLogger(ctx).Errorf("Failed to release storage quota after ticket creation failure: %v", releaseErr)
		}
		return 0, "", errors.NewRPCErrorf(
			codes.ModelRepoRevisionCreateFailed,
			"failed to create model import ticket: %v",
			err,
		)
	}

	trace.GetLogger(ctx).Infof("Model import ticket created successfully: ticketID=%s, modelID=%s, revisionID=%s",
		ticketID, modelID.String(), revisionID.String())

	return estimatedSize, ticketID, nil
}

// handleSaveAsMethodForRevision 处理版本创建后的另存为导入方法
// 实现将现有模型文件另存为新版本的完整流程
//
// 业务流程:
// 1. 验证save_as_storage_path字段存在且非空
// 2. 使用API层路径验证工具验证路径格式和类型
// 3. 验证路径类型是否支持（Local、HostPath、PVC）
// 4. 调用worker获取本地模型的实际大小
// 5. 验证模型大小有效性（必须大于0）
// 6. 扣除存储配额（如果配额不足则失败）
// 7. 构造目标存储路径
// 8. 调用worker启动异步复制任务
// 9. 如果复制任务启动失败，释放已扣除的配额
//
// 路径验证:
// - 支持Local路径: 本地文件系统路径
// - 支持HostPath路径: Kubernetes HostPath卷路径
// - 支持PVC路径: Kubernetes PersistentVolumeClaim路径
// - 其他路径类型将被拒绝
//
// 错误处理:
// - 路径缺失或无效: 返回InvalidArguments错误
// - 路径类型不支持: 返回InvalidArguments错误
// - 模型大小获取失败: 返回RevisionCreateFailed错误
// - 配额不足: 返回RevisionCreateFailed错误
// - 复制任务启动失败: 释放配额并返回SaveAsFailed错误
//
// 参数:
//   - ctx: 上下文
//   - header: 请求头信息
//   - req: 创建版本请求
//   - modelID: 模型ID
//   - revisionID: 版本ID
//
// 返回:
//   - actualSize: 实际复制的模型大小（字节）
//   - error: 处理失败时的错误信息
func (b *modelRevisionBusiness) handleSaveAsMethodForRevision(
	ctx context.Context,
	header *common.Header,
	req *api.CreateModelRevisionRequest,
	modelID, revisionID types.UUID,
	modelEntity *domain.ModelEntity,
) (int64, error) {
	// 验证SaveAsStoragePath字段必须存在
	if req.Revision.SaveAsStoragePath == "" {
		return 0, errors.NewRPCErrorf(
			codes.InvalidArguments,
			"save_as_storage_path is required for save as method",
		)
	}

	sourcePath := req.Revision.SaveAsStoragePath

	// 1. 路径格式验证
	// 使用API层的路径验证工具进行严格验证
	pathValidationResult := api.ValidatePathWithRegex(sourcePath)
	if !pathValidationResult.IsValid {
		return 0, errors.NewRPCErrorf(
			codes.InvalidArguments,
			"invalid saveas_storage_path format: %s",
			pathValidationResult.ErrorMsg,
		)
	}

	// 2. 验证路径类型是否支持
	switch pathValidationResult.PathType {
	case api.PathTypeLocal, api.PathTypeHostPath, api.PathTypePVC:
		// 支持的路径类型，继续处理
	default:
		return 0, errors.NewRPCErrorf(
			codes.InvalidArguments,
			"unsupported path type for save-as operation: %s",
			api.GetPathTypeString(pathValidationResult.PathType),
		)
	}

	// 3. 调用worker获取本地模型的大小
	actualSize, err := b.workerClient.GetLocalModelSize(ctx, header, sourcePath)
	if err != nil {
		return 0, errors.NewRPCErrorf(
			codes.ModelRepoRevisionCreateFailed,
			"failed to get local model size: %v",
			err,
		)
	}

	if actualSize <= 0 {
		return 0, errors.NewRPCErrorf(
			codes.ModelRepoRevisionCreateFailed,
			"invalid model size: %d",
			actualSize,
		)
	}

	// 4. 扣除存储配额（配额管理客户端必须配置）
	if b.quotaClient == nil {
		return 0, errors.NewRPCErrorf(
			codes.ModelRepoRevisionCreateFailed,
			"quota client is not configured, cannot deduct storage quota",
		)
	}

	// 扣除存储配额
	if err := b.deductQuotaForRevision(ctx, revisionID, actualSize, modelEntity); err != nil {
		return 0, err
	}

	// 5. 构造目标路径
	targetPath := BuildUploadModelStoragePath(revisionID)

	// 6. 调用worker启动复制任务
	err = b.workerClient.CopyModel(
		ctx,
		header,
		&modelID,
		&revisionID,
		sourcePath,
		targetPath,
	)
	if err != nil {
		// 复制任务启动失败，需要释放已扣除的配额
		if b.quotaClient != nil {
			if releaseErr := b.releaseQuotaForRevision(ctx, revisionID, modelEntity); releaseErr != nil {
				trace.GetLogger(ctx).Errorf("Failed to release storage quota after copy task failure: %v", releaseErr)
			}
		}
		return 0, errors.NewRPCErrorf(
			codes.ModelRepoRevisionSaveAsFailed,
			"failed to start copy task: %v",
			err,
		)
	}

	// 复制任务已启动，返回实际大小
	trace.GetLogger(ctx).Infof(
		"Save-as task started: source=%s, target=%s, type=%s, size=%d bytes",
		sourcePath,
		targetPath,
		api.GetPathTypeString(pathValidationResult.PathType),
		actualSize,
	)

	return actualSize, nil
}

// ============================================================================
// 配额管理辅助函数
// ============================================================================

// deductQuotaForRevision 为版本扣除存储配额
// 这是一个辅助函数，用于简化配额扣除的重复逻辑
//
// 参数:
//   - ctx: 上下文
//   - revisionID: 版本ID
//   - size: 要扣除的存储大小
//   - modelEntity: 模型实体（必须提供）
//
// 返回:
//   - error: 扣除失败时的错误信息
func (b *modelRevisionBusiness) deductQuotaForRevision(
	ctx context.Context,
	revisionID types.UUID,
	size int64,
	modelEntity *domain.ModelEntity,
) error {
	// 验证模型实体必须提供
	if modelEntity == nil {
		return errors.NewRPCErrorf(
			codes.ModelRepoRevisionCreateFailed,
			"model entity is required for quota deduction",
		)
	}

	// 根据模型实体确定配额管理的拥有者信息
	trace.GetLogger(ctx).Infof("Getting quota owner info for model: ID=%s, OwnerType=%d, OwnerID=%v, ProjectID=%v",
		modelEntity.ID.String(), modelEntity.OwnerType, modelEntity.OwnerID, modelEntity.ProjectID)

	ownerType, ownerID, projectID, err := getQuotaOwnerInfoFromModelEntity(modelEntity)
	if err != nil {
		return errors.NewRPCErrorf(
			codes.ModelRepoRevisionCreateFailed,
			"failed to get quota owner info: %v",
			err,
		)
	}

	trace.GetLogger(ctx).
		Infof("Quota owner info: ownerType=%v, ownerID=%s, projectID=%s", ownerType, ownerID, projectID)
	trace.GetLogger(ctx).
		Infof("Attempting to deduct storage quota: assetType=model, assetID=%s, size=%d bytes (%.2f MB)",
			revisionID.String(), size, float64(size)/(1024*1024))

	success, err := b.quotaClient.DeductStorageQuota(
		ctx,
		ownerType,
		ownerID,
		projectID,
		"model",
		revisionID,
		size,
		false, // 不强制扣除
	)
	if err != nil {
		return errors.NewRPCErrorf(
			codes.ModelRepoRevisionCreateFailed,
			"failed to deduct storage quota: %v",
			err,
		)
	}
	if !success {
		return errors.NewRPCErrorf(
			codes.ModelRepoRevisionCreateFailed,
			"insufficient storage quota for revision creation, required: %d bytes",
			size,
		)
	}

	trace.GetLogger(ctx).
		Infof("Successfully deducted storage quota for revision %s, size: %d bytes", revisionID.String(), size)
	return nil
}

// releaseQuotaForRevision 为版本释放存储配额
// 这是一个辅助函数，用于简化配额释放的重复逻辑
//
// 参数:
//   - ctx: 上下文
//   - revisionID: 版本ID
//   - modelEntity: 模型实体（必须提供）
//
// 返回:
//   - error: 释放失败时的错误信息
func (b *modelRevisionBusiness) releaseQuotaForRevision(
	ctx context.Context,
	revisionID types.UUID,
	modelEntity *domain.ModelEntity,
) error {
	// 验证模型实体必须提供
	if modelEntity == nil {
		return errors.NewRPCErrorf(
			codes.ModelRepoRevisionCreateFailed,
			"model entity is required for quota release",
		)
	}

	// 根据模型实体确定配额管理的拥有者信息
	ownerType, ownerID, projectID, err := getQuotaOwnerInfoFromModelEntity(modelEntity)
	if err != nil {
		return errors.NewRPCErrorf(
			codes.ModelRepoRevisionCreateFailed,
			"failed to get quota owner info: %v",
			err,
		)
	}

	err = b.quotaClient.ReleaseStorageQuota(ctx, ownerType, ownerID, projectID, "model", revisionID)
	if err != nil {
		return errors.NewRPCErrorf(
			codes.ModelRepoRevisionCreateFailed,
			"failed to release storage quota: %v",
			err,
		)
	}

	trace.GetLogger(ctx).Infof("Successfully released storage quota for revision %s", revisionID.String())
	return nil
}
