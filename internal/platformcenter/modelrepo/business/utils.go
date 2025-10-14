// Package business 模型仓库业务逻辑层工具函数
// 包含模型业务逻辑的辅助函数和工具方法
package business

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	interapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	commonerrors "gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/retryhandler"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/domain"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/repo"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	"gorm.io/gorm"
)

// ============================================================================
// 模型版本创建权限检查工具函数
// ============================================================================

// CanCreateRevision 检查模型是否可以创建新版本
// 规则：
// 1. 用户级模型（私有模型）可以创建新版本
// 2. 共享模型不能创建新版本
// 3. 特例：unavailable的内置模型可以创建新版本
//
// 参数:
//   - modelEntity: 模型实体
//
// 返回:
//   - bool: true表示可以创建新版本，false表示不能创建
//   - error: 如果不能创建，返回相应的错误信息
func CanCreateRevision(modelEntity *domain.ModelEntity) (bool, error) {
	if modelEntity == nil {
		return false, commonerrors.NewRPCErrorf(
			codes.InvalidArguments,
			"model entity cannot be nil",
		)
	}

	// 用户级模型可以创建新版本
	if modelEntity.OwnerType == int32(types.OwnerTypeUser) {
		return true, nil
	}

	// 检查是否是unavailable的内置模型（特例）
	if modelEntity.Builtin && modelEntity.State == string(types.ModelStateUnavailable) {
		return true, nil
	}

	// 其他共享模型不能创建新版本
	return false, commonerrors.NewRPCErrorf(
		codes.ModelRepoRevisionShareNotAllowed,
		"shared models cannot create new revisions",
	)
}

// ============================================================================
// 模型名字唯一性错误处理工具函数
// ============================================================================

// HandleModelNameUniquenessError 处理模型名字唯一性约束错误
// 解析数据库唯一约束错误，返回友好的业务错误信息
//
// 支持的约束类型:
// - idx_models_platform_unique: 平台级模型名字唯一性
// - idx_models_organization_unique: 组织级模型名字唯一性
// - idx_models_project_unique: 项目级模型名字唯一性
// - idx_models_user_unique: 用户级模型名字唯一性
//
// 参数:
//   - err: 数据库返回的错误
//   - modelName: 模型名称
//
// 返回:
//   - error: 解析后的业务错误，如果不是唯一约束错误则返回nil
func HandleModelNameUniquenessError(err error, modelName string) error {
	if err == nil {
		return nil
	}

	errStr := strings.ToLower(err.Error())

	// 检查是否是唯一约束冲突
	switch {
	case strings.Contains(errStr, "idx_models_platform_unique"):
		return commonerrors.NewRPCErrorf(
			codes.ModelRepoModelNameAlreadyExists,
			"model name '%s' already exists in platform scope",
			modelName,
		)
	case strings.Contains(errStr, "idx_models_organization_unique"):
		return commonerrors.NewRPCErrorf(
			codes.ModelRepoModelNameAlreadyExists,
			"model name '%s' already exists in organization scope",
			modelName,
		)
	case strings.Contains(errStr, "idx_models_project_unique"):
		return commonerrors.NewRPCErrorf(
			codes.ModelRepoModelNameAlreadyExists,
			"model name '%s' already exists in project scope",
			modelName,
		)
	case strings.Contains(errStr, "idx_models_user_unique"):
		return commonerrors.NewRPCErrorf(
			codes.ModelRepoModelNameAlreadyExists,
			"model name '%s' already exists in user scope",
			modelName,
		)
	}

	// 如果不是唯一约束错误，返回nil让上层处理
	return nil
}

// ============================================================================
// 模型创建工具函数
// ============================================================================

// validateCreateModelRequest 验证创建模型请求参数
// 对创建模型请求进行基础的参数完整性验证
// 这是业务逻辑的第一道防线，确保后续处理不会因为空指针而失败
//
// 验证项目:
// - 请求对象不能为空
// - 模型信息不能为空
// - 版本信息不能为空
// - 模型信息的完整性验证
// - 版本信息的导入方式验证
//
// 参数:
//   - req: 创建模型请求对象
//
// 返回:
//   - error: 验证失败时的错误信息，验证通过时返回nil
func (b *modelBusiness) validateCreateModelRequest(req *api.CreateModelRequest) error {
	if req == nil {
		return commonerrors.NewRPCErrorf(codes.InvalidArguments, "create model request is nil")
	}
	if req.ModelInfo == nil {
		return commonerrors.NewRPCErrorf(codes.InvalidArguments, "model info is required")
	}
	if req.RevisionInfo == nil {
		return commonerrors.NewRPCErrorf(codes.InvalidArguments, "revision info is required")
	}

	// 验证创建模型请求的完整性
	if err := api.ValidateCreateModelRequest(req); err != nil {
		return commonerrors.NewRPCErrorf(codes.InvalidArguments, "create model request validation failed: %v", err)
	}

	return nil
}

// validateUpdateModelRequest 验证更新模型请求的完整性
// 验证更新请求中提供的字段是否符合业务规则
//
// 参数:
//   - req: 更新模型请求，包含要更新的字段
//   - existingEntity: 现有模型实体，用于获取模型类型等信息
//
// 返回:
//   - error: 验证失败时的错误信息，验证通过时返回nil
func (b *modelBusiness) validateUpdateModelRequest(
	req *api.UpdateModelRequest,
	existingEntity *domain.ModelEntity,
) error {
	if req == nil {
		return commonerrors.NewRPCErrorf(codes.InvalidArguments, "update model request is nil")
	}
	if req.ModelInfo == nil {
		return nil // 允许只更新部分字段，ModelInfo为nil时跳过验证
	}

	// 验证Usage字段（如果提供）
	if req.ModelInfo.Usage != "" {
		validUsages := []types.Usage{
			types.UsageTextGeneration,
			types.UsageCodeGeneration,
			types.UsageChat,
			types.UsageEmbedding,
			types.UsageRerank,
		}

		isValidUsage := false
		for _, validUsage := range validUsages {
			if req.ModelInfo.Usage == validUsage {
				isValidUsage = true
				break
			}
		}

		if !isValidUsage {
			return commonerrors.NewRPCErrorf(
				codes.InvalidArguments,
				"invalid usage: %s, must be one of: TEXT_GENERATION, CODE_GENERATION, CHAT, EMBEDDING, RERANK",
				req.ModelInfo.Usage,
			)
		}
	}

	// 验证Specs字段（如果提供）
	if req.ModelInfo.Specs != nil {
		// 使用现有模型的类型进行验证
		modelType := types.ModelType(existingEntity.Type)
		if err := api.ValidateModelSpecs(req.ModelInfo.Specs, modelType); err != nil {
			return commonerrors.NewRPCErrorf(codes.InvalidArguments, "specs validation failed: %v", err)
		}
	}

	// 验证模型名称唯一性（如果提供新名称且与现有名称不同）
	if req.ModelInfo.Name != "" && req.ModelInfo.Name != existingEntity.Name {
		if err := b.validateModelNameUniquenessInProject(context.Background(), existingEntity.ProjectID.String(), req.ModelInfo.Name); err != nil {
			return err
		}
	}

	return nil
}

// validateModelNameUniqueness 验证模型名称全局唯一性
// 检查指定的模型名称是否已经存在于系统中
//
// 参数:
//   - name: 要验证的模型名称
//
// 返回:
//   - error: 名称已存在时的错误信息，验证通过时返回nil
func (b *modelBusiness) validateModelNameUniqueness(name string) error {
	if name == "" {
		return commonerrors.NewRPCErrorf(codes.InvalidArguments, "model name cannot be empty")
	}

	// 查询是否存在同名的模型
	existingModel, err := b.modelRepo.GetModelByName(context.Background(), nil, name)
	if err != nil {
		// 如果是记录不存在的错误，说明名称可用
		if errors.Is(err, interapi.ErrNotFound) {
			return nil
		}
		// 其他数据库错误
		return commonerrors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"failed to check model name uniqueness: %v",
			err,
		)
	}

	// 如果找到了同名模型，返回错误
	if existingModel != nil {
		return commonerrors.NewRPCErrorf(
			codes.ModelRepoModelNameAlreadyExists,
			"model name '%s' already exists",
			name,
		)
	}

	return nil
}

// validateModelNameUniquenessInProject 验证模型名称在项目层面的唯一性
// 检查指定的模型名称是否已经在指定项目中存在
// 用于创建模型时的项目内唯一性检查
//
// 参数:
//   - ctx: 上下文，用于数据库查询
//   - projectID: 项目ID
//   - name: 要验证的模型名称
//
// 返回:
//   - error: 名称已存在时的错误信息，验证通过时返回nil
func (b *modelBusiness) validateModelNameUniquenessInProject(ctx context.Context, projectID string, name string) error {
	if name == "" {
		return commonerrors.NewRPCErrorf(codes.InvalidArguments, "model name cannot be empty")
	}

	if projectID == "" {
		return commonerrors.NewRPCErrorf(
			codes.InvalidArguments,
			"project_id is required for model name uniqueness check",
		)
	}

	// 查询是否存在同名的模型（在项目范围内）
	existingModel, err := b.modelRepo.GetModelByNameAndProject(ctx, nil, name, projectID)
	if err != nil {
		// 如果是记录不存在的错误，说明名称可用
		if errors.Is(err, interapi.ErrNotFound) {
			return nil
		}
		// 其他数据库错误
		return commonerrors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"failed to check model name uniqueness in project: %v",
			err,
		)
	}

	// 如果找到了同名模型，返回错误
	if existingModel != nil {
		return commonerrors.NewRPCErrorf(
			codes.ModelRepoModelNameAlreadyExists,
			"model name '%s' already exists in project",
			name,
		)
	}

	return nil
}

// validateRevisionNameUniqueness 验证版本名称在模型内的唯一性
// 检查指定的版本名称是否已经在指定模型中存在
// 这是一个通用工具函数，可以被 modelBusiness 和 modelRevisionBusiness 使用
//
// 参数:
//   - ctx: 上下文，用于数据库查询
//   - revisionRepo: 版本数据访问层接口
//   - db: 数据库连接
//   - modelID: 模型ID
//   - name: 要验证的版本名称
//
// 返回:
//   - error: 名称已存在时的错误信息，验证通过时返回nil
func validateRevisionNameUniqueness(
	ctx context.Context,
	revisionRepo repo.ModelRevisionRepo,
	db *gorm.DB,
	modelID types.UUID,
	name string,
) error {
	if name == "" {
		return commonerrors.NewRPCErrorf(codes.InvalidArguments, "revision name cannot be empty")
	}

	// 查询是否存在同名的版本
	existingRevision, err := revisionRepo.GetModelRevisionByNameAndModelID(ctx, db, &modelID, name)
	if err != nil {
		// 如果是记录不存在的错误，说明名称可用
		if errors.Is(err, interapi.ErrNotFound) {
			return nil
		}
		// 其他数据库错误
		return commonerrors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"failed to check revision name uniqueness: %v",
			err,
		)
	}

	// 如果找到了同名版本，返回错误
	if existingRevision != nil {
		return commonerrors.NewRPCErrorf(
			codes.ModelRepoRevisionNameAlreadyExists,
			"revision name '%s' already exists in model",
			name,
		)
	}

	return nil
}

// handleImportMethod 处理不同的模型导入方法
// 根据用户选择的导入方式，执行相应的处理逻辑
//
// 支持的导入方法:
// 1. Download: 从外部平台（HuggingFace、ModelScope等）下载模型
// 2. ManualUpload: 从本地路径手动复制模型文件到平台存储目录
// 3. SaveAs: 将现有模型另存为新版本
//
// 处理流程:
// - Download: 启动异步下载任务，更新下载状态
// - ManualUpload: 对接工单系统，发起工单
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
	case types.ImportMethodManualUpload:
		// ManualUpload: 对接工单系统，发起工单
		return b.handleManualUploadMethod(req)
	case types.ImportMethodSaveAs:
		// SaveAs: 验证本地文件路径，复制文件到平台管理目录
		return b.handleSaveAsMethod(req)
	default:
		// 不支持的导入方法
		return commonerrors.NewRPCErrorf(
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

// handleManualUploadMethod 处理手动复制导入方法
// ManualUpload: 对接工单系统，发起工单
// 参数:
//   - req: 创建模型请求，包含模型和版本信息
//
// 返回:
//   - error: 处理失败时的错误信息
func (b *modelBusiness) handleManualUploadMethod(req *api.CreateModelRequest) error {
	// 1. 验证请求参数
	if req == nil || req.RevisionInfo == nil {
		return commonerrors.NewRPCErrorf(
			codes.InvalidArguments,
			"request or revision info is nil",
		)
	}

	// 验证Manual upload时upload_estimated_size字段必须存在且格式正确
	if req.RevisionInfo.UploadEstimatedSize == nil {
		return commonerrors.NewRPCErrorf(
			codes.InvalidArguments,
			"upload_estimated_size is required for manual upload",
		)
	}

	if *req.RevisionInfo.UploadEstimatedSize <= 0 {
		return commonerrors.NewRPCErrorf(
			codes.InvalidArguments,
			"upload_estimated_size must be greater than 0, got: %d",
			*req.RevisionInfo.UploadEstimatedSize,
		)
	}

	// TODO: 实现手动复制方法的处理逻辑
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

// ============================================================================
// 数据处理工具函数
// ============================================================================

// processPagingParams 处理分页参数
// 复用common.types.NewPagingFromRequest逻辑，确保一致性
func (b *modelBusiness) processPagingParams(
	paging *common.PagingRequest,
) (pageNo, pageSize int32, sort, order string) {
	// 复用通用的分页处理逻辑
	pagingParams := types.NewPagingFromRequest(paging)

	return pagingParams.Page, pagingParams.PageSize, pagingParams.Sort, pagingParams.Order
}

// calculateTotalFileSize 计算文件列表的总大小
// 遍历JobFile数组，累加所有文件的大小
// 参数:
//   - files: JobFile数组，包含文件信息
//
// 返回:
//   - int64: 所有文件的总大小（字节）
// func (b *modelBusiness) calculateTotalFileSize(files []*api.JobFile) int64 {
// 	var totalSize int64
// 	for _, file := range files {
// 		if file != nil {
// 			totalSize += file.Size
// 		}
// 	}
// 	return totalSize
// }

// processMultiValueStrings 处理多值字符串参数
// 将可能包含逗号的字符串拆分成数组，并去除空白字符
// 参数:
//   - values: 字符串数组，每个字符串可能包含逗号分隔的多个值
//
// 返回:
//   - []string: 处理后的字符串数组
func (b *modelBusiness) processMultiValueStrings(values []string) []string {
	var result []string
	for _, value := range values {
		// 拆分可能包含逗号的字符串
		splitValues := strings.Split(value, ",")
		// 处理每个拆分后的值
		for _, sv := range splitValues {
			// 去除空白字符
			sv = strings.TrimSpace(sv)
			if sv != "" {
				result = append(result, sv)
			}
		}
	}
	return result
}

// calculateOwnerType 计算模型的拥有者类型
// 根据owner id、project id和organization id的值来确定拥有者类型
// 规则:
// - owner id、project id和organization id都有值时为OwnerTypeUser
// - 只有project id和organization id有值时为OwnerTypeProject
// - 只有organization id有值时为OwnerTypeOrganization
// - 所有都为空时为OwnerTypePlatform
//
// 注意：此函数只用于从数据库实体转换到API模型时的ownertype计算
// 对于分享模型，ownertype已经在数据库中正确设置，不应该被重新计算
func (b *modelBusiness) calculateOwnerType(apiModel *api.Model) {
	// 如果ownertype已经设置，说明是从数据库查询出来的，不需要重新计算
	// 这避免了覆盖分享模型时正确设置的ownertype
	if apiModel.OwnerType != 0 {
		return
	}

	hasOwnerID := apiModel.OwnerID != nil && *apiModel.OwnerID != 0
	hasProjectID := apiModel.ProjectID != nil && *apiModel.ProjectID != ""
	hasOrganizationID := apiModel.OrganizationID != nil && *apiModel.OrganizationID != ""

	if hasOwnerID && hasProjectID && hasOrganizationID {
		apiModel.OwnerType = types.OwnerTypeUser
	} else if hasProjectID && hasOrganizationID {
		apiModel.OwnerType = types.OwnerTypeProject
	} else if hasOrganizationID {
		apiModel.OwnerType = types.OwnerTypeOrganization
	} else {
		apiModel.OwnerType = types.OwnerTypePlatform
	}
}

// ============================================================================
// 模型信息补全函数
// ============================================================================

// enrichModelWithAdditionalInfo 补全模型的附加信息
// 根据模型实体中的ID字段，查询并补全对应的名称字段
// 容错性 : 每个方法都有空值检查，避免不必要的gRPC调用
// 阻断性 : 单个字段补全失败会阻断整个流程并返回错误
// 参数:
//   - ctx: 上下文
//   - apiModel: API模型对象
//
// 返回:
//   - error: 处理失败时的错误信息
func (b *modelBusiness) enrichModelWithAdditionalInfo(
	ctx context.Context,
	apiModel *api.Model,
) error {
	// 使用批量接口处理单个模型
	return b.batchEnrichModelsWithAdditionalInfo(ctx, []*api.Model{apiModel})
}

// batchEnrichModelsWithAdditionalInfo 批量补充模型的额外信息，避免N+1查询问题
// 通过批量预加载所有需要的额外信息，然后一次性填充到所有模型中
// 参数:
//   - ctx: 上下文
//   - apiModels: 已包含基本信息的API模型对象列表
//
// 返回:
//   - error: 处理失败时的错误信息
//

func (b *modelBusiness) batchEnrichModelsWithAdditionalInfo(
	ctx context.Context,
	apiModels []*api.Model,
) error {
	if len(apiModels) == 0 {
		return nil
	}

	// 1. 使用批量名称补全函数补全CreatorName、OwnerName、OrganizationName、ProjectName
	err := b.batchEnrichNamesWithExternalAPIs(ctx, apiModels)
	if err != nil {
		return fmt.Errorf("failed to enrich names: %w", err)
	}

	// 2. 计算所有模型的OwnerType（仅对OwnerType为0的模型进行计算）
	for _, model := range apiModels {
		// 只有当OwnerType为0时（即未设置时）才进行计算
		// 对于从数据库查询出来的模型，OwnerType已经在数据库中正确设置，不应该被重新计算
		if model.OwnerType == 0 {
			b.calculateOwnerType(model)
		}
	}

	return nil
}

// batchEnrichNamesWithExternalAPIs 批量补全用户、组织、项目名称
// 通过调用外部服务的批量接口来优化性能，避免N+1查询问题
//
// 参数:
//   - ctx: 上下文
//   - apiModels: 需要补全名称的模型列表
//
// 返回:
//   - error: 补全过程中的错误
//
//nolint:gocyclo // 批量处理逻辑复杂度较高，但为了性能优化是必要的
func (b *modelBusiness) batchEnrichNamesWithExternalAPIs(
	ctx context.Context,
	apiModels []*api.Model,
) error {
	if len(apiModels) == 0 {
		return nil
	}

	// 1. 收集所有需要查询的ID
	creatorIDs := make(map[int64]bool)
	ownerIDs := make(map[int64]bool)
	orgIDs := make(map[string]bool)
	projectIDs := make(map[string]bool)

	for _, model := range apiModels {
		if model.CreatorID != 0 {
			creatorIDs[model.CreatorID] = true
		}
		if model.OwnerID != nil && *model.OwnerID != 0 {
			ownerIDs[*model.OwnerID] = true
		}
		if model.OrganizationID != nil && *model.OrganizationID != "" {
			orgIDs[*model.OrganizationID] = true
		}
		if model.ProjectID != nil && *model.ProjectID != "" {
			projectIDs[*model.ProjectID] = true
		}
	}

	// 2. 批量查询用户名称
	userNames, err := b.batchGetUserNames(ctx, creatorIDs, ownerIDs)
	if err != nil {
		return fmt.Errorf("failed to batch get user names: %w", err)
	}

	// 3. 批量查询组织和项目名称
	orgNames, projectNames, err := b.batchGetOrgUnitNames(ctx, orgIDs, projectIDs)
	if err != nil {
		return fmt.Errorf("failed to batch get org unit names: %w", err)
	}

	// 4. 批量填充所有模型的名称信息
	for _, model := range apiModels {
		// 填充创建者名称
		if model.CreatorID != 0 {
			if name, exists := userNames[model.CreatorID]; exists {
				model.CreatorName = name
			}
		}

		// 填充拥有者名称
		// 只有私人模型才设置拥有者名称
		if model.OwnerType == types.OwnerTypeUser && model.OwnerID != nil && *model.OwnerID != 0 {
			if name, exists := userNames[*model.OwnerID]; exists {
				model.OwnerName = name
			}
		}

		// 填充组织名称
		if model.OrganizationID != nil && *model.OrganizationID != "" {
			if name, exists := orgNames[*model.OrganizationID]; exists {
				model.OrganizationName = name
			}
		}
		// 平台级模型不设置组织名称，保持为空

		// 填充项目名称
		if model.ProjectID != nil && *model.ProjectID != "" {
			if name, exists := projectNames[*model.ProjectID]; exists {
				model.ProjectName = name
			}
		}
		// 平台级模型不设置项目名称，保持为空
	}

	return nil
}

// ============================================================================
// 外部服务集成函数
// ============================================================================

// batchGetUserNames 批量获取用户名称
// 通过AuthManager的批量接口获取用户名称，如果没有批量接口则逐个调用
//
//nolint:unparam // TODO实现中暂时总是返回nil
func (b *modelBusiness) batchGetUserNames(
	ctx context.Context,
	creatorIDs, ownerIDs map[int64]bool,
) (map[int64]string, error) {
	_ = ctx // 标记未使用的参数

	// 合并所有用户ID
	allUserIDs := make(map[int64]bool)
	for id := range creatorIDs {
		allUserIDs[id] = true
	}
	for id := range ownerIDs {
		allUserIDs[id] = true
	}

	if len(allUserIDs) == 0 {
		return make(map[int64]string), nil
	}

	// TODO: 未来调用AuthManager的批量接口
	// 如果AuthManager提供了BatchGetUsers或GetNamesByUserIds接口，使用批量查询

	// 临时实现：批量接口未实现，使用模拟数据
	userNames := make(map[int64]string)
	for id := range allUserIDs {
		userNames[id] = fmt.Sprintf("User-%d", id)
	}

	return userNames, nil
}

// batchGetOrgUnitNames 批量获取组织和项目名称
// 通过ProjectManager的GetOrgUnitsWithIDs接口批量获取组织和项目名称
//
// 参数:
//   - ctx: 上下文
//   - orgIDs: 组织ID集合
//   - projectIDs: 项目ID集合
//
// 返回:
//   - map[string]string: 组织ID到组织名称的映射
//   - map[string]string: 项目ID到项目名称的映射
//   - error: 批量查询过程中的错误
//
//nolint:unparam // TODO: 未来调用外部接口会返回有意义的error
func (b *modelBusiness) batchGetOrgUnitNames(
	ctx context.Context,
	orgIDs, projectIDs map[string]bool,
) (orgNames map[string]string, projectNames map[string]string, err error) {
	_ = ctx // 标记未使用的参数

	orgNames = make(map[string]string)
	projectNames = make(map[string]string)

	if len(orgIDs) == 0 && len(projectIDs) == 0 {
		return orgNames, projectNames, nil
	}

	// TODO: 调用ProjectManager的GetOrgUnitsWithIDs接口
	// 根据project.go中的GetOrgUnitsWithIDs函数，可以批量查询组织和项目信息
	// 示例代码:
	// import "gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/internalapi"
	// import "gitlab.bjuci.io/platform-be/internal/common/types"
	//
	// var orgUnits []*internalapi.OrgUnit
	// for orgID := range orgIDs {
	//     uuid, err := types.ParseUUID(orgID)
	//     if err != nil {
	//         continue
	//     }
	//     orgUnits = append(orgUnits, &internalapi.OrgUnit{
	//         Type: "organization",
	//         ID:   uuid,
	//     })
	// }
	// for projectID := range projectIDs {
	//     uuid, err := types.ParseUUID(projectID)
	//     if err != nil {
	//         continue
	//     }
	//     orgUnits = append(orgUnits, &internalapi.OrgUnit{
	//         Type: "project",
	//         ID:   uuid,
	//     })
	// }
	//
	// orgUnitMap, badIDs, err := internalapi.GetOrgUnitsWithIDs(b.db, orgUnits, false)
	// if err != nil {
	//     return nil, nil, err
	// }
	//
	// for id, orgUnit := range orgUnitMap {
	//     if orgUnit.Type == "organization" {
	//         orgNames[id] = orgUnit.Name
	//     } else if orgUnit.Type == "project" {
	//         projectNames[id] = orgUnit.Name
	//     }
	// }

	// 临时实现：使用模拟数据
	for id := range orgIDs {
		orgNames[id] = fmt.Sprintf("Org-%s", id[:8])
	}
	for id := range projectIDs {
		projectNames[id] = fmt.Sprintf("Project-%s", id[:8])
	}

	return orgNames, projectNames, nil
}

// ============================================================================
// 文件存储路径拼写函数
// ============================================================================

// BuildModelMountPath 构建模型逻辑挂载路径
// 根据不同的共享级别生成对应的路径格式
// 路径格式: <mount_point>/model_targets/0/organization_id/project_id/user_id/target_model_id/target_version_id
func BuildModelMountPath(
	organizationID, projectID *types.UUID,
	userID *int64,
	targetModelID, targetVersionID types.UUID,
) (string, error) {
	mountPoint := types.ModelStorageMountPoint
	modelTargets := types.ModelTargetsDir // 区分于model soource的"models"
	clusterID := types.DefaultClusterID   // 未来可能会有多个cluster，路径中预留cluster id以备扩展

	var pathComponents []string
	pathComponents = append(pathComponents, mountPoint, modelTargets)

	// 根据参数判断共享级别并设置路径组件
	if organizationID == nil && projectID == nil && userID == nil {
		// 平台级共享模型：organization_id、project_id和user_id都为空
		// 不添加任何额外组件
		_ = clusterID // 增加有意的空操作，避免lint empty-block error
	} else if organizationID != nil && projectID == nil && userID == nil {
		// 组织级共享模型：organization_id是共享组织的uuid，project_id、user_id为空
		pathComponents = append(pathComponents, clusterID, organizationID.String())
	} else if organizationID != nil && projectID != nil && userID == nil {
		// 项目级共享模型：organization_id和project_id是共享项目所在的组织和项目uuid，user_id为空
		pathComponents = append(pathComponents, clusterID, organizationID.String(), projectID.String())
	} else if organizationID != nil && projectID != nil && userID != nil {
		// 私人模型：organization_id、project_id和user_id是owner所在的组织、项目uuid和个人id
		pathComponents = append(pathComponents, clusterID, organizationID.String(), projectID.String(), fmt.Sprintf("%d", *userID))
	} else {
		// 其他情况，参数组合无效
		return "", fmt.Errorf("invalid parameter combination for model mount path")
	}

	// 添加目标模型ID和版本ID
	pathComponents = append(pathComponents, targetModelID.String(), targetVersionID.String())

	// 使用strings.Join避免空字符串导致的连续斜杠
	return "/" + strings.Join(pathComponents, "/"), nil
}

// BuildPlatformModelMountPath 构建平台级共享模型挂载路径
func BuildPlatformModelMountPath(targetModelID, targetVersionID types.UUID) (string, error) {
	return BuildModelMountPath(nil, nil, nil, targetModelID, targetVersionID)
}

// BuildOrganizationModelMountPath 构建组织级共享模型挂载路径
func BuildOrganizationModelMountPath(organizationID, targetModelID, targetVersionID types.UUID) (string, error) {
	return BuildModelMountPath(&organizationID, nil, nil, targetModelID, targetVersionID)
}

// BuildProjectModelMountPath 构建项目级共享模型挂载路径
func BuildProjectModelMountPath(organizationID, projectID, targetModelID, targetVersionID types.UUID) (string, error) {
	return BuildModelMountPath(&organizationID, &projectID, nil, targetModelID, targetVersionID)
}

// BuildPrivateModelMountPath 构建私人模型挂载路径
func BuildPrivateModelMountPath(
	organizationID, projectID, targetModelID, targetVersionID types.UUID,
	userID int64,
) (string, error) {
	return BuildModelMountPath(&organizationID, &projectID, &userID, targetModelID, targetVersionID)
}

// BuildDownloadModelStoragePath 构建下载方式的模型文件存储路径
// 参数:
//   - sourceModelID: 源模型标识（包含组织和模型信息， 格式xx/xx）
//   - sourceVersion: 源版本标识
//
// 返回: /data/models/sourceModelID/sourceVersion
func BuildDownloadModelStoragePath(sourceModelID, sourceVersion string) string {
	mountPoint := types.ModelStorageMountPoint
	objectRoot := types.ModelSourcesDir
	return fmt.Sprintf("/%s/%s/%s/%s", mountPoint, objectRoot, sourceModelID, sourceVersion)
}

// BuildUploadModelStoragePath 构建大文件上传和另存为的模型文件存储路径
// 参数:
//   - objectUUID: 模型版本源ID（由系统生成的UUID）
//
// 返回: /data/models/objectUUID
func BuildUploadModelStoragePath(objectUUID types.UUID) string {
	mountPoint := types.ModelStorageMountPoint
	objectRoot := types.ModelSourcesDir
	return fmt.Sprintf("/%s/%s/%s", mountPoint, objectRoot, objectUUID.String())
}

// ============================================================================
// 作业状态管理函数
// ============================================================================

// UpdateJobStatus 更新作业状态
// 更新模型相关作业的状态，如下载任务、训练任务等
// 参数:
//   - ctx: 上下文
//   - req: 更新作业状态请求，包含作业信息和新状态
//
// 返回:
//   - error: 更新失败时的错误信息
func (b *modelBusiness) UpdateJobStatus(ctx context.Context, req *api.UpdateJobStatusRequest) error {
	if req == nil {
		return commonerrors.NewRPCErrorf(codes.InvalidArguments, "update job status request is nil")
	}

	if len(req.Jobs) == 0 {
		return commonerrors.NewRPCErrorf(codes.InvalidArguments, "jobs list is empty")
	}

	// 验证每个作业信息
	for i, job := range req.Jobs {
		if job == nil {
			return commonerrors.NewRPCErrorf(
				codes.InvalidArguments,
				"job at index %d is nil",
				i,
			)
		}
		if job.SourceID == "" {
			return commonerrors.NewRPCErrorf(
				codes.InvalidArguments,
				"source id at index %d is empty",
				i,
			)
		}
	}

	// 处理作业状态更新
	for _, job := range req.Jobs {
		// 验证作业的TotalSize和Files字段
		if job.Files != nil {
			filesBytes, err := json.Marshal(job.Files)
			if err != nil {
				return commonerrors.NewRPCErrorf(
					codes.InvalidArguments,
					"failed to marshal job files: %v",
					err,
				)
			}

			// 验证Files字段格式
			if err := domain.ValidateFiles(filesBytes); err != nil {
				if domain.IsValidationError(err) {
					return commonerrors.NewRPCErrorf(
						codes.InvalidArguments,
						"job files validation failed: %v",
						err,
					)
				}
				return commonerrors.NewRPCErrorf(
					codes.ModelRepoFailOnDBOperations,
					"job files validation error: %v",
					err,
				)
			}
		}

		// 验证TotalSize字段
		if err := domain.ValidateTotalSize(job.TotalSize); err != nil {
			if domain.IsValidationError(err) {
				return commonerrors.NewRPCErrorf(
					codes.InvalidArguments,
					"job total size validation failed: %v",
					err,
				)
			}
			return commonerrors.NewRPCErrorf(
				codes.ModelRepoFailOnDBOperations,
				"job total size validation error: %v",
				err,
			)
		}

		// TODO: 根据SourceID确定作业类型并处理
		// 目前简化处理，直接更新状态
		if err := b.updateJobStatusInternal(ctx, job); err != nil {
			return commonerrors.NewRPCErrorf(
				codes.ModelRepoFailOnDBOperations,
				"failed to update job %s: %v",
				job.SourceID,
				err,
			)
		}
	}

	return nil
}

// updateJobStatusInternal 内部作业状态更新方法
//
//nolint:unparam // TODO实现中暂时总是返回nil
func (b *modelBusiness) updateJobStatusInternal(ctx context.Context, job *api.JobStatus) error {
	_ = ctx
	// TODO: 根据SourceID确定具体的作业类型并调用相应的处理方法
	// 目前简化处理，仅记录日志
	trace.GetLogger(ctx).Infof("Updating job %s to status %s", job.SourceID, job.Status)

	// 当作业完成时，记录文件信息
	if job.Status == "SUCCESS" && job.Files != nil && len(job.Files) > 0 {
		trace.GetLogger(ctx).Infof("Job %s completed with %d files, total size: %d bytes",
			job.SourceID, len(job.Files), job.TotalSize)
		// TODO: 根据SourceID更新对应的ModelRevisionSource实体的Files和TotalSize字段
		// 这里需要调用Repository层来更新数据库记录
	}

	return nil
}

// ============================================================================
// 上下文工具函数
// ============================================================================

// getUserInfoFromContext 从上下文中获取用户信息
// 返回包含用户ID等信息的map
func getUserInfoFromContext(ctx context.Context) map[string]string {
	// 从上下文中获取Header信息
	header, ok := types.HeaderFromContext(ctx)
	if !ok || header == nil {
		return map[string]string{}
	}

	// 从Header中提取用户信息
	if header.User == nil {
		return map[string]string{}
	}

	userInfo := map[string]string{
		"id":       fmt.Sprintf("%d", header.User.Id),
		"username": header.User.Username,
	}

	// 添加管理模式信息
	if header.Context != nil {
		userInfo["inManagementMode"] = fmt.Sprintf("%t", header.Context.InManagementMode)
	} else {
		userInfo["inManagementMode"] = "false"
	}

	return userInfo
}

// getCurrentOrgIDFromContext 从上下文中获取当前组织ID
func getCurrentOrgIDFromContext(ctx context.Context) string {
	// 从上下文中获取Header信息
	header, ok := types.HeaderFromContext(ctx)
	if !ok || header == nil || header.Context == nil {
		return ""
	}

	return header.Context.OrganizationId
}

// getCurrentProjectIDFromContext 从上下文中获取当前项目ID
func getCurrentProjectIDFromContext(ctx context.Context) string {
	// 从上下文中获取Header信息
	header, ok := types.HeaderFromContext(ctx)
	if !ok || header == nil || header.Context == nil {
		return ""
	}

	return header.Context.ProjectId
}

// ============================================================================
// 其他工具函数
// ============================================================================

// // fakeValidationPlaceholder 占位函数，用于验证enrichment输入参数
// // 返回业务格式错误以避免函数总是返回nil的警告
// // TODO: 当第三方服务集成完成后，可以移除此占位函数
// func (b *modelBusiness) fakeValidationPlaceholder(input interface{}) error {
// 	if input == nil {
// 		return commonerrors.NewRPCErrorf(codes.InvalidArguments, "enrichment input cannot be nil")
// 	}
// 	return nil
// }

// getModelUnitSeparateLists 将模型单元按类型分组
// 参考getSeparateLists函数的实现
func (b *modelBusiness) getModelUnitSeparateLists(
	modelUnits []*api.ModelUnit,
) (models []types.UUID, revisions []types.UUID) {
	models = make([]types.UUID, 0, len(modelUnits))
	revisions = make([]types.UUID, 0, len(modelUnits))

	for _, unit := range modelUnits {
		switch unit.Type {
		case "model":
			models = append(models, unit.ID)
		case "revision":
			revisions = append(revisions, unit.ID)
		}
	}
	return models, revisions
}

// getModelUnitLackedIDs 获取源ID中不存在于结果列表的ID
// 参考getLackedIds函数的实现
func (b *modelBusiness) getModelUnitLackedIDs(
	sourceIDs []types.UUID,
	resultMap map[string]*api.ModelUnitInfo,
) []types.UUID {
	lackedIDs := make([]types.UUID, 0, len(sourceIDs))
	for _, id := range sourceIDs {
		if _, exists := resultMap[id.String()]; !exists {
			lackedIDs = append(lackedIDs, id)
		}
	}
	return lackedIDs
}

// ============================================================================
// 模型版本工具函数
// ============================================================================

// unmountModelWithRetry 调用unmount model同步函数，带重试逻辑
// 用于卸载已挂载的模型文件，支持重试机制以提高成功率
// 对于500错误不进行重试，因为这通常表示服务器端问题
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

		// 使用 retryhandler.IsRecoverable 检查错误是否可恢复
		// 对于500错误，将其包装为不可恢复的错误
		if isInternalServerError(unmountErr) {
			return retryhandler.Unrecoverable(unmountErr) // 500错误标记为不可恢复
		}

		// 检查错误是否可恢复
		if !retryhandler.IsRecoverable(unmountErr) {
			return unmountErr // 不可恢复的错误直接返回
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

// ============================================================================
// 权限检查工具函数
// ============================================================================

// CheckModelPermissionInternal 内部权限检查函数
// 复用 service 层的 checkModelPermission 逻辑，但保持在 business 层内部
// 参数:
//   - userID: 用户ID
//   - orgUUID: 组织UUID
//   - projectUUID: 项目UUID
//   - permission: 权限类型
//
// 返回:
//   - error: 权限检查失败时的错误信息
//
//nolint:gocritic // TODO: 临时禁用权限检查，等GetOrgUnitsUserHasPermission实现后再恢复
func CheckModelPermissionInternal(userID int64, orgUUID types.UUID, projectUUID types.UUID, permission string) error {
	_ = userID
	_ = orgUUID
	_ = projectUUID
	_ = permission
	return nil
	// // 验证参数：orgUUID 和 projectUUID 不能同时为空
	// if orgUUID.IsEmpty() && projectUUID.IsEmpty() {
	// 	return commonerrors.NewRPCErrorf(codes.InvalidArguments, "orgUUID and projectUUID cannot both be empty")
	// }

	// // 获取用户有指定权限的所有组织和项目
	// allowedOrgUnits, err := internalapi.GetOrgUnitsUserHasPermission(userID, permission, false)
	// if err != nil {
	// 	return commonerrors.NewRPCErrorf(codes.PermissionDenied, "failed to check permissions: %v", err)
	// }

	// // 验证当前组织和项目是否在允许的列表中，必须同时通过组织和项目权限检查
	// var hasOrgPermission, hasProjectPermission bool
	// for _, orgUnit := range allowedOrgUnits {
	// 	// 检查组织级权限（如果提供了 orgUUID）
	// 	if !orgUUID.IsEmpty() && orgUnit.Type == types.OrgUnitTypeOrganization && orgUnit.ID == orgUUID {
	// 		hasOrgPermission = true
	// 	}
	// 	// 检查项目级权限（如果提供了 projectUUID）
	// 	if !projectUUID.IsEmpty() && orgUnit.Type == types.OrgUnitTypeProject && orgUnit.ID == projectUUID {
	// 		hasProjectPermission = true
	// 	}
	// }

	// // 必须同时有组织权限和项目权限才能通过验证
	// if hasOrgPermission && hasProjectPermission {
	// 	return nil
	// }

	// return commonerrors.NewRPCErrorf(codes.PermissionDenied,
	// 	"insufficient permission to perform this operation in the specified organization/project")
}

// CheckModelBelongsTo 检查模型是否属于当前用户
// 验证模型的组织/项目ID是否与当前用户所属的组织/项目一致
// 参数:
//   - modelEntity: 模型实体
//   - currentOrgUUID: 当前用户所属的组织UUID
//   - currentProjectUUID: 当前用户所属的项目UUID
//
// 返回:
//   - error: 归属检查失败时的错误信息
func CheckModelBelongsTo(
	modelEntity *domain.ModelEntity,
	currentOrgUUID, currentProjectUUID types.UUID,
) error {
	// 检查组织归属
	if modelEntity.OrganizationID != nil {
		if !currentOrgUUID.IsEmpty() && *modelEntity.OrganizationID != currentOrgUUID {
			return commonerrors.NewRPCErrorf(
				codes.PermissionDenied,
				"model does not belong to your organization",
			)
		}
	}

	// 检查项目归属
	if modelEntity.ProjectID != nil {
		if !currentProjectUUID.IsEmpty() && *modelEntity.ProjectID != currentProjectUUID {
			return commonerrors.NewRPCErrorf(
				codes.PermissionDenied,
				"model does not belong to your project",
			)
		}
	}

	return nil
}
