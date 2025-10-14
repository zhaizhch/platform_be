// Package business 模型仓库业务逻辑层
// 负责处理模型和版本的业务逻辑，包括创建、查询、更新、删除等操作
// 该层位于API层和Repository层之间，封装复杂的业务规则和事务处理
package business

import (
	"context"
	"errors"
	"fmt"
	"time"

	interapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	commonerrors "gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/internalapi"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/domain"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/infra/clients"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/mapper"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/repo"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	"gorm.io/gorm"
)

// modelBusiness 模型业务逻辑实现
// 实现ModelBusiness接口，提供模型相关的所有业务操作
// ModelBusinessImpl 模型业务逻辑实现
type modelBusiness struct {
	modelRepo      repo.ModelRepo            // 模型数据访问层接口
	revisionRepo   repo.ModelRevisionRepo    // 模型版本数据访问层接口
	jobRepo        repo.ModelRevisionJobRepo // 模型版本任务数据访问层接口
	modelMapper    *mapper.ModelMapper       // 模型数据映射器，负责API和Domain实体之间的转换
	revisionMapper *mapper.RevisionMapper    // 版本数据映射器，负责API和Domain实体之间的转换
	db             *gorm.DB                  // 数据库连接实例，用于事务管理
	workerClient   clients.WorkerClient      // Worker客户端，用于调用模型下载等异步任务
}

// NewModelBusiness 创建模型业务逻辑实例
// 参数:
//   - modelRepo: 模型数据访问层接口
//   - revisionRepo: 模型版本数据访问层接口
//   - jobRepo: 模型版本任务数据访问层接口
//   - modelMapper: 模型数据映射器
//   - revisionMapper: 版本数据映射器
//   - db: GORM数据库连接实例
//   - workerClient: Worker客户端，用于调用模型文件删除等异步任务
//
// 返回:
//   - ModelBusiness: 模型业务逻辑接口实现
func NewModelBusiness(
	modelRepo repo.ModelRepo,
	revisionRepo repo.ModelRevisionRepo,
	jobRepo repo.ModelRevisionJobRepo,
	modelMapper *mapper.ModelMapper,
	revisionMapper *mapper.RevisionMapper,
	db *gorm.DB,
	workerClient clients.WorkerClient,
) ModelBusiness {
	return &modelBusiness{
		modelRepo:      modelRepo,
		revisionRepo:   revisionRepo,
		jobRepo:        jobRepo,
		modelMapper:    modelMapper,
		revisionMapper: revisionMapper,
		db:             db,
		workerClient:   workerClient,
	}
}

// CreateModel 创建模型和第一个版本
// 这是模型仓库的核心业务逻辑，实现模型和版本的事务性创建，确保数据一致性
//
// 业务逻辑流程:
// 1. 请求参数验证 - 确保必要字段的完整性
// 2. 事务开启 - 保证模型和版本创建的原子性
// 3. 模型实体创建 - 创建模型基础信息记录
// 4. 版本实体创建 - 创建第一个版本记录和版本源记录
// 5. 导入方法处理 - 根据不同导入方式进行相应处理
// 6. 事务提交 - 确保所有操作成功后才持久化数据
//
// 支持的导入方式:
// - DOWNLOAD: 从外部平台（HuggingFace、ModelScope）下载模型文件
// - MANUAL_UPLOAD: 手动复制已有文件到指定挂载路径
// - SAVE_AS: 将现有模型文件另存为新版本到指定存储路径
//
// 数据库事务保证:
// - 模型创建失败时，不会产生孤立的版本记录
// - 版本创建失败时，会回滚已创建的模型记录
// - 导入方法处理失败时，会回滚所有数据库操作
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

	var response *api.CreateModelResponse

	// 3: 在事务中执行所有创建操作，确保原子性
	txErr := b.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 3.1: 创建模型实体
		// 将API请求转换为Domain实体并持久化到数据库
		createdModelEntity, createModelErr := b.createModelEntity(ctx, tx, req, header)
		if createModelErr != nil {
			// 使用模型创建失败的专用错误码，便于gRPC层识别和处理
			return commonerrors.NewRPCErrorf(
				codes.ModelRepoModelCreateFailed,
				"failed to create model entity: %v",
				createModelErr,
			)
		}

		// 3.2: 创建版本实体
		// 为新创建的模型创建第一个版本，包括版本信息和版本源信息
		createdRevisionEntity, createRevisionErr := b.createRevisionEntity(ctx, tx, req, createdModelEntity.ID)
		if createRevisionErr != nil {
			// 使用版本创建失败的专用错误码，便于gRPC层识别和处理
			return commonerrors.NewRPCErrorf(
				codes.ModelRepoRevisionCreateFailed,
				"failed to create revision entity: %v",
				createRevisionErr,
			)
		}

		// 3.3: 处理导入方法
		// 根据不同的导入方式进行相应的业务处理（下载、复制、另存为）
		// 这里会调用worker或者工单系统
		if handleImportErr := b.handleImportMethod(req); handleImportErr != nil {
			// 导入方法处理失败，根据具体导入方式返回相应错误码
			switch req.RevisionInfo.ImportMethod {
			case types.ImportMethodDownload:
				return commonerrors.NewRPCErrorf(
					codes.ModelRepoRevisionDownloadFailed,
					"failed to handle download method: %v",
					handleImportErr,
				)
			case types.ImportMethodManualUpload:
				return commonerrors.NewRPCErrorf(
					codes.ModelRepoRevisionManualUploadFailed,
					"failed to handle manual upload method: %v",
					handleImportErr,
				)
			case types.ImportMethodSaveAs:
				return commonerrors.NewRPCErrorf(
					codes.ModelRepoRevisionSaveAsFailed,
					"failed to handle save as method: %v",
					handleImportErr,
				)
			default:
				return commonerrors.NewRPCErrorf(
					codes.ModelRepoModelCreateFailed,
					"failed to handle import method: %v",
					handleImportErr,
				)
			}
		}

		// 3.4: 构造API响应
		// 构造API响应，将创建成功的实体ID转换为API响应格式返回给客户端
		response = &api.CreateModelResponse{
			ModelID:    createdModelEntity.ID.String(),
			RevisionID: createdRevisionEntity.ID.String(),
		}

		return nil
	})

	if txErr != nil {
		return nil, commonerrors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"transaction failed: %v",
			txErr,
		)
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
		if errors.Is(err, interapi.ErrValidation) {
			return nil, commonerrors.NewRPCErrorf(codes.InvalidArguments, "validation failed: %v", err)
		}
		if errors.Is(err, interapi.ErrInternal) {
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

// createRevisionEntity 创建版本实体
// 为新创建的模型创建第一个版本，包括版本信息和版本源信息
//
// 处理流程:
// 1. 构造版本创建请求，关联到指定的模型ID
// 2. 使用RevisionMapper将API请求转换为Domain实体
// 3. 创建版本源实体（ModelRevisionSourceEntity）
// 4. 建立版本与版本源的关联关系
// 5. 调用Repository层持久化版本实体
//
// 版本源的作用:
// - 记录版本的来源信息（外部平台、本地路径等）
// - 跟踪版本的下载状态和存储路径
// - 支持版本的重新下载和状态管理
//
// 参数:
//   - ctx: 请求上下文
//   - tx: 数据库事务对象
//   - req: 创建模型请求，包含版本信息
//   - modelID: 关联的模型ID
//
// 返回:
//   - *domain.ModelRevisionEntity: 创建成功的版本实体
//   - error: 创建失败时的错误信息
func (b *modelBusiness) createRevisionEntity(
	ctx context.Context,
	tx *gorm.DB,
	req *api.CreateModelRequest,
	modelID types.UUID,
) (*domain.ModelRevisionEntity, error) {
	// 构造版本创建请求，将模型的版本信息转换为独立的版本创建请求
	revisionReq := &api.CreateModelRevisionRequest{
		ModelID:  modelID.String(),
		Revision: req.RevisionInfo,
	}
	// 使用映射器将API请求转换为Domain实体
	revisionEntity, err := b.revisionMapper.CreateRequestToEntity(revisionReq, modelID)
	if err != nil {
		return nil, commonerrors.NewRPCErrorf(
			codes.ModelRepoMapperToEntityFailed,
			"failed to convert revision request to entity: %v",
			err,
		)
	}
	// 为版本生成唯一标识符并关联传入的模型
	revisionEntity.ID = types.NewUUID()
	revisionEntity.ModelID = modelID

	// 从上下文中获取用户信息来生成挂载路径
	header, ok := types.HeaderFromContext(ctx)
	if !ok {
		return nil, commonerrors.NewRPCErrorf(codes.InvalidArguments, "failed to get header from context")
	}

	userID, orgUUID, projectUUID, _ := types.GetHeaderInfo(header)

	// 根据不同的共享级别生成FileMountPath
	mountPath, mountPathErr := b.generateMountPath(orgUUID, projectUUID, userID, modelID, revisionEntity.ID)

	if mountPathErr != nil {
		return nil, commonerrors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"failed to build mount path: %v",
			mountPathErr,
		)
	}

	// 设置FileMountPath
	revisionEntity.FileMountPath = &mountPath
	trace.GetLogger(ctx).Debugf("Generated FileMountPath: %s", mountPath)

	// 验证版本名称在模型内的唯一性
	if revisionEntity.Name != "" {
		if err := validateRevisionNameUniqueness(ctx, b.revisionRepo, b.db, modelID, revisionEntity.Name); err != nil {
			return nil, err
		}
	}

	// 创建版本源实体，用于记录版本的来源和状态信息
	sourceEntity, err := b.createRevisionSource(req)
	if err != nil {
		return nil, commonerrors.NewRPCErrorf(
			codes.ModelRepoRevisionSourceCreateFailed,
			"failed to create revision source: %v",
			err,
		)
	}
	trace.GetLogger(ctx).Debugf("Creating source entity in model.go with ID: %s", sourceEntity.ID.String())

	// 先持久化版本源实体
	if dbErr := tx.Create(sourceEntity).Error; dbErr != nil {
		return nil, commonerrors.NewRPCErrorf(
			codes.ModelRepoRevisionSourceCreateFailed,
			"failed to persist revision source: %v",
			dbErr,
		)
	}
	trace.GetLogger(ctx).Debugf("Source entity created successfully in model.go with ID: %s", sourceEntity.ID.String())

	// 建立版本与版本源的关联关系
	revisionEntity.SourceID = sourceEntity.ID
	trace.GetLogger(ctx).Debugf("Set revisionEntity.SourceID to: %s in model.go", revisionEntity.SourceID.String())

	// 调用Repository层持久化版本实体
	createdRevision, err := b.revisionRepo.CreateModelRevision(ctx, tx, revisionEntity)
	if err != nil {
		// 检查是否是哨兵错误
		if errors.Is(err, interapi.ErrValidation) {
			return nil, commonerrors.NewRPCErrorf(codes.InvalidArguments, "validation failed: %v", err)
		}
		if errors.Is(err, interapi.ErrInternal) {
			return nil, commonerrors.NewRPCErrorf(codes.ModelRepoFailOnDBOperations, "internal error: %v", err)
		}
		return nil, commonerrors.NewRPCErrorf(
			codes.ModelRepoRevisionCreateFailed,
			"failed to create revision in repository: %v",
			err,
		)
	}
	return createdRevision, nil
}

// generateMountPath 根据共享级别生成挂载路径
func (b *modelBusiness) generateMountPath(
	orgUUID, projectUUID types.UUID,
	userID int64,
	modelID, revisionID types.UUID,
) (string, error) {
	// 检查UUID是否为空（零值）
	orgUUIDEmpty := orgUUID == types.UUID{}
	projectUUIDEmpty := projectUUID == types.UUID{}

	if orgUUIDEmpty && projectUUIDEmpty {
		// 平台级共享模型
		return BuildPlatformModelMountPath(modelID, revisionID)
	}
	if !orgUUIDEmpty && projectUUIDEmpty {
		// 组织级共享模型
		return BuildOrganizationModelMountPath(orgUUID, modelID, revisionID)
	}
	if !orgUUIDEmpty && !projectUUIDEmpty && userID == 0 {
		// 项目级共享模型
		return BuildProjectModelMountPath(orgUUID, projectUUID, modelID, revisionID)
	}
	if !orgUUIDEmpty && !projectUUIDEmpty && userID != 0 {
		// 私人模型
		return BuildPrivateModelMountPath(orgUUID, projectUUID, modelID, revisionID, userID)
	}
	if !orgUUIDEmpty && !projectUUIDEmpty {
		// 默认使用项目级共享模型
		return BuildProjectModelMountPath(orgUUID, projectUUID, modelID, revisionID)
	}

	return "", commonerrors.NewRPCErrorf(
		codes.ModelRepoFailOnDBOperations,
		"invalid organization and project information for mount path generation",
	)
}

// createRevisionSource 创建版本源实体
// 版本源记录了版本的来源信息、下载状态和存储路径
//
// 版本源的作用:
// - 记录版本来自哪个外部平台（HuggingFace、ModelScope等）
// - 跟踪版本的下载状态（Downloading、Available）
// - 存储版本文件的本地路径信息
// - 支持版本的重新下载和状态管理
//
// 状态说明:
// - "Downloading": 正在从外部平台下载模型文件
// - "Available": 模型文件已可用（下载完成或本地复制完成）
//
// 参数:
//   - req: 版本创建请求，包含版本的来源信息
//
// 返回:
//   - *domain.ModelRevisionSourceEntity: 创建的版本源实体
//   - error: 创建失败时的错误信息
func (b *modelBusiness) createRevisionSource(
	req *api.CreateModelRequest,
) (*domain.ModelRevisionSourceEntity, error) {
	now := time.Now()

	// 创建版本源实体的基础结构
	sourceEntity := &domain.ModelRevisionSourceEntity{
		BaseModel: types.BaseModel{
			ID:        types.NewUUID(),
			CreatedAt: now,
			UpdatedAt: now,
		},
		FileStoragePath: "", // 存储路径将在后续的文件处理中设置
	}

	// 根据版本信息设置源相关字段
	if req.RevisionInfo == nil {
		return nil, commonerrors.NewRPCErrorf(codes.InvalidArguments, "revision info is required")
	}

	// 设置源版本标识符（如git tag、版本号等）
	if req.RevisionInfo.SourceVersion != nil && *req.RevisionInfo.SourceVersion != "" {
		sourceEntity.SourceVersion = req.RevisionInfo.SourceVersion
	} else {
		// TODO 未指定版本时，获取最新的commit id作为版本号，需要调用worker的Python sdk获取
		latestCommitID := "latestCommitId"
		sourceEntity.SourceVersion = &latestCommitID
	}

	// 设置源网站和源模型ID（仅在下载方式时设置）
	if req.RevisionInfo.ImportMethod == types.ImportMethodDownload && req.ModelInfo != nil {
		if req.ModelInfo.SourceWebsite != "" {
			sourceWebsite := string(req.ModelInfo.SourceWebsite)
			sourceEntity.SourceWebsite = &sourceWebsite
		}
		if req.ModelInfo.SourceModelID != "" {
			sourceEntity.SourceModelID = &req.ModelInfo.SourceModelID
		}
	}

	// 根据导入方法设置初始状态和文件存储路径
	switch req.RevisionInfo.ImportMethod {
	case types.ImportMethodDownload:
		// 下载方式：初始状态为正在下载
		sourceEntity.Status = string(types.RevisionSourceStatusDownloading)
		// 使用ModelInfo中的SourceModelID和RevisionInfo中的SourceVersion设置下载方式的文件存储路径
		if req.RevisionInfo.SourceVersion != nil && *req.RevisionInfo.SourceVersion != "" && req.ModelInfo != nil &&
			req.ModelInfo.SourceModelID != "" {
			sourceEntity.FileStoragePath = BuildDownloadModelStoragePath(
				req.ModelInfo.SourceModelID,
				*req.RevisionInfo.SourceVersion,
			)
		}
	case types.ImportMethodManualUpload:
		// 手动复制：发起工单，初始状态为正在下载（等待工单处理）
		sourceEntity.Status = string(types.RevisionSourceStatusDownloading) // TODO update to ticket status
		// 手动复制使用上传路径格式
		sourceEntity.FileStoragePath = BuildUploadModelStoragePath(sourceEntity.ID)
	case types.ImportMethodSaveAs:
		// 另存为：初始状态为正在下载（等待文件复制）
		sourceEntity.Status = string(types.RevisionSourceStatusDownloading) // TODO update to job status
		// 另存为使用上传路径格式
		sourceEntity.FileStoragePath = BuildUploadModelStoragePath(sourceEntity.ID)
	}

	// 设置默认的TotalSize和Files字段，避免验证失败
	// 在模型创建阶段，这些字段通常为空，会在后续的文件处理过程中更新
	sourceEntity.TotalSize = 0
	sourceEntity.Files = []byte("{}") // 默认空对象

	return sourceEntity, nil
}

// GetModel 根据ID获取模型
// 根据模型ID查询模型详细信息
// 参数:
//   - ctx: 上下文
//   - req: 获取模型请求，包含模型ID
//
// 返回:
//   - *api.GetModelResponse: 模型详细信息
//   - error: 查询失败时的错误信息
//

func (b *modelBusiness) GetModel(ctx context.Context, req *api.GetModelRequest) (*api.GetModelResponse, error) {
	logger := trace.GetLogger(ctx)
	logger.Infof("GetModel called with ModelID: %s, IncludeRevisions: %v", req.ModelID, req.IncludeRevisions)

	if req == nil {
		return nil, commonerrors.NewRPCErrorf(codes.InvalidArguments, "get model request is nil")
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
			if errors.Is(getModelErr, interapi.ErrNotFound) {
				return commonerrors.NewRPCErrorf(codes.ModelRepoModelNotFound, "model not found")
			}
			if errors.Is(getModelErr, interapi.ErrValidation) {
				return commonerrors.NewRPCErrorf(codes.InvalidArguments, "validation failed: %v", getModelErr)
			}
			if errors.Is(getModelErr, interapi.ErrInternal) {
				return commonerrors.NewRPCErrorf(codes.ModelRepoFailOnDBOperations, "internal error: %v", getModelErr)
			}
			return commonerrors.NewRPCErrorf(codes.ModelRepoFailOnDBOperations, "failed to get model: %v", getModelErr)
		}

		logger.Infof("Successfully retrieved model entity: ID=%s, Name=%s", entity.ID.String(), entity.Name)

		// TODO: 验证模型属于当前组织或项目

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
			logger.Infof("IncludeRevisions is true, starting to query revisions for model %s", req.ModelID)

			// 查询模型的所有版本
			listReq := &api.ListModelRevisionsRequest{
				ModelID: req.ModelID,
			}
			logger.Infof("Created ListModelRevisionsRequest: ModelID=%s", listReq.ModelID)

			revisionEntities, listRevisionsErr := b.revisionRepo.ListModelRevisions(ctx, tx, listReq)
			if listRevisionsErr != nil {
				// 版本查询失败不应该影响模型基本信息的返回，记录警告日志
				logger.Errorf("Failed to get revisions for model %s: %v", req.ModelID, listRevisionsErr)
				logger.Warnf("Revision query failed but continuing with model response")
			} else {
				logger.Infof("Successfully retrieved %d revision entities for model %s", len(revisionEntities), req.ModelID)

				if len(revisionEntities) == 0 {
					logger.Warnf("No revision entities found for model %s - this might indicate a data issue", req.ModelID)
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
					len(apiRevisions), req.ModelID, len(revisionEntities))

				if len(apiRevisions) != len(revisionEntities) {
					logger.Warnf("Mismatch between revision entities (%d) and API revisions (%d) - some conversions failed",
						len(revisionEntities), len(apiRevisions))
				}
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
		return nil, commonerrors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"transaction failed: %v",
			txErr,
		)
	}

	logger.Infof("GetModel completed successfully for model %s", req.ModelID)
	return response, nil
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
			if errors.Is(getModelErr, interapi.ErrNotFound) {
				return commonerrors.NewRPCErrorf(codes.ModelRepoModelNotFound, "model not found")
			}
			if errors.Is(getModelErr, interapi.ErrValidation) {
				return commonerrors.NewRPCErrorf(codes.InvalidArguments, "validation failed: %v", getModelErr)
			}
			if errors.Is(getModelErr, interapi.ErrInternal) {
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
			inManagementMode = header.Context.InManagementMode
		}

		// 检查模型更新权限
		if inManagementMode {
			// 管理模式：使用权限检查函数
			if err := CheckModelPermissionInternal(userID, *existingEntity.OrganizationID, *existingEntity.ProjectID, types.ModelPermissionModify); err != nil {
				return err
			}
		} else {
			// 非管理模式：检查模型是否属于当前用户
			if err := CheckModelBelongsTo(existingEntity, currentOrgUUID, currentProjectUUID); err != nil {
				return err
			}
		}

		// 验证更新请求的完整性
		if err := b.validateUpdateModelRequest(req, existingEntity); err != nil {
			return err
		}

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
			if errors.Is(updateErr, interapi.ErrValidation) {
				return commonerrors.NewRPCErrorf(codes.InvalidArguments, "validation failed: %v", updateErr)
			}
			if errors.Is(updateErr, interapi.ErrInternal) {
				return commonerrors.NewRPCErrorf(codes.ModelRepoFailOnDBOperations, "internal error: %v", updateErr)
			}
			return commonerrors.NewRPCErrorf(codes.ModelRepoModelUpdateFailed, "failed to update model: %v", updateErr)
		}

		return nil
	})

	if txErr != nil {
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
//   - req: 批量删除请求，包含要删除的模型ID列表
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

	var failures []*api.DeleteFailureItem
	var successfulModelIDs []string

	// 在单个事务中执行所有删除操作
	txErr := b.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, modelID := range req.ModelIDs {
			if deleteErr := b.deleteModelInTransaction(ctx, tx, modelID); deleteErr != nil {
				failures = append(failures, &api.DeleteFailureItem{
					ID:           modelID,
					ErrorMessage: deleteErr.Error(),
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
func (b *modelBusiness) deleteModelInTransaction(ctx context.Context, tx *gorm.DB, id string) error {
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
		if errors.Is(getModelErr, interapi.ErrNotFound) {
			return commonerrors.NewRPCErrorf(codes.ModelRepoModelNotFound, "model not found")
		}
		if errors.Is(getModelErr, interapi.ErrValidation) {
			return commonerrors.NewRPCErrorf(codes.InvalidArguments, "validation failed: %v", getModelErr)
		}
		if errors.Is(getModelErr, interapi.ErrInternal) {
			return commonerrors.NewRPCErrorf(codes.ModelRepoFailOnDBOperations, "internal error: %v", getModelErr)
		}
		return commonerrors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"failed to get existing model: %v",
			getModelErr,
		)
	}

	// TODO: 验证模型属于当前组织或项目
	_ = existingEntity

	// 验证模型没有revision，如果有revision则不允许删除
	latestRevision, getRevisionErr := b.revisionRepo.GetLatestModelRevision(ctx, tx, &uuid)
	if getRevisionErr != nil && !errors.Is(getRevisionErr, interapi.ErrNotFound) {
		return commonerrors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"failed to check model revisions: %v",
			getRevisionErr,
		)
	}
	if latestRevision != nil {
		return commonerrors.NewRPCErrorf(codes.ModelRepoModelInUse, "model has revisions, deletion not allowed")
	}

	// 调用Repository层删除模型
	if deleteErr := b.modelRepo.DeleteModel(ctx, tx, &uuid); deleteErr != nil {
		// 检查是否是哨兵错误
		if errors.Is(deleteErr, interapi.ErrValidation) {
			return commonerrors.NewRPCErrorf(codes.InvalidArguments, "validation failed: %v", deleteErr)
		}
		if errors.Is(deleteErr, interapi.ErrInternal) {
			return commonerrors.NewRPCErrorf(codes.ModelRepoFailOnDBOperations, "internal error: %v", deleteErr)
		}
		return commonerrors.NewRPCErrorf(codes.ModelRepoModelDeleteFailed, "failed to delete model: %v", deleteErr)
	}

	return nil
}

// ListModels 列出模型
// 根据查询条件分页获取模型列表，支持按名称、标签、所有者等条件过滤
// 参数:
//   - ctx: 上下文
//   - req: 列表查询请求，包含过滤条件和分页参数
//
// 返回:
//   - *api.ListModelsResponse: 模型列表响应
//   - error: 查询失败时的错误信息
//
//nolint:gocyclo,funlen // 列表查询包含复杂的过滤、排序和分页逻辑，函数较长但逻辑清晰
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
		inManagementMode = header.Context.InManagementMode
	}

	// 确定当前请求的Location级别
	location := b.determineLocation(ctx, orgUUID, projectUUID)
	trace.GetLogger(ctx).Infof("ListModels: location=%s, inManagementMode=%v, userID=%d, orgID=%s, projectID=%s",
		location, inManagementMode, userID, orgUUID.String(), projectUUID.String())

	// 第一步：根据Location和inManagementMode检查权限
	err := b.checkPermissions(ctx, location, inManagementMode, userID, orgUUID, projectUUID)
	if err != nil {
		return nil, commonerrors.NewRPCErrorf(
			codes.PermissionDenied,
			"failed to check permissions: %v",
			err,
		)
	}

	// 第二步：根据权限检查结果构建scope conditions
	scopeConditions, err := b.buildScopeConditions(ctx, location, inManagementMode, userID, orgUUID, projectUUID)
	if err != nil {
		return nil, commonerrors.NewRPCErrorf(
			codes.ModelRepoModelListFailed,
			"failed to build scope conditions: %v",
			err,
		)
	}

	trace.GetLogger(ctx).Infof("ListModels: scope conditions: %+v", scopeConditions)

	// 构建查询条件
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
		return nil, commonerrors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"failed to list models: %v",
			listModelsErr,
		)
	}

	// 将Domain实体列表转换为API响应
	apiModels, mapperErr := b.modelMapper.ToAPIList(ctx, entities)
	if mapperErr != nil {
		return nil, commonerrors.NewRPCErrorf(
			codes.ModelRepoMapperToAPIFailed,
			"failed to convert entities to api: %v",
			mapperErr,
		)
	}

	// 批量预加载额外信息，避免N+1查询问题
	if enrichErr := b.batchEnrichModelsWithAdditionalInfo(ctx, apiModels); enrichErr != nil {
		return nil, commonerrors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"failed to batch enrich models with additional info: %v",
			enrichErr,
		)
	}

	// 如果需要包含版本信息
	if req.IncludeRevisions {
		// 为每个模型加载版本信息
		for _, model := range apiModels {
			// 查询模型的所有版本
			listReq := &api.ListModelRevisionsRequest{
				ModelID: model.ID,
			}

			revisionEntities, listRevisionsErr := b.revisionRepo.ListModelRevisions(ctx, b.db, listReq)
			if listRevisionsErr != nil {
				trace.GetLogger(ctx).Warnf("Failed to get revisions for model %s: %v", model.ID, listRevisionsErr)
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

	response := &api.ListModelsResponse{
		Models: apiModels,
		Paging: &common.PagingInfo{
			Page:     pageNo,
			PageSize: pageSize,
			Total:    total,
		},
	}

	// // 如果有警告信息，添加到响应中
	// if len(warnings) > 0 {
	// 	// TODO: 将警告信息添加到响应中，需要在API响应结构中添加warnings字段
	// 	// response.Warnings = warnings
	// 	zap.S().Warnf("ListModels warnings: %v", warnings)
	// }

	return response, nil
}

// DeleteUserModelsInProjects 删除用户在指定项目列表中的所有模型
// 在 modelBusiness 中直接处理模型和版本操作
// 处理逻辑：
// 1. 批量查询所有要删除的模型ID和版本ID
// 2. 批量删除所有版本（直接使用 revisionRepo）
// 3. 批量删除所有模型
//
// 参数:
//   - ctx: 上下文
//   - req: 删除用户项目模型请求，包含项目ID列表和用户ID
//
// 返回:
//   - *api.DeleteUserModelsInProjectsResponse: 删除结果响应
//   - error: 删除失败时的错误信息
func (b *modelBusiness) DeleteUserModelsInProjects(
	ctx context.Context,
	req *api.DeleteUserModelsInProjectsRequest,
) (*api.DeleteUserModelsInProjectsResponse, error) {
	if req == nil {
		return nil, commonerrors.NewRPCErrorf(codes.InvalidArguments, "delete user models in projects request is nil")
	}

	if len(req.ProjectIDs) == 0 {
		return nil, commonerrors.NewRPCErrorf(codes.InvalidArguments, "project ids list is empty")
	}

	if req.UserID <= 0 {
		return nil, commonerrors.NewRPCErrorf(codes.InvalidArguments, "user id is invalid")
	}

	trace.GetLogger(ctx).Infof("DeleteUserModelsInProjects: userID=%d, projectIDs=%v ",
		req.UserID, req.ProjectIDs)

	// 分阶段删除：查询 -> 标记状态 -> 删除文件 -> 删除数据库记录
	var allFailures []*api.DeleteFailureItem
	allSuccess := true
	var modelIDs []string
	var revisionIDs []string
	var orphanedSourceIDs []string // 全局的孤立 source ID 列表，避免并发问题

	// 第一阶段：查询并标记状态
	err := b.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 1. 批量查询所有要删除的模型ID
		var queryErr error
		modelIDs, queryErr = b.modelRepo.BatchGetUserModelsInProjects(ctx, tx, req.UserID, req.ProjectIDs)
		if queryErr != nil {
			return fmt.Errorf("failed to get user models: %w", queryErr)
		}

		if len(modelIDs) == 0 {
			trace.GetLogger(ctx).Infof("DeleteUserModelsInProjects: userID=%d, no models found to delete",
				req.UserID)
			return nil // 没有模型需要删除，直接返回成功
		}

		// 2. 根据模型ID列表查询所有版本ID
		revisionIDs, queryErr = b.revisionRepo.BatchGetRevisionsByModelIDs(ctx, tx, modelIDs)
		if queryErr != nil {
			return fmt.Errorf("failed to get model revisions: %w", queryErr)
		}

		trace.GetLogger(ctx).Infof("DeleteUserModelsInProjects: userID=%d, found %d models and %d revisions to delete",
			req.UserID, len(modelIDs), len(revisionIDs))

		// 3. 标记模型状态为 deleting
		if len(modelIDs) > 0 {
			modelFailures, markModelErr := b.modelRepo.BatchMarkModelsAsState(
				ctx, tx, modelIDs, types.ModelStateDeleting)
			if markModelErr != nil {
				return fmt.Errorf("failed to mark models as deleting: %w", markModelErr)
			}
			// 记录模型标记失败的情况
			if len(modelFailures) > 0 {
				trace.GetLogger(ctx).
					Warnf("DeleteUserModelsInProjects: failed to mark %d models as deleting", len(modelFailures))
			}
		}

		// 4. 标记版本状态为 deleting（而不是直接删除）
		if len(revisionIDs) > 0 {
			markErr := b.revisionRepo.BatchMarkRevisionsAsState(ctx, tx, revisionIDs, types.RevisionStateDeleting)
			if markErr != nil {
				return fmt.Errorf("failed to mark revisions as deleting: %w", markErr)
			}
		}

		return nil
	})
	if err != nil {
		return nil, commonerrors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"failed to mark revisions for deletion: %v",
			err,
		)
	}

	// 第二阶段：删除版本文件（通过 worker）
	if len(revisionIDs) > 0 {
		// TODO: 调用 worker 删除版本文件 (unmount revision link)
		trace.GetLogger(ctx).
			Infof("DeleteUserModelsInProjects: TODO - call worker to delete revision files, revisionIDs=%v", revisionIDs)
	}

	// 第三阶段：删除数据库记录
	err = b.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		trace.GetLogger(ctx).Infof("DeleteUserModelsInProjects: Starting database deletion phase")
		trace.GetLogger(ctx).Infof("DeleteUserModelsInProjects: modelIDs to delete: %v", modelIDs)
		trace.GetLogger(ctx).Infof("DeleteUserModelsInProjects: revisionIDs to delete: %v", revisionIDs)

		// 1. 先删除 model_revision_jobs 记录（避免外键约束冲突）
		if len(revisionIDs) > 0 {
			trace.GetLogger(ctx).
				Infof("DeleteUserModelsInProjects: Step 1 - Deleting model_revision_jobs for revisions")
			jobFailures, jobDeleteErr := b.jobRepo.BatchDeleteJobsByRevisionIDs(ctx, tx, revisionIDs)
			if jobDeleteErr != nil {
				trace.GetLogger(ctx).Errorf("DeleteUserModelsInProjects: failed to delete jobs: %v", jobDeleteErr)
				allFailures = append(allFailures, jobFailures...)
				allSuccess = false
			} else {
				trace.GetLogger(ctx).Infof("DeleteUserModelsInProjects: Successfully deleted jobs for revisions")
				allFailures = append(allFailures, jobFailures...)
				if len(jobFailures) > 0 {
					allSuccess = false
				}
			}
		}

		// 2. 删除版本记录
		if len(revisionIDs) > 0 {
			trace.GetLogger(ctx).Infof("DeleteUserModelsInProjects: Step 2 - Deleting model_revisions")
			revisionFailures, deleteErr := b.revisionRepo.BatchDeleteModelRevisions(ctx, tx, revisionIDs)
			if deleteErr != nil {
				trace.GetLogger(ctx).Errorf("DeleteUserModelsInProjects: failed to delete revisions: %v", deleteErr)
				allFailures = append(allFailures, revisionFailures...)
				allSuccess = false
				// 不返回错误，继续删除模型
			} else {
				trace.GetLogger(ctx).Infof("DeleteUserModelsInProjects: Successfully deleted %d revisions", len(revisionIDs))
				allFailures = append(allFailures, revisionFailures...)
				if len(revisionFailures) > 0 {
					allSuccess = false
				}
			}
		}

		// 3. 处理 source 表：标记没有 revision 的 source 为 deleting
		trace.GetLogger(ctx).Infof("DeleteUserModelsInProjects: Step 3 - Processing orphaned sources")
		var orphanErr error
		orphanedSourceIDs, orphanErr = b.revisionRepo.GetOrphanedSourceIDs(ctx, tx)
		//nolint:nestif // 业务逻辑复杂，需要多层嵌套处理孤儿源数据
		if orphanErr != nil {
			trace.GetLogger(ctx).Errorf("DeleteUserModelsInProjects: failed to get orphaned sources: %v", orphanErr)
			// 不返回错误，继续删除模型
		} else {
			trace.GetLogger(ctx).Infof("DeleteUserModelsInProjects: Found %d orphaned sources: %v", len(orphanedSourceIDs), orphanedSourceIDs)
			if len(orphanedSourceIDs) > 0 {
				// 只标记 source 为 deleting，不删除 job（job 在真正删除 source 时删除）
				markSourceErr := b.revisionRepo.BatchMarkSourcesAsState(ctx, tx, orphanedSourceIDs, types.RevisionSourceStatusDeleting)
				if markSourceErr != nil {
					trace.GetLogger(ctx).Errorf("DeleteUserModelsInProjects: failed to mark orphaned sources as deleting: %v", markSourceErr)
					// 不返回错误，继续删除模型
				} else {
					trace.GetLogger(ctx).Infof("DeleteUserModelsInProjects: marked %d orphaned sources as deleting", len(orphanedSourceIDs))
				}
			}
		}

		// 4. 删除模型记录
		trace.GetLogger(ctx).Infof("DeleteUserModelsInProjects: Step 4 - Deleting models")
		modelFailures, deleteErr := b.modelRepo.BatchDeleteModels(ctx, tx, modelIDs)
		if deleteErr != nil {
			trace.GetLogger(ctx).Errorf("DeleteUserModelsInProjects: failed to delete models: %v", deleteErr)
			allFailures = append(allFailures, modelFailures...)
			allSuccess = false
			// 不返回错误，让事务继续
		} else {
			trace.GetLogger(ctx).Infof("DeleteUserModelsInProjects: Successfully deleted %d models", len(modelIDs))
			allFailures = append(allFailures, modelFailures...)
			if len(modelFailures) > 0 {
				allSuccess = false
			}
		}

		trace.GetLogger(ctx).Infof("DeleteUserModelsInProjects: Database deletion phase completed")
		return nil // 即使部分删除失败，也不回滚整个事务
	})
	if err != nil {
		return nil, commonerrors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"failed to delete database records: %v",
			err,
		)
	}

	// 第四阶段：释放配额
	// TODO: 调用配额接口释放配额
	trace.GetLogger(ctx).Infof("DeleteUserModelsInProjects: TODO - release quota for userID=%d", req.UserID)

	// 第五阶段：删除 source 文件
	// 使用全局的 orphanedSourceIDs，避免并发问题
	if len(orphanedSourceIDs) > 0 {
		// TODO: 调用 worker 删除 source 文件
		trace.GetLogger(ctx).
			Infof("DeleteUserModelsInProjects: TODO - call worker to delete source files, sourceIDs=%v", orphanedSourceIDs)
	}

	// 第六阶段：删除 source 数据库记录
	// 使用全局的 orphanedSourceIDs，避免并发问题
	//nolint:nestif // 业务逻辑复杂，需要多层嵌套处理孤儿源数据删除
	if len(orphanedSourceIDs) > 0 {
		trace.GetLogger(ctx).
			Infof("DeleteUserModelsInProjects: Step 6 - Deleting orphaned sources: %v", orphanedSourceIDs)
		err = b.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			// 1. 先删除相关的 model_revision_jobs 记录（避免外键约束冲突）
			trace.GetLogger(ctx).Infof("DeleteUserModelsInProjects: Step 6.1 - Deleting jobs for orphaned sources")
			jobFailures, jobDeleteErr := b.jobRepo.BatchDeleteJobsBySourceIDs(ctx, tx, orphanedSourceIDs)
			if jobDeleteErr != nil {
				trace.GetLogger(ctx).
					Errorf("DeleteUserModelsInProjects: failed to delete jobs for orphaned sources: %v", jobDeleteErr)
				allFailures = append(allFailures, jobFailures...)
				allSuccess = false
			} else {
				trace.GetLogger(ctx).Infof("DeleteUserModelsInProjects: Successfully deleted jobs for orphaned sources")
				allFailures = append(allFailures, jobFailures...)
				if len(jobFailures) > 0 {
					allSuccess = false
				}
			}

			// 2. 批量删除 source 记录
			trace.GetLogger(ctx).Infof("DeleteUserModelsInProjects: Step 6.2 - Deleting orphaned source records")
			sourceFailures, deleteSourceErr := b.revisionRepo.BatchDeleteSources(ctx, tx, orphanedSourceIDs)
			if deleteSourceErr != nil {
				trace.GetLogger(ctx).Errorf("DeleteUserModelsInProjects: failed to delete sources: %v", deleteSourceErr)
				allFailures = append(allFailures, sourceFailures...)
				allSuccess = false
			} else {
				allFailures = append(allFailures, sourceFailures...)
				if len(sourceFailures) > 0 {
					allSuccess = false
				}
				trace.GetLogger(ctx).Infof("DeleteUserModelsInProjects: Successfully deleted %d source records", len(orphanedSourceIDs))
			}

			return nil
		})
	}

	if err != nil {
		trace.GetLogger(ctx).Errorf("DeleteUserModelsInProjects: failed to delete source records: %v", err)
		// 不返回错误，因为这是最后的清理步骤
	}

	trace.GetLogger(ctx).Infof("DeleteUserModelsInProjects: userID=%d, allSuccess=%v, failureCount=%d (删除完成)",
		req.UserID, allSuccess, len(allFailures))

	return &api.DeleteUserModelsInProjectsResponse{
		BatchOperationResponse: api.BatchOperationResponse{
			AllSuccess: allSuccess,
			Failures:   allFailures,
		},
	}, nil
}

// SetModelRecommend 设置模型推荐状态
// 设置或取消模型的推荐状态，推荐的模型会在首页或推荐列表中优先显示
// 参数:
//   - ctx: 上下文
//   - req: 设置推荐请求，包含模型ID和推荐状态
//
// 返回:
//   - error: 设置失败时的错误信息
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

	// 在事务中执行所有更新操作，确保原子性
	txErr := b.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 获取现有模型
		existingEntity, getModelErr := b.modelRepo.GetModelByID(ctx, tx, &uuid)
		if getModelErr != nil {
			// 检查是否是哨兵错误
			if errors.Is(getModelErr, interapi.ErrNotFound) {
				return commonerrors.NewRPCErrorf(codes.ModelRepoModelNotFound, "model not found")
			}
			if errors.Is(getModelErr, interapi.ErrValidation) {
				return commonerrors.NewRPCErrorf(codes.InvalidArguments, "validation failed: %v", getModelErr)
			}
			if errors.Is(getModelErr, interapi.ErrInternal) {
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
			inManagementMode = header.Context.InManagementMode
		}

		// 检查模型更新权限
		if inManagementMode {
			// 管理模式：使用权限检查函数
			if err := CheckModelPermissionInternal(userID, *existingEntity.OrganizationID, *existingEntity.ProjectID, types.ModelPermissionModify); err != nil {
				return err
			}
		} else {
			// 非管理模式：检查模型是否属于当前用户
			if err := CheckModelBelongsTo(existingEntity, currentOrgUUID, currentProjectUUID); err != nil {
				return err
			}
		}

		// 更新推荐状态
		existingEntity.Recommended = req.Recommend

		// 调用Repository层更新模型
		_, updateErr := b.modelRepo.UpdateModel(ctx, tx, existingEntity)
		if updateErr != nil {
			// 检查是否是哨兵错误
			if errors.Is(updateErr, interapi.ErrValidation) {
				return commonerrors.NewRPCErrorf(codes.InvalidArguments, "validation failed: %v", updateErr)
			}
			if errors.Is(updateErr, interapi.ErrInternal) {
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
		return commonerrors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"transaction failed: %v",
			txErr,
		)
	}

	return nil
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
	req *api.GetModelStatisticsRequest,
) (*api.GetModelStatisticsResponse, error) {
	if req == nil {
		return nil, commonerrors.NewRPCErrorf(codes.InvalidArguments, "get model statistics request is nil")
	}

	// 从header context中获取inManagementMode
	header, ok := types.HeaderFromContext(ctx)
	if !ok {
		return nil, commonerrors.NewRPCErrorf(codes.InvalidArguments, "failed to get header from context")
	}

	userID, orgUUID, projectUUID, _ := types.GetHeaderInfo(header)
	inManagementMode := false
	if header.Context != nil {
		inManagementMode = header.Context.InManagementMode
	}

	// 确定当前请求的Location级别
	location := b.determineLocation(ctx, orgUUID, projectUUID)
	trace.GetLogger(ctx).
		Infof("GetModelStatistics: location=%s, inManagementMode=%v, userID=%d, orgID=%s, projectID=%s",
			location, inManagementMode, userID, orgUUID.String(), projectUUID.String())

	// 第一步：根据Location和inManagementMode检查权限
	err := b.checkPermissions(ctx, location, inManagementMode, userID, orgUUID, projectUUID)
	if err != nil {
		return nil, commonerrors.NewRPCErrorf(
			codes.PermissionDenied,
			"failed to check permissions: %v",
			err,
		)
	}

	// 第二步：根据权限检查结果构建scope conditions
	// 注意：统计的scope conditions与ListModels不同，不包含上级共享模型
	scopeConditions, err := b.buildStatisticsScopeConditions(
		ctx,
		location,
		inManagementMode,
		userID,
		orgUUID,
		projectUUID,
	)
	if err != nil {
		return nil, commonerrors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"failed to build scope conditions: %v",
			err,
		)
	}

	trace.GetLogger(ctx).Infof("GetModelStatistics: scope conditions: %+v", scopeConditions)

	// 处理分页参数
	pageNo, pageSize, sort, order := b.processPagingParams(req.Paging)

	// 调用Repository层获取模型列表和统计信息
	entities, total, err := b.modelRepo.ListModels(ctx, b.db, scopeConditions, nil, pageNo, pageSize, sort, order)
	if err != nil {
		return nil, commonerrors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"failed to get model statistics: %v",
			err,
		)
	}

	// 将Domain实体列表转换为API响应
	models := make([]*api.Model, len(entities))
	for i, entity := range entities {
		model, err := b.modelMapper.ToAPI(ctx, entity)
		if err != nil {
			return nil, commonerrors.NewRPCErrorf(
				codes.ModelRepoMapperToAPIFailed,
				"failed to convert model entity to API: %v",
				err,
			)
		}
		models[i] = model
	}

	// 构建分页信息
	pagingInfo := &common.PagingInfo{
		PageSize: pageSize,
		Page:     pageNo,
		Total:    total,
	}

	return &api.GetModelStatisticsResponse{
		Paging: pagingInfo,
		Models: models,
		Total:  total,
	}, nil
}

// DeleteProjectModels 删除项目下的模型
// 删除指定项目下的所有模型，通常在项目删除时调用
// 参数:
//   - ctx: 上下文
//   - req: 删除项目模型请求，包含项目ID
//
// 返回:
//   - *api.DeleteProjectModelsResponse: 删除结果响应
//   - error: 删除失败时的错误信息
func (b *modelBusiness) DeleteProjectModels(
	ctx context.Context,
	req *api.DeleteProjectModelsRequest,
) (*api.DeleteProjectModelsResponse, error) {
	if req == nil {
		return nil, commonerrors.NewRPCErrorf(codes.InvalidArguments, "delete project models request is nil")
	}

	if req.ProjectID == "" {
		return nil, commonerrors.NewRPCErrorf(codes.InvalidArguments, "project id is empty")
	}

	// 获取用户信息进行权限校验
	userInfo := getUserInfoFromContext(ctx)
	currentProjectID := getCurrentProjectIDFromContext(ctx)

	// 添加权限校验
	if userInfo == nil || userInfo["id"] == "" {
		return nil, commonerrors.NewRPCErrorf(codes.Unauthenticated, "user authentication required")
	}

	// TODO: 调用auth接口验证用户是否有删除该项目模型的权限
	// 临时实现：检查用户是否属于该项目
	if currentProjectID != req.ProjectID {
		return nil, commonerrors.NewRPCErrorf(
			codes.PermissionDenied,
			"insufficient permissions to delete models in this project",
		)
	}

	// 先查询项目下的所有模型
	listReq := &api.ListModelsRequest{
		// TODO: 根据项目ID过滤模型
	}

	listResp, err := b.ListModels(ctx, listReq)
	if err != nil {
		return nil, commonerrors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"failed to list models in project: %v",
			err,
		)
	}

	// 批量删除模型
	modelIDs := make([]string, 0, len(listResp.Models))
	for _, model := range listResp.Models {
		modelIDs = append(modelIDs, model.ID)
	}

	if len(modelIDs) == 0 {
		return &api.DeleteProjectModelsResponse{
			BatchOperationResponse: api.BatchOperationResponse{
				AllSuccess: true,
				Failures:   []*api.DeleteFailureItem{},
			},
		}, nil
	}

	batchReq := &api.BatchDeleteModelsRequest{
		ModelIDs: modelIDs,
	}

	batchResp, err := b.BatchDeleteModels(ctx, batchReq)
	if err != nil {
		return nil, err
	}

	return &api.DeleteProjectModelsResponse{
		BatchOperationResponse: batchResp.BatchOperationResponse,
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
	if b.db == nil {
		return nil, fmt.Errorf("database connection is nil")
	}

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
				if errors.Is(err, interapi.ErrNotFound) {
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
				if errors.Is(err, interapi.ErrNotFound) {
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

// determineLocation 根据orgID和projectID确定当前请求的Location级别
func (b *modelBusiness) determineLocation(ctx context.Context, orgID, projectID types.UUID) types.Location {
	// 项目级别：必须有projectID，且orgID也应该存在（项目属于组织）
	if !projectID.IsEmpty() {
		if !orgID.IsEmpty() {
			return types.LocationProject
		}
		// 如果只有projectID没有orgID，这是异常情况，但为了兼容性，仍然返回项目级别
		trace.GetLogger(ctx).Warnf("Project %s exists but no organization ID provided", projectID.String())
		return types.LocationProject
	}

	// 组织级别：只有orgID，没有projectID
	if !orgID.IsEmpty() {
		return types.LocationOrganization
	}

	// 平台级别：既没有orgID也没有projectID
	return types.LocationPlatform
}

// checkPermissions 根据Location和inManagementMode检查权限
func (b *modelBusiness) checkPermissions(
	ctx context.Context,
	location types.Location,
	inManagementMode bool,
	userID int64,
	orgID, projectID types.UUID,
) error {
	switch location {
	case types.LocationProject:
		// 项目级别：检查用户在当前项目的权限
		return b.checkProjectPermissions(ctx, inManagementMode, userID, orgID, projectID)

	case types.LocationOrganization:
		// 组织级别：检查用户在当前组织的权限
		return b.checkOrganizationPermissions(ctx, inManagementMode, userID, orgID)

	case types.LocationPlatform:
		// 平台级别：检查用户的平台权限
		return b.checkPlatformPermissions(ctx, inManagementMode, userID)

	default:
		return fmt.Errorf("unknown location: %s", location)
	}
}

// buildScopeConditions 根据权限检查结果拼装scope conditions
func (b *modelBusiness) buildScopeConditions(
	ctx context.Context,
	location types.Location,
	inManagementMode bool,
	userID int64,
	orgID, projectID types.UUID,
) (*types.ScopeConditions, error) {
	switch location {
	case types.LocationProject:
		// 项目级别：构建项目级别的scope conditions
		return b.buildProjectScopeConditions(ctx, inManagementMode, userID, orgID, projectID)

	case types.LocationOrganization:
		// 组织级别：构建组织级别的scope conditions
		return b.buildOrganizationScopeConditions(ctx, inManagementMode, userID, orgID)

	case types.LocationPlatform:
		// 平台级别：构建平台级别的scope conditions
		return b.buildPlatformScopeConditions(ctx, inManagementMode, userID)

	default:
		return nil, fmt.Errorf("unknown location: %s", location)
	}
}

// checkProjectPermissions 检查项目级别的权限
//
//nolint:gocritic // TODO: 临时禁用权限检查，等GetOrgUnitsUserHasPermission实现后再恢复
func (b *modelBusiness) checkProjectPermissions(
	ctx context.Context,
	inManagementMode bool,
	userID int64,
	orgID, projectID types.UUID,
) error {
	_ = ctx
	_ = inManagementMode
	_ = userID
	_ = orgID
	_ = projectID
	// 项目级别权限检查
	// permission := interapi.PermissionIDMap[interapi.PermissionViewSharedModel]

	// TODO: 临时禁用权限检查，等GetOrgUnitsUserHasPermission实现后再恢复
	// 检查用户在当前项目的权限
	// allowedOrgUnits, err := internalapi.GetOrgUnitsUserHasPermission(b.db, userID, permission, inManagementMode)
	// if err != nil {
	// 	return fmt.Errorf("failed to check project permission: %w", err)
	// }

	// // 验证当前项目是否在允许的列表中
	// // 项目级别需要同时验证组织权限和项目权限
	// hasOrgPermission := false
	// hasProjectPermission := false

	// for _, orgUnit := range allowedOrgUnits {
	// 	if orgUnit.Type == types.OrgUnitTypeOrganization && orgUnit.ID == orgID {
	// 		hasOrgPermission = true
	// 	}
	// 	if orgUnit.Type == types.OrgUnitTypeProject && orgUnit.ID == projectID {
	// 		hasProjectPermission = true
	// 	}
	// }

	// // 项目级别需要同时有组织权限和项目权限
	// if !hasOrgPermission {
	// 	return commonerrors.NewRPCErrorf(codes.PermissionDenied, "no permission in organization %s", orgID.String())
	// }
	// if !hasProjectPermission {
	// 	return commonerrors.NewRPCErrorf(codes.PermissionDenied, "no permission in project %s", projectID.String())
	// }

	return nil
}

// buildProjectScopeConditions 构建项目级别的scope conditions
func (b *modelBusiness) buildProjectScopeConditions(
	ctx context.Context,
	inManagementMode bool,
	userID int64,
	orgID, projectID types.UUID,
) (*types.ScopeConditions, error) {
	_ = ctx
	result := &types.ScopeConditions{
		IncludePlatform:   true, // 项目级别包含平台级模型
		VisibleOrgIDs:     []string{},
		VisibleProjectIDs: []string{},
		OwnerID:           nil,
	}

	// 项目级别可见范围：
	// - 平台共享模型（所有用户可见）
	// - 当前组织共享模型
	// - 当前项目共享模型
	// - 如果是管理模式：项目所有私人模型
	// - 如果是非管理模式：只能看到owner是当前用户的模型

	// 添加组织ID（用于组织共享模型）
	if !orgID.IsEmpty() {
		result.VisibleOrgIDs = append(result.VisibleOrgIDs, orgID.String())
	}

	// 添加项目ID（用于项目共享模型和私人模型）
	if !projectID.IsEmpty() {
		result.VisibleProjectIDs = append(result.VisibleProjectIDs, projectID.String())
	}

	// 如果不是管理模式，添加owner限制
	if !inManagementMode {
		result.OwnerID = &userID
	}

	trace.GetLogger(ctx).Infof("Project scope result: %+v, inManagementMode=%v", result, inManagementMode)

	return result, nil
}

// checkOrganizationPermissions 检查组织级别的权限
//
//nolint:gocritic // TODO: 临时禁用权限检查，等GetOrgUnitsUserHasPermission实现后再恢复
func (b *modelBusiness) checkOrganizationPermissions(
	ctx context.Context,
	inManagementMode bool,
	userID int64,
	orgID types.UUID,
) error {
	_ = ctx
	_ = inManagementMode
	_ = userID
	_ = orgID
	// 组织级别权限检查
	// permission := interapi.PermissionIDMap[interapi.PermissionViewSharedModel]

	// TODO: 临时禁用权限检查，等GetOrgUnitsUserHasPermission实现后再恢复
	// 检查用户在当前组织的权限
	// allowedOrgUnits, err := internalapi.GetOrgUnitsUserHasPermission(b.db, userID, permission, inManagementMode)
	// if err != nil {
	// 	return fmt.Errorf("failed to check organization permission: %w", err)
	// }

	// // 验证当前组织是否在允许的列表中
	// hasPermission := false
	// for _, orgUnit := range allowedOrgUnits {
	// 	if orgUnit.Type == types.OrgUnitTypeOrganization && orgUnit.ID == orgID {
	// 		hasPermission = true
	// 		break
	// 	}
	// }
	// if !hasPermission {
	// 	return commonerrors.NewRPCErrorf(codes.PermissionDenied, "no permission in organization")
	// }

	return nil
}

// buildOrganizationScopeConditions 构建组织级别的scope conditions
func (b *modelBusiness) buildOrganizationScopeConditions(
	ctx context.Context,
	inManagementMode bool,
	userID int64,
	orgID types.UUID,
) (*types.ScopeConditions, error) {
	result := &types.ScopeConditions{
		IncludePlatform:   true, // 组织级别包含平台级模型
		VisibleOrgIDs:     []string{},
		VisibleProjectIDs: []string{},
		OwnerID:           nil,
	}

	// 获取组织下的所有项目ID
	projectIDs, err := b.getProjectIDsByOrganization(ctx, orgID)
	if err != nil {
		trace.GetLogger(ctx).Warnf("Failed to get projects in organization %s: %v", orgID.String(), err)
		// 即使获取项目列表失败，也继续执行，只是项目范围可能不完整
	}

	// 组织级别可见范围：
	// - 平台共享模型（所有用户可见）
	// - 当前组织共享模型
	// - 组织下各项目的所有项目级共享模型
	// - 如果是管理模式：组织下所有项目的所有私人模型
	// - 如果是非管理模式：只能看到所有项目下owner是当前用户的模型

	// 添加组织ID
	result.VisibleOrgIDs = append(result.VisibleOrgIDs, orgID.String())

	// 添加组织下的所有项目ID
	result.VisibleProjectIDs = append(result.VisibleProjectIDs, projectIDs...)

	// 如果不是管理模式，添加owner限制
	if !inManagementMode {
		result.OwnerID = &userID
	}

	trace.GetLogger(ctx).Infof("Organization scope result: %+v, inManagementMode=%v", result, inManagementMode)

	return result, nil
}

// checkPlatformPermissions 检查平台级别的权限
func (b *modelBusiness) checkPlatformPermissions(
	ctx context.Context,
	inManagementMode bool,
	userID int64,
) error {
	_ = ctx
	_ = inManagementMode
	_ = userID
	// 平台级别权限检查
	// 检查用户是否有平台权限
	// TODO： 检查是否有为平台级角色：inManagementMode 为true：平台管理员； inManagementMode 为false：平台用户

	return nil
}

// buildPlatformScopeConditions 构建平台级别的scope conditions
func (b *modelBusiness) buildPlatformScopeConditions(
	ctx context.Context,
	inManagementMode bool,
	userID int64,
) (*types.ScopeConditions, error) {
	result := &types.ScopeConditions{
		IncludePlatform:   true, // 平台级别包含平台级模型
		VisibleOrgIDs:     []string{},
		VisibleProjectIDs: []string{},
		OwnerID:           nil,
	}
	_ = ctx

	// 平台级别权限检查
	permission := interapi.PermissionIDMap[interapi.PermissionViewSharedModel]

	// 检查用户是否有平台权限
	allowedOrgUnits, err := internalapi.GetOrgUnitsUserHasPermission(b.db, userID, permission, inManagementMode)
	if err != nil {
		return nil, fmt.Errorf("failed to check platform permission: %w", err)
	}

	// 平台级别可见范围：
	// - 所有可见项目和可见组织下的共享模型
	// - 如果是管理模式：可以看到所有私有模型
	// - 如果是非管理模式：只能看到owner是当前用户的模型

	for _, orgUnit := range allowedOrgUnits {
		switch orgUnit.Type {
		case types.OrgUnitTypeOrganization:
			result.VisibleOrgIDs = append(result.VisibleOrgIDs, orgUnit.ID.String())
		case types.OrgUnitTypeProject:
			result.VisibleProjectIDs = append(result.VisibleProjectIDs, orgUnit.ID.String())
		}
	}

	// 如果不是管理模式，添加owner限制
	if !inManagementMode {
		result.OwnerID = &userID
	}

	trace.GetLogger(ctx).Infof("Platform scope result: %+v, inManagementMode=%v", result, inManagementMode)

	return result, nil
}

// buildStatisticsScopeConditions 构建统计专用的scope conditions
// 与ListModels的buildScopeConditions主要区别：
// - 统计不包含上级共享模型（平台级、组织级），只统计当前组织或项目下的模型
// - 私人模型的处理逻辑与ListModels一致
func (b *modelBusiness) buildStatisticsScopeConditions(
	ctx context.Context,
	location types.Location,
	inManagementMode bool,
	userID int64,
	orgID, projectID types.UUID,
) (*types.ScopeConditions, error) {
	switch location {
	case types.LocationProject:
		// 项目级别：构建项目级别的统计scope conditions
		return b.buildProjectStatisticsScopeConditions(ctx, inManagementMode, userID, projectID)

	case types.LocationOrganization:
		// 组织级别：构建组织级别的统计scope conditions
		return b.buildOrganizationStatisticsScopeConditions(ctx, inManagementMode, userID, orgID)

	case types.LocationPlatform:
		// 平台级别：构建平台级别的统计scope conditions
		return b.buildPlatformStatisticsScopeConditions(ctx, inManagementMode, userID)

	default:
		return nil, fmt.Errorf("unknown location: %s", location)
	}
}

// buildProjectStatisticsScopeConditions 构建项目级别的统计scope conditions
// 项目级别统计范围：
// - 当前项目共享模型
// - 如果是管理模式：项目所有私人模型
// - 如果是非管理模式：只能看到owner是当前用户的模型
// 注意：不包含平台级和组织级共享模型
func (b *modelBusiness) buildProjectStatisticsScopeConditions(
	ctx context.Context,
	inManagementMode bool,
	userID int64,
	projectID types.UUID,
) (*types.ScopeConditions, error) {
	_ = ctx
	result := &types.ScopeConditions{
		IncludePlatform:   false, // 统计不包含平台级模型
		VisibleOrgIDs:     []string{},
		VisibleProjectIDs: []string{},
		OwnerID:           nil,
	}

	// 项目级别统计范围：
	// - 当前项目共享模型
	// - 如果是管理模式：项目所有私人模型
	// - 如果是非管理模式：只能看到owner是当前用户的模型

	// 添加项目ID（用于项目共享模型和私人模型）
	if !projectID.IsEmpty() {
		result.VisibleProjectIDs = append(result.VisibleProjectIDs, projectID.String())
	}

	// 如果不是管理模式，添加owner限制
	if !inManagementMode {
		result.OwnerID = &userID
	}

	trace.GetLogger(ctx).Infof("Project statistics scope result: %+v, inManagementMode=%v", result, inManagementMode)

	return result, nil
}

// buildOrganizationStatisticsScopeConditions 构建组织级别的统计scope conditions
// 组织级别统计范围：
// - 当前组织共享模型
// - 组织下各项目的所有项目级共享模型
// - 如果是管理模式：组织下所有项目的所有私人模型
// - 如果是非管理模式：只能看到所有项目下owner是当前用户的模型
// 注意：不包含平台级共享模型
func (b *modelBusiness) buildOrganizationStatisticsScopeConditions(
	ctx context.Context,
	inManagementMode bool,
	userID int64,
	orgID types.UUID,
) (*types.ScopeConditions, error) {
	result := &types.ScopeConditions{
		IncludePlatform:   false, // 统计不包含平台级模型
		VisibleOrgIDs:     []string{},
		VisibleProjectIDs: []string{},
		OwnerID:           nil,
	}

	// 获取组织下的所有项目ID
	projectIDs, err := b.getProjectIDsByOrganization(ctx, orgID)
	if err != nil {
		trace.GetLogger(ctx).Warnf("Failed to get projects in organization %s: %v", orgID.String(), err)
		// 即使获取项目列表失败，也继续执行，只是项目范围可能不完整
	}

	// 组织级别统计范围：
	// - 当前组织共享模型
	// - 组织下各项目的所有项目级共享模型
	// - 如果是管理模式：组织下所有项目的所有私人模型
	// - 如果是非管理模式：只能看到所有项目下owner是当前用户的模型

	// 添加组织ID
	result.VisibleOrgIDs = append(result.VisibleOrgIDs, orgID.String())

	// 添加组织下的所有项目ID
	result.VisibleProjectIDs = append(result.VisibleProjectIDs, projectIDs...)

	// 如果不是管理模式，添加owner限制
	if !inManagementMode {
		result.OwnerID = &userID
	}

	trace.GetLogger(ctx).
		Infof("Organization statistics scope result: %+v, inManagementMode=%v", result, inManagementMode)

	return result, nil
}

// buildPlatformStatisticsScopeConditions 构建平台级别的统计scope conditions
// 平台级别统计范围：
// - 所有可见项目和可见组织下的共享模型
// - 如果是管理模式：可以看到所有私有模型
// - 如果是非管理模式：只能看到owner是当前用户的模型
// 注意：不包含平台级共享模型
func (b *modelBusiness) buildPlatformStatisticsScopeConditions(
	ctx context.Context,
	inManagementMode bool,
	userID int64,
) (*types.ScopeConditions, error) {
	_ = ctx
	result := &types.ScopeConditions{
		IncludePlatform:   false, // 统计不包含平台级模型
		VisibleOrgIDs:     []string{},
		VisibleProjectIDs: []string{},
		OwnerID:           nil,
	}

	// 平台级别权限检查
	permission := interapi.PermissionIDMap[interapi.PermissionViewSharedModel]

	// 检查用户是否有平台权限
	allowedOrgUnits, err := internalapi.GetOrgUnitsUserHasPermission(b.db, userID, permission, inManagementMode)
	if err != nil {
		return nil, fmt.Errorf("failed to check platform permission: %w", err)
	}

	// 平台级别统计范围：
	// - 所有可见项目和可见组织下的共享模型
	// - 如果是管理模式：可以看到所有私有模型
	// - 如果是非管理模式：只能看到owner是当前用户的模型

	for _, orgUnit := range allowedOrgUnits {
		switch orgUnit.Type {
		case types.OrgUnitTypeOrganization:
			result.VisibleOrgIDs = append(result.VisibleOrgIDs, orgUnit.ID.String())
		case types.OrgUnitTypeProject:
			result.VisibleProjectIDs = append(result.VisibleProjectIDs, orgUnit.ID.String())
		}
	}

	// 如果不是管理模式，添加owner限制
	if !inManagementMode {
		result.OwnerID = &userID
	}

	trace.GetLogger(ctx).Infof("Platform statistics scope result: %+v, inManagementMode=%v", result, inManagementMode)

	return result, nil
}

// getProjectIDsByOrganization 获取组织下的所有项目ID
//
//nolint:unparam // TODO: 临时禁用参数检查，等getProjectIDsByOrganization实现后再返回实际值
func (b *modelBusiness) getProjectIDsByOrganization(ctx context.Context, orgID types.UUID) ([]string, error) {
	// TODO: 实现获取组织下项目列表的逻辑
	// 这里需要调用项目管理服务或直接查询数据库
	// 暂时返回空列表，避免编译错误
	_ = ctx
	_ = orgID
	trace.GetLogger(ctx).Warnf("getProjectIDsByOrganization not implemented yet for orgID: %s", orgID.String())
	return []string{}, nil
}

// GetDB 获取数据库连接
func (b *modelBusiness) GetDB() *gorm.DB {
	return b.db
}
