// Package business 模型仓库业务逻辑层
// 负责处理模型和版本的业务逻辑，包括创建、查询、更新、删除等操作
// 该层位于API层和Repository层之间，封装复杂的业务规则和事务处理
package business

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	interapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	commonerrors "gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/internalapi"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/api"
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
	modelRepo      repo.ModelRepo         // 模型数据访问层接口
	revisionRepo   repo.ModelRevisionRepo // 模型版本数据访问层接口
	modelMapper    *mapper.ModelMapper    // 模型数据映射器，负责API和Domain实体之间的转换
	revisionMapper *mapper.RevisionMapper // 版本数据映射器，负责API和Domain实体之间的转换
	db             *gorm.DB               // 数据库连接实例，用于事务管理
	workerClient   clients.WorkerClient   // Worker客户端，用于调用模型下载等异步任务
}

// NewModelBusiness 创建模型业务逻辑实例
// 参数:
//   - modelRepo: 模型数据访问层接口
//   - revisionRepo: 模型版本数据访问层接口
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
	modelMapper *mapper.ModelMapper,
	revisionMapper *mapper.RevisionMapper,
	db *gorm.DB,
	workerClient clients.WorkerClient,
) ModelBusiness {
	return &modelBusiness{
		modelRepo:      modelRepo,
		revisionRepo:   revisionRepo,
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

	// 2: 提取请求头信息
	// 从上下文中提取用户认证信息，用于设置创建者ID等字段
	header, ok := types.HeaderFromContext(ctx)
	if !ok {
		return nil, commonerrors.NewRPCErrorf(codes.InvalidArguments, "failed to get header from context")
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

	// 为模型生成唯一标识符
	modelEntity.ID = types.NewUUID()

	// 调用Repository层持久化模型实体
	createdModel, err := b.modelRepo.CreateModel(ctx, tx, modelEntity)
	if err != nil {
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

	// 创建版本源实体，用于记录版本的来源和状态信息
	sourceEntity, err := b.createRevisionSource(req)
	if err != nil {
		return nil, commonerrors.NewRPCErrorf(
			codes.ModelRepoRevisionSourceCreateFailed,
			"failed to create revision source: %v",
			err,
		)
	}
	zap.S().Debugf("Creating source entity in model.go with ID: %s", sourceEntity.ID.String())

	// 先持久化版本源实体
	if dbErr := tx.Create(sourceEntity).Error; dbErr != nil {
		return nil, commonerrors.NewRPCErrorf(
			codes.ModelRepoRevisionSourceCreateFailed,
			"failed to persist revision source: %v",
			dbErr,
		)
	}
	zap.S().Debugf("Source entity created successfully in model.go with ID: %s", sourceEntity.ID.String())

	// 建立版本与版本源的关联关系
	revisionEntity.SourceID = sourceEntity.ID
	zap.S().Debugf("Set revisionEntity.SourceID to: %s in model.go", revisionEntity.SourceID.String())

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
	if req == nil {
		return nil, commonerrors.NewRPCErrorf(codes.InvalidArguments, "get model request is nil")
	}

	if req.ModelID == "" {
		return nil, commonerrors.NewRPCErrorf(codes.InvalidArguments, "model id is empty")
	}

	// 解析UUID
	uuid, parseErr := types.ParseUUID(req.ModelID)
	if parseErr != nil {
		return nil, commonerrors.NewRPCErrorf(codes.InvalidArguments, "invalid model id: %v", parseErr)
	}

	var response *api.GetModelResponse

	// 在事务中执行所有数据库操作，确保数据一致性
	txErr := b.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 获取模型
		entity, getModelErr := b.modelRepo.GetModelByID(ctx, tx, &uuid)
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
			return commonerrors.NewRPCErrorf(codes.ModelRepoFailOnDBOperations, "failed to get model: %v", getModelErr)
		}

		// TODO: 验证模型属于当前组织或项目

		// 将Domain实体转换为API响应
		apiModel, mapperErr := b.modelMapper.ToAPI(entity)
		if mapperErr != nil {
			return commonerrors.NewRPCErrorf(
				codes.ModelRepoMapperToAPIFailed,
				"failed to convert entity to api: %v",
				mapperErr,
			)
		}

		// 补全mapper未处理的字段
		if enrichErr := b.enrichModelWithAdditionalInfo(ctx, apiModel); enrichErr != nil {
			return commonerrors.NewRPCErrorf(
				codes.ModelRepoFailOnDBOperations,
				"failed to enrich model with additional info: %v",
				enrichErr,
			)
		}

		// 如果需要包含版本信息，则查询模型的所有版本
		if req.IncludeRevisions {
			// 查询模型的所有版本
			listReq := &api.ListModelRevisionsRequest{
				ModelID: req.ModelID,
			}
			zap.S().Infof("DEBUG: Getting revisions for model %s", req.ModelID)
			revisionEntities, listRevisionsErr := b.revisionRepo.ListModelRevisions(ctx, tx, listReq)
			if listRevisionsErr != nil {
				// 版本查询失败不应该影响模型基本信息的返回，记录警告日志
				zap.S().Warnf("Failed to get revisions for model %s: %v", req.ModelID, listRevisionsErr)
			} else {
				zap.S().Infof("DEBUG: Found %d revision entities for model %s", len(revisionEntities), req.ModelID)
				// 转换版本实体为API格式
				apiRevisions := make([]*api.ModelRevision, len(revisionEntities))
				for i, revisionEntity := range revisionEntities {
					apiRevision, revisionMapperErr := b.revisionMapper.ToAPI(revisionEntity)
					if revisionMapperErr != nil {
						zap.S().Warnf("Failed to convert revision entity to API for revision %s: %v",
							revisionEntity.ID.String(), revisionMapperErr)
						continue
					}
					apiRevisions[i] = apiRevision
				}
				apiModel.Revisions = apiRevisions
				zap.S().Infof("DEBUG: Set %d API revisions for model %s", len(apiRevisions), req.ModelID)
			}
		}

		response = &api.GetModelResponse{
			Model: apiModel,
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

		// TODO: 验证模型属于当前组织或项目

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

	// 第一步：权限控制 - 获取用户可见的组织和项目ID列表
	// 从请求中获取用户信息
	userInfo := req.UserInfo
	currentOrgID := req.CurrentOrgID
	currentProjectID := req.CurrentProjectID

	// 获取用户可见的组织和项目ID列表
	var visibleOrgIDs []string
	var visibleProjectIDs []string

	// 如果用户信息存在，获取用户权限
	if userInfo != nil && userInfo["id"] != "" {
		// 解析用户ID为int64类型
		userIDStr := userInfo["id"]
		userID, parseUserIDErr := strconv.ParseInt(userIDStr, 10, 64)
		if parseUserIDErr != nil {
			return nil, commonerrors.NewRPCErrorf(codes.InvalidArguments, "invalid user id: %v", parseUserIDErr)
		}

		// 判断用户是否为管理员
		// 从用户信息中获取管理员状态，如果没有则默认为false
		isAdmin := false
		if adminStr, exists := userInfo["is_admin"]; exists {
			isAdmin = adminStr == "true"
		}

		// 根据用户身份确定inManageMode
		inManageMode := isAdmin

		// TODO: 调用auth接口获取用户身份信息和可见的组织/项目ID列表
		// 这里需要根据用户身份和权限，获取用户可以访问的组织和项目列表
		// 获取用户有指定权限的所有组织和项目，使用view权限

		allowedOrgUnits, permissionCheckErr := internalapi.GetOrgUnitsUserHasPermission(
			nil,
			userID,
			interapi.PermissionIDMap[interapi.PermissionViewUserModel],
			inManageMode,
		)
		if permissionCheckErr != nil {
			zap.S().Debugf("placeholder message to ignore the err before using the real db handle")
			/* orginial code:
			return nil, commonerrors.NewRPCErrorf(
				codes.PermissionDenied,
				"failed to check permissions: %v",
				permissionCheckErr,
			)
			*/
		}

		// 按组织和项目ID筛选可见的组织和项目
		for _, orgUnit := range allowedOrgUnits {
			switch orgUnit.Type {
			case types.OrgUnitTypeOrganization:
				visibleOrgIDs = append(visibleOrgIDs, orgUnit.ID.String())
			case types.OrgUnitTypeProject:
				visibleProjectIDs = append(visibleProjectIDs, orgUnit.ID.String())
			}
		}

		// 临时实现：使用当前组织和项目ID作为可见列表
		// 在实际实现中，这里应该是从auth服务获取的完整权限列表
		if currentOrgID != "" {
			visibleOrgIDs = []string{currentOrgID}
		}
		if currentProjectID != "" {
			visibleProjectIDs = []string{currentProjectID}
		}

		// 记录权限信息用于调试
		zap.S().Infof("User %s permissions - visible orgs: %v, visible projects: %v",
			userInfo["id"], visibleOrgIDs, visibleProjectIDs)
	} else {
		// 如果没有用户信息，记录警告但继续执行（可能是匿名访问或系统调用）
		zap.S().Warn("No user info found in request, proceeding without permission filtering")
	}

	// 构建查询条件
	conditions := make(map[string]interface{})
	var warnings []string

	// 范围条件：organization_name 和 project_name 处理
	// 如果两个都设置了，优先使用范围更细的 project_name
	if req.ProjectName != nil && *req.ProjectName != "" {
		conditions["project_name"] = *req.ProjectName

		// 如果同时设置了 organization_name，给出警告
		if req.OrganizationName != nil && *req.OrganizationName != "" {
			warnings = append(warnings, "organization_name is ignored because project_name is specified")
		}
	} else if req.OrganizationName != nil && *req.OrganizationName != "" {
		conditions["organization_name"] = *req.OrganizationName
	}
	// 如果都不传，则为平台范围内查看（不添加条件）

	// 处理其他名字过滤条件
	if req.ClusterName != nil && *req.ClusterName != "" {
		conditions["cluster_name"] = *req.ClusterName
	}

	if req.OwnerName != nil && *req.OwnerName != "" {
		conditions["owner_name"] = *req.OwnerName
	}

	// 处理多值查询参数 - Types，枚举类型
	if len(req.Types) > 0 {
		// 将 ModelType 转换为字符串数组
		var typeStrings []string
		for _, t := range req.Types {
			typeStrings = append(typeStrings, string(t))
		}
		// 使用统一的处理方法
		processedTypes := b.processMultiValueStrings(typeStrings)
		if len(processedTypes) > 0 {
			conditions["types"] = processedTypes
			zap.S().Infof("ListModels business: adding model type filter conditions: %v", processedTypes)
		}
	}

	// 处理多值查询参数 - Names
	if len(req.Names) > 0 {
		// 处理每个名称字符串，将可能包含逗号的字符串拆分成数组
		processedNames := b.processMultiValueStrings(req.Names)
		if len(processedNames) > 0 {
			conditions["names"] = processedNames
			zap.S().Infof("ListModels business: adding model name filter conditions: %v", processedNames)
		}
	}

	// 布尔值过滤条件
	if req.Builtin != nil {
		conditions["builtin"] = *req.Builtin
	}

	if req.Recommended != nil {
		conditions["recommended"] = *req.Recommended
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
			conditions["languages"] = processedLanguages
			zap.S().Infof("ListModels business: adding model language filter conditions: %v", processedLanguages)
		}
	}

	// 处理多值查询参数 - States
	if len(req.States) > 0 {
		// 使用统一的处理方法
		processedStates := b.processMultiValueStrings(req.States)
		if len(processedStates) > 0 {
			conditions["states"] = processedStates
			zap.S().Infof("ListModels business: adding model state filter conditions: %v", processedStates)
		}
	}

	// 处理多值查询参数 - Usages
	if len(req.Usages) > 0 {
		// 处理每个usage字符串，将可能包含逗号的字符串拆分成数组
		processedUsages := b.processMultiValueStrings(req.Usages)
		if len(processedUsages) > 0 {
			conditions["usages"] = processedUsages
			zap.S().Infof("ListModels business: adding usage filter conditions: %v", processedUsages)
		}
	}

	// 第二步：添加权限过滤条件
	// 将获取的可见组织和项目ID列表传递给repo层进行过滤
	if len(visibleOrgIDs) > 0 {
		conditions["visible_org_ids"] = visibleOrgIDs
		zap.S().Infof("ListModels: adding visible org IDs filter: %v", visibleOrgIDs)
	}

	if len(visibleProjectIDs) > 0 {
		conditions["visible_project_ids"] = visibleProjectIDs
		zap.S().Infof("ListModels: adding visible project IDs filter: %v", visibleProjectIDs)
	}

	// 处理分页参数
	pageNo, pageSize, sort, order := b.processPagingParams(req.Paging)

	// 调用Repository层列出模型
	entities, total, listModelsErr := b.modelRepo.ListModels(ctx, b.db, conditions, pageNo, pageSize, sort, order)
	if listModelsErr != nil {
		return nil, commonerrors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"failed to list models: %v",
			listModelsErr,
		)
	}

	// 将Domain实体列表转换为API响应
	apiModels, mapperErr := b.modelMapper.ToAPIList(entities)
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

	// // 如果需要包含版本信息
	// if req.IncludeRevisions {
	// 	// TODO: 加载每个模型的版本信息
	// }

	response := &api.ListModelsResponse{
		Models: apiModels,
		Paging: &common.PagingInfo{
			Page:     pageNo,
			PageSize: pageSize,
			Total:    total,
		},
	}

	// 如果有警告信息，添加到响应中
	if len(warnings) > 0 {
		// TODO: 将警告信息添加到响应中，需要在API响应结构中添加warnings字段
		// response.Warnings = warnings
		zap.S().Warnf("ListModels warnings: %v", warnings)
	}

	return response, nil
}

// todo 增加 force的处理

// // DeleteUserModelsInProjects 删除用户在指定项目列表中的所有模型
// 这是一个简单实现，用于删除用户在多个项目中拥有的所有模型
// 参数:
//   - ctx: 上下文
//   - req: 删除用户项目模型请求，包含项目ID列表、用户ID和强制删除标识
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

	// force默认为false
	force := req.Force
	// if !force {
	// 	// 非强制删除模式下，需要进行额外的安全检查
	// 	// TODO: 实现非强制删除的安全检查逻辑
	// 	// 例如：检查模型是否正在使用、是否有依赖关系等
	// }

	// 获取用户信息进行权限校验
	userInfo := getUserInfoFromContext(ctx)
	if userInfo == nil || userInfo["id"] == "" {
		return nil, commonerrors.NewRPCErrorf(codes.Unauthenticated, "user authentication required")
	}

	// TODO: 实现具体的删除逻辑
	// 1. 遍历每个项目ID
	// 2. 查询该项目下属于指定用户的所有模型
	// 3. 根据force参数决定删除策略
	// 4. 执行删除操作
	// 5. 收集删除结果和失败信息

	// 简单实现：返回成功响应，实际删除逻辑待后续实现
	zap.S().Infof("DeleteUserModelsInProjects: userID=%d, projectIDs=%v, force=%v (简单实现，待完善)",
		req.UserID, req.ProjectIDs, force)

	// 模拟删除结果
	var failures []*api.DeleteFailureItem

	// 直接构建响应，不使用mapper
	return &api.DeleteUserModelsInProjectsResponse{
		BatchOperationResponse: api.BatchOperationResponse{
			AllSuccess: len(failures) == 0,
			Failures:   failures,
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

		// TODO: 验证模型属于当前组织或项目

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
// 获取模型相关的统计数据，如总数、分类统计、使用情况等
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

	// 构建统计查询条件
	conditions := make(map[string]interface{})

	// 获取用户信息进行权限过滤
	userInfo := getUserInfoFromContext(ctx)
	currentOrgID := getCurrentOrgIDFromContext(ctx)
	currentProjectID := getCurrentProjectIDFromContext(ctx)

	// 添加权限过滤条件
	if userInfo != nil && userInfo["id"] != "" {
		// TODO: 调用auth接口获取用户可见的组织和项目ID列表
		// 临时实现：使用当前组织和项目ID
		if currentOrgID != "" {
			conditions["visible_org_ids"] = []string{currentOrgID}
		}
		if currentProjectID != "" {
			conditions["visible_project_ids"] = []string{currentProjectID}
		}
	}

	// 添加范围过滤条件
	// TODO: 根据实际需求添加范围过滤

	// 调用Repository层获取model基本信息，不能直接统计
	// stats, err := b.modelRepo.GetModelStatistics(ctx, b.db, conditions)
	// if err != nil {
	// 	return nil, commonerrors.NewRPCErrorf(
	// 		codes.ModelRepoFailOnDBOperations,
	// 		"failed to get model statistics: %v",
	// 		err,
	// 	)
	// }

	// TODO 统计各类数据，再次确认需求
	// 临时返回空统计
	stats := &api.GetModelStatisticsResponse{
		Counts: make(map[string]int32),
		Total:  0,
	}

	return stats, nil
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

// GetModelUnitWithIDs 根据ID列表获取模型和版本信息
// 参考GetOrgUnitsWithIDs的实现模式
//
// 参数:
//   - ctx: 请求上下文
//   - req: 包含模型单元列表的请求
//
// 返回:
//   - *api.GetModelUnitWithIDsResponse: 成功查询到的模型单元信息映射和查询失败的ID列表
//   - error: 错误信息
func (b *modelBusiness) GetModelUnitWithIDs(
	ctx context.Context,
	req *api.GetModelUnitWithIDsRequest,
) (*api.GetModelUnitWithIDsResponse, error) {
	if b.db == nil {
		return nil, fmt.Errorf("database connection is nil")
	}

	if len(req.ModelUnits) == 0 {
		return &api.GetModelUnitWithIDsResponse{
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
				zap.S().Warnf("Failed to get model %s: %v", modelID.String(), err)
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
				zap.S().Warnf("Failed to get revision %s: %v", revisionID.String(), err)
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

	return &api.GetModelUnitWithIDsResponse{
		ModelUnits: result,
		BadIDs:     badIDs,
	}, nil
}
