// Package business 模型仓库业务逻辑层工具函数
// 包含模型业务逻辑的辅助函数和工具方法
package business

import (
	"context"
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
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/internalapi"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/constants"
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
// 3. 特例：内置模型在 CREATED 或 UNAVAILABLE 状态时可以创建新版本
//   - CREATED: 模型刚创建，还没有版本，允许创建第一个版本
//   - UNAVAILABLE: 模型不可用，允许创建新版本来恢复可用性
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

	// 检查是否是内置模型且状态为 CREATED 或 UNAVAILABLE（特例）
	// CREATED: 内置模型初始状态，还没有版本，允许创建第一个版本
	// UNAVAILABLE: 模型不可用，允许创建新版本来恢复可用性
	if modelEntity.Builtin {
		if modelEntity.State == string(types.ModelStateCreated) ||
			modelEntity.State == string(types.ModelStateUnavailable) {
			return true, nil
		}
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
// 工单标题生成工具函数
// ============================================================================

// nowForTicket 是一个可注入的时间函数，默认使用 time.Now。
// 主要用于单元测试时控制生成的日期。
var nowForTicket = time.Now

// GenerateModelImportTicketTitle 生成标准化的模型导入工单标题
// 格式: 模型导入工单-{模型名称}-{版本名称}-{日期}
// 日期使用当前日期，格式为 YYYYMMDD
// 例如: 模型导入工单-testmodel-v1-20251124
func GenerateModelImportTicketTitle(modelName, revisionName string) string {
	dateStr := nowForTicket().Format("20060102")
	return fmt.Sprintf("模型导入工单-%s-%s-%s", modelName, revisionName, dateStr)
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
//

func (b *modelBusiness) validateUpdateModelRequest(
	ctx context.Context,
	req *api.UpdateModelRequest,
	existingEntity *domain.ModelEntity,
) error {
	if req == nil {
		return commonerrors.NewRPCErrorf(codes.InvalidArguments, "update model request is nil")
	}
	if req.ModelInfo == nil {
		return nil // 允许只更新部分字段，ModelInfo为nil时跳过验证
	}

	if err := b.validateUpdateModelUsages(req, existingEntity); err != nil {
		return err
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
	// 注意：对于平台级、组织级模型，ProjectID 可能为 nil，需要根据模型级别进行不同的处理
	if req.ModelInfo.Name != "" && req.ModelInfo.Name != existingEntity.Name {
		if err := b.validateUpdateModelNameUniqueness(ctx, req.ModelInfo.Name, existingEntity); err != nil {
			return err
		}
	}

	return nil
}

func (b *modelBusiness) validateUpdateModelUsages(
	req *api.UpdateModelRequest,
	existingEntity *domain.ModelEntity,
) error {
	// 验证 Usages（如果提供）；临时允许老 usage 取值（仅校验放行，不做映射/改写）
	// 说明：更新接口的 repeated 字段需要靠 handler 的 nil/空切片策略区分“未传”与“清空”。
	if req.ModelInfo.Usages == nil {
		return nil
	}

	// Normalize first so mapper can do pure transport.
	req.ModelInfo.Usages = api.NormalizeUsages(req.ModelInfo.Usages)

	category := types.ModelCategory(existingEntity.Category)
	modelType := types.ModelType(existingEntity.Type)
	for _, u := range req.ModelInfo.Usages {
		if u == "" || u == types.UsageUnspecified {
			continue
		}
		if api.IsLegacyUsageValue(u) {
			continue
		}
		if err := types.ValidateModelTaxonomy(category, modelType, &u); err != nil {
			return commonerrors.NewRPCErrorf(codes.InvalidArguments, "invalid taxonomy: %v", err)
		}
	}
	return nil
}

func (b *modelBusiness) validateUpdateModelNameUniqueness(
	ctx context.Context,
	newName string,
	existingEntity *domain.ModelEntity,
) error {
	trace.GetLogger(ctx).
		Infof("validateUpdateModelRequest: checking name uniqueness - modelID=%s, ownerType=%d, projectID=%v, orgID=%v",
			existingEntity.ID.String(),
			existingEntity.OwnerType, existingEntity.ProjectID != nil, existingEntity.OrganizationID != nil)

	// 根据模型的 ownerType 决定如何检查名称唯一性
	ownerType := types.OwnerType(existingEntity.OwnerType)
	switch ownerType {
	case types.OwnerTypePlatform:
		// 平台级模型：名称唯一性由数据库约束保证（idx_models_platform_unique）
		// 更新时不需要额外检查，数据库约束会自动处理
		trace.GetLogger(ctx).
			Infof("validateUpdateModelRequest: platform model, skipping name uniqueness check (database constraint will handle it)")

	case types.OwnerTypeOrganization:
		// 组织级模型：名称唯一性由数据库约束保证（idx_models_organization_unique）
		// 更新时不需要额外检查，数据库约束会自动处理
		trace.GetLogger(ctx).
			Infof("validateUpdateModelRequest: organization model, skipping name uniqueness check (database constraint will handle it)")

	case types.OwnerTypeProject:
		// 项目级模型：需要检查项目内的名称唯一性
		if existingEntity.ProjectID == nil {
			trace.GetLogger(ctx).
				Errorf("validateUpdateModelRequest: project model has nil ProjectID - modelID=%s", existingEntity.ID.String())
			return commonerrors.NewRPCErrorf(
				codes.InvalidArguments,
				"project model must have project ID",
			)
		}
		if err := b.validateModelNameUniquenessInProject(ctx, existingEntity.ProjectID.String(), newName); err != nil {
			trace.GetLogger(ctx).
				Errorf("validateUpdateModelRequest: name uniqueness check failed - modelID=%s, error=%v", existingEntity.ID.String(), err)
			return err
		}

	case types.OwnerTypeUser:
		// 用户级模型：名称唯一性由数据库约束保证（idx_models_user_unique）
		// 更新时不需要额外检查，数据库约束会自动处理
		trace.GetLogger(ctx).
			Infof("validateUpdateModelRequest: user model, skipping name uniqueness check (database constraint will handle it)")

	default:
		trace.GetLogger(ctx).
			Warnf("validateUpdateModelRequest: unknown owner type - modelID=%s, ownerType=%d", existingEntity.ID.String(), existingEntity.OwnerType)

		// 对于未知类型，跳过名称唯一性检查，让数据库约束处理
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
		if errors.Is(err, domain.ErrEntityNotFound) {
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
		if errors.Is(err, domain.ErrEntityNotFound) {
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

// ============================================================================
// 数据处理工具函数
// ============================================================================

// processPagingParams 处理分页参数
// 当 paging 为 nil 或 pageSize 为 -1 时，返回 pageSize=-1 表示返回全部数据
// 复用common.types.NewPagingFromRequest逻辑，确保一致性
func (b *modelBusiness) processPagingParams(
	paging *common.PagingRequest,
) (pageNo, pageSize int32, sort, order string) {
	// 如果 paging 为 nil 或 pageSize 为 -1，表示返回全部数据
	if paging == nil || paging.PageSize == -1 {
		apiSort, defaultOrder := b.extractSortAndOrder(paging)
		return 1, -1, string(apiSort), defaultOrder
	}

	// 复用通用的分页处理逻辑
	pagingParams := types.NewPagingFromRequest(paging)
	apiSort := b.validateSortKey(pagingParams.Sort)

	return pagingParams.Page, pagingParams.PageSize, string(apiSort), pagingParams.Order
}

// extractSortAndOrder 从分页请求中提取排序字段和顺序
// 如果 paging 为 nil 或字段为空，返回默认值
func (b *modelBusiness) extractSortAndOrder(paging *common.PagingRequest) (types.APISortKey, string) {
	apiSort := types.DefaultAPISortKey
	defaultOrder := types.SortOrderDesc

	if paging == nil {
		return apiSort, defaultOrder
	}

	// 处理排序字段
	if paging.Sort != "" {
		apiSort = b.validateSortKey(paging.Sort)
	}

	// 处理排序顺序
	if paging.Order != "" {
		defaultOrder = paging.Order
	}

	return apiSort, defaultOrder
}

// validateSortKey 验证排序字段是否在白名单中
// 如果不在白名单中或为空，返回默认排序字段
func (b *modelBusiness) validateSortKey(sortKey string) types.APISortKey {
	if sortKey == "" {
		return types.DefaultAPISortKey
	}

	validSorts := map[types.APISortKey]bool{
		types.APISortKeyCreatedAt: true,
		types.APISortKeyUpdatedAt: true,
	}

	candidate := types.APISortKey(sortKey)
	if !validSorts[candidate] {
		return types.DefaultAPISortKey
	}

	return candidate
}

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

// batchEnrichModelListItemsWithAdditionalInfo 批量补充轻量列表：creator / owner 用户名 + org/project 名称。
// 与 batchEnrichNamesWithExternalAPIs 一致：仅 OwnerType 为 User 且 owner_id 有效时填充 OwnerName。
// 仅在存在非空 organization_id / project_id 时调用 BatchGetOrgUnitNames。
//
//nolint:gocyclo // 收集 ID 与回填名称分两阶段，分支多为显式边界判断。
func (b *modelBusiness) batchEnrichModelListItemsWithAdditionalInfo(
	ctx context.Context,
	items []*api.ModelListItem,
) error {
	if len(items) == 0 {
		return nil
	}

	creatorIDs := make(map[int64]bool)
	ownerIDs := make(map[int64]bool)
	orgIDs := make(map[string]bool)
	projectIDs := make(map[string]bool)
	for _, item := range items {
		if item.CreatorID != 0 {
			creatorIDs[item.CreatorID] = true
		}
		if item.OwnerType == types.OwnerTypeUser && item.OwnerID != nil && *item.OwnerID != 0 {
			ownerIDs[*item.OwnerID] = true
		}
		if item.OrganizationID != nil && *item.OrganizationID != "" {
			orgIDs[*item.OrganizationID] = true
		}
		if item.ProjectID != nil && *item.ProjectID != "" {
			projectIDs[*item.ProjectID] = true
		}
	}

	userNames, err := b.batchGetUserNames(ctx, creatorIDs, ownerIDs)
	if err != nil {
		return fmt.Errorf("failed to batch get user names for list items: %w", err)
	}

	var orgNames, projectNames map[string]string
	if len(orgIDs) > 0 || len(projectIDs) > 0 {
		orgNames, projectNames, err = b.batchGetOrgUnitNames(ctx, orgIDs, projectIDs)
		if err != nil {
			return fmt.Errorf("failed to batch get org unit names for list items: %w", err)
		}
	}

	for _, item := range items {
		if item.CreatorID != 0 {
			if name, ok := userNames[item.CreatorID]; ok {
				item.CreatorName = name
			}
		}
		if item.OwnerType == types.OwnerTypeUser && item.OwnerID != nil && *item.OwnerID != 0 {
			if name, ok := userNames[*item.OwnerID]; ok {
				item.OwnerName = name
			}
		}
		if item.OrganizationID != nil && *item.OrganizationID != "" {
			if name, ok := orgNames[*item.OrganizationID]; ok {
				item.OrganizationName = name
			}
		}
		if item.ProjectID != nil && *item.ProjectID != "" {
			if name, ok := projectNames[*item.ProjectID]; ok {
				item.ProjectName = name
			}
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

		// 填充拥有者名称，owner type为user时，owner id不为0时，填充拥有者名称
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
// 通过AuthManager的批量接口获取用户名称
func (b *modelBusiness) batchGetUserNames(
	ctx context.Context,
	creatorIDs, ownerIDs map[int64]bool,
) (map[int64]string, error) {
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

	// 检查数据库连接是否可用
	if b.db == nil {
		return nil, fmt.Errorf("database connection is not available")
	}

	// 将map转换为slice
	userIDList := make([]int64, 0, len(allUserIDs))
	for id := range allUserIDs {
		userIDList = append(userIDList, id)
	}

	// 调用AuthManager的批量接口获取真实的用户名称
	userNames, err := internalapi.GetNamesByUserIDs(b.db, userIDList)
	if err != nil {
		trace.GetLogger(ctx).Errorf("failed to batch get user names: %v", err)
		return nil, fmt.Errorf("failed to batch get user names: %w", err)
	}

	return userNames, nil
}

// batchGetOrgUnitNames 批量获取组织和项目名称
// 通过ProjectManager的BatchGetOrgUnitNames接口批量获取组织和项目名称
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
func (b *modelBusiness) batchGetOrgUnitNames(
	ctx context.Context,
	orgIDs, projectIDs map[string]bool,
) (orgNames map[string]string, projectNames map[string]string, err error) {
	// 直接调用ProjectManager客户端的BatchGetOrgUnitNames方法
	return b.projectClient.BatchGetOrgUnitNames(ctx, orgIDs, projectIDs)
}

// ============================================================================
// 文件存储路径拼写函数
// ============================================================================

// BuildModelMountPath 构建模型逻辑挂载路径
// 根据不同的共享级别生成对应的路径格式
// 路径格式: /platform-assets/models/cluster_id/organization_id/project_id/user_id/target_model_id/target_version_id
func BuildModelMountPath(
	organizationID, projectID *types.UUID,
	userID *int64,
	targetModelID, targetVersionID types.UUID,
) (string, error) {
	mountPoint := types.GetAssetsMountPoint()
	// 去掉开头的 /，因为后面会用 "/" + strings.Join 来组合
	if mountPoint != "" && mountPoint[0] == '/' {
		mountPoint = mountPoint[1:]
	}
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
	} else if organizationID != nil && projectID != nil { // userID always != nil
		// 私人模型：organization_id、project_id和user_id是owner所在的组织、项目uuid和个人id
		pathComponents = append(pathComponents, clusterID, organizationID.String(), projectID.String(), fmt.Sprintf("%d", *userID))
	} else {
		// 其他情况，参数组合无效
		return "", fmt.Errorf("invalid parameter combination for model mount path")
	}

	// 添加目标模型ID和版本ID（只有当它们不为空时才添加）
	if !targetModelID.IsEmpty() {
		pathComponents = append(pathComponents, targetModelID.String())
	}
	if !targetVersionID.IsEmpty() {
		pathComponents = append(pathComponents, targetVersionID.String())
	}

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
// 返回: /public/platform-assets/model_storage/sourceModelID/sourceVersion
func BuildDownloadModelStoragePath(sourceModelID, sourceVersion string) string {
	mountPoint := types.GetAssetsMountPoint()
	objectRoot := types.ModelSourcesDir
	// mountPoint 已经包含开头的 /，所以不需要再加 /
	return fmt.Sprintf("%s/%s/%s/%s", mountPoint, objectRoot, sourceModelID, sourceVersion)
}

// BuildUploadModelStoragePath 构建大文件上传和另存为的模型文件存储路径（相对路径）
// 参数:
//   - objectUUID: 模型版本源ID（由系统生成的UUID）
//
// 返回: model_storage/objectUUID (相对路径，用于存储到数据库)
func BuildUploadModelStoragePath(objectUUID types.UUID) string {
	objectRoot := types.ModelSourcesDir
	return fmt.Sprintf("%s/%s", objectRoot, objectUUID.String())
}

// ============================================================================
// 其他工具函数
// ============================================================================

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

// DeleteRevisionWithRetry 调用worker的DeleteRevision接口，带重试逻辑（公开方法，供 failover 使用）
// Worker 负责文件系统清理：停止作业、删除软链接、清理 source（如果唯一关联）
// 注意：Worker 不删除数据库中的 revision 记录，由 Platform Center 负责删除（软删除）
//
// 支持重试机制以提高成功率：
// - 最多重试 3 次
// - 500 错误不进行重试（标记为不可恢复）
// - 可恢复错误会重试，每次重试间隔递增（1s, 2s, 3s）
//
// 对于500错误不进行重试，因为这通常表示服务器端问题
func (b *modelRevisionBusiness) DeleteRevisionWithRetry(
	ctx context.Context,
	modelID *types.UUID,
	revisionID *types.UUID,
) error {
	// 获取header信息
	header, ok := types.HeaderFromContext(ctx)
	if !ok || header == nil {
		return fmt.Errorf("header is required for delete revision operation")
	}

	// 重试逻辑
	const maxRetries = 3
	var lastErr error

	for i := 0; i < maxRetries; i++ {
		// 调用worker client的DeleteRevision方法
		serviceHeader := createServiceHeaderForWorker(header)
		deleteErr := b.workerClient.DeleteRevision(ctx, serviceHeader, modelID, revisionID)
		if deleteErr == nil {
			return nil // 成功
		}

		lastErr = deleteErr

		// 使用 retryhandler.IsRecoverable 检查错误是否可恢复
		// 对于500错误，将其包装为不可恢复的错误
		if isInternalServerError(deleteErr) {
			return retryhandler.Unrecoverable(deleteErr) // 500错误标记为不可恢复
		}

		// 检查错误是否可恢复
		if !retryhandler.IsRecoverable(deleteErr) {
			return deleteErr // 不可恢复的错误直接返回
		}

		// 如果不是最后一次重试，等待一段时间后重试
		if i < maxRetries-1 {
			time.Sleep(time.Second * time.Duration(i+1))
		}
	}

	return fmt.Errorf("delete revision failed after %d retries: %w", maxRetries, lastErr)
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
// 配额管理工具函数
// ============================================================================

// getQuotaOwnerInfoFromModelEntity 根据模型实体确定配额管理的拥有者信息
// 这是一个优化版本，避免重复查询数据库
//
// 参数:
//   - modelEntity: 模型实体
//
// 返回:
//   - ownerType: 拥有者类型
//   - ownerID: 拥有者ID字符串
//   - projectID: 项目ID字符串（用于用户级模型）
//   - error: 查询失败时的错误信息
func getQuotaOwnerInfoFromModelEntity(
	modelEntity *domain.ModelEntity,
) (types.OwnerType, string, string, error) {
	if modelEntity == nil {
		return types.OwnerTypePlatform, "", "", fmt.Errorf("model entity is nil")
	}

	ownerType := types.OwnerType(modelEntity.OwnerType)

	switch ownerType {
	case types.OwnerTypePlatform:
		// 平台级：使用平台ID
		return ownerType, interapi.GetPlatformID().String(), "", nil
	case types.OwnerTypeOrganization:
		// 组织级：使用组织ID
		if modelEntity.OrganizationID != nil {
			return ownerType, modelEntity.OrganizationID.String(), "", nil
		}
		// 如果没有组织ID，报错而不是降级
		return types.OwnerTypePlatform, "", "", commonerrors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"organization model missing organization ID",
		)
	case types.OwnerTypeProject:
		// 项目级：使用项目ID
		if modelEntity.ProjectID != nil {
			return ownerType, modelEntity.ProjectID.String(), "", nil
		}
		// 如果没有项目ID，报错而不是降级
		return types.OwnerTypePlatform, "", "", commonerrors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"project model missing project ID",
		)
	case types.OwnerTypeUser:
		// 用户级：使用用户ID和项目ID
		if modelEntity.OwnerID == nil {
			return ownerType, "", "", commonerrors.NewRPCErrorf(
				codes.ModelRepoFailOnDBOperations,
				"user model missing user ID",
			)
		}
		if modelEntity.ProjectID == nil {
			return ownerType, "", "", commonerrors.NewRPCErrorf(
				codes.ModelRepoFailOnDBOperations,
				"user model missing project ID",
			)
		}
		return ownerType, fmt.Sprintf("%d", *modelEntity.OwnerID), modelEntity.ProjectID.String(), nil
	default:
		// 未知类型，报错
		return types.OwnerTypePlatform, "", "", commonerrors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"unsupported owner type: %v",
			ownerType,
		)
	}
}

// getQuotaOwnerInfoFromShareScope 根据分享范围和 scopeID 获取配额管理的拥有者信息
// 用于分享模型时确定目标区域的配额拥有者
//
// 参数:
//   - shareScope: 分享范围（PlatformLevel/OrganizationLevel/ProjectLevel）
//   - scopeID: 范围ID（对于组织级和项目级分享，必须提供）
//
// 返回:
//   - ownerType: 拥有者类型
//   - ownerID: 拥有者ID字符串
//   - projectID: 项目ID字符串（用于用户级模型，分享场景下通常为空）
//   - error: 查询失败时的错误信息
func getQuotaOwnerInfoFromShareScope(
	shareScope string,
	scopeID *string,
) (types.OwnerType, string, string, error) {
	switch shareScope {
	case types.PlatformLevel:
		// 平台级：使用平台ID
		return types.OwnerTypePlatform, interapi.GetPlatformID().String(), "", nil
	case types.OrganizationLevel:
		// 组织级：使用组织ID
		if scopeID == nil || *scopeID == "" {
			return types.OwnerTypePlatform, "", "", commonerrors.NewRPCErrorf(
				codes.InvalidArguments,
				"scope_id is required for organization share",
			)
		}
		return types.OwnerTypeOrganization, *scopeID, "", nil
	case types.ProjectLevel:
		// 项目级：使用项目ID
		if scopeID == nil || *scopeID == "" {
			return types.OwnerTypePlatform, "", "", commonerrors.NewRPCErrorf(
				codes.InvalidArguments,
				"scope_id is required for project share",
			)
		}
		// 对于项目级别，projectID 与 ownerID 相同（都是项目ID）
		return types.OwnerTypeProject, *scopeID, *scopeID, nil
	default:
		// 未知类型，报错
		return types.OwnerTypePlatform, "", "", commonerrors.NewRPCErrorf(
			codes.InvalidArguments,
			"unsupported share scope: %s",
			shareScope,
		)
	}
}

// ============================================================================
// Save As 处理逻辑说明
// ============================================================================

/*
Save As 操作的正确架构设计：

API Server 职责：
1. 参数验证：验证SaveAsStoragePath格式和安全性
2. 调用Worker：将文件复制任务委托给worker处理
3. 状态管理：更新任务状态为处理中

Worker 职责：
1. 源路径存在性验证：检查源路径是否存在且可访问
2. 目标路径准备：确保目标存储目录存在
3. 文件复制操作：将源文件复制到目标路径
4. 文件完整性验证：验证复制后的文件完整性
5. 状态更新：完成后更新任务状态

这样的设计符合微服务架构原则：
- API Server 不直接访问文件系统
- Worker 负责具体的文件操作
- 通过异步任务处理长时间运行的操作
- 职责分离，便于维护和扩展
*/

// ============================================================================
// 错误码提取工具函数
// ============================================================================

// extractErrorCode 从错误中提取错误码字符串
// 如果是 RPCError 且错误码为 ModelRepoModelInUse，返回 "MODEL_IN_USE"
// 如果是 RPCError 且错误码为 ModelRepoRevisionInUse，返回 "REVISION_IN_USE"
// 其他情况返回空字符串
func extractErrorCode(err error) string {
	if err == nil {
		return ""
	}
	errorCode := commonerrors.ErrorCode(err)
	if errorCode == nil {
		return ""
	}
	// 检查是否是 in-use 错误
	if *errorCode == codes.ModelRepoModelInUse {
		return constants.ErrorCodeModelInUse
	}
	if *errorCode == codes.ModelRepoRevisionInUse {
		return constants.ErrorCodeRevisionInUse
	}

	// 权限相关
	if *errorCode == codes.PermissionDenied {
		return constants.ErrorCodePermissionDenied
	}

	// 参数/格式相关
	if *errorCode == codes.InvalidArguments {
		return constants.ErrorCodeInvalidArgument
	}

	// 未找到
	if *errorCode == codes.ModelRepoModelNotFound || *errorCode == codes.ModelRepoRevisionNotFound {
		return constants.ErrorCodeNotFound
	}

	// 前置条件
	if *errorCode == codes.FailedPrecondition || *errorCode == codes.ModelRepoModelStateInvalid ||
		*errorCode == codes.ModelRepoRevisionStateInvalid {
		return constants.ErrorCodeFailedPrecondition
	}

	// 其他未映射的情况兜底为内部错误
	return constants.ErrorCodeInternal
}
