package business

import (
	"context"
	stderrors "errors"
	"fmt"
	"strings"
	"time"

	interapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/domain"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/infra/clients"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/mapper"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/repo"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	"go.uber.org/zap"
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
}

// NewModelRevisionBusiness 创建模型版本业务逻辑实例
// 参数:
//   - revisionRepo: 模型版本数据访问层接口
//   - modelRepo: 模型数据访问层接口
//   - revisionMapper: 版本数据映射器
//   - modelMapper: 模型数据映射器
//   - db: GORM数据库连接实例
//   - workerClient: Worker客户端，用于文件操作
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
) ModelRevisionBusiness {
	return &modelRevisionBusiness{
		revisionRepo:   revisionRepo,
		modelRepo:      modelRepo,
		revisionMapper: revisionMapper,
		modelMapper:    modelMapper,
		db:             db,
		workerClient:   workerClient,
	}
}

// CreateModelRevision 创建模型版本
//
//nolint:gocyclo // TODO 简化逻辑
func (b *modelRevisionBusiness) CreateModelRevision(
	ctx context.Context,
	req *api.CreateModelRevisionRequest,
) (*api.CreateModelRevisionResponse, error) {
	if req == nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "create model revision request is nil")
	}
	if req.ModelID == "" {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "model id is empty")
	}

	// 解析模型UUID
	modelUUID, parseUUIDErr := types.ParseUUID(req.ModelID)
	if parseUUIDErr != nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "invalid model id: %v", parseUUIDErr)
	}

	// 权限校验 - 检查用户是否有权限在该模型下创建版本
	userInfo := getUserInfoFromContext(ctx)
	currentOrgID := getCurrentOrgIDFromContext(ctx)
	currentProjectID := getCurrentProjectIDFromContext(ctx)

	if userInfo == nil || userInfo["id"] == "" {
		return nil, errors.NewRPCErrorf(codes.Unauthenticated, "user authentication required")
	}

	// TODO: 实现模型版本创建权限校验
	// 需要检查用户是否有权限在指定模型下创建版本（通常需要写权限）
	_ = userInfo
	_ = currentOrgID
	_ = currentProjectID

	// 验证Manual upload时upload_estimated_size字段必须存在且格式正确
	if req.Revision != nil && req.Revision.ImportMethod == types.ImportMethodManualUpload {
		if req.Revision.UploadEstimatedSize == nil {
			return nil, errors.NewRPCErrorf(
				codes.InvalidArguments,
				"upload_estimated_size is required for manual upload",
			)
		}

		if *req.Revision.UploadEstimatedSize <= 0 {
			return nil, errors.NewRPCErrorf(
				codes.InvalidArguments,
				"upload_estimated_size must be greater than 0, got: %d",
				*req.Revision.UploadEstimatedSize,
			)
		}

		// 验证Manual upload时upload_model_id字段必须存在且格式正确
		if req.Revision.UploadModelID == nil {
			return nil, errors.NewRPCErrorf(
				codes.InvalidArguments,
				"upload_model_id is required for manual upload",
			)
		}

		if *req.Revision.UploadModelID == "" {
			return nil, errors.NewRPCErrorf(
				codes.InvalidArguments,
				"upload_model_id cannot be empty for manual upload",
			)
		}
	}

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

	// 在事务中创建source和revision
	transactionErr := b.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 创建ModelRevisionSourceEntity
		sourceEntity, createSourceErr := b.createRevisionSourceFromRequest(ctx, req)
		if createSourceErr != nil {
			return createSourceErr
		}
		zap.S().Debugf("Creating source entity with ID: %s", sourceEntity.ID.String())
		if createSourceDBErr := tx.Create(sourceEntity).Error; createSourceDBErr != nil {
			return errors.NewRPCErrorf(
				codes.ModelRepoRevisionCreateFailed,
				"failed to create revision source: %v",
				createSourceDBErr,
			)
		}
		zap.S().Debugf("Source entity created successfully with ID: %s", sourceEntity.ID.String())

		// 设置source_id
		entity.SourceID = sourceEntity.ID
		zap.S().Debugf("Set entity.SourceID to: %s", entity.SourceID.String())

		// 创建模型版本
		zap.S().Debugf("Creating revision entity with SourceID: %v", entity.SourceID)
		if createRevisionDBErr := tx.Create(entity).Error; createRevisionDBErr != nil {
			return errors.NewRPCErrorf(
				codes.ModelRepoRevisionCreateFailed,
				"failed to create model revision: %v",
				createRevisionDBErr,
			)
		}
		zap.S().Debug("Revision entity created successfully")

		return nil
	})
	if transactionErr != nil {
		return nil, transactionErr
	}

	return &api.CreateModelRevisionResponse{
		RevisionID: entity.ID.String(),
	}, nil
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

	// 解析UUID
	uuid, parseUUIDErr := types.ParseUUID(req.RevisionID)
	if parseUUIDErr != nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "invalid revision id: %v", parseUUIDErr)
	}

	// 权限校验 - 检查用户是否有权限访问该模型版本
	userInfo := getUserInfoFromContext(ctx)
	currentOrgID := getCurrentOrgIDFromContext(ctx)
	currentProjectID := getCurrentProjectIDFromContext(ctx)

	// TODO: 实现模型版本的权限校验
	// 需要先获取版本信息，然后检查对应模型的访问权限
	_ = userInfo
	_ = currentOrgID
	_ = currentProjectID

	// 调用Repository层获取模型版本
	entity, getRevisionErr := b.revisionRepo.GetModelRevisionByID(ctx, b.db, &uuid)
	if getRevisionErr != nil {
		if stderrors.Is(getRevisionErr, interapi.ErrNotFound) {
			return nil, errors.NewRPCErrorf(codes.ModelRepoRevisionNotFound, "model revision not found")
		}
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoRevisionGetFailed,
			"failed to get model revision: %v",
			getRevisionErr,
		)
	}

	// 将Domain实体转换为API响应
	apiRevision, mapperErr := b.revisionMapper.ToAPI(entity)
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

	// 权限校验 - 添加权限过滤条件
	userInfo := getUserInfoFromContext(ctx)
	currentOrgID := getCurrentOrgIDFromContext(ctx)
	currentProjectID := getCurrentProjectIDFromContext(ctx)

	// TODO: 根据用户权限过滤可见的模型版本
	// 需要在repo层查询时添加权限过滤条件
	_ = userInfo
	_ = currentOrgID
	_ = currentProjectID

	// 调用Repository层列出模型版本
	entities, listRevisionsErr := b.revisionRepo.ListModelRevisions(ctx, b.db, req)
	if listRevisionsErr != nil {
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoRevisionListFailed,
			"failed to list model revisions: %v",
			listRevisionsErr,
		)
	}

	// 将Domain实体列表转换为API响应
	apiRevisions, mapperErr := b.revisionMapper.ToAPIList(entities)
	if mapperErr != nil {
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoMapperToAPIFailed,
			"failed to convert entities to api: %v",
			mapperErr,
		)
	}

	// 构建分页信息
	var pagingInfo *pbcommon.PagingInfo
	if req.Paging != nil {
		pagingInfo = &pbcommon.PagingInfo{
			Page:     req.Paging.Page,
			PageSize: req.Paging.PageSize,
		}
	}

	return &api.ListModelRevisionsResponse{
		Paging:    pagingInfo,
		Revisions: apiRevisions,
	}, nil
}

// DeleteModelRevision 删除模型版本 - 实现两步删除逻辑
func (b *modelRevisionBusiness) DeleteModelRevision(ctx context.Context, id string) error {
	if id == "" {
		return errors.NewRPCErrorf(codes.InvalidArguments, "revision id is empty")
	}

	// 解析UUID
	uuid, parseUUIDErr := types.ParseUUID(id)
	if parseUUIDErr != nil {
		return errors.NewRPCErrorf(codes.InvalidArguments, "invalid revision id: %v", parseUUIDErr)
	}

	// 权限校验 - 检查用户是否有权限删除该模型版本
	userInfo := getUserInfoFromContext(ctx)
	currentOrgID := getCurrentOrgIDFromContext(ctx)
	currentProjectID := getCurrentProjectIDFromContext(ctx)

	if userInfo == nil || userInfo["id"] == "" {
		return errors.NewRPCErrorf(codes.Unauthenticated, "user authentication required")
	}

	// TODO: 实现模型版本删除权限校验
	// 需要先获取版本信息，然后检查对应模型的删除权限
	_ = userInfo
	_ = currentOrgID
	_ = currentProjectID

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

	// 第二步：设置revision状态为Deleting
	if updateStateErr := b.updateRevisionState(ctx, uuid, types.RevisionStateDeleting); updateStateErr != nil {
		zap.L().Error("failed to update revision state to deleting",
			zap.String("revision_id", id),
			zap.Error(updateStateErr))
		return errors.NewRPCErrorf(
			codes.ModelRepoRevisionDeleteFailed,
			"failed to update revision state to deleting: %v",
			updateStateErr,
		)
	}

	// 第三步：调用unmount model同步函数清理文件
	unmountErr := b.unmountModelWithRetry(ctx, revision)
	if unmountErr != nil {
		return errors.NewRPCErrorf(
			codes.ModelRepoRevisionDeleteFailed,
			"failed to unmount model files: %v",
			unmountErr,
		)
	}

	// 第四步：unmount成功，删除数据库记录
	if deleteRevisionErr := b.revisionRepo.DeleteModelRevision(ctx, b.db, &uuid); deleteRevisionErr != nil {
		return errors.NewRPCErrorf(
			codes.ModelRepoRevisionDeleteFailed,
			"failed to delete model revision from database: %v",
			deleteRevisionErr,
		)
	}

	zap.L().Info("model revision deleted successfully",
		zap.String("revision_id", id))

	return nil
}

// updateRevisionState 更新revision的状态
func (b *modelRevisionBusiness) updateRevisionState(
	ctx context.Context,
	revisionID types.UUID,
	state types.RevisionState,
) error {
	_ = ctx
	// 直接使用GORM更新revision状态
	result := b.db.WithContext(ctx).
		Model(&domain.ModelRevisionEntity{}).
		Where("id = ?", revisionID).
		Update("state", string(state))

	if result.Error != nil {
		return fmt.Errorf("failed to update revision state: %w", result.Error)
	}

	if result.RowsAffected == 0 {
		return fmt.Errorf("no revision found for revision_id: %s", revisionID)
	}

	return nil
}

// updateRevisionSourceStatus 更新revision source的状态
//
//nolint:unused // TODO 后续会用到，暂时nolint
func (b *modelRevisionBusiness) updateRevisionSourceStatus(
	ctx context.Context,
	revisionID types.UUID,
	status types.RevisionSourceStatus,
) error {
	// 直接使用GORM更新revision source状态
	result := b.db.WithContext(ctx).
		Model(&domain.ModelRevisionSourceEntity{}).
		Where("revision_id = ?", revisionID).
		Update("status", status)

	if result.Error != nil {
		return fmt.Errorf("failed to update revision source status: %w", result.Error)
	}

	if result.RowsAffected == 0 {
		return fmt.Errorf("no revision source found for revision_id: %s", revisionID)
	}

	return nil
}

// unmountModelWithRetry 调用unmount model同步函数，带重试逻辑
func (b *modelRevisionBusiness) unmountModelWithRetry(ctx context.Context, revision *domain.ModelRevisionEntity) error {
	// 检查是否有挂载路径
	if revision.FileMountPath == nil || *revision.FileMountPath == "" {
		return nil // 没有挂载路径，无需卸载
	}

	// 获取header信息
	header, ok := types.HeaderFromContext(ctx)
	if !ok || header == nil {
		return fmt.Errorf("header is required for unmount operation")
	}

	// 重试逻辑
	const maxRetries = 3
	var lastErr error

	for i := 0; i < maxRetries; i++ {
		// 调用worker client的UnmountModel方法，使用revisionID
		unmountErr := b.workerClient.UnmountModel(ctx, header, &revision.ID, *revision.FileMountPath)
		if unmountErr == nil {
			return nil // 成功
		}

		lastErr = unmountErr

		// 检查是否为500错误
		if isInternalServerError(unmountErr) {
			return unmountErr // 500错误直接返回，不重试
		}

		// 如果不是最后一次重试，等待一段时间后重试
		if i < maxRetries-1 {
			time.Sleep(time.Second * time.Duration(i+1))
		}
	}

	return fmt.Errorf("unmount model failed after %d retries: %w", maxRetries, lastErr)
}

// isInternalServerError 检查错误是否为500内部服务器错误
func isInternalServerError(err error) bool {
	if err == nil {
		return false
	}

	// 检查错误信息中是否包含500状态码相关信息
	errMsg := err.Error()
	return strings.Contains(errMsg, "500") ||
		strings.Contains(errMsg, "Internal Server Error") ||
		strings.Contains(errMsg, "internal server error")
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

	// 调用Repository层获取文件存储路径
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

	for _, revisionID := range req.RevisionIDs {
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
//nolint:gocyclo // TODO 简化逻辑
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
	// 验证分享范围, todo 分支没有cover全
	if req.ShareScope != "" {
		if req.ShareScope == "project" || req.ShareScope == "organization" {
			if req.ScopeID == nil || *req.ScopeID == "" {
				return nil, errors.NewRPCErrorf(
					codes.InvalidArguments,
					"scope_id is required when share_scope is project or organization",
				)
			}
		}
	}

	// 权限校验 - 检查用户是否有权限访问源模型版本
	userInfo := getUserInfoFromContext(ctx)

	if userInfo == nil || userInfo["id"] == "" {
		return nil, errors.NewRPCErrorf(codes.Unauthenticated, "user authentication required")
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
		if stderrors.Is(getSourceModelErr, interapi.ErrNotFound) {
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
		if stderrors.Is(getSourceRevisionErr, interapi.ErrNotFound) {
			return nil, errors.NewRPCErrorf(codes.ModelRepoRevisionNotFound, "source revision not found")
		}
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"failed to get source revision: %v",
			getSourceRevisionErr,
		)
	}

	// 2. 创建新模型
	var newModelInfo *api.ModelInfo
	if req.ModelInfo != nil {
		// 使用请求中提供的模型信息
		newModelInfo = req.ModelInfo
	} else {
		// 使用源模型信息作为基础
		sourceModelAPI, convertSourceModelErr := b.modelMapper.ToAPI(sourceModel)
		if convertSourceModelErr != nil {
			tx.Rollback()
			return nil, errors.NewRPCErrorf(codes.ModelRepoRevisionShareFailed, "failed to convert source model to API: %v", convertSourceModelErr)
		}
		// 从API Model创建ModelInfo
		newModelInfo = &api.ModelInfo{
			Name:       sourceModelAPI.Name,
			Type:       sourceModelAPI.Type,
			Usage:      sourceModelAPI.Usage,
			Language:   sourceModelAPI.Language,
			Frameworks: sourceModelAPI.Frameworks,
			Readme:     &sourceModelAPI.Readme, // Readme字段现在是*string类型
		}
	}

	// 设置源模型ID，标记这是一个分享的模型
	newModelInfo.SourceModelID = req.ModelID

	// 创建完整的Model对象用于转换
	newModel := &api.Model{
		Name:       newModelInfo.Name,
		Type:       newModelInfo.Type,
		Usage:      newModelInfo.Usage,
		Language:   newModelInfo.Language,
		Frameworks: newModelInfo.Frameworks,
		Readme:     *newModelInfo.Readme, // 解引用*string为string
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

	// 从上下文获取用户信息
	header, ok := types.HeaderFromContext(ctx)
	if !ok || header == nil {
		tx.Rollback()
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "header is required")
	}

	// 根据分享范围设置 domain 实体的 OwnerType 和 OwnerID
	switch req.ShareScope {
	case "organization":
		if req.ScopeID != nil {
			// 组织级别分享
			newModelEntity.OwnerType = int32(types.OwnerTypeOrganization)
		} else {
			tx.Rollback()
			return nil, errors.NewRPCErrorf(codes.InvalidArguments, "scope_id is required for organization share")
		}
	case "project":
		if req.ScopeID != nil {
			// 项目级别分享
			newModelEntity.OwnerType = int32(types.OwnerTypeProject)
		} else {
			tx.Rollback()
			return nil, errors.NewRPCErrorf(codes.InvalidArguments, "scope_id is required for project share")
		}
	case "public":
		// 公开分享，设置为平台级别
		newModelEntity.OwnerType = int32(types.OwnerTypePlatform)
	default:
		// 默认为当前用户的私有模型
		newModelEntity.OwnerType = int32(types.OwnerTypeUser)
	}

	createdModel, createModelErr := b.modelRepo.CreateModel(ctx, tx, newModelEntity)
	if createModelErr != nil {
		tx.Rollback()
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

	// 复制源版本信息
	newRevision := &domain.ModelRevisionEntity{
		BaseModel: types.BaseModel{
			ID:        newRevisionID,
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
		},
		ModelID:           createdModel.ID,
		Name:              sourceRevision.Name,
		Description:       sourceRevision.Description,
		State:             sourceRevision.State,
		ImportMethod:      sourceRevision.ImportMethod,
		FileMountPath:     sourceRevision.FileMountPath,
		Readme:            sourceRevision.Readme,
		Files:             sourceRevision.Files,
		ExtraInfo:         sourceRevision.ExtraInfo,
		SaveAsStoragePath: sourceRevision.SaveAsStoragePath,
		AvailableAt:       sourceRevision.AvailableAt,
	}

	// 如果请求中指定了新的版本名称或描述，使用新的值
	if req.RevisionName != nil {
		newRevision.Name = *req.RevisionName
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

	// 权限校验 - 检查用户是否有权限重新下载该版本
	userInfo := getUserInfoFromContext(ctx)
	currentOrgID := getCurrentOrgIDFromContext(ctx)
	currentProjectID := getCurrentProjectIDFromContext(ctx)

	if userInfo == nil || userInfo["id"] == "" {
		return errors.NewRPCErrorf(codes.Unauthenticated, "user authentication required")
	}

	// TODO: 检查用户是否有权限访问和修改该模型版本
	// 重新下载通常需要写权限
	_ = userInfo
	_ = currentOrgID
	_ = currentProjectID

	// TODO: 实现重新下载版本的逻辑
	// 这里需要根据实际的Repository接口来实现
	return nil
}

// createRevisionSource 创建模型版本源实体
//
//nolint:gocyclo // 函数逻辑复杂，暂不 lint
func (b *modelRevisionBusiness) createRevisionSourceFromRequest(
	ctx context.Context,
	req *api.CreateModelRevisionRequest,
) (*domain.ModelRevisionSourceEntity, error) {
	if req == nil || req.Revision == nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "revision info is required")
	}

	revision := req.Revision
	importMethod := revision.ImportMethod

	// 无需根据导入方式验证相关参数，已存入模型或者上层已验证

	now := time.Now()
	sourceEntity := &domain.ModelRevisionSourceEntity{
		BaseModel: types.BaseModel{
			ID:        types.NewUUID(),
			CreatedAt: now,
			UpdatedAt: now,
		},
	}

	// 根据导入方式设置 FileStoragePath
	switch importMethod {
	case types.ImportMethodDownload:
		// 下载方式：需要获取模型信息来构建存储路径
		modelUUID, parseModelUUIDErr := types.ParseUUID(req.ModelID)
		if parseModelUUIDErr != nil {
			return nil, errors.NewRPCErrorf(codes.InvalidArguments, "invalid model id: %v", parseModelUUIDErr)
		}

		// 获取模型信息
		modelEntity, getModelErr := b.modelRepo.GetModelByID(ctx, b.db, &modelUUID)
		if getModelErr != nil {
			if stderrors.Is(getModelErr, interapi.ErrNotFound) {
				return nil, errors.NewRPCErrorf(codes.ModelRepoModelNotFound, "model not found")
			}
			return nil, errors.NewRPCErrorf(codes.ModelRepoFailOnDBOperations, "failed to get model: %v", getModelErr)
		}

		// 构建下载存储路径
		if revision.SourceVersion == nil || *revision.SourceVersion == "" {
			return nil, errors.NewRPCErrorf(
				codes.ModelRepoFailOnDBOperations,
				"source_version is missing in revision data",
			)
		}
		sourceVersion := *revision.SourceVersion

		if modelEntity.SourceModelID == nil || *modelEntity.SourceModelID == "" {
			return nil, errors.NewRPCErrorf(
				codes.ModelRepoFailOnDBOperations,
				"source_model_id is missing in model data",
			)
		}
		sourceModelID := *modelEntity.SourceModelID

		sourceEntity.FileStoragePath = BuildDownloadModelStoragePath(sourceModelID, sourceVersion)
		sourceEntity.Status = string(types.RevisionSourceStatusDownloading)
	case types.ImportMethodSaveAs:
		// 另存为方式：使用 BuildUploadModelStoragePath
		sourceEntity.FileStoragePath = BuildUploadModelStoragePath(sourceEntity.ID)
		sourceEntity.Status = string(types.RevisionSourceStatusDownloading)
	case types.ImportMethodManualUpload:
		// 手动复制方式：使用 BuildUploadModelStoragePath
		sourceEntity.FileStoragePath = BuildUploadModelStoragePath(sourceEntity.ID)
		sourceEntity.Status = "SomeStatusFromTicketManagerFromCommon" // TODO update to ticket status
	}

	// 设置版本信息
	if revision.SourceVersion != nil {
		sourceEntity.SourceVersion = revision.SourceVersion
	}

	// Files和TotalSize字段已从API中移除，现在由服务端管理
	// 设置默认值
	sourceEntity.Files = []byte("{}")
	sourceEntity.TotalSize = 0

	// 验证源实体
	if validateSourceEntityErr := domain.ValidateModelRevisionSourceEntity(sourceEntity); validateSourceEntityErr != nil {
		if domain.IsValidationError(validateSourceEntityErr) {
			return nil, errors.NewRPCErrorf(
				codes.InvalidArguments,
				"source entity validation failed: %v",
				validateSourceEntityErr,
			)
		}
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoRevisionCreateFailed,
			"source entity validation error: %v",
			validateSourceEntityErr,
		)
	}

	return sourceEntity, nil
}

// UpdateModelRevisionReadme 更新模型版本README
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

	// 权限校验 - 检查用户是否有权限修改该模型版本的README
	userInfo := getUserInfoFromContext(ctx)
	currentOrgID := getCurrentOrgIDFromContext(ctx)
	currentProjectID := getCurrentProjectIDFromContext(ctx)

	if userInfo == nil || userInfo["id"] == "" {
		return errors.NewRPCErrorf(codes.Unauthenticated, "user authentication required")
	}

	// TODO: 实现模型版本README更新权限校验
	// 需要检查用户是否有权限修改指定模型版本（通常需要写权限）
	_ = userInfo
	_ = currentOrgID
	_ = currentProjectID

	// 获取现有的模型版本
	existingRevision, getRevisionErr := b.revisionRepo.GetModelRevisionByID(ctx, b.db, &revisionUUID)
	if getRevisionErr != nil {
		if stderrors.Is(getRevisionErr, interapi.ErrNotFound) {
			return errors.NewRPCErrorf(codes.ModelRepoRevisionNotFound, "model revision not found")
		}
		return errors.NewRPCErrorf(codes.UnknownInternalError, "failed to get model revision: %v", getRevisionErr)
	}

	// 验证版本是否属于指定的模型
	if existingRevision.ModelID != modelUUID {
		return errors.NewRPCErrorf(codes.InvalidArguments, "revision does not belong to the specified model")
	}

	// 应用README更新请求到现有实体
	b.revisionMapper.UpdateRevisionReadmeRequestToEntity(req, existingRevision)

	// 调用Repository层更新模型版本
	_, updateRevisionErr := b.revisionRepo.UpdateModelRevision(ctx, b.db, existingRevision)
	if updateRevisionErr != nil {
		return errors.NewRPCErrorf(codes.UnknownInternalError, "failed to update model revision: %v", updateRevisionErr)
	}

	return nil
}
