// Package business 模型仓库业务逻辑层
// 负责处理模型和版本的业务逻辑，包括创建、查询、更新、删除等操作
// 该层位于API层和Repository层之间，封装复杂的业务规则和事务处理
package business

import (
	"context"
	"fmt"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/domain"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/mapper"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/repo"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// modelBusiness 模型业务逻辑实现
// 实现ModelBusiness接口，提供模型相关的所有业务操作
type modelBusiness struct {
	modelRepo      repo.ModelRepo         // 模型数据访问层接口
	revisionRepo   repo.ModelRevisionRepo // 模型版本数据访问层接口
	modelMapper    *mapper.ModelMapper    // 模型数据映射器，负责API和Domain实体之间的转换
	revisionMapper *mapper.RevisionMapper // 版本数据映射器，负责API和Domain实体之间的转换
	db             *gorm.DB               // 数据库连接实例，用于事务管理
}

// NewModelBusiness 创建模型业务逻辑实例
// 参数:
//   - db: GORM数据库连接实例
//
// 返回:
//   - ModelBusiness: 模型业务逻辑接口实现
func NewModelBusiness(db *gorm.DB) ModelBusiness {
	return &modelBusiness{
		modelRepo:    repo.NewModelRepo(db),
		revisionRepo: repo.NewModelRevisionRepo(db),

		modelMapper:    mapper.NewModelMapper(),
		revisionMapper: mapper.NewRevisionMapper(),
		db:             db,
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
// - MANUAL_COPY: 手动复制已有文件到指定挂载路径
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
	if err := b.validateCreateModelRequest(req); err != nil {
		return nil, err
	}
	// 2: 提取请求头信息和开启数据库事务
	// 从上下文中提取用户认证信息，用于设置创建者ID等字段
	header, _ := types.HeaderFromContext(ctx)

	// 开启数据库事务，确保模型和版本创建的原子性
	tx := b.db.Begin()
	if tx.Error != nil {
		return nil, errors.NewRPCErrorf(codes.ModelRepoFailOnDBOperations, "failed to begin transaction: %v", tx.Error)
	}
	// 设置 panic 恢复机制，确保异常情况下事务能够正确回滚
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
			panic(r)
		}
	}()

	// 3: 创建模型实体
	// 将API请求转换为Domain实体并持久化到数据库
	createdModelEntity, err := b.createModelEntity(ctx, tx, req, header)
	if err != nil {
		tx.Rollback()
		// 使用模型创建失败的专用错误码，便于gRPC层识别和处理
		return nil, errors.NewRPCErrorf(codes.ModelRepoModelCreateFailed, "failed to create model entity: %v", err)
	}

	// 4: 创建版本实体
	// 为新创建的模型创建第一个版本，包括版本信息和版本源信息
	createdRevisionEntity, err := b.createRevisionEntity(ctx, tx, req, createdModelEntity.ID)
	if err != nil {
		tx.Rollback()
		// 使用版本创建失败的专用错误码，便于gRPC层识别和处理
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoRevisionCreateFailed,
			"failed to create revision entity: %v",
			err,
		)
	}

	// 5: 处理导入方法
	// 根据不同的导入方式进行相应的业务处理（下载、复制、另存为）
	if err := b.handleImportMethod(req); err != nil {
		tx.Rollback()
		// 导入方法处理失败，根据具体导入方式返回相应错误码
		switch req.RevisionInfo.ImportMethod {
		case types.ImportMethodDownload:
			return nil, errors.NewRPCErrorf(
				codes.ModelRepoRevisionDownloadFailed,
				"failed to handle download method: %v",
				err,
			)
		case types.ImportMethodManualCopy:
			return nil, errors.NewRPCErrorf(
				codes.ModelRepoRevisionManualCopyFailed,
				"failed to handle manual copy method: %v",
				err,
			)
		case types.ImportMethodSaveAs:
			return nil, errors.NewRPCErrorf(
				codes.ModelRepoRevisionSaveAsFailed,
				"failed to handle save as method: %v",
				err,
			)
		default:
			return nil, errors.NewRPCErrorf(
				codes.ModelRepoModelCreateFailed,
				"failed to handle import method: %v",
				err,
			)
		}
	}

	// 6: 提交事务
	// 所有操作成功后提交事务，将数据持久化到数据库
	if err := tx.Commit().Error; err != nil {
		return nil, fmt.Errorf("failed to commit transaction: %w", err)
	}

	// 步骤7: 构造API响应
	// 7: 构造API响应
	// 构造API响应，将创建成功的实体ID转换为API响应格式返回给客户端
	response := &api.CreateModelResponse{
		ModelID:    createdModelEntity.ID.String(),
		RevisionID: createdRevisionEntity.ID.String(),
	}

	return response, nil
}

// validateCreateModelRequest 验证创建模型请求参数
// 对创建模型请求进行基础的参数完整性验证
// 这是业务逻辑的第一道防线，确保后续处理不会因为空指针而失败
//
// 验证项目:
// - 请求对象不能为空
// - 模型信息不能为空
// - 版本信息不能为空
//
// 参数:
//   - req: 创建模型请求对象
//
// 返回:
//   - error: 验证失败时的错误信息，验证通过时返回nil
func (b *modelBusiness) validateCreateModelRequest(req *api.CreateModelRequest) error {
	if req == nil {
		return errors.NewRPCErrorf(codes.InvalidArguments, "create model request is nil")
	}
	if req.ModelInfo == nil {
		return errors.NewRPCErrorf(codes.InvalidArguments, "model info is required")
	}
	if req.RevisionInfo == nil {
		return errors.NewRPCErrorf(codes.InvalidArguments, "revision info is required")
	}
	// TODO, go through all validation check make sure no rule missed by proto rules
	return nil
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
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoMapperToEntityFailed,
			"failed to convert model request to entity: %v",
			err,
		)
	}

	// 为模型生成唯一标识符
	modelEntity.ID = types.NewUUID()

	// 调用Repository层持久化模型实体
	return b.modelRepo.CreateModel(ctx, tx, modelEntity)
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
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoMapperToEntityFailed,
			"failed to convert revision request to entity: %v",
			err,
		)
	}
	// 为版本生成唯一标识符并关联传入的模型
	revisionEntity.ID = types.NewUUID()
	revisionEntity.ModelID = modelID

	// 创建版本源实体，用于记录版本的来源和状态信息
	sourceEntity, err := b.createRevisionSource(revisionReq)
	if err != nil {
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoRevisionSourceCreateFailed,
			"failed to create revision source: %v",
			err,
		)
	}
	zap.S().Debugf("Creating source entity in model.go with ID: %s", sourceEntity.ID.String())

	// 先持久化版本源实体
	if err := tx.Create(sourceEntity).Error; err != nil {
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoRevisionSourceCreateFailed,
			"failed to persist revision source: %v",
			err,
		)
	}
	zap.S().Debugf("Source entity created successfully in model.go with ID: %s", sourceEntity.ID.String())

	// 建立版本与版本源的关联关系
	revisionEntity.SourceID = sourceEntity.ID
	zap.S().Debugf("Set revisionEntity.SourceID to: %s in model.go", revisionEntity.SourceID.String())

	// 调用Repository层持久化版本实体
	return b.revisionRepo.CreateModelRevision(ctx, tx, revisionEntity)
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
	req *api.CreateModelRevisionRequest,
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
	if req.Revision == nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "revision info is required")
	}

	// 设置源版本标识符（如git tag、版本号等）
	if req.Revision.SourceVersion != "" {
		sourceEntity.SourceVersion = &req.Revision.SourceVersion
	} else {
		// TODO 未指定版本时，获取最新的commit id作为版本号
		latestCommitID := "latestCommitId"
		sourceEntity.SourceVersion = &latestCommitID
	}

	// 根据导入方法设置初始状态
	switch req.Revision.ImportMethod {
	case types.ImportMethodDownload:
		// 下载方式：初始状态为正在下载
		sourceEntity.Status = string(types.RevisionSourceStatusDownloading)
	case types.ImportMethodManualCopy:
		// 手动复制：发起工单，初始状态为待接受
		sourceEntity.Status = "SomeStatusFromTicketManagerFromCommon" // TODO update to ticket status
	case types.ImportMethodSaveAs:
		// 另存为：直接设置为导入中
		sourceEntity.Status = string(types.RevisionStateImporting)
	}

	return sourceEntity, nil
}

// handleImportMethod 处理不同的模型导入方法
// 根据用户选择的导入方式，执行相应的处理逻辑
//
// 支持的导入方法:
// 1. Download: 从外部平台（HuggingFace、ModelScope等）下载模型
// 2. ManualCopy: 从本地路径手动复制模型文件到平台存储目录
// 3. SaveAs: 将现有模型另存为新版本
//
// 处理流程:
// - Download: 启动异步下载任务，更新下载状态
// - ManualCopy: 对接工单系统，发起工单
// - SaveAs: 验证本地文件路径，复制文件到平台管理目录
//
// 参数:
//   - req: 创建模型请求，包含导入方法和相关参数
//
// 返回:
//   - error: 处理失败时的错误信息
func (b *modelBusiness) handleImportMethod(req *api.CreateModelRequest) error {
	// 根据用户选择的导入方法执行相应的处理逻辑
	switch req.RevisionInfo.ImportMethod {
	case types.ImportMethodDownload:
		// Download: 启动异步下载任务，更新下载状态
		return b.handleDownloadMethod(req)
	case types.ImportMethodManualCopy:
		// ManualCopy: 对接工单系统，发起工单
		return b.handleManualCopyMethod(req)
	case types.ImportMethodSaveAs:
		// SaveAs: 验证本地文件路径，复制文件到平台管理目录
		return b.handleSaveAsMethod(req)
	default:
		// 不支持的导入方法
		return errors.NewRPCErrorf(
			codes.InvalidArguments,
			"unsupported import method: %v",
			req.RevisionInfo.ImportMethod,
		)
	}
}

// handleDownloadMethod 处理从外部平台下载模型的导入方法
// 当用户选择从HuggingFace、ModelScope等平台下载模型时调用此方法
//
// 处理流程:
// 1. 解析下载源信息（平台、模型名称、版本等）
// 2. 验证下载参数的有效性
// 3. 启动异步下载任务
// 4. 更新版本源状态为"Downloading"
// 5. 返回成功，实际下载在后台进行
//
// 下载任务包括:
// - 从外部平台获取模型文件列表
// - 下载模型文件到本地存储目录
// - 验证文件完整性
// - 更新下载状态和存储路径
//
// 参数:
//   - req: 创建模型请求，包含下载源信息
//
// 返回:
//   - error: 启动下载任务失败时的错误信息
//
// 注意:
// - 此方法只负责启动下载任务，不等待下载完成
// - 下载进度和状态通过版本源实体的Status字段跟踪
// - 下载完成后会异步更新Status为"Available"
func (b *modelBusiness) handleDownloadMethod(req *api.CreateModelRequest) error {
	// 验证下载源信息的完整性
	if req.ModelInfo.SourceWebsite != "" || req.ModelInfo.SourceModelID != "" {
		// 注意：版本源实体已在 createRevisionEntity -> createRevisionSource 中创建并持久化
		// 此处只需要获取source id，不需要重复创建 sourceEntity

		// TODO: 实现实际的下载逻辑
		// 1. 根据SourceWebsite选择对应的下载适配器（HuggingFace、ModelScope等）
		// 2. 验证模型访问权限和可用性
		// 3. 创建下载任务并提交到异步任务队列
		// 4. 启动文件下载流程
		// 5. 设置下载进度回调和完成通知
		return nil
	}

	// 下载任务已启动，返回成功
	// 实际下载过程在后台异步进行，不阻塞当前请求
	return nil
}

// handleManualCopyMethod 处理手动复制导入方法
// ManualCopy: 对接工单系统，发起工单
// 参数:
//   - req: 创建模型请求，包含模型和版本信息
//
// 返回:
//   - error: 处理失败时的错误信息
func (b *modelBusiness) handleManualCopyMethod(_ *api.CreateModelRequest) error {
	// TODO: 实现手动复制方法的处理逻辑
	// 1. 验证请求参数
	// 2. 对接工单系统，创建工单
	// 3. 设置工单状态
	// 4. 记录工单信息到数据库
	return nil
}

// handleSaveAsMethod 处理另存为导入方法
// SaveAs: 验证本地文件路径，复制文件到平台管理目录
// 参数:
//   - req: 创建模型请求，包含模型和版本信息
//
// 返回:
//   - error: 处理失败时的错误信息
func (b *modelBusiness) handleSaveAsMethod(_ *api.CreateModelRequest) error {
	// TODO: 实现另存为方法的处理逻辑
	// 1. 验证本地文件路径是否存在和可访问
	// 2. 创建平台管理目录
	// 3. 复制文件到平台管理目录
	// 4. 更新版本状态为 IMPORTING
	// 5. 验证文件完整性
	return nil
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
func (b *modelBusiness) GetModel(ctx context.Context, req *api.GetModelRequest) (*api.GetModelResponse, error) {
	if req == nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "get model request is nil")
	}

	if req.ModelID == "" {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "model id is empty")
	}

	// 解析UUID
	uuid, err := types.ParseUUID(req.ModelID)
	if err != nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "invalid model id: %v", err)
	}

	// 调用Repository层获取模型
	entity, err := b.modelRepo.GetModelByID(ctx, b.db, &uuid)
	if err != nil {
		return nil, errors.NewRPCErrorf(codes.ModelRepoFailOnDBOperations, "failed to get model: %v", err)
	}

	if entity == nil {
		return nil, errors.NewRPCErrorf(codes.ModelRepoModelNotFound, "model not found")
	}

	// 将Domain实体转换为API响应
	apiModel, err := b.modelMapper.ToAPI(entity)
	if err != nil {
		return nil, errors.NewRPCErrorf(codes.ModelRepoMapperToAPIFailed, "failed to convert entity to api: %v", err)
	}

	return &api.GetModelResponse{
		Model: apiModel,
	}, nil
}

// UpdateModel 更新模型
// 更新模型的基本信息，如名称、描述、标签等
// 参数:
//   - ctx: 上下文
//   - req: 更新模型请求，包含模型ID和要更新的字段
//
// 返回:
//   - error: 更新失败时的错误信息
func (b *modelBusiness) UpdateModel(ctx context.Context, req *api.UpdateModelRequest) error {
	if req == nil {
		return errors.NewRPCErrorf(codes.InvalidArguments, "update model request is nil")
	}
	if req.ModelID == "" {
		return errors.NewRPCErrorf(codes.InvalidArguments, "model id is empty")
	}

	// 解析UUID
	uuid, err := types.ParseUUID(req.ModelID)
	if err != nil {
		return errors.NewRPCErrorf(codes.InvalidArguments, "invalid model id: %v", err)
	}

	// 获取现有模型
	existingEntity, err := b.modelRepo.GetModelByID(ctx, b.db, &uuid)
	if err != nil {
		return errors.NewRPCErrorf(codes.ModelRepoFailOnDBOperations, "failed to get existing model: %v", err)
	}

	if existingEntity == nil {
		return errors.NewRPCErrorf(codes.ModelRepoModelNotFound, "model not found")
	}

	// 应用更新请求到现有实体
	if mapErr := b.modelMapper.UpdateRequestToEntity(req, existingEntity); mapErr != nil {
		return errors.NewRPCErrorf(codes.ModelRepoFailOnDBOperations, "failed to apply update to entity: %v", mapErr)
	}

	// 调用Repository层更新模型
	_, err = b.modelRepo.UpdateModel(ctx, b.db, existingEntity)
	if err != nil {
		return errors.NewRPCErrorf(codes.ModelRepoFailOnDBOperations, "failed to update model: %v", err)
	}

	return nil
}

// UpdateModelReadme 更新模型README
// 专门用于更新模型的README文档内容
// 参数:
//   - ctx: 上下文
//   - req: 更新README请求，包含模型ID和新的README内容
//
// 返回:
//   - error: 更新失败时的错误信息
func (b *modelBusiness) UpdateModelReadme(ctx context.Context, req *api.UpdateModelReadmeRequest) error {
	if req == nil {
		return errors.NewRPCErrorf(codes.InvalidArguments, "update model readme request is nil")
	}
	if req.ModelID == "" {
		return errors.NewRPCErrorf(codes.InvalidArguments, "model id is empty")
	}

	// 解析UUID
	uuid, err := types.ParseUUID(req.ModelID)
	if err != nil {
		return errors.NewRPCErrorf(codes.InvalidArguments, "invalid model id: %v", err)
	}

	// 获取现有模型
	existingEntity, err := b.modelRepo.GetModelByID(ctx, b.db, &uuid)
	if err != nil {
		return errors.NewRPCErrorf(codes.ModelRepoFailOnDBOperations, "failed to get existing model: %v", err)
	}

	if existingEntity == nil {
		return errors.NewRPCErrorf(codes.ModelRepoModelNotFound, "model not found")
	}

	// 应用README更新请求到现有实体
	if mapErr := b.modelMapper.UpdateReadmeRequestToEntity(req, existingEntity); mapErr != nil {
		return errors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"failed to apply readme update to entity: %v",
			mapErr,
		)
	}

	// 调用Repository层更新模型
	_, err = b.modelRepo.UpdateModel(ctx, b.db, existingEntity)
	if err != nil {
		return errors.NewRPCErrorf(codes.ModelRepoFailOnDBOperations, "failed to update model readme: %v", err)
	}

	return nil
}

// DeleteModel 删除模型
// 根据模型ID删除指定模型，同时会级联删除相关的版本信息
// 参数:
//   - ctx: 上下文
//   - id: 模型ID字符串
//
// 返回:
//   - error: 删除失败时的错误信息
func (b *modelBusiness) DeleteModel(ctx context.Context, id string) error {
	if id == "" {
		return errors.NewRPCErrorf(codes.InvalidArguments, "model id is empty")
	}

	// 解析UUID
	uuid, err := types.ParseUUID(id)
	if err != nil {
		return errors.NewRPCErrorf(codes.InvalidArguments, "invalid model id: %v", err)
	}

	// 调用Repository层删除模型
	if err := b.modelRepo.DeleteModel(ctx, b.db, &uuid); err != nil {
		return errors.NewRPCErrorf(codes.ModelRepoFailOnDBOperations, "failed to delete model: %v", err)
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
func (b *modelBusiness) ListModels(ctx context.Context, req *api.ListModelsRequest) (*api.ListModelsResponse, error) {
	if req == nil {
		req = &api.ListModelsRequest{}
	}

	// 调用Repository层列出模型
	entities, _, err := b.modelRepo.ListModels(ctx, b.db, req)
	if err != nil {
		return nil, errors.NewRPCErrorf(codes.ModelRepoFailOnDBOperations, "failed to list models: %v", err)
	}

	// 将Domain实体列表转换为API响应
	apiModels, err := b.modelMapper.ToAPIList(entities)
	if err != nil {
		return nil, errors.NewRPCErrorf(codes.ModelRepoFailOnDBOperations, "failed to convert entities to api: %v", err)
	}

	return &api.ListModelsResponse{
		Models: apiModels,
	}, nil
}

// BatchDeleteModels 批量删除模型
// 批量删除多个模型，返回删除结果统计信息
// 即使部分删除失败，也会继续处理其他模型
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
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "batch delete models request is nil")
	}

	if len(req.ModelIDs) == 0 {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "model ids list is empty")
	}

	var failures []*api.DeleteFailureItem
	allSuccess := true

	for _, modelID := range req.ModelIDs {
		if err := b.DeleteModel(ctx, modelID); err != nil {
			allSuccess = false
			failures = append(failures, &api.DeleteFailureItem{
				ID:           modelID,
				ErrorMessage: err.Error(),
			})
		}
	}

	return &api.BatchDeleteModelsResponse{
		BatchOperationResponse: api.BatchOperationResponse{
			AllSuccess: allSuccess,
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
		return errors.NewRPCErrorf(codes.InvalidArguments, "set model recommend request is nil")
	}

	if req.ModelID == "" {
		return errors.NewRPCErrorf(codes.InvalidArguments, "model id is empty")
	}

	// 解析UUID
	uuid, err := types.ParseUUID(req.ModelID)
	if err != nil {
		return errors.NewRPCErrorf(codes.InvalidArguments, "invalid model id: %v", err)
	}

	// 获取现有模型
	existingEntity, err := b.modelRepo.GetModelByID(ctx, b.db, &uuid)
	if err != nil {
		return errors.NewRPCErrorf(codes.ModelRepoFailOnDBOperations, "failed to get existing model: %v", err)
	}

	if existingEntity == nil {
		return errors.NewRPCErrorf(codes.ModelRepoModelNotFound, "model not found")
	}

	// 更新推荐状态
	existingEntity.Recommended = req.Recommend

	// 调用Repository层更新模型
	_, err = b.modelRepo.UpdateModel(ctx, b.db, existingEntity)
	if err != nil {
		return errors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"failed to update model recommend status: %v",
			err,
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
	_ context.Context,
	req *api.GetModelStatisticsRequest,
) (*api.GetModelStatisticsResponse, error) {
	if req == nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "get model statistics request is nil")
	}

	// TODO: 实现统计逻辑，这里需要根据实际的Repository接口来实现
	// 暂时返回空统计
	return &api.GetModelStatisticsResponse{
		Counts: make(map[string]int32),
		Total:  0,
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
	_ context.Context,
	req *api.DeleteProjectModelsRequest,
) (*api.DeleteProjectModelsResponse, error) {
	if req == nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "delete project models request is nil")
	}

	if req.ProjectID == "" {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "project id is empty")
	}

	// TODO: 实现删除项目下所有模型的逻辑
	// 这里需要根据实际的Repository接口来实现
	return &api.DeleteProjectModelsResponse{
		BatchOperationResponse: api.BatchOperationResponse{
			AllSuccess: true,
			Failures:   []*api.DeleteFailureItem{},
		},
	}, nil
}

// UpdateJobStatus 更新作业状态
// 更新模型相关作业的状态，如下载任务、训练任务等
// 参数:
//   - ctx: 上下文
//   - req: 更新作业状态请求，包含作业信息和新状态
//
// 返回:
//   - error: 更新失败时的错误信息
func (b *modelBusiness) UpdateJobStatus(ctx context.Context, req *api.UpdateJobStatusRequest) error {
	_ = ctx // TODO - 后续完善具体逻辑
	if req == nil {
		return errors.NewRPCErrorf(codes.InvalidArguments, "update job status request is nil")
	}

	if len(req.Jobs) == 0 {
		return errors.NewRPCErrorf(codes.InvalidArguments, "jobs list is empty")
	}

	// TODO: 实现作业状态更新逻辑
	// 这里需要根据实际的Repository接口来实现
	return nil
}
