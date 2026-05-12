// Package business 模型仓库业务逻辑层
// 负责处理模型和版本的业务逻辑，包括创建、查询、更新、删除等操作
// 该层位于API层和Repository层之间，封装复杂的业务规则和事务处理
package business

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	commonerrors "gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/constants"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/domain"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/infra/clients"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/mapper"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/repo"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// modelBusiness 模型业务逻辑实现
// 实现ModelBusiness接口，提供模型相关的所有业务操作
// ModelBusinessImpl 模型业务逻辑实现
type modelBusiness struct {
	modelRepo        repo.ModelRepo               // 模型数据访问层接口
	revisionRepo     repo.ModelRevisionRepo       // 模型版本数据访问层接口
	modelMapper      *mapper.ModelMapper          // 模型数据映射器，负责API和Domain实体之间的转换
	revisionMapper   *mapper.RevisionMapper       // 版本数据映射器，负责API和Domain实体之间的转换
	db               *gorm.DB                     // 数据库连接实例，用于事务管理
	workerClient     clients.WorkerClient         // Worker客户端，用于调用模型下载等异步任务
	authClient       clients.AuthClient           // 权限客户端，用于权限检查
	projectClient    clients.ProjectManagerClient // 项目管理客户端，用于项目和组织相关操作
	quotaClient      clients.QuotaManagerClient   // 配额管理客户端，用于配额扣除和释放
	jobClient        clients.JobClient            // Job客户端，用于检查模型是否正在被任务使用
	revisionBusiness ModelRevisionBusiness        // 版本业务逻辑，用于处理导入方法
}

// NewModelBusiness 创建模型业务逻辑实例
// 参数:
//   - modelRepo: 模型数据访问层接口
//   - revisionRepo: 模型版本数据访问层接口
//   - modelMapper: 模型数据映射器
//   - revisionMapper: 版本数据映射器
//   - db: GORM数据库连接实例
//   - workerClient: Worker客户端，用于调用模型文件删除等异步任务
//   - authClient: 权限客户端，用于权限检查
//   - projectClient: 项目管理客户端，用于项目和组织相关操作
//   - quotaClient: 配额管理客户端，用于配额扣除和释放
//   - jobClient: Job客户端，用于检查模型是否正在被任务使用
//   - revisionBusiness: 版本业务逻辑，用于处理导入方法
//
// 返回:
//   - ModelBusiness: 模型业务逻辑接口实现
func NewModelBusiness(
	modelRepo repo.ModelRepo,
	revisionRepo repo.ModelRevisionRepo,
	modelMapper *mapper.ModelMapper,
	revisionMapper *mapper.RevisionMapper,
	db *gorm.DB,
	workerClient clients.WorkerClient,
	authClient clients.AuthClient,
	projectClient clients.ProjectManagerClient,
	quotaClient clients.QuotaManagerClient,
	jobClient clients.JobClient,
	revisionBusiness ModelRevisionBusiness,
) ModelBusiness {
	return &modelBusiness{
		modelRepo:        modelRepo,
		revisionRepo:     revisionRepo,
		modelMapper:      modelMapper,
		revisionMapper:   revisionMapper,
		db:               db,
		workerClient:     workerClient,
		authClient:       authClient,
		projectClient:    projectClient,
		quotaClient:      quotaClient,
		jobClient:        jobClient,
		revisionBusiness: revisionBusiness,
	}
}

// CreateModel 创建模型和第一个版本
// 这是模型仓库的核心业务逻辑，实现模型和版本的事务性创建，确保数据一致性
//
// 业务逻辑流程:
// 1. 请求参数验证 - 确保必要字段的完整性
// 2. 在事务中创建模型实体
// 3. 调用 CreateModelRevision 创建第一个版本（使用新的3个事务设计）：
//   - 事务1：创建 revision（基础信息）
//   - 事务2：分配配额
//   - 事务3：启动导入任务
//
// 4. 如果 revision 创建失败，删除已创建的 model
//
// 支持的导入方式:
// - DOWNLOAD: 从外部平台（HuggingFace、ModelScope）下载模型文件
// - MANUAL_UPLOAD: 手动复制已有文件到指定挂载路径
// - SAVE_AS: 将现有模型文件另存为新版本到指定存储路径
//
// 设计原则:
// - 模型创建和版本创建分离，确保逻辑清晰
// - 版本创建通过调用 CreateModelRevision 完成，确保 CreateModel 和 CreateModelRevision 使用完全相同的逻辑
// - 如果 revision 创建失败，会删除已创建的 model（因为 model 没有 revision 不符合业务逻辑）
//
// 错误处理策略:
// - 使用哨兵错误模式，根据不同业务场景返回特定错误码
// - gRPC层可根据错误码类型映射到相应的业务错误响应
// - 确保错误信息的可追溯性和业务语义的准确性
//
// 参数:
//   - ctx: 请求上下文，包含用户认证信息、请求头和超时控制
//   - req: 创建模型请求，包含模型基本信息和第一个版本信息
//
// 返回:
//   - *api.CreateModelResponse: 创建成功响应，包含新生成的模型ID和版本ID
//   - error: 创建失败时的详细错误信息，使用业务特定错误码
func (b *modelBusiness) CreateModel(
	ctx context.Context,
	req *api.CreateModelRequest,
) (*api.CreateModelResponse, error) {
	// 1: 请求参数验证
	// 验证请求的基本完整性，防止后续处理中的空指针异常
	if validateErr := b.validateCreateModelRequest(req); validateErr != nil {
		return nil, validateErr
	}

	// 2: 提取请求头信息并验证模型名称在项目层面的唯一性
	// 从上下文中提取用户认证信息，用于设置创建者ID等字段
	header, ok := types.HeaderFromContext(ctx)
	if !ok {
		return nil, commonerrors.NewRPCErrorf(codes.InvalidArguments, "failed to get header from context")
	}
	if header == nil || header.Context == nil {
		return nil, commonerrors.NewRPCErrorf(codes.InvalidArguments, "missing user context information")
	}

	// 验证模型名称在项目层面的唯一性
	projectID := header.Context.ProjectId
	if projectID == "" {
		return nil, commonerrors.NewRPCErrorf(
			codes.InvalidArguments,
			"project_id is required for model name uniqueness check",
		)
	}
	if err := b.validateModelNameUniquenessInProject(ctx, projectID, req.ModelInfo.Name); err != nil {
		return nil, commonerrors.NewRPCErrorf(
			codes.ModelRepoModelNameAlreadyExists,
			"model name already exists in project: %v",
			err,
		)
	}

	// 创建逻辑会保证只创建私人模型，私人模型的创建不需额外检查权限

	// 3: 在事务中创建模型实体
	// 注意：revision 的创建将通过调用 CreateModelRevision 完成，使用新的3个事务设计
	var createdModelEntity *domain.ModelEntity
	txErr := b.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 创建模型实体
		var createModelErr error
		createdModelEntity, createModelErr = b.createModelEntity(ctx, tx, req, header)
		if createModelErr != nil {
			return commonerrors.NewRPCErrorf(
				codes.ModelRepoModelCreateFailed,
				"failed to create model entity: %v",
				createModelErr,
			)
		}
		return nil
	})
	if txErr != nil {
		return nil, txErr
	}

	// 4: 调用 CreateModelRevision 创建 revision（使用新的3个事务设计）
	// 这样确保 CreateModel 和 CreateModelRevision 使用完全相同的逻辑
	revisionReq := &api.CreateModelRevisionRequest{
		ModelID:  createdModelEntity.ID.String(),
		Revision: req.RevisionInfo,
	}
	revisionResponse, createRevisionErr := b.revisionBusiness.CreateModelRevision(ctx, revisionReq)
	if createRevisionErr != nil {
		// revision 创建失败，需要删除已创建的 model
		// 注意：model 没有 revision 不符合业务逻辑，需要清理
		logger := trace.GetLogger(ctx)
		logger.Errorf("Failed to create revision after model creation: modelID=%s, error=%v, deleting model",
			createdModelEntity.ID.String(), createRevisionErr)

		// 在事务中删除 model（不需要权限验证，因为这是内部清理操作）
		deleteErr := b.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			if deleteModelErr := b.modelRepo.DeleteModel(ctx, tx, &createdModelEntity.ID); deleteModelErr != nil {
				logger.Errorf("Failed to delete model after revision creation failure: modelID=%s, error=%v",
					createdModelEntity.ID.String(), deleteModelErr)
				// 注意：如果删除失败，failover daemon 会通过 RecoverModelsWithoutRevisions 清理
				return deleteModelErr
			}
			logger.Infof("Model deleted after revision creation failure: modelID=%s", createdModelEntity.ID.String())
			return nil
		})
		if deleteErr != nil {
			logger.Errorf("Failed to delete model in transaction after revision creation failure: %v", deleteErr)
			// 注意：如果删除失败，failover daemon 会通过 RecoverModelsWithoutRevisions 清理
		}

		// 返回 revision 创建的错误
		return nil, createRevisionErr
	}

	// 5: 构造响应
	response := &api.CreateModelResponse{
		ModelID:    createdModelEntity.ID.String(),
		RevisionID: revisionResponse.RevisionID,
	}

	// 如果是ManualUpload方式，设置工单ID
	if req.RevisionInfo.ImportMethod == types.ImportMethodManualUpload && revisionResponse.TicketID != nil {
		response.TicketID = revisionResponse.TicketID
	}

	return response, nil
}

// createModelEntity 创建模型实体
// 将API层的创建请求转换为Domain层实体，并持久化到数据库
//
// 处理流程:
// 1. 使用ModelMapper将API请求转换为Domain实体
// 2. 为模型实体生成唯一的UUID标识符
// 3. 调用Repository层将实体持久化到数据库
//
// 参数:
//   - ctx: 请求上下文
//   - tx: 数据库事务对象
//   - req: 创建模型请求
//   - header: 请求头信息，包含用户认证信息
//
// 返回:
//   - *domain.ModelEntity: 创建成功的模型实体
//   - error: 创建失败时的错误信息
func (b *modelBusiness) createModelEntity(
	ctx context.Context,
	tx *gorm.DB,
	req *api.CreateModelRequest,
	header *common.Header,
) (*domain.ModelEntity, error) {
	// 使用映射器将API请求转换为Domain实体
	modelEntity, err := b.modelMapper.CreateRequestToEntity(req, header)
	if err != nil {
		return nil, commonerrors.NewRPCErrorf(
			codes.ModelRepoMapperToEntityFailed,
			"failed to convert model request to entity: %v",
			err,
		)
	}

	// 验证创建的模型必须是私有模型
	if modelEntity.OwnerType != int32(types.OwnerTypeUser) {
		return nil, commonerrors.NewRPCErrorf(
			codes.InvalidArguments,
			"only private models can be created directly, got owner type: %d",
			modelEntity.OwnerType,
		)
	}

	// 为模型生成唯一标识符
	modelEntity.ID = types.NewUUID()

	// 调用Repository层持久化模型实体
	createdModel, err := b.modelRepo.CreateModel(ctx, tx, modelEntity)
	if err != nil {
		// 检查是否是唯一约束冲突
		if err := HandleModelNameUniquenessError(err, modelEntity.Name); err != nil {
			return nil, err
		}

		// 检查是否是哨兵错误
		if errors.Is(err, domain.ErrInvalidParameter) {
			return nil, commonerrors.NewRPCErrorf(codes.InvalidArguments, "validation failed: %v", err)
		}
		if errors.Is(err, domain.ErrEntityNil) {
			return nil, commonerrors.NewRPCErrorf(codes.ModelRepoFailOnDBOperations, "internal error: %v", err)
		}
		return nil, commonerrors.NewRPCErrorf(
			codes.ModelRepoModelCreateFailed,
			"failed to create model in repository: %v",
			err,
		)
	}
	return createdModel, nil
}

// GetModel 根据ID获取模型
// 非管理模式下组织/项目共享模型须同时具备 *Meta 与 ViewSharedModel（与 ListModels 的 Visible*ForShared 一致）。
// 参数:
//   - ctx: 上下文
//   - req: 获取模型请求，包含模型ID
//
// 返回:
//   - *api.GetModelResponse: 模型详细信息
//   - error: 查询失败时的错误信息
//
//nolint:gocyclo,funlen // 业务逻辑清晰，不需要优化
func (b *modelBusiness) GetModel(ctx context.Context, req *api.GetModelRequest) (*api.GetModelResponse, error) {
	logger := trace.GetLogger(ctx)
	logger.Infof("GetModel called with ModelID: %s, IncludeRevisions: %v", req.ModelID, req.IncludeRevisions)

	// 从header context中获取inManagementMode
	header, ok := types.HeaderFromContext(ctx)
	if !ok {
		return nil, commonerrors.NewRPCErrorf(codes.InvalidArguments, "failed to get header from context")
	}
	userID, currentOrgUUID, currentProjectUUID, traceID := types.GetHeaderInfo(header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)

	// 获取管理模式标志
	inManagementMode := false
	if header.Context != nil {
		inManagementMode = header.Context.GetInManagementMode()
	}

	if req.ModelID == "" {
		return nil, commonerrors.NewRPCErrorf(codes.InvalidArguments, "model id is empty")
	}

	// 解析UUID
	uuid, parseErr := types.ParseUUID(req.ModelID)
	if parseErr != nil {
		logger.Errorf("Failed to parse model UUID: %s, error: %v", req.ModelID, parseErr)
		return nil, commonerrors.NewRPCErrorf(codes.InvalidArguments, "invalid model id: %v", parseErr)
	}

	var response *api.GetModelResponse

	// 在事务中执行所有数据库操作，确保数据一致性
	txErr := b.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		logger.Infof("Starting transaction for GetModel with UUID: %s", uuid.String())

		// 获取模型
		entity, getModelErr := b.modelRepo.GetModelByID(ctx, tx, &uuid)
		if getModelErr != nil {
			logger.Errorf("Failed to get model by ID %s: %v", uuid.String(), getModelErr)
			// 检查是否是哨兵错误
			if errors.Is(getModelErr, domain.ErrEntityNotFound) {
				return commonerrors.NewRPCErrorf(codes.ModelRepoModelNotFound, "model not found")
			}
			if errors.Is(getModelErr, domain.ErrInvalidParameter) {
				return commonerrors.NewRPCErrorf(codes.InvalidArguments, "validation failed: %v", getModelErr)
			}
			if errors.Is(getModelErr, domain.ErrEntityNil) {
				return commonerrors.NewRPCErrorf(codes.ModelRepoFailOnDBOperations, "internal error: %v", getModelErr)
			}
			return commonerrors.NewRPCErrorf(codes.ModelRepoFailOnDBOperations, "failed to get model: %v", getModelErr)
		}

		logger.Infof("Successfully retrieved model entity: ID=%s, Name=%s", entity.ID.String(), entity.Name)

		// 验证模型属于当前组织或项目或个人
		// GetModel 是读操作，failOnNonActive 设置为 false
		if err := CheckModelBelongsTo(entity, userID, currentOrgUUID, currentProjectUUID, inManagementMode, b.authClient, false); err != nil {
			return err
		}
		// 根据模型的ownerType，检查用户是否有权限访问模型
		if err := checkModelAccessPermission(ctx, entity, userID, currentOrgUUID, currentProjectUUID, inManagementMode, b.authClient); err != nil {
			return err
		}

		// 将Domain实体转换为API响应
		apiModel, mapperErr := b.modelMapper.ToAPI(ctx, entity)
		if mapperErr != nil {
			logger.Errorf("Failed to convert model entity to API: %v", mapperErr)
			return commonerrors.NewRPCErrorf(
				codes.ModelRepoMapperToAPIFailed,
				"failed to convert entity to api: %v",
				mapperErr,
			)
		}

		logger.Infof("Successfully converted model entity to API: ID=%s", apiModel.ID)

		// 补全mapper未处理的字段
		if enrichErr := b.enrichModelWithAdditionalInfo(ctx, apiModel); enrichErr != nil {
			logger.Errorf("Failed to enrich model with additional info: %v", enrichErr)
			return commonerrors.NewRPCErrorf(
				codes.ModelRepoFailOnDBOperations,
				"failed to enrich model with additional info: %v",
				enrichErr,
			)
		}

		// 如果需要包含版本信息，则查询模型的所有版本
		if req.IncludeRevisions {
			if err := b.loadModelRevisions(ctx, tx, req.ModelID, apiModel); err != nil {
				logger.Errorf("Failed to load model revisions: %v", err)
				// 版本查询失败不应该影响模型基本信息的返回，记录警告日志
			}
		} else {
			logger.Infof("IncludeRevisions is false, skipping revision query")
		}

		response = &api.GetModelResponse{
			Model: apiModel,
		}

		logger.Infof("Successfully created GetModelResponse with model ID: %s, revisions count: %d",
			apiModel.ID, len(apiModel.Revisions))

		return nil
	})

	if txErr != nil {
		logger.Errorf("Transaction failed for GetModel: %v", txErr)
		// 检查是否是权限错误及其他已知错误，如果是权限错误，直接返回，不要包装成事务失败
		if commonerrors.IsError(txErr, codes.PermissionDenied) ||
			commonerrors.IsError(txErr, codes.InvalidArguments) ||
			commonerrors.IsError(txErr, codes.ModelRepoMapperToAPIFailed) ||
			commonerrors.IsError(txErr, codes.ModelRepoModelNotFound) ||
			commonerrors.IsError(txErr, codes.ModelRepoFailOnDBOperations) {
			return nil, txErr
		}

		// 其他错误包装成事务失败
		return nil, commonerrors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"transaction failed: %v",
			txErr,
		)
	}

	logger.Infof("GetModel completed successfully for model %s", req.ModelID)
	return response, nil
}

// CheckModelAccessPermission 检查模型访问权限
// 只检查模型归属和权限,不检查用户 membership 和组织项目是否 active
// 用于 header 中没有 org id 或 project id 的场景
//
//nolint:gocyclo,funlen // 函数包含多种错误处理和权限检查逻辑，复杂度合理
func (b *modelBusiness) CheckModelAccessPermission(
	ctx context.Context,
	req *api.CheckModelAccessPermissionRequest,
) (*api.CheckModelAccessPermissionResponse, error) {
	logger := trace.GetLogger(ctx)
	logger.Infof("CheckModelAccessPermission called with ModelID: %s", req.ModelID)

	// 从header context中获取用户信息和管理模式
	header, ok := types.HeaderFromContext(ctx)
	if !ok {
		return nil, commonerrors.NewRPCErrorf(codes.InvalidArguments, "failed to get header from context")
	}
	userID, _, _, traceID := types.GetHeaderInfo(header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)

	// 获取管理模式
	inManagementMode := false
	if header.Context != nil {
		inManagementMode = header.Context.GetInManagementMode()
	}

	if req.ModelID == "" {
		return nil, commonerrors.NewRPCErrorf(codes.InvalidArguments, "model id is empty")
	}

	// 解析UUID
	uuid, parseErr := types.ParseUUID(req.ModelID)
	if parseErr != nil {
		logger.Errorf("Failed to parse model UUID: %s, error: %v", req.ModelID, parseErr)
		return nil, commonerrors.NewRPCErrorf(codes.InvalidArguments, "invalid model id: %v", parseErr)
	}

	// 如果提供了 revision_id，提前验证格式（在事务外验证，避免不必要的事务开销）
	var revisionUUID *types.UUID
	if req.RevisionID != "" {
		parsedRevisionUUID, parseRevisionUUIDErr := types.ParseUUID(req.RevisionID)
		if parseRevisionUUIDErr != nil {
			logger.Errorf("Failed to parse revision UUID: %s, error: %v", req.RevisionID, parseRevisionUUIDErr)
			return nil, commonerrors.NewRPCErrorf(
				codes.InvalidArguments,
				"invalid revision id: %v",
				parseRevisionUUIDErr,
			)
		}
		revisionUUID = &parsedRevisionUUID
	}

	var response *api.CheckModelAccessPermissionResponse

	// 在事务中执行所有数据库操作，确保数据一致性
	txErr := b.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		logger.Infof("Starting transaction for CheckModelAccessPermission with UUID: %s", uuid.String())

		// 获取模型
		entity, getModelErr := b.modelRepo.GetModelByID(ctx, tx, &uuid)
		if getModelErr != nil {
			logger.Errorf("Failed to get model by ID %s: %v", uuid.String(), getModelErr)
			// 检查是否是哨兵错误
			if errors.Is(getModelErr, domain.ErrEntityNotFound) {
				// Model 不存在，返回 has_permission=false（与其他拒绝情况保持一致）
				logger.Infof("Model %s not found, denying access", req.ModelID)
				denialReason := api.DenialReasonModelNotFound
				response = &api.CheckModelAccessPermissionResponse{
					HasPermission: false,
					DenialReason:  &denialReason,
				}
				return nil
			}
			if errors.Is(getModelErr, domain.ErrInvalidParameter) {
				return commonerrors.NewRPCErrorf(codes.InvalidArguments, "validation failed: %v", getModelErr)
			}
			if errors.Is(getModelErr, domain.ErrEntityNil) {
				return commonerrors.NewRPCErrorf(codes.ModelRepoFailOnDBOperations, "internal error: %v", getModelErr)
			}
			return commonerrors.NewRPCErrorf(codes.ModelRepoFailOnDBOperations, "failed to get model: %v", getModelErr)
		}

		logger.Infof("Successfully retrieved model entity: ID=%s, Name=%s", entity.ID.String(), entity.Name)

		// 检查权限（检查模型归属和权限）
		hasPermission, err := CheckModelAccessPermission(ctx, entity, userID, inManagementMode, b.authClient)
		if err != nil {
			return err
		}

		var denialReason *api.DenialReason

		// 如果权限检查失败，设置拒绝原因
		if !hasPermission {
			denialReasonValue := api.DenialReasonNoPermission
			denialReason = &denialReasonValue
		}

		// 如果提供了 revision_id，检查该 revision 是否存在且未删除
		if hasPermission && revisionUUID != nil {
			revHasPermission, revDenialReason, revErr := b.checkRevisionAccess(
				ctx, tx, logger, req, uuid, revisionUUID,
			)
			if revErr != nil {
				return revErr
			}
			if !revHasPermission {
				hasPermission = false
				denialReason = revDenialReason
			}
		}

		// 构建响应
		// 无论是否有权限，都返回响应，而不是错误
		// 根据 proto 定义，has_permission = false 是正常的业务逻辑，应该返回响应
		response = &api.CheckModelAccessPermissionResponse{
			HasPermission: hasPermission,
			DenialReason:  denialReason,
		}

		// 只有在有权限时才返回模型归属信息，避免信息泄露
		if hasPermission {
			response.OwnerType = api.OwnerType(entity.OwnerType)

			// 直接赋值三个 id，因为存入时就是按 type 存的
			if entity.OrganizationID != nil {
				orgID := entity.OrganizationID.String()
				response.OrganizationID = &orgID
			}
			if entity.ProjectID != nil {
				projectID := entity.ProjectID.String()
				response.ProjectID = &projectID
			}
			if entity.OwnerID != nil {
				userIDVal := *entity.OwnerID
				response.UserID = &userIDVal
			}
		}

		return nil
	})

	if txErr != nil {
		logger.Errorf("Transaction failed for CheckModelAccessPermission: %v", txErr)
		// 检查是否是权限错误及其他已知错误，如果是权限错误，直接返回，不要包装成事务失败
		if commonerrors.IsError(txErr, codes.PermissionDenied) ||
			commonerrors.IsError(txErr, codes.InvalidArguments) ||
			commonerrors.IsError(txErr, codes.ModelRepoModelNotFound) ||
			commonerrors.IsError(txErr, codes.ModelRepoFailOnDBOperations) {
			return nil, txErr
		}

		// 其他错误包装成事务失败
		return nil, commonerrors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"transaction failed: %v",
			txErr,
		)
	}

	logger.Infof("CheckModelAccessPermission completed successfully for model %s", req.ModelID)
	return response, nil
}

// checkRevisionAccess 检查 revision 访问权限
// 返回: hasPermission, denialReason, error
func (b *modelBusiness) checkRevisionAccess(
	ctx context.Context,
	tx *gorm.DB,
	logger *zap.SugaredLogger,
	req *api.CheckModelAccessPermissionRequest,
	modelUUID types.UUID,
	revisionUUID *types.UUID,
) (bool, *api.DenialReason, error) {
	// 获取 revision 信息
	revisionEntity, getRevisionErr := b.revisionRepo.GetModelRevisionByID(ctx, tx, revisionUUID)
	if getRevisionErr != nil {
		if errors.Is(getRevisionErr, domain.ErrEntityNotFound) {
			// revision 不存在，拒绝访问
			logger.Infof("Revision %s not found for model %s, denying access", req.RevisionID, req.ModelID)
			denialReasonValue := api.DenialReasonRevisionNotFound
			return false, &denialReasonValue, nil
		}
		logger.Errorf("Failed to get revision by ID %s for model %s: %v", req.RevisionID, req.ModelID, getRevisionErr)
		return false, nil, commonerrors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"failed to get revision: %v",
			getRevisionErr,
		)
	}

	// 检查 revision 是否属于该 model
	if revisionEntity.ModelID != modelUUID {
		logger.Infof("Revision %s does not belong to model %s, denying access", req.RevisionID, req.ModelID)
		denialReasonValue := api.DenialReasonRevisionMismatch
		return false, &denialReasonValue, nil
	}

	// 检查 revision 状态是否为 DELETING（删除中）
	revisionState := types.RevisionState(revisionEntity.State)
	if revisionState == types.RevisionStateDeleting {
		logger.Infof("Revision %s for model %s is in DELETING state, denying access", req.RevisionID, req.ModelID)
		denialReasonValue := api.DenialReasonRevisionDeleting
		return false, &denialReasonValue, nil
	}

	// revision 检查通过
	return true, nil, nil
}

// loadModelRevisions 加载模型版本信息
// 将复杂的版本查询和转换逻辑提取为独立方法，减少嵌套复杂度
func (b *modelBusiness) loadModelRevisions(
	ctx context.Context,
	tx *gorm.DB,
	modelID string,
	apiModel *api.Model,
) error {
	logger := trace.GetLogger(ctx)
	logger.Infof("IncludeRevisions is true, starting to query revisions for model %s", modelID)

	// 解析模型ID
	modelUUID, parseErr := types.ParseUUID(modelID)
	if parseErr != nil {
		logger.Errorf("Failed to parse model ID %s: %v", modelID, parseErr)
		logger.Warnf("Model ID parsing failed but continuing with model response")
		return parseErr
	}

	// 查询模型的所有版本
	revisionEntities, listRevisionsErr := b.revisionRepo.ListModelRevisions(ctx, tx, &modelUUID, nil)
	if listRevisionsErr != nil {
		// 版本查询失败不应该影响模型基本信息的返回，记录警告日志
		logger.Errorf("Failed to get revisions for model %s: %v", modelID, listRevisionsErr)
		logger.Warnf("Revision query failed but continuing with model response")
		return listRevisionsErr
	}

	logger.Infof("Successfully retrieved %d revision entities for model %s", len(revisionEntities), modelID)

	if len(revisionEntities) == 0 {
		logger.Warnf("No revision entities found for model %s - this might indicate a data issue", modelID)
	}

	// 转换版本实体为API格式
	apiRevisions := make([]*api.ModelRevision, 0, len(revisionEntities))
	for i, revisionEntity := range revisionEntities {
		logger.Infof("Processing revision entity %d: ID=%s, Name=%s, State=%s",
			i, revisionEntity.ID.String(), revisionEntity.Name, revisionEntity.State)

		apiRevision, revisionMapperErr := b.revisionMapper.ToAPI(ctx, revisionEntity)
		if revisionMapperErr != nil {
			logger.Errorf("Failed to convert revision entity to API for revision %s: %v",
				revisionEntity.ID.String(), revisionMapperErr)
			continue
		}

		logger.Infof("Successfully converted revision entity to API: ID=%s, Name=%s",
			apiRevision.ID, apiRevision.Name)
		apiRevisions = append(apiRevisions, apiRevision)
	}

	apiModel.Revisions = apiRevisions
	logger.Infof("Successfully set %d API revisions for model %s (original entities: %d)",
		len(apiRevisions), modelID, len(revisionEntities))
	if len(apiRevisions) != len(revisionEntities) {
		logger.Warnf("Number of API revisions (%d) does not match number of revision entities (%d)",
			len(apiRevisions), len(revisionEntities))
	}

	return nil
}

// UpdateModel 更新模型
// 更新模型的基本信息，如名称、描述、标签等
// 参数:
//   - ctx: 上下文
//   - req: 更新模型请求，包含模型ID和要更新的字段
//
// 返回:
//   - error: 更新失败时的错误信息
//

//nolint:gocyclo,funlen // 函数包含复杂的模型更新逻辑，包括权限检查和字段验证，复杂度较高但逻辑清晰
func (b *modelBusiness) UpdateModel(ctx context.Context, req *api.UpdateModelRequest) error {
	if req == nil {
		return commonerrors.NewRPCErrorf(codes.InvalidArguments, "update model request is nil")
	}
	if req.ModelID == "" {
		return commonerrors.NewRPCErrorf(codes.InvalidArguments, "model id is empty")
	}

	// 解析UUID
	uuid, parseErr := types.ParseUUID(req.ModelID)
	if parseErr != nil {
		return commonerrors.NewRPCErrorf(codes.InvalidArguments, "invalid model id: %v", parseErr)
	}

	// 在事务中执行所有更新操作，确保原子性
	txErr := b.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 获取现有模型
		existingEntity, getModelErr := b.modelRepo.GetModelByID(ctx, tx, &uuid)
		if getModelErr != nil {
			// 检查是否是哨兵错误
			if errors.Is(getModelErr, domain.ErrEntityNotFound) {
				return commonerrors.NewRPCErrorf(codes.ModelRepoModelNotFound, "model not found")
			}
			if errors.Is(getModelErr, domain.ErrInvalidParameter) {
				return commonerrors.NewRPCErrorf(codes.InvalidArguments, "validation failed: %v", getModelErr)
			}
			if errors.Is(getModelErr, domain.ErrEntityNil) {
				return commonerrors.NewRPCErrorf(codes.ModelRepoFailOnDBOperations, "internal error: %v", getModelErr)
			}
			return commonerrors.NewRPCErrorf(
				codes.ModelRepoFailOnDBOperations,
				"failed to get existing model: %v",
				getModelErr,
			)
		}

		// 获取用户信息和管理模式
		header, ok := types.HeaderFromContext(ctx)
		if !ok {
			trace.GetLogger(ctx).Errorf("UpdateModel: failed to get header from context")
			return commonerrors.NewRPCErrorf(codes.InvalidArguments, "failed to get header from context")
		}
		userID, currentOrgUUID, currentProjectUUID, _ := types.GetHeaderInfo(header)
		inManagementMode := false
		if header.Context != nil {
			inManagementMode = header.Context.GetInManagementMode()
		}

		trace.GetLogger(ctx).Infof(
			"UpdateModel: checking permissions - modelID=%s, ownerType=%d, userID=%d, orgUUID=%s, projectUUID=%s, inManagementMode=%v, authClient=%v",
			existingEntity.ID.String(), existingEntity.OwnerType, userID,
			currentOrgUUID.String(), currentProjectUUID.String(), inManagementMode, b.authClient != nil)

		// 验证模型属于当前组织或项目或个人
		// UpdateModel failOnNonActive 设置为 true
		if err := CheckModelBelongsTo(existingEntity, userID, currentOrgUUID, currentProjectUUID, inManagementMode, b.authClient, true); err != nil {
			trace.GetLogger(ctx).Errorf(
				"UpdateModel: CheckModelBelongsTo failed - modelID=%s, error=%v",
				existingEntity.ID.String(), err)
			return err
		}

		// 检查模型更新权限
		trace.GetLogger(ctx).Infof(
			"UpdateModel: calling checkModelUpdatePermission - modelID=%s, authClient=%v",
			existingEntity.ID.String(), b.authClient != nil)
		if err := checkModelUpdatePermission(ctx, existingEntity, userID, currentOrgUUID, currentProjectUUID, inManagementMode, b.authClient); err != nil {
			trace.GetLogger(ctx).Errorf(
				"UpdateModel: checkModelUpdatePermission failed - modelID=%s, error=%v",
				existingEntity.ID.String(), err)
			return err
		}
		trace.GetLogger(ctx).
			Infof("UpdateModel: checkModelUpdatePermission passed - modelID=%s", existingEntity.ID.String())

		// 验证更新请求的完整性
		if err := b.validateUpdateModelRequest(ctx, req, existingEntity); err != nil {
			trace.GetLogger(ctx).
				Errorf("UpdateModel: validateUpdateModelRequest failed - modelID=%s, error=%v", existingEntity.ID.String(), err)
			return err
		}
		trace.GetLogger(ctx).
			Infof("UpdateModel: validateUpdateModelRequest passed - modelID=%s", existingEntity.ID.String())

		// 应用更新请求到现有实体
		if mapErr := b.modelMapper.UpdateRequestToEntity(req, existingEntity); mapErr != nil {
			return commonerrors.NewRPCErrorf(
				codes.ModelRepoFailOnDBOperations,
				"failed to apply update to entity: %v",
				mapErr,
			)
		}

		// 调用Repository层更新模型
		_, updateErr := b.modelRepo.UpdateModel(ctx, tx, existingEntity)
		if updateErr != nil {
			// 检查是否是哨兵错误
			if errors.Is(updateErr, domain.ErrInvalidParameter) {
				return commonerrors.NewRPCErrorf(codes.InvalidArguments, "validation failed: %v", updateErr)
			}
			if errors.Is(updateErr, domain.ErrEntityNil) {
				return commonerrors.NewRPCErrorf(codes.ModelRepoFailOnDBOperations, "internal error: %v", updateErr)
			}
			return commonerrors.NewRPCErrorf(codes.ModelRepoModelUpdateFailed, "failed to update model: %v", updateErr)
		}

		return nil
	})

	if txErr != nil {
		// 检查是否是权限错误及其他已知错误，如果是权限错误，直接返回，不要包装成事务失败
		if commonerrors.IsError(txErr, codes.PermissionDenied) ||
			commonerrors.IsError(txErr, codes.InvalidArguments) ||
			commonerrors.IsError(txErr, codes.ModelRepoModelUpdateFailed) ||
			commonerrors.IsError(txErr, codes.ModelRepoModelNotFound) {
			return txErr
		}

		// 其他错误包装成事务失败
		return commonerrors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"transaction failed: %v",
			txErr,
		)
	}

	return nil
}

// BatchDeleteModels 批量删除模型
// 批量删除多个模型，返回删除结果统计信息
// 在单个事务中执行所有删除操作，确保数据一致性和性能优化
// 参数:
//   - ctx: 上下文
//   - req: 批量删除请求，包含要删除的模型ID列表和 force 标志
//
// 返回:
//   - *api.BatchDeleteModelsResponse: 批量删除结果，包含成功/失败统计
//   - error: 请求处理失败时的错误信息
func (b *modelBusiness) BatchDeleteModels(
	ctx context.Context,
	req *api.BatchDeleteModelsRequest,
) (*api.BatchDeleteModelsResponse, error) {
	if req == nil {
		return nil, commonerrors.NewRPCErrorf(codes.InvalidArguments, "batch delete models request is nil")
	}

	if len(req.ModelIDs) == 0 {
		return nil, commonerrors.NewRPCErrorf(codes.InvalidArguments, "model ids list is empty")
	}

	logger := trace.GetLogger(ctx)
	header, ok := types.HeaderFromContext(ctx)
	if !ok {
		return nil, commonerrors.NewRPCErrorf(codes.InvalidArguments, "failed to get header from context")
	}

	// 如果 force 为 false，先检查所有模型是否 in-use
	// 如果有任何一个 in-use，返回失败和 in-use 列表，不删除任何内容
	if !req.Force {
		var inUseModels []string
		for _, modelID := range req.ModelIDs {
			hasReference, err := b.jobClient.CheckModelInUse(ctx, header, modelID)
			if err != nil {
				logger.Errorw("BatchDeleteModels: Failed to check model in-use",
					"model_id", modelID,
					"error", err)
				return nil, commonerrors.NewRPCErrorf(
					codes.ModelRepoFailOnDBOperations,
					"failed to check model in-use for model %s: %v",
					modelID,
					err,
				)
			}
			if hasReference {
				inUseModels = append(inUseModels, modelID)
			}
		}

		// 如果有任何一个模型 in-use，返回失败和 in-use 列表
		if len(inUseModels) > 0 {
			failures := make([]*api.DeleteFailureItem, len(inUseModels))
			for i, modelID := range inUseModels {
				failures[i] = &api.DeleteFailureItem{
					ID:           modelID,
					ErrorMessage: "model is referenced by jobs and cannot be deleted",
					ErrorCode:    constants.ErrorCodeModelInUse,
				}
			}
			return &api.BatchDeleteModelsResponse{
				BatchOperationResponse: api.BatchOperationResponse{
					AllSuccess: false,
					Failures:   failures,
				},
			}, nil
		}
	}

	var failures []*api.DeleteFailureItem
	var successfulModelIDs []string

	// 在单个事务中执行所有删除操作
	txErr := b.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, modelID := range req.ModelIDs {
			// force=true 时跳过 in-use 检查
			if deleteErr := b.deleteModelInTransaction(ctx, tx, modelID, req.Force); deleteErr != nil {
				errorCode := extractErrorCode(deleteErr)
				failures = append(failures, &api.DeleteFailureItem{
					ID:           modelID,
					ErrorMessage: deleteErr.Error(),
					ErrorCode:    errorCode,
				})
			} else {
				successfulModelIDs = append(successfulModelIDs, modelID)
			}
		}
		return nil // 即使部分删除失败，也不回滚整个事务
	})

	if txErr != nil {
		return nil, commonerrors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"batch delete transaction failed: %v",
			txErr,
		)
	}

	// 注意：删除模型的前提是没有revision，因此不需要清理文件
	// 文件清理逻辑已移至revision删除流程中

	allSuccess := len(failures) == 0

	return &api.BatchDeleteModelsResponse{
		BatchOperationResponse: api.BatchOperationResponse{
			AllSuccess: allSuccess,
			Failures:   failures,
		},
	}, nil
}

// deleteModelInTransaction 在给定事务中删除单个模型
// 这是 DeleteModel 方法的内部版本，用于批量删除操作
//
//nolint:gocyclo,funlen,nestif // 业务逻辑清晰，不需要优化
func (b *modelBusiness) deleteModelInTransaction(
	ctx context.Context,
	tx *gorm.DB,
	id string,
	skipInUseCheck bool,
) error {
	if id == "" {
		return commonerrors.NewRPCErrorf(codes.InvalidArguments, "model id is empty")
	}

	// 解析UUID
	uuid, parseErr := types.ParseUUID(id)
	if parseErr != nil {
		return commonerrors.NewRPCErrorf(codes.InvalidArguments, "invalid model id: %v", parseErr)
	}

	// 获取现有模型
	existingEntity, getModelErr := b.modelRepo.GetModelByID(ctx, tx, &uuid)
	if getModelErr != nil {
		// 检查是否是哨兵错误
		if errors.Is(getModelErr, domain.ErrEntityNotFound) {
			return commonerrors.NewRPCErrorf(codes.ModelRepoModelNotFound, "model not found")
		}
		if errors.Is(getModelErr, domain.ErrInvalidParameter) {
			return commonerrors.NewRPCErrorf(codes.InvalidArguments, "validation failed: %v", getModelErr)
		}
		if errors.Is(getModelErr, domain.ErrEntityNil) {
			return commonerrors.NewRPCErrorf(codes.ModelRepoFailOnDBOperations, "internal error: %v", getModelErr)
		}
		return commonerrors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"failed to get existing model: %v",
			getModelErr,
		)
	}

	// 验证模型属于当前组织或项目
	header, ok := types.HeaderFromContext(ctx)
	if !ok {
		return commonerrors.NewRPCErrorf(codes.InvalidArguments, "failed to get header from context")
	}
	userID, currentOrgUUID, currentProjectUUID, _ := types.GetHeaderInfo(header)

	// 获取管理模式标志
	inManagementMode := false
	if header.Context != nil {
		inManagementMode = header.Context.GetInManagementMode()
	}

	// DeleteModel failOnNonActive 设置为 false
	if err := CheckModelBelongsTo(existingEntity, userID, currentOrgUUID, currentProjectUUID, inManagementMode, b.authClient, false); err != nil {
		return err
	}

	// 检查模型删除权限
	if err := checkModelDeletePermission(ctx, existingEntity, userID, currentOrgUUID, currentProjectUUID, inManagementMode, b.authClient); err != nil {
		return err
	}

	// 检查是否是内置模型，内置模型不允许删除
	if existingEntity.Builtin {
		return commonerrors.NewRPCErrorf(
			codes.FailedPrecondition,
			"cannot delete builtin model: %s",
			existingEntity.ID.String(),
		)
	}

	// 首推下限：删除最后一个平台推荐模型将导致首推为空时拒绝
	if existingEntity.OwnerType == int32(types.OwnerTypePlatform) &&
		existingEntity.OrganizationID == nil && existingEntity.ProjectID == nil &&
		existingEntity.RecommendScore != 0 {
		minRequired := constants.MinPlatformRecommendedModelLimit()
		hasEnough, cntErr := b.modelRepo.HasAtLeastPlatformModelsWithRecommendScore(ctx, tx, &uuid, minRequired)
		if cntErr != nil {
			return commonerrors.NewRPCErrorf(
				codes.ModelRepoFailOnDBOperations,
				"failed to check recommended models threshold: %v",
				cntErr,
			)
		}
		if !hasEnough {
			return commonerrors.NewRPCErrorf(
				codes.ModelRepoTopRecommendGuardConflict,
				"cannot delete model: at least %d top-recommended platform models must remain",
				minRequired,
			)
		}
	}

	// 检查模型是否正在被任务使用（如果 skipInUseCheck 为 false）
	if !skipInUseCheck {
		logger := trace.GetLogger(ctx)
		hasReference, err := b.jobClient.CheckModelInUse(ctx, header, id)
		if err != nil {
			logger.Errorw("deleteModelInTransaction: Failed to check model in-use",
				"model_id", id,
				"error", err)
			return commonerrors.NewRPCErrorf(
				codes.ModelRepoFailOnDBOperations,
				"failed to check model in-use: %v",
				err,
			)
		}
		if hasReference {
			return commonerrors.NewRPCErrorf(
				codes.ModelRepoModelInUse,
				"model is referenced by jobs and cannot be deleted",
			)
		}
	}

	// 如果模型有revision，先删除所有revision
	revisionEntities, listRevisionsErr := b.revisionRepo.ListModelRevisions(ctx, tx, &uuid, nil)
	if listRevisionsErr != nil {
		return commonerrors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"failed to list model revisions: %v",
			listRevisionsErr,
		)
	}

	// 如果有revision，先删除所有revision（事务外，因为BatchDeleteModelRevisions包含外部服务调用）
	if len(revisionEntities) > 0 {
		logger := trace.GetLogger(ctx)
		logger.Infow("deleteModelInTransaction: Model has revisions, deleting all revisions first",
			"model_id", id,
			"revision_count", len(revisionEntities))

		// 收集所有revision ID
		revisionIDs := make([]string, 0, len(revisionEntities))
		for _, revisionEntity := range revisionEntities {
			revisionIDs = append(revisionIDs, revisionEntity.ID.String())
		}

		// 在事务外批量删除所有revision
		// 注意：BatchDeleteModelRevisions包含外部服务调用（worker、quota），需要在事务外执行
		// 最后一个revision删除时会自动删除模型，所以我们需要检查模型是否还存在
		// 删除模型时，如果模型本身是 force 删除，那么删除其 revision 也应该使用 force
		batchDeleteReq := &api.BatchDeleteModelRevisionsRequest{
			ModelID:     id,
			RevisionIDs: revisionIDs,
			Force:       skipInUseCheck, // 如果模型删除时跳过了 in-use 检查，revision 删除也应该跳过
		}
		batchDeleteResp, deleteRevisionErr := b.revisionBusiness.BatchDeleteModelRevisions(ctx, batchDeleteReq)
		if deleteRevisionErr != nil {
			logger.Errorw("deleteModelInTransaction: Failed to delete revisions",
				"model_id", id,
				"revision_count", len(revisionIDs),
				"error", deleteRevisionErr)
			return commonerrors.NewRPCErrorf(
				codes.ModelRepoRevisionDeleteFailed,
				"failed to delete revisions: %v",
				deleteRevisionErr,
			)
		}

		// 检查是否有删除失败的revision
		if !batchDeleteResp.AllSuccess && len(batchDeleteResp.Failures) > 0 {
			failureMessages := make([]string, 0, len(batchDeleteResp.Failures))
			for _, failure := range batchDeleteResp.Failures {
				failureMessages = append(failureMessages, fmt.Sprintf("%s: %s", failure.ID, failure.ErrorMessage))
			}
			logger.Errorw("deleteModelInTransaction: Some revisions failed to delete",
				"model_id", id,
				"failure_count", len(batchDeleteResp.Failures),
				"failures", failureMessages)
			return commonerrors.NewRPCErrorf(
				codes.ModelRepoRevisionDeleteFailed,
				"failed to delete some revisions: %v",
				failureMessages,
			)
		}

		logger.Infow("deleteModelInTransaction: Successfully deleted all revisions",
			"model_id", id,
			"revision_count", len(revisionIDs))

		// 检查模型是否还存在（最后一个revision删除时会自动删除模型）
		// 如果模型已被删除，则不需要再次删除
		checkEntity, checkErr := b.modelRepo.GetModelByID(ctx, tx, &uuid)
		if checkErr != nil {
			if errors.Is(checkErr, domain.ErrEntityNotFound) {
				// 模型已被删除（最后一个revision删除时自动删除），直接返回成功
				logger.Infow("deleteModelInTransaction: Model already deleted by last revision deletion",
					"model_id", id)
				return nil
			}
			return commonerrors.NewRPCErrorf(
				codes.ModelRepoFailOnDBOperations,
				"failed to check if model still exists: %v",
				checkErr,
			)
		}
		if checkEntity == nil {
			// 模型已被删除，直接返回成功
			logger.Infow("deleteModelInTransaction: Model already deleted by last revision deletion",
				"model_id", id)
			return nil
		}
	}

	// 调用Repository层删除模型
	if deleteErr := b.modelRepo.DeleteModel(ctx, tx, &uuid); deleteErr != nil {
		// 检查是否是哨兵错误
		if errors.Is(deleteErr, domain.ErrInvalidParameter) {
			return commonerrors.NewRPCErrorf(codes.InvalidArguments, "validation failed: %v", deleteErr)
		}
		if errors.Is(deleteErr, domain.ErrEntityNil) {
			return commonerrors.NewRPCErrorf(codes.ModelRepoFailOnDBOperations, "internal error: %v", deleteErr)
		}
		return commonerrors.NewRPCErrorf(codes.ModelRepoModelDeleteFailed, "failed to delete model: %v", deleteErr)
	}

	return nil
}

// ListModels 列出模型
// 根据查询条件分页获取模型列表，支持按名称、标签、所有者等条件过滤。
// 非管理模式下：组织/项目级「共享」行仅包含 *Meta 成员范围与 ViewSharedModel 的交集（ScopeConditions.Visible*ForShared），与 GetModel 读校验一致。
// 参数:
//   - ctx: 上下文
//   - req: 列表查询请求，包含过滤条件和分页参数
//
// 返回:
//   - *api.ListModelsResponse: 模型列表响应
//   - error: 查询失败时的错误信息
func (b *modelBusiness) ListModels(ctx context.Context, req *api.ListModelsRequest) (*api.ListModelsResponse, error) {
	if req == nil {
		req = &api.ListModelsRequest{}
	}

	// 从header context中获取inManagementMode
	header, ok := types.HeaderFromContext(ctx)
	if !ok {
		return nil, commonerrors.NewRPCErrorf(codes.InvalidArguments, "failed to get header from context")
	}

	userID, orgUUID, projectUUID, _ := types.GetHeaderInfo(header)
	inManagementMode := false
	if header.Context != nil {
		inManagementMode = header.Context.GetInManagementMode()
	}

	// 第二步：根据权限检查结果构建scope conditions
	// 管理模式：直接通过 ResolveAdminScope 获取所有有管理权限的组织和项目，不依赖 Location
	// 非管理模式：需要确定 Location 级别并进行权限检查
	var scopeConditions *types.ScopeConditions
	var err error
	if inManagementMode {
		// 管理模式：直接通过权限获取组织和项目，不依赖 Location
		scopeConditions, err = buildManagementModeScopeConditions(ctx, userID, b.authClient)
	} else {
		// 非管理模式：确定 Location 级别并进行权限检查
		location := determineLocation(ctx, orgUUID, projectUUID)
		trace.GetLogger(ctx).Infof("ListModels: location=%s, inManagementMode=%v, userID=%d, orgID=%s, projectID=%s",
			location, inManagementMode, userID, orgUUID.String(), projectUUID.String())

		// 非管理模式需要提前检查权限
		err = checkListModelPermissionBasedOnLocation(
			ctx,
			location,
			userID,
			orgUUID,
			projectUUID,
			b.authClient,
		)
		if err != nil {
			return nil, commonerrors.NewRPCErrorf(
				codes.PermissionDenied,
				"failed to check permissions: %v",
				err,
			)
		}

		// 构建非管理模式的 scope conditions
		scopeConditions, err = buildScopeConditions(
			ctx,
			location,
			inManagementMode,
			userID,
			orgUUID,
			projectUUID,
			b.db,
			b.authClient,
		)
	}
	if err != nil {
		return nil, commonerrors.NewRPCErrorf(
			codes.ModelRepoModelListFailed,
			"failed to build scope conditions: %v",
			err,
		)
	}

	trace.GetLogger(ctx).Infof("ListModels: scope conditions: %+v", scopeConditions)

	// 使用公共函数执行查询
	apiModels, pagingInfo, err := b.executeListModelsQuery(ctx, req, scopeConditions)
	if err != nil {
		return nil, err
	}

	response := &api.ListModelsResponse{
		Models: apiModels,
		Paging: pagingInfo,
	}

	return response, nil
}

// buildFilterConditions 构建查询过滤条件
// 从 ListModelsRequest 中提取所有过滤条件，构建 filterConditions map
//
//nolint:gocyclo,funlen // 过滤条件构建包含多种类型的处理逻辑，函数较长且复杂度较高但逻辑清晰
func (b *modelBusiness) buildFilterConditions(
	ctx context.Context,
	req *api.ListModelsRequest,
) map[string]interface{} {
	filterConditions := make(map[string]interface{})

	// 范围条件：organization_id 和 project_id 处理
	// 如果两个都设置了，优先使用范围更细的 project_id
	if req.ProjectID != nil && *req.ProjectID != "" {
		// 直接使用 project_id 进行过滤
		filterConditions["project_id"] = *req.ProjectID

		// 如果同时设置了 organization_id，给出警告
		if req.OrganizationID != nil && *req.OrganizationID != "" {
			// 打印警告日志
			trace.GetLogger(ctx).Warnw("organization_id is ignored because project_id is specified",
				"organization_id", *req.OrganizationID,
				"project_id", *req.ProjectID)
		}
	} else if req.OrganizationID != nil && *req.OrganizationID != "" {
		// 直接使用 organization_id 进行过滤
		filterConditions["organization_id"] = *req.OrganizationID
	}
	// 如果都不传，则为平台范围内查看（不添加条件）

	// 处理其他ID过滤条件
	if req.ClusterID != nil && *req.ClusterID != "" {
		filterConditions["cluster_id"] = *req.ClusterID
	}

	// 处理 OwnerID 过滤条件 - 直接使用 owner_id 进行过滤
	if req.OwnerID != nil && *req.OwnerID > 0 {
		filterConditions["owner_id"] = *req.OwnerID
	}

	// 处理 CreatorID 过滤条件 - 直接使用 creator_id 进行过滤
	if req.CreatorID != nil && *req.CreatorID > 0 {
		filterConditions["creator_id"] = *req.CreatorID
	}

	// 处理多值查询参数 - Types，枚举类型
	if len(req.Types) > 0 {
		// 将 ModelType 转换为字符串数组
		var typeStrings []string
		for _, t := range req.Types {
			// 如果包含 MODEL_TYPE_UNSPECIFIED，则不添加类型过滤条件
			if t == types.ModelTypeUnspecified {
				trace.GetLogger(ctx).Infof("ListModels business: MODEL_TYPE_UNSPECIFIED found, skipping type filter")
				break
			}
			typeStrings = append(typeStrings, string(t))
		}
		// 只有在没有UNSPECIFIED类型时才添加过滤条件
		if len(typeStrings) > 0 {
			processedTypes := b.processMultiValueStrings(typeStrings)
			if len(processedTypes) > 0 {
				filterConditions["types"] = processedTypes
				trace.GetLogger(ctx).
					Infof("ListModels business: adding model type filter conditions: %v", processedTypes)
			}
		}
	}

	// 处理多值查询参数 - Names
	if len(req.Names) > 0 {
		// 处理每个名称字符串，将可能包含逗号的字符串拆分成数组
		processedNames := b.processMultiValueStrings(req.Names)
		if len(processedNames) > 0 {
			filterConditions["names"] = processedNames
			trace.GetLogger(ctx).Infof("ListModels business: adding model name filter conditions: %v", processedNames)
		}
	}

	// 布尔值过滤条件
	if req.Builtin != nil {
		filterConditions["builtin"] = *req.Builtin
	}

	if req.Recommended != nil {
		filterConditions["recommended"] = *req.Recommended
	}

	// 处理多值查询参数 - Languages，枚举类型
	if len(req.Languages) > 0 {
		// 将 ModelLanguage 转换为字符串数组
		var languageStrings []string
		for _, l := range req.Languages {
			languageStrings = append(languageStrings, string(l))
		}
		// 使用统一的处理方法
		processedLanguages := b.processMultiValueStrings(languageStrings)
		if len(processedLanguages) > 0 {
			filterConditions["languages"] = processedLanguages
			trace.GetLogger(ctx).
				Infof("ListModels business: adding model language filter conditions: %v", processedLanguages)
		}
	}

	// 处理多值查询参数 - States
	if len(req.States) > 0 {
		// 使用统一的处理方法
		processedStates := b.processMultiValueStrings(req.States)
		if len(processedStates) > 0 {
			filterConditions["states"] = processedStates
			trace.GetLogger(ctx).Infof("ListModels business: adding model state filter conditions: %v", processedStates)
		}
	}

	// 处理多值查询参数 - Usages
	if len(req.Usages) > 0 {
		// 将Usage枚举转换为字符串数组
		usageStrings := make([]string, len(req.Usages))
		for i, usage := range req.Usages {
			usageStrings[i] = string(usage)
		}
		// 处理每个usage字符串，将可能包含逗号的字符串拆分成数组
		processedUsages := b.processMultiValueStrings(usageStrings)
		if len(processedUsages) > 0 {
			filterConditions["usages"] = processedUsages
			trace.GetLogger(ctx).Infof("ListModels business: adding usage filter conditions: %v", processedUsages)
		}
	}

	// 处理多值查询参数 - OwnerTypes，枚举类型
	if len(req.OwnerTypes) > 0 {
		trace.GetLogger(ctx).Infof("Business Layer: Processing OwnerTypes - Input req.OwnerTypes: %v", req.OwnerTypes)
		// 将OwnerType枚举转换为字符串数组
		ownerTypeStrings := make([]string, len(req.OwnerTypes))
		for i, ownerType := range req.OwnerTypes {
			ownerTypeStrings[i] = ownerType.String() // 将OwnerType枚举转换为字符串, fix bug: 枚举类型不能直接转换为字符串
			trace.GetLogger(ctx).Infof(
				"Business Layer: Converting OwnerType[%d]: %v -> %s",
				i,
				ownerType,
				ownerTypeStrings[i],
			)
		}
		trace.GetLogger(ctx).Infof("Business Layer: OwnerType strings after conversion: %v", ownerTypeStrings)
		// 使用统一的处理方法
		processedOwnerTypes := b.processMultiValueStrings(ownerTypeStrings)
		trace.GetLogger(ctx).Infof("Business Layer: OwnerTypes after processMultiValueStrings: %v", processedOwnerTypes)
		if len(processedOwnerTypes) > 0 {
			filterConditions["ownertypes"] = processedOwnerTypes
			trace.GetLogger(ctx).
				Infof("Business Layer: Final filterConditions[\"ownertypes\"]: %v", filterConditions["ownertypes"])
		}
	}

	// 处理多值查询参数 - Frameworks
	if len(req.Frameworks) > 0 {
		processedFrameworks := b.processMultiValueStrings(req.Frameworks)
		if len(processedFrameworks) > 0 {
			filterConditions["frameworks"] = processedFrameworks
			trace.GetLogger(ctx).
				Infof("ListModels business: adding frameworks filter conditions: %v", processedFrameworks)
		}
	}

	// 处理多值查询参数 - Tags
	if len(req.Tags) > 0 {
		// 处理每个tag字符串，将可能包含逗号的字符串拆分成数组
		processedTags := b.processMultiValueStrings(req.Tags)
		if len(processedTags) > 0 {
			filterConditions["tags"] = processedTags
			trace.GetLogger(ctx).Infof("ListModels business: adding tags filter conditions: %v", processedTags)
		}
	}

	// 处理多值查询参数 - Categories
	if len(req.Categories) > 0 {
		categoryStrings := make([]string, 0, len(req.Categories))
		for _, c := range req.Categories {
			// 没有显式 UNSPECIFIED 常量，空值直接跳过
			if c == "" {
				continue
			}
			categoryStrings = append(categoryStrings, string(c))
		}
		processedCategories := b.processMultiValueStrings(categoryStrings)
		if len(processedCategories) > 0 {
			filterConditions["categories"] = processedCategories
		}
	}

	// 处理多值查询参数 - SystemTags
	if len(req.SystemTags) > 0 {
		processedSystemTags := b.processMultiValueStrings(req.SystemTags)
		if len(processedSystemTags) > 0 {
			filterConditions["system_tags"] = processedSystemTags
		}
	}

	return filterConditions
}

// executeListModelsQuery 执行模型列表查询的公共逻辑
// 包括：构建过滤条件、执行查询、转换实体、填充额外信息、加载版本信息
func (b *modelBusiness) executeListModelsQuery(
	ctx context.Context,
	req *api.ListModelsRequest,
	scopeConditions *types.ScopeConditions,
) ([]*api.ModelListItem, *common.PagingInfo, error) {
	// 构建查询条件
	filterConditions := b.buildFilterConditions(ctx, req)
	// 列表接口仅返回轻量字段，避免读取大文本/JSON字段
	filterConditions["summary_only"] = true

	// 处理分页参数
	pageNo, pageSize, sort, order := b.processPagingParams(req.Paging)

	// 调用Repository层列出模型
	// 将scope conditions和filter conditions分别传给repo层，由repo层处理"与"操作
	entities, total, listModelsErr := b.modelRepo.ListModels(
		ctx,
		b.db,
		scopeConditions,
		filterConditions,
		pageNo,
		pageSize,
		sort,
		order,
	)
	if listModelsErr != nil {
		return nil, nil, commonerrors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"failed to list models: %v",
			listModelsErr,
		)
	}

	// 将Domain实体列表转换为轻量API响应
	apiModels, mapperErr := b.modelMapper.ToAPIListItems(ctx, entities)
	if mapperErr != nil {
		return nil, nil, commonerrors.NewRPCErrorf(
			codes.ModelRepoMapperToAPIFailed,
			"failed to convert entities to list items: %v",
			mapperErr,
		)
	}

	// 批量补全轻量列表需要的附加信息
	if enrichErr := b.batchEnrichModelListItemsWithAdditionalInfo(ctx, apiModels); enrichErr != nil {
		return nil, nil, commonerrors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"failed to batch enrich model list items: %v",
			enrichErr,
		)
	}

	// include_revisions=true 时，按需加载版本信息
	if req.IncludeRevisions {
		// 复用现有批量版本加载逻辑：构建临时模型数组，仅使用ID字段
		tempModels := make([]*api.Model, 0, len(apiModels))
		for _, item := range apiModels {
			tempModels = append(tempModels, &api.Model{ID: item.ID})
		}
		b.loadRevisionsForModels(ctx, tempModels)
		for i, temp := range tempModels {
			revisionItems := make([]*api.ModelRevisionListItem, 0, len(temp.Revisions))
			for _, rev := range temp.Revisions {
				revisionItems = append(revisionItems, &api.ModelRevisionListItem{
					ID:    rev.ID,
					Name:  rev.Name,
					State: rev.State,
				})
			}
			apiModels[i].Revisions = revisionItems
		}
	}

	// 构建分页信息
	pagingInfo := &common.PagingInfo{
		Page:     pageNo,
		PageSize: pageSize,
		Total:    total,
	}

	return apiModels, pagingInfo, nil
}

// loadRevisionsForModels 为模型列表批量加载版本信息
// 使用批量查询优化 N+1 问题，一次性查询所有模型的版本
func (b *modelBusiness) loadRevisionsForModels(ctx context.Context, apiModels []*api.Model) {
	if len(apiModels) == 0 {
		return
	}

	// 收集所有模型ID
	modelUUIDs := make([]types.UUID, 0, len(apiModels))
	modelIDToUUID := make(map[string]types.UUID, len(apiModels))
	for _, model := range apiModels {
		modelUUID, parseErr := types.ParseUUID(model.ID)
		if parseErr != nil {
			trace.GetLogger(ctx).Warnf("Failed to parse model ID %s: %v", model.ID, parseErr)
			continue
		}
		modelUUIDs = append(modelUUIDs, modelUUID)
		modelIDToUUID[model.ID] = modelUUID
	}

	if len(modelUUIDs) == 0 {
		return
	}

	// 批量查询所有模型的版本
	revisionsByModelID, batchListErr := b.revisionRepo.BatchListModelRevisions(ctx, b.db, modelUUIDs)
	if batchListErr != nil {
		trace.GetLogger(ctx).Warnf("Failed to batch get revisions: %v", batchListErr)
		return
	}

	// 为每个模型设置版本
	for _, model := range apiModels {
		modelUUID, exists := modelIDToUUID[model.ID]
		if !exists {
			// 如果模型ID解析失败，跳过
			continue
		}

		revisionEntities, ok := revisionsByModelID[modelUUID]
		if !ok {
			// 如果没有找到版本，设置为空列表
			model.Revisions = []*api.ModelRevision{}
			continue
		}

		// 转换版本实体为API格式
		apiRevisions := make([]*api.ModelRevision, 0, len(revisionEntities))
		for _, revisionEntity := range revisionEntities {
			apiRevision, revisionMapperErr := b.revisionMapper.ToAPI(ctx, revisionEntity)
			if revisionMapperErr != nil {
				trace.GetLogger(ctx).Warnf("Failed to convert revision entity to API for revision %s: %v",
					revisionEntity.ID.String(), revisionMapperErr)
				continue
			}
			apiRevisions = append(apiRevisions, apiRevision)
		}

		model.Revisions = apiRevisions
	}
}

// queryAndMarkDeletingInScope 根据范围查询模型并标记为删除状态
// 统一的查询和标记逻辑，支持不同范围级别的删除操作
//
// 参数:
//   - ctx: 上下文
//   - tx: 数据库事务
//   - location: 删除范围类型（platform/organization/project）
//   - scopeIDs: 范围ID列表（根据location类型不同）
//   - isRemoveMember: 是否删除特定用户的模型
//   - userID: 用户ID（当isRemoveMember为true时必填）
//
// 返回:
//   - modelIDs: 要删除的模型ID列表
//   - revisionIDs: 要删除的版本ID列表
//   - error: 查询失败时的错误信息
func (b *modelBusiness) queryAndMarkDeletingInScope(
	ctx context.Context,
	tx *gorm.DB,
	location types.Location,
	scopeIDs []types.UUID,
	isRemoveMember bool,
	userID *int64,
) (modelIDs []string, revisionIDs []string, err error) {
	// 参数验证
	if err := b.validateScopeDeletionParams(location, scopeIDs, isRemoveMember, userID); err != nil {
		return nil, nil, err
	}

	// 查询模型ID
	modelIDs, err = b.queryModelsInScope(ctx, tx, location, scopeIDs, isRemoveMember, userID)
	if err != nil {
		return nil, nil, err
	}

	if len(modelIDs) == 0 {
		return []string{}, []string{}, nil
	}

	// 查询版本ID并标记删除
	revisionIDs, err = b.queryRevisionsAndMarkDeleting(ctx, tx, modelIDs)
	if err != nil {
		return nil, nil, err
	}

	return modelIDs, revisionIDs, nil
}

// validateScopeDeletionParams 验证作用域删除参数
func (b *modelBusiness) validateScopeDeletionParams(
	location types.Location,
	scopeIDs []types.UUID,
	isRemoveMember bool,
	userID *int64,
) error {
	// 平台级别的删除不需要scopeIDs，其他级别需要
	if location != types.PlatformLevel && len(scopeIDs) == 0 {
		return commonerrors.NewRPCErrorf(codes.InvalidArguments, "scope ids list is empty")
	}

	// 如果isRemoveMember为true，userID必须提供
	if isRemoveMember {
		if userID == nil || *userID <= 0 {
			return commonerrors.NewRPCErrorf(
				codes.InvalidArguments,
				"user id is required when isRemoveMember is true",
			)
		}
	}

	return nil
}

// queryModelsInScope 根据作用域查询模型ID
func (b *modelBusiness) queryModelsInScope(
	ctx context.Context,
	tx *gorm.DB,
	location types.Location,
	scopeIDs []types.UUID,
	isRemoveMember bool,
	userID *int64,
) ([]string, error) {
	// 构建安全的日志信息
	var userIDStr string
	if userID != nil {
		userIDStr = fmt.Sprintf("%d", *userID)
	} else {
		userIDStr = "nil"
	}

	trace.GetLogger(ctx).Infof("queryModelsInScope: location=%s, isRemoveMember=%t, userID=%s, scopeIDs=%v",
		location, isRemoveMember, userIDStr, scopeIDs)

	// 根据location和isRemoveMember参数决定查询策略
	switch location {
	case types.ProjectLevel:
		return b.queryProjectModels(ctx, tx, scopeIDs, isRemoveMember, userID)
	case types.OrganizationLevel:
		return b.queryOrganizationModels(ctx, tx, scopeIDs, isRemoveMember, userID)
	case types.PlatformLevel:
		return b.queryPlatformModels(ctx, tx, isRemoveMember, userID)
	default:
		return nil, commonerrors.NewRPCErrorf(
			codes.InvalidArguments,
			"unsupported location type: %s",
			location,
		)
	}
}

// queryProjectModels 查询项目模型
func (b *modelBusiness) queryProjectModels(
	ctx context.Context,
	tx *gorm.DB,
	scopeIDs []types.UUID,
	isRemoveMember bool,
	userID *int64,
) ([]string, error) {
	if isRemoveMember {
		return b.modelRepo.BatchGetUserModelsInProjects(ctx, tx, *userID, scopeIDs)
	}
	return b.modelRepo.BatchGetModelsInProjects(ctx, tx, scopeIDs)
}

// queryOrganizationModels 查询组织模型
func (b *modelBusiness) queryOrganizationModels(
	ctx context.Context,
	tx *gorm.DB,
	scopeIDs []types.UUID,
	isRemoveMember bool,
	userID *int64,
) ([]string, error) {
	if isRemoveMember {
		return b.modelRepo.BatchGetUserModelsInOrgs(ctx, tx, *userID, scopeIDs)
	}
	return b.modelRepo.BatchGetModelsInOrgs(ctx, tx, scopeIDs)
}

// queryPlatformModels 查询平台模型
func (b *modelBusiness) queryPlatformModels(
	ctx context.Context,
	tx *gorm.DB,
	isRemoveMember bool,
	userID *int64,
) ([]string, error) {
	if isRemoveMember {
		return b.modelRepo.BatchGetUserAllModels(ctx, tx, *userID)
	}
	// 平台级别暂不支持删除所有模型，需要明确指定组织或项目
	return nil, commonerrors.NewRPCErrorf(
		codes.InvalidArguments,
		"platform level deletion without user scope is not supported",
	)
}

// queryRevisionsAndMarkDeleting 查询版本并标记删除
func (b *modelBusiness) queryRevisionsAndMarkDeleting(
	ctx context.Context,
	tx *gorm.DB,
	modelIDs []string,
) ([]string, error) {
	// 根据模型ID列表查询所有版本ID
	revisionIDs, err := b.revisionRepo.BatchGetRevisionsByModelIDs(ctx, tx, modelIDs)
	if err != nil {
		return nil, fmt.Errorf("failed to get model revisions: %w", err)
	}

	trace.GetLogger(ctx).Infof("queryRevisionsAndMarkDeleting: found %d models and %d revisions to delete",
		len(modelIDs), len(revisionIDs))

	// 标记模型状态为 deleting
	if err := b.markModelsAsDeleting(ctx, tx, modelIDs); err != nil {
		return nil, err
	}

	// 标记版本状态为 deleting
	if err := b.markRevisionsAsDeleting(ctx, tx, revisionIDs); err != nil {
		return nil, err
	}

	return revisionIDs, nil
}

// markModelsAsDeleting 标记模型为删除状态
func (b *modelBusiness) markModelsAsDeleting(ctx context.Context, tx *gorm.DB, modelIDs []string) error {
	if len(modelIDs) == 0 {
		return nil
	}

	modelFailures, err := b.modelRepo.BatchMarkModelsAsState(ctx, tx, modelIDs, types.ModelStateDeleting)
	if err != nil {
		return fmt.Errorf("failed to mark models as deleting: %w", err)
	}

	if len(modelFailures) > 0 {
		trace.GetLogger(ctx).Warnf("markModelsAsDeleting: failed to mark %d models as deleting", len(modelFailures))
	}

	return nil
}

// markRevisionsAsDeleting 标记版本为删除状态
func (b *modelBusiness) markRevisionsAsDeleting(ctx context.Context, tx *gorm.DB, revisionIDs []string) error {
	if len(revisionIDs) == 0 {
		return nil
	}

	if err := b.revisionRepo.BatchMarkRevisionsAsState(ctx, tx, revisionIDs, types.RevisionStateDeleting); err != nil {
		return fmt.Errorf("failed to mark revisions as deleting: %w", err)
	}

	return nil
}

// batchDeleteModelsInScope 通用的批量删除函数，支持不同范围的删除操作
// 统一的删除逻辑，支持项目、组织、平台级别的删除
//
// 简化的事务流程（异步删除模式）：
//  1. 查询并标记状态（事务内）：查询模型和版本，批量标记为 DELETING
//  2. 返回成功，具体的清理工作由 failover daemon 异步处理
//     已实现：FailoverBusiness.RecoverDeletingRevisions 会处理 DELETING 状态的资源清理：
//     - 批量调用 worker 删除文件（停止作业、删除软链接、清理 source）
//     - 批量释放配额（只释放占用配额的状态，使用domain.IsQuotaOccupyingState判断）
//     - 删除数据库记录（删除 revision 和 model 记录）
//
// 参数:
//   - ctx: 上下文
//   - location: 删除范围类型（platform/organization/project）
//   - scopeIDs: 范围ID列表（根据location类型不同）
//   - isRemoveMember: 是否删除特定用户的模型
//   - userID: 用户ID（当isRemoveMember为true时必填）
//
// 返回:
//   - *api.BatchOperationResponse: 删除结果响应
//   - error: 删除失败时的错误信息
func (b *modelBusiness) batchDeleteModelsInScope(
	ctx context.Context,
	location types.Location,
	scopeIDs []types.UUID,
	isRemoveMember bool,
	userID *int64,
) (*api.BatchOperationResponse, error) {
	logger := trace.GetLogger(ctx)

	// ========== 第一阶段：查询并标记状态（事务内） ==========
	// 查询模型和版本，批量标记为 DELETING 状态
	// 标记 DELETING 状态后，具体的清理工作由 failover daemon 异步处理
	modelIDs, revisionIDs, err := b.queryAndMarkDeletingPhase(ctx, location, scopeIDs, isRemoveMember, userID)
	if err != nil {
		return nil, err
	}

	if len(modelIDs) == 0 {
		return &api.BatchOperationResponse{AllSuccess: true, Failures: []*api.DeleteFailureItem{}}, nil
	}

	logger.Infof(
		"batchDeleteModelsInScope: Marked %d models and %d revisions as DELETING, cleanup will be handled by failover daemon",
		len(modelIDs),
		len(revisionIDs),
	)

	// 标记 DELETING 状态后直接返回成功
	// 具体的清理工作（worker 删除文件、释放配额、删除数据库记录）由 failover daemon 异步处理
	return &api.BatchOperationResponse{
		AllSuccess: true,
		Failures:   []*api.DeleteFailureItem{},
	}, nil
}

// queryAndMarkDeletingPhase 查询并标记删除阶段
// 返回模型ID列表和版本ID列表
func (b *modelBusiness) queryAndMarkDeletingPhase(
	ctx context.Context,
	location types.Location,
	scopeIDs []types.UUID,
	isRemoveMember bool,
	userID *int64,
) (modelIDs []string, revisionIDs []string, err error) {
	err = b.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var queryErr error
		modelIDs, revisionIDs, queryErr = b.queryAndMarkDeletingInScope(
			ctx, tx, location, scopeIDs, isRemoveMember, userID)
		return queryErr
	})
	if err != nil {
		return nil, nil, commonerrors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"failed to mark revisions for deletion: %v",
			err,
		)
	}

	return modelIDs, revisionIDs, nil
}

// SetModelRecommend 设置模型推荐状态
// 设置或取消模型的推荐状态，推荐的模型会在首页或推荐列表中优先显示
// 参数:
//   - ctx: 上下文
//   - req: 设置推荐请求，包含模型ID和推荐状态
//
// 返回:
//   - error: 设置失败时的错误信息
//
//nolint:gocyclo,funlen,nestif // 推荐设置事务内逻辑集中，暂不拆分函数
func (b *modelBusiness) SetModelRecommend(ctx context.Context, req *api.SetModelRecommendRequest) error {
	if req == nil {
		return commonerrors.NewRPCErrorf(codes.InvalidArguments, "set model recommend request is nil")
	}

	if req.ModelID == "" {
		return commonerrors.NewRPCErrorf(codes.InvalidArguments, "model id is empty")
	}

	// 解析UUID
	uuid, parseErr := types.ParseUUID(req.ModelID)
	if parseErr != nil {
		return commonerrors.NewRPCErrorf(codes.InvalidArguments, "invalid model id: %v", parseErr)
	}

	// 仅在设置推荐时解析 image_id，避免在事务中做字符串处理和 UUID 解析
	var imgUUID *types.UUID
	if req.RecommendScore > 0 && req.ImageID != nil && strings.TrimSpace(*req.ImageID) != "" {
		parsed, perr := types.ParseUUID(strings.TrimSpace(*req.ImageID))
		if perr != nil {
			return commonerrors.NewRPCErrorf(codes.InvalidArguments, "invalid image_id: %v", perr)
		}
		imgUUID = &parsed
	}

	// 在事务中执行所有更新操作，确保原子性
	txErr := b.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 获取现有模型
		existingEntity, getModelErr := b.modelRepo.GetModelByID(ctx, tx, &uuid)
		if getModelErr != nil {
			// 检查是否是哨兵错误
			if errors.Is(getModelErr, domain.ErrEntityNotFound) {
				return commonerrors.NewRPCErrorf(codes.ModelRepoModelNotFound, "model not found")
			}
			if errors.Is(getModelErr, domain.ErrInvalidParameter) {
				return commonerrors.NewRPCErrorf(codes.InvalidArguments, "validation failed: %v", getModelErr)
			}
			if errors.Is(getModelErr, domain.ErrEntityNil) {
				return commonerrors.NewRPCErrorf(codes.ModelRepoFailOnDBOperations, "internal error: %v", getModelErr)
			}
			return commonerrors.NewRPCErrorf(
				codes.ModelRepoFailOnDBOperations,
				"failed to get existing model: %v",
				getModelErr,
			)
		}

		// 获取用户信息和管理模式
		header, ok := types.HeaderFromContext(ctx)
		if !ok {
			return commonerrors.NewRPCErrorf(codes.InvalidArguments, "failed to get header from context")
		}
		userID, currentOrgUUID, currentProjectUUID, _ := types.GetHeaderInfo(header)
		inManagementMode := false
		if header.Context != nil {
			inManagementMode = header.Context.GetInManagementMode()
		}

		// 检查模型是否为平台级共享模型（owner_type 必须是 PLATFORM）
		// 注意：管理模式和平台管理员权限检查已在service层完成
		if existingEntity.OwnerType != int32(types.OwnerTypePlatform) {
			return commonerrors.NewRPCErrorf(
				codes.PermissionDenied,
				"only platform-level shared models can be recommended",
			)
		}

		// 验证模型属于当前组织或项目或个人
		// SetModelRecommend failOnNonActive 设置为 true
		if err := CheckModelBelongsTo(existingEntity, userID, currentOrgUUID, currentProjectUUID, inManagementMode, b.authClient, true); err != nil {
			return err
		}

		// 权限检查已在service层检查

		if req.RecommendScore < 0 {
			return commonerrors.NewRPCErrorf(codes.InvalidArguments, "recommend_score must be >= 0")
		}

		if req.RecommendScore != 0 {
			if req.Slogan != nil && utf8.RuneCountInString(strings.TrimSpace(*req.Slogan)) > 60 {
				return commonerrors.NewRPCErrorf(codes.InvalidArguments, "slogan exceeds max length 60 characters")
			}
		}

		// 首推下限：取消推荐时不得清空最后一个平台推荐模型
		if req.RecommendScore == 0 && existingEntity.RecommendScore != 0 {
			minRequired := constants.MinPlatformRecommendedModelLimit()
			hasEnough, cntErr := b.modelRepo.HasAtLeastPlatformModelsWithRecommendScore(ctx, tx, &uuid, minRequired)
			if cntErr != nil {
				return commonerrors.NewRPCErrorf(
					codes.ModelRepoFailOnDBOperations,
					"failed to check recommended models threshold: %v",
					cntErr,
				)
			}
			if !hasEnough {
				return commonerrors.NewRPCErrorf(
					codes.ModelRepoTopRecommendGuardConflict,
					"cannot clear recommendation: at least %d top-recommended platform models must remain",
					minRequired,
				)
			}
		}

		existingEntity.RecommendScore = req.RecommendScore

		if req.RecommendScore == 0 {
			if delErr := b.modelRepo.DeleteRecommendationsForModel(ctx, tx, uuid); delErr != nil {
				return commonerrors.NewRPCErrorf(
					codes.ModelRepoFailOnDBOperations,
					"failed to delete recommendation row: %v",
					delErr,
				)
			}
		} else {
			var sloganPtr *string
			if req.Slogan != nil {
				s := strings.TrimSpace(*req.Slogan)
				if s != "" {
					sloganPtr = &s
				}
			}
			now := time.Now().UTC()
			rec := &domain.RecommendationEntity{
				RecommendType: domain.RecommendTypeModel,
				EntityID:      uuid,
				Slogan:        sloganPtr,
				ImageID:       imgUUID,
				Operator:      userID,
				RecommendedAt: now,
			}
			if upsertErr := b.modelRepo.UpsertModelRecommendation(ctx, tx, rec); upsertErr != nil {
				return commonerrors.NewRPCErrorf(codes.ModelRepoFailOnDBOperations, "failed to upsert recommendation: %v", upsertErr)
			}
		}

		// 调用Repository层更新模型
		_, updateErr := b.modelRepo.UpdateModel(ctx, tx, existingEntity)
		if updateErr != nil {
			// 检查是否是哨兵错误
			if errors.Is(updateErr, domain.ErrInvalidParameter) {
				return commonerrors.NewRPCErrorf(codes.InvalidArguments, "validation failed: %v", updateErr)
			}
			if errors.Is(updateErr, domain.ErrEntityNil) {
				return commonerrors.NewRPCErrorf(codes.ModelRepoFailOnDBOperations, "internal error: %v", updateErr)
			}
			return commonerrors.NewRPCErrorf(
				codes.ModelRepoModelUpdateFailed,
				"failed to update model recommend status: %v",
				updateErr,
			)
		}

		return nil
	})

	if txErr != nil {
		// 检查是否是权限错误及其他已知错误，如果是权限错误，直接返回，不要包装成事务失败
		if commonerrors.IsError(txErr, codes.PermissionDenied) ||
			commonerrors.IsError(txErr, codes.InvalidArguments) ||
			commonerrors.IsError(txErr, codes.ModelRepoModelUpdateFailed) ||
			commonerrors.IsError(txErr, codes.ModelRepoModelNotFound) ||
			commonerrors.IsError(txErr, codes.ModelRepoTopRecommendGuardConflict) {
			return txErr
		}

		return commonerrors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"transaction failed: %v",
			txErr,
		)
	}

	return nil
}

// ListRecommendedModels 推荐模型列表（平台共享模型池）。
func (b *modelBusiness) ListRecommendedModels(
	ctx context.Context,
	req *api.ListRecommendedModelsRequest,
) (*api.ListRecommendedModelsResponse, error) {
	if req == nil {
		return nil, commonerrors.NewRPCErrorf(codes.InvalidArguments, "request is nil")
	}
	mode := strings.TrimSpace(strings.ToLower(req.Mode))
	if !constants.IsValidRecommendMode(mode) {
		return nil, commonerrors.NewRPCErrorf(codes.InvalidArguments, "invalid mode %q", req.Mode)
	}
	topK := constants.TopRecommendModelLimit()
	topN := constants.RecommendModelLimit()
	if topN < topK {
		topN = topK
	}
	pageNo, pageSize := int32(1), int32(20)
	if req.Paging != nil {
		if req.Paging.Page > 0 {
			pageNo = req.Paging.Page
		}
		if req.Paging.PageSize > 0 {
			pageSize = req.Paging.PageSize
		}
	}
	var filterConditions map[string]interface{}
	if mode == constants.RecommendModeGeneral || mode == constants.RecommendModeAll {
		filterConditions = b.buildRecommendedFilterConditions(ctx, req)
	}
	rows, total, err := b.modelRepo.ListPlatformRecommendedModels(
		ctx,
		nil,
		mode,
		topK,
		topN,
		pageNo,
		pageSize,
		filterConditions,
	)
	if err != nil {
		return nil, commonerrors.NewRPCErrorf(
			codes.ModelRepoModelListFailed,
			"failed to list recommended models: %v",
			err,
		)
	}
	items := make([]*api.RecommendedModelListItem, 0, len(rows))
	for _, row := range rows {
		if row == nil || row.Model == nil {
			continue
		}
		apiModel, mapErr := b.modelMapper.ToAPI(ctx, row.Model)
		if mapErr != nil {
			return nil, mapErr
		}
		item := &api.RecommendedModelListItem{Model: apiModel}
		if mode != constants.RecommendModeGeneral {
			item.Slogan = row.Slogan
			if row.ImageID != nil {
				s := row.ImageID.String()
				item.ImageID = &s
			}
			item.RecommendedAt = row.RecommendedAt
			item.Operator = row.Operator
		}
		if mode == constants.RecommendModeAll {
			score := row.Model.RecommendScore
			item.RecommendScore = &score
		}
		items = append(items, item)
	}
	out := &api.ListRecommendedModelsResponse{Items: items}
	if mode == constants.RecommendModeAll {
		out.Paging = &common.PagingInfo{
			Page:     pageNo,
			PageSize: pageSize,
			Total:    total,
		}
	}
	return out, nil
}

func (b *modelBusiness) buildRecommendedFilterConditions(
	ctx context.Context,
	req *api.ListRecommendedModelsRequest,
) map[string]interface{} {
	if req == nil {
		return map[string]interface{}{}
	}
	// 复用 ListModels 过滤构建逻辑（不支持 organization_id/project_id）。
	bridgeReq := &api.ListModelsRequest{
		Names:       req.Names,
		Types:       req.Types,
		States:      req.States,
		Builtin:     req.Builtin,
		Recommended: req.Recommended,
		ClusterID:   req.ClusterID,
		OwnerID:     req.OwnerID,
		CreatorID:   req.CreatorID,
		Frameworks:  req.Frameworks,
		OwnerTypes:  req.OwnerTypes,
		Languages:   req.Languages,
		Usages:      req.Usages,
		Tags:        req.Tags,
		Categories:  req.Categories,
		SystemTags:  req.SystemTags,
	}
	return b.buildFilterConditions(ctx, bridgeReq)
}

// BatchGetModelRecommendFlags 批量查询模型是否处于首推 / 一般推荐集合。
func (b *modelBusiness) BatchGetModelRecommendFlags(
	ctx context.Context,
	req *api.BatchGetModelRecommendFlagsRequest,
) (*api.BatchGetModelRecommendFlagsResponse, error) {
	if req == nil {
		return nil, commonerrors.NewRPCErrorf(codes.InvalidArguments, "request is nil")
	}
	if req.Type != "model" {
		return nil, commonerrors.NewRPCErrorf(codes.InvalidArguments, "unsupported type %q", req.Type)
	}
	if len(req.IDs) == 0 {
		return &api.BatchGetModelRecommendFlagsResponse{Type: req.Type, Items: []*api.ModelRecommendFlagItem{}}, nil
	}
	if len(req.IDs) > 100 {
		return nil, commonerrors.NewRPCErrorf(codes.InvalidArguments, "ids exceeds maximum 100")
	}
	topK := constants.TopRecommendModelLimit()
	topN := constants.RecommendModelLimit()
	if topN < topK {
		topN = topK
	}
	topSet, err := b.modelRepo.PlatformTopRecommendModelIDSet(ctx, nil, topK)
	if err != nil {
		return nil, commonerrors.NewRPCErrorf(
			codes.ModelRepoModelListFailed,
			"failed to load top recommend set: %v",
			err,
		)
	}
	genSet, err := b.modelRepo.PlatformGeneralRecommendModelIDSet(ctx, nil, topN)
	if err != nil {
		return nil, commonerrors.NewRPCErrorf(
			codes.ModelRepoModelListFailed,
			"failed to load general recommend set: %v",
			err,
		)
	}
	items := make([]*api.ModelRecommendFlagItem, 0, len(req.IDs))
	for _, id := range req.IDs {
		if _, perr := types.ParseUUID(id); perr != nil {
			return nil, commonerrors.NewRPCErrorf(codes.InvalidArguments, "invalid model id: %v", perr)
		}
		_, isTop := topSet[id]
		_, inGeneral := genSet[id]
		items = append(items, &api.ModelRecommendFlagItem{
			ID:        id,
			IsTop:     isTop,
			IsGeneral: inGeneral || isTop,
		})
	}
	return &api.BatchGetModelRecommendFlagsResponse{Type: req.Type, Items: items}, nil
}

// GetModelStatistics 获取模型统计信息
// 与ListModels的主要区别：统计只关心当前组织或项目下的模型，不包含上级共享模型
// 参数:
//   - ctx: 上下文
//   - req: 统计查询请求，可包含统计维度和过滤条件
//
// 返回:
//   - *api.GetModelStatisticsResponse: 统计信息响应
//   - error: 查询失败时的错误信息
func (b *modelBusiness) GetModelStatistics(
	ctx context.Context,
) (*api.GetModelStatisticsResponse, error) {
	// 从header context中获取用户信息
	header, ok := types.HeaderFromContext(ctx)
	if !ok {
		return nil, commonerrors.NewRPCErrorf(codes.InvalidArguments, "failed to get header from context")
	}

	userID, orgUUID, projectUUID, _ := types.GetHeaderInfo(header)

	// 统计接口不支持管理模式
	inManagementMode := false
	if header.Context != nil {
		inManagementMode = header.Context.GetInManagementMode()
		if inManagementMode {
			return nil, commonerrors.NewRPCErrorf(
				codes.InvalidArguments,
				"statistics APIs do not support management mode",
			)
		}
	}

	// 确定当前请求的Location级别（从用户信息中获取，而不是从参数中）
	location := determineLocation(ctx, orgUUID, projectUUID)
	trace.GetLogger(ctx).Infof("GetModelStatistics: location=%s, userID=%d, orgID=%s, projectID=%s",
		location, userID, orgUUID.String(), projectUUID.String())

	// 入口：需具备当前上下文的组织/项目成员身份（*Meta）；统计 scope 与列表 ListModels 可分叉，见 buildStatisticsScopeConditions。
	err := checkListModelPermissionBasedOnLocation(
		ctx,
		location,
		userID,
		orgUUID,
		projectUUID,
		b.authClient,
	)
	if err != nil {
		return nil, commonerrors.NewRPCErrorf(
			codes.PermissionDenied,
			"failed to check permissions: %v",
			err,
		)
	}

	// 构建统计专用的scope conditions（不包含上级共享模型）
	scopeConditions, err := buildStatisticsScopeConditions(
		ctx,
		location,
		inManagementMode,
		userID,
		orgUUID,
		projectUUID,
		b.db,
		b.authClient,
	)
	if err != nil {
		return nil, commonerrors.NewRPCErrorf(
			codes.ModelRepoModelListFailed,
			"failed to build statistics scope conditions: %v",
			err,
		)
	}

	trace.GetLogger(ctx).Infof("GetModelStatistics: scope conditions: %+v", scopeConditions)

	// 统计指定可见范围内私人模型数量
	privateModelsCount, err := b.modelRepo.CountPrivateModelsInScope(ctx, b.db, scopeConditions, userID)
	if err != nil {
		return nil, commonerrors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"failed to count private models: %v",
			err,
		)
	}
	// 统计指定可见范围内的共享模型数量（平台/组织/项目共享）
	sharedModelsCount, err := b.modelRepo.CountSharedModelsInScope(ctx, b.db, scopeConditions)
	if err != nil {
		return nil, commonerrors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"failed to count shared models: %v",
			err,
		)
	}
	total := privateModelsCount + sharedModelsCount

	return &api.GetModelStatisticsResponse{
		Total:              total,
		PrivateModelsCount: privateModelsCount,
		SharedModelsCount:  sharedModelsCount,
	}, nil
}

// ListModelsInStatistics 获取统计模式下的模型列表（分页）
// 与ListModels的主要区别：统计只关心当前组织或项目下的模型，不包含上级共享模型
// 通过用户信息和权限相关字段确定统计范围，支持与ListModels相同的所有过滤条件
// 参数:
//   - ctx: 上下文
//   - req: 统计模式下的模型列表查询请求，复用ListModelsRequest的所有字段
//
// 返回:
//   - *api.ListModelsInStatisticsResponse: 统计模式下的模型列表响应
//   - error: 查询失败时的错误信息
func (b *modelBusiness) ListModelsInStatistics(
	ctx context.Context,
	req *api.ListModelsRequest,
) (*api.ListModelsInStatisticsResponse, error) {
	if req == nil {
		return nil, commonerrors.NewRPCErrorf(codes.InvalidArguments, "list models in statistics request is nil")
	}

	// 从header context中获取用户信息
	header, ok := types.HeaderFromContext(ctx)
	if !ok {
		return nil, commonerrors.NewRPCErrorf(codes.InvalidArguments, "failed to get header from context")
	}

	userID, orgUUID, projectUUID, _ := types.GetHeaderInfo(header)

	// 统计接口不支持管理模式
	inManagementMode := false
	if header.Context != nil {
		inManagementMode = header.Context.GetInManagementMode()
		if inManagementMode {
			return nil, commonerrors.NewRPCErrorf(
				codes.InvalidArguments,
				"statistics APIs do not support management mode",
			)
		}
	}

	// 确定当前请求的Location级别（从用户信息中获取，而不是从参数中）
	location := determineLocation(ctx, orgUUID, projectUUID)
	trace.GetLogger(ctx).Infof("ListModelsInStatistics: location=%s, userID=%d, orgID=%s, projectID=%s",
		location, userID, orgUUID.String(), projectUUID.String())

	// 入口：需具备当前上下文的组织/项目成员身份（*Meta）；统计 scope 与列表 ListModels 可分叉，见 buildStatisticsScopeConditions。
	err := checkListModelPermissionBasedOnLocation(
		ctx,
		location,
		userID,
		orgUUID,
		projectUUID,
		b.authClient,
	)
	if err != nil {
		return nil, commonerrors.NewRPCErrorf(
			codes.PermissionDenied,
			"failed to check permissions: %v",
			err,
		)
	}

	// 构建统计专用的scope conditions（不包含上级共享模型）
	scopeConditions, err := buildStatisticsScopeConditions(
		ctx,
		location,
		inManagementMode,
		userID,
		orgUUID,
		projectUUID,
		b.db,
		b.authClient,
	)
	if err != nil {
		return nil, commonerrors.NewRPCErrorf(
			codes.ModelRepoModelListFailed,
			"failed to build statistics scope conditions: %v",
			err,
		)
	}

	trace.GetLogger(ctx).Infof("ListModelsInStatistics: scope conditions: %+v", scopeConditions)

	// 使用公共函数执行查询（复用 ListModelsRequest）
	apiModels, pagingInfo, err := b.executeListModelsQuery(ctx, req, scopeConditions)
	if err != nil {
		return nil, err
	}

	return &api.ListModelsInStatisticsResponse{
		Paging: pagingInfo,
		Models: apiModels,
	}, nil
}

// ListAvailableModels 列出可用模型（模型与版本均为 AVAILABLE）
// 复用 ListModels 的 scope/过滤/分页逻辑，但会强制 state=AVAILABLE 且要求存在 AVAILABLE revision。
//
//nolint:funlen // Reuse existing list scope/filters + revisions loading logic; keep function for now
func (b *modelBusiness) ListAvailableModels(
	ctx context.Context,
	req *api.ListModelsRequest,
) (*api.ListAvailableModelsResponse, error) {
	if req == nil {
		req = &api.ListModelsRequest{}
	}

	// 从header context中获取inManagementMode
	header, ok := types.HeaderFromContext(ctx)
	if !ok {
		return nil, commonerrors.NewRPCErrorf(codes.InvalidArguments, "failed to get header from context")
	}

	userID, orgUUID, projectUUID, _ := types.GetHeaderInfo(header)
	inManagementMode := false
	if header.Context != nil {
		inManagementMode = header.Context.GetInManagementMode()
	}

	// 构建 scope conditions（逻辑同 ListModels）
	var scopeConditions *types.ScopeConditions
	var err error
	if inManagementMode {
		scopeConditions, err = buildManagementModeScopeConditions(ctx, userID, b.authClient)
	} else {
		location := determineLocation(ctx, orgUUID, projectUUID)
		err = checkListModelPermissionBasedOnLocation(
			ctx,
			location,
			userID,
			orgUUID,
			projectUUID,
			b.authClient,
		)
		if err != nil {
			return nil, commonerrors.NewRPCErrorf(
				codes.PermissionDenied,
				"failed to check permissions: %v",
				err,
			)
		}
		scopeConditions, err = buildScopeConditions(
			ctx,
			location,
			inManagementMode,
			userID,
			orgUUID,
			projectUUID,
			b.db,
			b.authClient,
		)
	}
	if err != nil {
		return nil, commonerrors.NewRPCErrorf(
			codes.ModelRepoModelListFailed,
			"failed to build scope conditions: %v",
			err,
		)
	}

	// 过滤条件：复用 buildFilterConditions，但强制 states=AVAILABLE
	filterConditions := b.buildFilterConditions(ctx, req)
	filterConditions["states"] = []string{string(types.ModelStateAvailable)}
	filterConditions["compact_only"] = true
	filterConditions["require_available_revision"] = true

	pageNo, pageSize, sort, order := b.processPagingParams(req.Paging)

	entities, total, listErr := b.modelRepo.ListModels(
		ctx,
		b.db,
		scopeConditions,
		filterConditions,
		pageNo,
		pageSize,
		sort,
		order,
	)
	if listErr != nil {
		return nil, commonerrors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"failed to list available models: %v",
			listErr,
		)
	}

	// 批量查询所有模型的 revisions，然后只保留 AVAILABLE 的 revision（并裁剪为 id/name）
	modelUUIDs := make([]types.UUID, 0, len(entities))
	for _, e := range entities {
		u := e.ID
		modelUUIDs = append(modelUUIDs, u)
	}

	revisionsByModelID, batchErr := b.revisionRepo.BatchListModelRevisions(ctx, b.db, modelUUIDs)
	if batchErr != nil {
		return nil, commonerrors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"failed to batch list revisions: %v",
			batchErr,
		)
	}

	items := make([]*api.AvailableModelItem, 0, len(entities))
	for _, e := range entities {
		modelUUID := e.ID
		revisionEntities := revisionsByModelID[modelUUID]
		revs := make([]*api.AvailableRevisionItem, 0, len(revisionEntities))
		for _, r := range revisionEntities {
			if r.State == string(types.RevisionStateAvailable) {
				revs = append(revs, &api.AvailableRevisionItem{
					ID:   r.ID.String(),
					Name: r.Name,
				})
			}
		}

		// 保险：虽然 repo 已要求存在 AVAILABLE revision，但仍跳过空列表
		if len(revs) == 0 {
			continue
		}

		var orgID *string
		if e.OrganizationID != nil {
			s := e.OrganizationID.String()
			orgID = &s
		}
		var projectID *string
		if e.ProjectID != nil {
			s := e.ProjectID.String()
			projectID = &s
		}

		cat, mdlType, usages := b.modelMapper.TaxonomyToAPI(e)

		items = append(items, &api.AvailableModelItem{
			ID:             e.ID.String(),
			Name:           e.Name,
			OwnerType:      api.OwnerType(e.OwnerType),
			OrganizationID: orgID,
			ProjectID:      projectID,
			OwnerID:        e.OwnerID,
			Builtin:        e.Builtin,
			Revisions:      revs,
			Category:       cat,
			Type:           mdlType,
			Usages:         usages,
		})
	}

	return &api.ListAvailableModelsResponse{
		Paging: &common.PagingInfo{
			Page:     pageNo,
			PageSize: pageSize,
			Total:    total,
		},
		Models: items,
	}, nil
}

// BatchGetModelUnitWithIDs 根据ID列表获取模型和版本信息
// 参考GetOrgUnitsWithIDs的实现模式
//
// 参数:
//   - ctx: 请求上下文
//   - req: 包含模型单元列表的请求
//
// 返回:
//   - *api.BatchGetModelUnitWithIDsResponse: 成功查询到的模型单元信息映射和查询失败的ID列表
//   - error: 错误信息
func (b *modelBusiness) BatchGetModelUnitWithIDs(
	ctx context.Context,
	req *api.BatchGetModelUnitWithIDsRequest,
) (*api.BatchGetModelUnitWithIDsResponse, error) {
	if len(req.ModelUnits) == 0 {
		return &api.BatchGetModelUnitWithIDsResponse{
			ModelUnits: make(map[string]*api.ModelUnitInfo),
			BadIDs:     nil,
		}, nil
	}

	// 分离模型ID和版本ID
	modelIDs, revisionIDs := b.getModelUnitSeparateLists(req.ModelUnits)

	result := make(map[string]*api.ModelUnitInfo)
	allSourceIDs := make([]types.UUID, 0, len(req.ModelUnits))

	// 收集所有源ID
	for _, unit := range req.ModelUnits {
		allSourceIDs = append(allSourceIDs, unit.ID)
	}

	// 查询模型信息
	if len(modelIDs) > 0 {
		for _, modelID := range modelIDs {
			model, err := b.modelRepo.GetModelByID(ctx, b.db, &modelID)
			if err != nil {
				if errors.Is(err, domain.ErrEntityNotFound) {
					// 模型不存在，跳过
					continue
				}
				trace.GetLogger(ctx).Warnf("Failed to get model %s: %v", modelID.String(), err)
				continue
			}
			result[modelID.String()] = &api.ModelUnitInfo{
				Type: "model",
				ID:   modelID,
				Name: model.Name,
			}
		}
	}

	// 查询版本信息
	if len(revisionIDs) > 0 {
		for _, revisionID := range revisionIDs {
			revision, err := b.revisionRepo.GetModelRevisionByID(ctx, b.db, &revisionID)
			if err != nil {
				if errors.Is(err, domain.ErrEntityNotFound) {
					// 版本不存在，跳过
					continue
				}
				trace.GetLogger(ctx).Warnf("Failed to get revision %s: %v", revisionID.String(), err)
				continue
			}
			result[revisionID.String()] = &api.ModelUnitInfo{
				Type: "revision",
				ID:   revisionID,
				Name: revision.Name,
			}
		}
	}

	// 获取查询失败的ID列表
	badIDs := b.getModelUnitLackedIDs(allSourceIDs, result)

	return &api.BatchGetModelUnitWithIDsResponse{
		ModelUnits: result,
		BadIDs:     badIDs,
	}, nil
}

// DeleteWithScope 根据作用域删除模型
// 这是一个通用的删除接口，支持按平台、组织、项目作用域删除模型
//
// 业务逻辑流程:
// 1. 参数验证 - 确保请求参数的完整性
// 2. 根据作用域类型和删除模式确定删除策略
// 3. 调用相应的删除方法执行删除操作
// 4. 返回删除结果
//
// 支持的删除模式:
// - 删除指定作用域下的所有模型（isRemoveMember=false）
// - 删除指定用户在指定作用域下的模型（isRemoveMember=true）
//
// 参数:
//   - ctx: 请求上下文，包含用户认证信息和超时控制
//   - ownerType: 所有者类型（平台、组织、项目）
//   - organizationID: 组织ID（当ownerType为组织时必填）
//   - projectID: 项目ID（当ownerType为项目时必填）
//   - isRemoveMember: 是否删除特定用户的模型
//   - userID: 用户ID（当isRemoveMember为true时必填）
//
// 返回:
//   - bool: 删除是否成功
//   - error: 删除失败时的错误信息
func (b *modelBusiness) DeleteWithScope(
	ctx context.Context,
	ownerType types.OwnerType,
	organizationID *types.UUID,
	projectID *types.UUID,
	isRemoveMember bool,
	userID *int64,
) (bool, error) {
	// 根据作用域类型和删除模式调用统一的删除方法
	switch ownerType {
	case types.OwnerTypePlatform:
		if isRemoveMember {
			if userID == nil {
				return false, commonerrors.NewRPCErrorf(
					codes.InvalidArguments,
					"user ID is required when removing member from platform",
				)
			}
			// 删除用户在平台下的模型 - 使用平台级别删除
			deleteResp, err := b.batchDeleteModelsInScope(ctx, types.PlatformLevel, nil, isRemoveMember, userID)
			if err != nil {
				return false, err
			}
			return deleteResp.AllSuccess, nil
		}
		// 平台级别不支持删除所有模型（已在handler层验证）
		return false, commonerrors.NewRPCErrorf(
			codes.InvalidArguments,
			"platform scope does not support deleting all models",
		)
	case types.OwnerTypeOrganization:
		if organizationID == nil {
			return false, commonerrors.NewRPCErrorf(
				codes.InvalidArguments,
				"organization ID is required for organization scope",
			)
		}
		// 删除组织下的模型 - 使用组织级别删除
		deleteResp, err := b.batchDeleteModelsInScope(
			ctx,
			types.OrganizationLevel,
			[]types.UUID{*organizationID},
			isRemoveMember,
			userID,
		)
		if err != nil {
			return false, err
		}
		return deleteResp.AllSuccess, nil
	case types.OwnerTypeProject:
		if projectID == nil {
			return false, commonerrors.NewRPCErrorf(codes.InvalidArguments, "project ID is required for project scope")
		}
		// 删除项目下的模型 - 使用项目级别删除
		deleteResp, err := b.batchDeleteModelsInScope(
			ctx,
			types.ProjectLevel,
			[]types.UUID{*projectID},
			isRemoveMember,
			userID,
		)
		if err != nil {
			return false, err
		}
		return deleteResp.AllSuccess, nil
	default:
		return false, commonerrors.NewRPCErrorf(
			codes.InvalidArguments,
			"unsupported owner type: %s",
			ownerType.String(),
		)
	}
}

// GetDB 获取数据库连接
func (b *modelBusiness) GetDB() *gorm.DB {
	return b.db
}
