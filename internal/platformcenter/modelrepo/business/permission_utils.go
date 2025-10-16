package business

import (
	"context"
	"fmt"

	interapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	commonerrors "gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/internalapi"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/domain"

	"gorm.io/gorm"
)

const (
	nilString = "nil"
)

// determineLocation 根据orgID和projectID确定当前请求的Location级别
func determineLocation(ctx context.Context, orgID, projectID types.UUID) types.Location {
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

// checkModelPermissionBasedOnLocation 根据Location和inManagementMode检查权限
func checkModelPermissionBasedOnLocation(
	ctx context.Context,
	location types.Location,
	inManagementMode bool,
	userID int64,
	orgID, projectID types.UUID,
	permission string,
) error {
	switch location {
	case types.LocationProject:
		// 项目级别：检查用户在当前项目的权限
		return checkProjectPermissions(ctx, inManagementMode, userID, orgID, projectID, permission)

	case types.LocationOrganization:
		// 组织级别：检查用户在当前组织的权限
		return checkOrganizationPermissions(ctx, inManagementMode, userID, orgID, permission)

	case types.LocationPlatform:
		// 平台级别：检查用户的平台权限
		return checkPlatformPermissions(ctx, inManagementMode, userID, permission)

	default:
		return fmt.Errorf("unknown location: %s", location)
	}
}

// buildScopeConditions 根据权限检查结果拼装scope conditions
func buildScopeConditions(
	ctx context.Context,
	location types.Location,
	inManagementMode bool,
	userID int64,
	orgID, projectID types.UUID,
	db *gorm.DB,
) (*types.ScopeConditions, error) {
	switch location {
	case types.LocationProject:
		// 项目级别：构建项目级别的scope conditions
		return buildProjectScopeConditions(ctx, inManagementMode, userID, orgID, projectID)

	case types.LocationOrganization:
		// 组织级别：构建组织级别的scope conditions
		return buildOrganizationScopeConditions(ctx, inManagementMode, userID, orgID, db)

	case types.LocationPlatform:
		// 平台级别：构建平台级别的scope conditions
		return buildPlatformScopeConditions(ctx, inManagementMode, userID, db)

	default:
		return nil, fmt.Errorf("unknown location: %s", location)
	}
}

// checkProjectPermissions 检查项目级别的权限
//
//nolint:gocritic // TODO: 临时禁用权限检查，等GetOrgUnitsUserHasPermission实现后再恢复
func checkProjectPermissions(
	ctx context.Context,
	inManagementMode bool,
	userID int64,
	orgID, projectID types.UUID,
	permission string,
) error {
	_ = ctx
	_ = inManagementMode
	_ = userID
	_ = orgID
	_ = projectID
	_ = permission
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
func buildProjectScopeConditions(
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
func checkOrganizationPermissions(
	ctx context.Context,
	inManagementMode bool,
	userID int64,
	orgID types.UUID,
	permission string,
) error {
	_ = ctx
	_ = inManagementMode
	_ = userID
	_ = orgID
	_ = permission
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
func buildOrganizationScopeConditions(
	ctx context.Context,
	inManagementMode bool,
	userID int64,
	orgID types.UUID,
	db *gorm.DB,
) (*types.ScopeConditions, error) {
	result := &types.ScopeConditions{
		IncludePlatform:   true, // 组织级别包含平台级模型
		VisibleOrgIDs:     []string{},
		VisibleProjectIDs: []string{},
		OwnerID:           nil,
	}

	// 获取组织下的所有项目ID
	projectIDs, err := getProjectIDsByOrganization(ctx, db, orgID)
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
func checkPlatformPermissions(
	ctx context.Context,
	inManagementMode bool,
	userID int64,
	permission string,
) error {
	_ = ctx
	_ = inManagementMode
	_ = userID
	_ = permission
	// 平台级别权限检查
	// 检查用户是否有平台权限
	// TODO： 检查是否有为平台级角色：inManagementMode 为true：平台管理员； inManagementMode 为false：平台用户

	return nil
}

// buildPlatformScopeConditions 构建平台级别的scope conditions
func buildPlatformScopeConditions(
	ctx context.Context,
	inManagementMode bool,
	userID int64,
	db *gorm.DB,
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
	allowedOrgUnits, err := internalapi.GetOrgUnitsUserHasPermission(db, userID, permission, inManagementMode)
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
func buildStatisticsScopeConditions(
	ctx context.Context,
	location types.Location,
	inManagementMode bool,
	userID int64,
	orgID, projectID types.UUID,
	db *gorm.DB,
) (*types.ScopeConditions, error) {
	switch location {
	case types.LocationProject:
		// 项目级别：构建项目级别的统计scope conditions
		return buildProjectStatisticsScopeConditions(ctx, inManagementMode, userID, projectID)

	case types.LocationOrganization:
		// 组织级别：构建组织级别的统计scope conditions
		return buildOrganizationStatisticsScopeConditions(ctx, inManagementMode, userID, orgID, db)

	case types.LocationPlatform:
		// 平台级别：构建平台级别的统计scope conditions
		return buildPlatformStatisticsScopeConditions(ctx, inManagementMode, userID, db)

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
func buildProjectStatisticsScopeConditions(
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
func buildOrganizationStatisticsScopeConditions(
	ctx context.Context,
	inManagementMode bool,
	userID int64,
	orgID types.UUID,
	db *gorm.DB,
) (*types.ScopeConditions, error) {
	result := &types.ScopeConditions{
		IncludePlatform:   false, // 统计不包含平台级模型
		VisibleOrgIDs:     []string{},
		VisibleProjectIDs: []string{},
		OwnerID:           nil,
	}

	// 获取组织下的所有项目ID
	projectIDs, err := getProjectIDsByOrganization(ctx, db, orgID)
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
func buildPlatformStatisticsScopeConditions(
	ctx context.Context,
	inManagementMode bool,
	userID int64,
	db *gorm.DB,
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
	allowedOrgUnits, err := internalapi.GetOrgUnitsUserHasPermission(db, userID, permission, inManagementMode)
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
// TODO: 未来改用项目管理接口
func getProjectIDsByOrganization(ctx context.Context, db *gorm.DB, orgID types.UUID) ([]string, error) {
	var projectIDs []string

	// 查询组织下的所有项目
	err := db.WithContext(ctx).
		Table("projects").
		Select("id").
		Where("organization_id = ?", orgID).
		Pluck("id", &projectIDs).Error
	if err != nil {
		return nil, fmt.Errorf("failed to get projects in organization %s: %w", orgID.String(), err)
	}

	// 转换为字符串格式
	result := make([]string, len(projectIDs))
	copy(result, projectIDs)

	return result, nil
}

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

// batchCheckModelPermissionsBasedOnOwnertype 按OwnerType分类检查用户对指定模型信息的权限
// 根据不同的OwnerType调用相应的权限检查函数
//
// 参数:
//   - ctx: 上下文
//   - modelInfosByOwnerType: 按OwnerType分类的模型信息
//   - userID: 用户ID
//   - orgUUID: 组织UUID
//   - projectUUID: 项目UUID
//   - permission: 要检查的权限类型
//
// 返回:
//   - error: 权限检查失败时的错误信息
func batchCheckModelPermissionsBasedOnOwnertype(
	ctx context.Context,
	modelInfosByOwnerType *domain.ModelInfosByOwnerType,
	userID int64,
	orgUUID, projectUUID types.UUID,
	permission string,
) error {
	if modelInfosByOwnerType == nil {
		trace.GetLogger(ctx).Infof("No model infos to check permissions for")
		return nil // 空列表无需检查
	}

	totalModels := len(modelInfosByOwnerType.UserModels) + len(modelInfosByOwnerType.ProjectModels) +
		len(modelInfosByOwnerType.OrganizationModels) + len(modelInfosByOwnerType.PlatformModels)

	if totalModels == 0 {
		trace.GetLogger(ctx).Infof("No models to check permissions for")
		return nil // 空列表无需检查
	}

	trace.GetLogger(ctx).Infof("Checking permissions for %d models: userID=%d, orgID=%s, projectID=%s",
		totalModels, userID, orgUUID.String(), projectUUID.String())

	// 1. 检查用户模型权限（OwnerTypeUser）
	if len(modelInfosByOwnerType.UserModels) > 0 {
		trace.GetLogger(ctx).Infof("Checking permissions for %d user models", len(modelInfosByOwnerType.UserModels))
		if err := batchCheckUserModelPermissions(ctx, modelInfosByOwnerType.UserModels, userID); err != nil {
			return err
		}
	}

	// 2. 检查项目模型权限（OwnerTypeProject）
	if len(modelInfosByOwnerType.ProjectModels) > 0 {
		trace.GetLogger(ctx).Infof("Checking permissions for %d project models",
			len(modelInfosByOwnerType.ProjectModels))
		if err := batchCheckProjectModelPermissions(ctx, modelInfosByOwnerType.ProjectModels, userID, orgUUID, projectUUID, permission); err != nil {
			return err
		}
	}

	// 3. 检查组织模型权限（OwnerTypeOrganization）
	if len(modelInfosByOwnerType.OrganizationModels) > 0 {
		trace.GetLogger(ctx).
			Infof("Checking permissions for %d organization models", len(modelInfosByOwnerType.OrganizationModels))
		if err := batchCheckOrganizationModelPermissions(ctx, modelInfosByOwnerType.OrganizationModels, userID, orgUUID, permission); err != nil {
			return err
		}
	}

	// 4. 检查平台模型权限（OwnerTypePlatform）
	if len(modelInfosByOwnerType.PlatformModels) > 0 {
		trace.GetLogger(ctx).
			Infof("Checking permissions for %d platform models", len(modelInfosByOwnerType.PlatformModels))
		if err := batchCheckPlatformModelPermissions(ctx, modelInfosByOwnerType.PlatformModels, userID, permission); err != nil {
			return err
		}
	}

	trace.GetLogger(ctx).Infof("All permission checks passed for %d models", totalModels)
	return nil
}

// checkUserModelPermissions 检查用户模型权限
// 用户模型：检查 owner_id 是否等于当前用户ID
func batchCheckUserModelPermissions(
	ctx context.Context,
	userModels []domain.ModelOwnershipInfo,
	userID int64,
) error {
	for i, modelInfo := range userModels {
		trace.GetLogger(ctx).Debugf("Checking user model permission %d/%d: modelID=%s, ownerID=%v",
			i+1, len(userModels), modelInfo.ModelID.String(),
			func() string {
				if modelInfo.OwnerID != nil {
					return fmt.Sprintf("%d", *modelInfo.OwnerID)
				}
				return nilString
			}())

		// 检查 owner_id 是否等于当前用户ID
		if modelInfo.OwnerID == nil || *modelInfo.OwnerID != userID {
			trace.GetLogger(ctx).Errorf("Permission denied for user model %s: ownerID=%v, currentUserID=%d",
				modelInfo.ModelID.String(), modelInfo.OwnerID, userID)
			return commonerrors.NewRPCErrorf(
				codes.PermissionDenied,
				"user %d does not have permission for user model %s",
				userID, modelInfo.ModelID.String(),
			)
		}
	}
	return nil
}

// checkProjectModelPermissions 检查项目模型权限
// 项目模型：批量调用 checkProjectPermissions
func batchCheckProjectModelPermissions(
	ctx context.Context,
	projectModels []domain.ModelOwnershipInfo,
	userID int64,
	orgUUID, projectUUID types.UUID,
	permission string,
) error {
	for i, modelInfo := range projectModels {
		trace.GetLogger(ctx).Debugf("Checking project model permission %d/%d: modelID=%s, projectID=%s",
			i+1, len(projectModels), modelInfo.ModelID.String(),
			func() string {
				if modelInfo.ProjectID != nil {
					return modelInfo.ProjectID.String()
				}
				return nilString
			}())

		// 使用模型所属的项目ID进行检查，如果为空则使用当前项目
		targetProjectID := projectUUID
		if modelInfo.ProjectID != nil {
			targetProjectID = *modelInfo.ProjectID
		}

		// 调用 checkProjectPermissions 检查权限
		if err := checkProjectPermissions(ctx, false, userID, orgUUID, targetProjectID, permission); err != nil {
			trace.GetLogger(ctx).Errorf("Permission denied for project model %s: %v",
				modelInfo.ModelID.String(), err)
			return commonerrors.NewRPCErrorf(
				codes.PermissionDenied,
				"user %d does not have %s permission for project model %s: %v",
				userID, permission, modelInfo.ModelID.String(), err,
			)
		}
	}
	return nil
}

// checkOrganizationModelPermissions 检查组织模型权限
// 组织模型：批量调用 checkOrganizationPermissions
func batchCheckOrganizationModelPermissions(
	ctx context.Context,
	organizationModels []domain.ModelOwnershipInfo,
	userID int64,
	orgUUID types.UUID,
	permission string,
) error {
	for i, modelInfo := range organizationModels {
		trace.GetLogger(ctx).Debugf("Checking organization model permission %d/%d: modelID=%s, orgID=%s",
			i+1, len(organizationModels), modelInfo.ModelID.String(),
			func() string {
				if modelInfo.OrgID != nil {
					return modelInfo.OrgID.String()
				}
				return nilString
			}())

		// 使用模型所属的组织ID进行检查，如果为空则使用当前组织
		targetOrgID := orgUUID
		if modelInfo.OrgID != nil {
			targetOrgID = *modelInfo.OrgID
		}

		// 调用 checkOrganizationPermissions 检查权限
		if err := checkOrganizationPermissions(ctx, false, userID, targetOrgID, permission); err != nil {
			trace.GetLogger(ctx).Errorf("Permission denied for organization model %s: %v",
				modelInfo.ModelID.String(), err)
			return commonerrors.NewRPCErrorf(
				codes.PermissionDenied,
				"user %d does not have %s permission for organization model %s: %v",
				userID, permission, modelInfo.ModelID.String(), err,
			)
		}
	}
	return nil
}

// checkPlatformModelPermissions 检查平台模型权限
// 平台模型：批量调用 checkPlatformPermissions
func batchCheckPlatformModelPermissions(
	ctx context.Context,
	platformModels []domain.ModelOwnershipInfo,
	userID int64,
	permission string,
) error {
	for i, modelInfo := range platformModels {
		trace.GetLogger(ctx).Debugf("Checking platform model permission %d/%d: modelID=%s",
			i+1, len(platformModels), modelInfo.ModelID.String())

		// 调用 checkPlatformPermissions 检查权限
		if err := checkPlatformPermissions(ctx, false, userID, permission); err != nil {
			trace.GetLogger(ctx).Errorf("Permission denied for platform model %s: %v",
				modelInfo.ModelID.String(), err)
			return commonerrors.NewRPCErrorf(
				codes.PermissionDenied,
				"user %d does not have %s permission for platform model %s: %v",
				userID, permission, modelInfo.ModelID.String(), err,
			)
		}
	}
	return nil
}
