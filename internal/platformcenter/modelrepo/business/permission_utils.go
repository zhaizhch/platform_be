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
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/infra/clients"
	pmapi "gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/internalapi"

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
			return types.ProjectLevel
		}
		// 如果只有projectID没有orgID，这是异常情况，但为了兼容性，仍然返回项目级别
		trace.GetLogger(ctx).Warnf("Project %s exists but no organization ID provided", projectID.String())
		return types.ProjectLevel
	}

	// 组织级别：只有orgID，没有projectID
	if !orgID.IsEmpty() {
		return types.OrganizationLevel
	}

	// 平台级别：既没有orgID也没有projectID
	return types.PlatformLevel
}

// checkListModelPermissionBasedOnLocation 根据Location检查权限（仅用于非管理模式）
//
// 函数检查原则：
// 1. 项目级别 (ProjectLevel)：需要 ViewSharedModel 权限
// 2. 组织级别 (OrganizationLevel)：需要 ViewSharedModel 权限
// 3. 平台级别 (PlatformLevel)：无权限限制
//
// 注意：管理模式下的权限检查已移至 buildScopeConditions 中通过 ResolveAdminScope 处理
//
// 参数:
//   - ctx: 上下文
//   - location: 位置类型 (项目/组织/平台)
//   - userID: 用户ID
//   - orgID: 组织ID
//   - projectID: 项目ID
//   - authClient: 权限检查客户端
//
// 返回:
//   - error: 权限检查失败时的错误信息
func checkListModelPermissionBasedOnLocation(
	ctx context.Context,
	location types.Location,
	userID int64,
	orgID, projectID types.UUID,
	authClient clients.AuthClient,
) error {
	if authClient == nil {
		return fmt.Errorf("auth client is not configured")
	}

	switch location {
	case types.ProjectLevel:
		// 项目级别：需要 ViewSharedModel 权限
		return authClient.CheckProjectPermissions(
			ctx,
			false, // 非管理模式
			userID,
			&orgID,
			projectID,
			domain.PermissionViewSharedModel,
		)

	case types.OrganizationLevel:
		// 组织级别：需要 ViewSharedModel 权限
		return authClient.CheckOrganizationPermissions(
			ctx,
			false, // 非管理模式
			userID,
			orgID,
			domain.PermissionViewSharedModel,
		)

	case types.PlatformLevel:
		// 平台级别：无权限限制
		return nil

	default:
		return fmt.Errorf("unknown location: %s", location)
	}
}

// buildScopeConditions 根据权限检查结果拼装scope conditions（仅用于非管理模式）
// 管理模式请直接调用 buildManagementModeScopeConditions
func buildScopeConditions(
	ctx context.Context,
	location types.Location,
	inManagementMode bool,
	userID int64,
	orgID, projectID types.UUID,
	db *gorm.DB,
	authClient clients.AuthClient,
) (*types.ScopeConditions, error) {
	// 非管理模式：根据 Location 构建 scope conditions
	switch location {
	case types.ProjectLevel:
		// 项目级别：构建项目级别的scope conditions
		return buildProjectScopeConditions(ctx, inManagementMode, userID, orgID, projectID)

	case types.OrganizationLevel:
		// 组织级别：构建组织级别的scope conditions
		return buildOrganizationScopeConditions(ctx, inManagementMode, userID, orgID, db, authClient)

	case types.PlatformLevel:
		// 平台级别：构建平台级别的scope conditions
		return buildPlatformScopeConditions(ctx, inManagementMode, userID, db, authClient)

	default:
		return nil, fmt.Errorf("unknown location: %s", location)
	}
}

// buildManagementModeScopeConditions 在管理模式下构建 scope conditions
// 直接通过 ResolveAdminScope 获取所有有管理权限的组织和项目，不依赖 Location
func buildManagementModeScopeConditions(
	ctx context.Context,
	userID int64,
	authClient clients.AuthClient,
) (*types.ScopeConditions, error) {
	if authClient == nil {
		return nil, fmt.Errorf("auth client is not configured")
	}

	// 获取管理员范围
	adminScope, err := authClient.ResolveAdminScope(userID)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve admin scope: %w", err)
	}

	mScopeConditions := &types.ScopeConditions{
		IncludePlatform:   false, // 默认不包含平台级，只有平台管理员才包含
		VisibleOrgIDs:     []string{},
		VisibleProjectIDs: []string{},
		OwnerID:           nil,  // 管理模式不限制 owner
		InManagementMode:  true, // 标记为管理模式
	}

	// 检查是否是平台管理员
	isGlobalAdmin, err := authClient.IsPlatformAdmin(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to check platform admin: %w", err)
	}
	if isGlobalAdmin {
		mScopeConditions.IncludePlatform = true // 平台管理员可以查看平台级模型
	}

	// 直接获取所有有管理权限的组织和项目
	if adminScope != nil {
		// 添加所有用户有管理权限的组织
		if orgIDs := adminScope.OrganizationIDs(); len(orgIDs) > 0 {
			for _, oid := range orgIDs {
				mScopeConditions.VisibleOrgIDs = append(mScopeConditions.VisibleOrgIDs, oid.String())
			}
		}
		// 添加所有用户有管理权限的项目
		if projectIDs := adminScope.ProjectIDs(); len(projectIDs) > 0 {
			for _, pid := range projectIDs {
				mScopeConditions.VisibleProjectIDs = append(mScopeConditions.VisibleProjectIDs, pid.String())
			}
		}
	}

	// 注意：管理模式下的所有私人模型（包括管理员自己和其他用户）都只显示在有管理权限的项目中
	// 这通过 applyScopeConditions 中的查询逻辑实现：
	// - 如果 InManagementMode = true（管理模式），只查询 project_id 在 VisibleProjectIDs 中的私人模型
	// - 不使用 organization_id 条件，因为组织下可能有非可管理项目

	trace.GetLogger(ctx).Infof("Management mode scope result: %+v", mScopeConditions)
	return mScopeConditions, nil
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
		InManagementMode:  false,
	}

	// 项目级别可见范围：
	// - 平台共享模型（所有用户可见）
	// - 当前组织共享模型
	// - 当前项目共享模型
	// - 如果是管理模式：当前项目所有私人模型
	// - 如果是非管理模式：当前项目owner是当前用户的模型

	// 添加当前组织ID（用于组织共享模型）
	if !orgID.IsEmpty() {
		result.VisibleOrgIDs = append(result.VisibleOrgIDs, orgID.String())
	}

	// 添加当前项目ID（用于项目共享模型和私人模型）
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

// buildOrganizationScopeConditions 构建组织级别的scope conditions
func buildOrganizationScopeConditions(
	ctx context.Context,
	inManagementMode bool,
	userID int64,
	orgID types.UUID,
	db *gorm.DB,
	authClient clients.AuthClient,
) (*types.ScopeConditions, error) {
	result := &types.ScopeConditions{
		IncludePlatform:   true, // 组织级别包含平台级模型
		VisibleOrgIDs:     []string{},
		VisibleProjectIDs: []string{},
		OwnerID:           nil,
		InManagementMode:  false,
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

	// 使用 authClient 获取用户有权限的组织和项目
	if authClient != nil {
		// 获取用户加入的组织
		userOrgs, err := authClient.GetUserAccessibleOrganizations(ctx, userID)
		if err != nil {
			trace.GetLogger(ctx).Warnf("Failed to get user organizations: %v", err)
		} else {
			// 添加用户有权限的组织ID
			for _, orgUUID := range userOrgs {
				result.VisibleOrgIDs = append(result.VisibleOrgIDs, orgUUID.String())
			}
		}

		// 获取用户加入的项目
		userProjects, err := authClient.GetUserAccessibleProjects(ctx, userID)
		if err != nil {
			trace.GetLogger(ctx).Warnf("Failed to get user projects: %v", err)
		} else {
			// 添加用户有权限的项目ID
			for _, projectUUID := range userProjects {
				result.VisibleProjectIDs = append(result.VisibleProjectIDs, projectUUID.String())
			}
		}
	}

	// 添加当前组织ID（如果不在用户权限列表中）
	orgIDStr := orgID.String()
	hasOrgID := false
	for _, visibleOrgID := range result.VisibleOrgIDs {
		if visibleOrgID == orgIDStr {
			hasOrgID = true
			break
		}
	}
	if !hasOrgID {
		result.VisibleOrgIDs = append(result.VisibleOrgIDs, orgIDStr)
	}

	// 添加组织下的所有项目ID（如果不在用户权限列表中）
	for _, projectID := range projectIDs {
		hasProjectID := false
		for _, visibleProjectID := range result.VisibleProjectIDs {
			if visibleProjectID == projectID {
				hasProjectID = true
				break
			}
		}
		if !hasProjectID {
			result.VisibleProjectIDs = append(result.VisibleProjectIDs, projectID)
		}
	}

	// 如果不是管理模式，添加owner限制
	if !inManagementMode {
		result.OwnerID = &userID
	}

	trace.GetLogger(ctx).Infof("Organization scope result: %+v, inManagementMode=%v", result, inManagementMode)

	return result, nil
}

// buildPlatformScopeConditions 构建平台级别的scope conditions
//
//nolint:gocyclo // 业务逻辑清晰，不需要优化
func buildPlatformScopeConditions(
	ctx context.Context,
	inManagementMode bool,
	userID int64,
	db *gorm.DB,
	authClient clients.AuthClient,
) (*types.ScopeConditions, error) {
	result := &types.ScopeConditions{
		IncludePlatform:   true, // 平台级别包含平台级模型
		VisibleOrgIDs:     []string{},
		VisibleProjectIDs: []string{},
		OwnerID:           nil,
		InManagementMode:  false,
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

	// 使用 authClient 获取用户有权限的组织和项目
	if authClient != nil {
		// 获取用户有权限的组织
		userOrgs, err := authClient.GetUserAccessibleOrganizations(ctx, userID)
		if err != nil {
			trace.GetLogger(ctx).Warnf("Failed to get user organizations: %v", err)
		} else {
			// 添加用户有权限的组织ID
			for _, orgUUID := range userOrgs {
				result.VisibleOrgIDs = append(result.VisibleOrgIDs, orgUUID.String())
			}
		}

		// 获取用户有权限的项目
		userProjects, err := authClient.GetUserAccessibleProjects(ctx, userID)
		if err != nil {
			trace.GetLogger(ctx).Warnf("Failed to get user projects: %v", err)
		} else {
			// 添加用户有权限的项目ID
			for _, projectUUID := range userProjects {
				result.VisibleProjectIDs = append(result.VisibleProjectIDs, projectUUID.String())
			}
		}
	}

	// 保留原有的逻辑作为备用
	for _, orgUnit := range allowedOrgUnits {
		switch orgUnit.Type {
		case types.OrganizationLevel:
			orgIDStr := orgUnit.ID.String()
			hasOrgID := false
			for _, visibleOrgID := range result.VisibleOrgIDs {
				if visibleOrgID == orgIDStr {
					hasOrgID = true
					break
				}
			}
			if !hasOrgID {
				result.VisibleOrgIDs = append(result.VisibleOrgIDs, orgIDStr)
			}
		case types.ProjectLevel:
			projectIDStr := orgUnit.ID.String()
			hasProjectID := false
			for _, visibleProjectID := range result.VisibleProjectIDs {
				if visibleProjectID == projectIDStr {
					hasProjectID = true
					break
				}
			}
			if !hasProjectID {
				result.VisibleProjectIDs = append(result.VisibleProjectIDs, projectIDStr)
			}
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
// 在管理模式下使用 ResolveAdminScope 构建 scope
func buildStatisticsScopeConditions(
	ctx context.Context,
	location types.Location,
	inManagementMode bool,
	userID int64,
	orgID, projectID types.UUID,
	db *gorm.DB,
	authClient clients.AuthClient,
) (*types.ScopeConditions, error) {
	// 管理模式：通过 ResolveAdminScope 构建 scope
	if inManagementMode {
		return buildManagementModeStatisticsScopeConditions(ctx, location, userID, orgID, projectID, authClient)
	}

	// 非管理模式：使用原有逻辑
	switch location {
	case types.ProjectLevel:
		// 项目级别：构建项目级别的统计scope conditions
		return buildProjectStatisticsScopeConditions(ctx, inManagementMode, userID, projectID)

	case types.OrganizationLevel:
		// 组织级别：构建组织级别的统计scope conditions
		return buildOrganizationStatisticsScopeConditions(ctx, inManagementMode, userID, orgID, db)

	case types.PlatformLevel:
		// 平台级别：构建平台级别的统计scope conditions
		return buildPlatformStatisticsScopeConditions(ctx, inManagementMode, userID, db)

	default:
		return nil, fmt.Errorf("unknown location: %s", location)
	}
}

// buildManagementModeStatisticsScopeConditions 在管理模式下构建统计专用的 scope conditions
// 使用 ResolveAdminScope 获取管理员范围
// 统计模式不包含上级共享模型（平台级、组织级）
//
//nolint:gocyclo // 函数包含复杂的权限检查逻辑，需要处理多种 location 类型和权限场景
func buildManagementModeStatisticsScopeConditions(
	ctx context.Context,
	location types.Location,
	userID int64,
	orgID, projectID types.UUID,
	authClient clients.AuthClient,
) (*types.ScopeConditions, error) {
	if authClient == nil {
		return nil, fmt.Errorf("auth client is not configured")
	}

	// 获取管理员范围
	adminScope, err := authClient.ResolveAdminScope(userID)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve admin scope: %w", err)
	}

	result := &types.ScopeConditions{
		IncludePlatform:   false, // 统计不包含平台级模型
		VisibleOrgIDs:     []string{},
		VisibleProjectIDs: []string{},
		OwnerID:           nil,  // 管理模式不限制 owner
		InManagementMode:  true, // 标记为管理模式
	}

	switch location {
	case types.ProjectLevel:
		// 项目级别统计：只包含当前项目
		if !projectID.IsEmpty() {
			if adminScope == nil || !adminScope.HasProject(projectID) {
				// 用户没有该项目的管理权限，返回空范围
				return result, nil
			}
			result.VisibleProjectIDs = append(result.VisibleProjectIDs, projectID.String())
		}

	case types.OrganizationLevel:
		// 组织级别统计：包含组织及其下用户有管理权限的项目
		if !orgID.IsEmpty() {
			if adminScope == nil || !adminScope.HasOrganization(orgID) {
				// 用户没有该组织的管理权限，返回空范围
				return result, nil
			}
			result.VisibleOrgIDs = append(result.VisibleOrgIDs, orgID.String())
			// 获取组织下用户有管理权限的项目
			if projects := adminScope.ProjectsForOrg(orgID); len(projects) > 0 {
				for _, pid := range projects {
					result.VisibleProjectIDs = append(result.VisibleProjectIDs, pid.String())
				}
			}
		}

	case types.PlatformLevel:
		// 平台级别统计：包含所有用户有管理权限的组织和项目（不包含平台级）
		if adminScope != nil {
			// 添加所有用户有管理权限的组织
			if orgIDs := adminScope.OrganizationIDs(); len(orgIDs) > 0 {
				for _, oid := range orgIDs {
					result.VisibleOrgIDs = append(result.VisibleOrgIDs, oid.String())
				}
			}
			// 添加所有用户有管理权限的项目
			if projectIDs := adminScope.ProjectIDs(); len(projectIDs) > 0 {
				for _, pid := range projectIDs {
					result.VisibleProjectIDs = append(result.VisibleProjectIDs, pid.String())
				}
			}
		}

	default:
		return nil, fmt.Errorf("unknown location: %s", location)
	}

	trace.GetLogger(ctx).Infof("Management mode statistics scope result: %+v, location=%s", result, location)
	return result, nil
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
		InManagementMode:  false,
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
		InManagementMode:  false,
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
		IncludePlatform:   true, // 统计包含平台级模型
		VisibleOrgIDs:     []string{},
		VisibleProjectIDs: []string{},
		OwnerID:           nil,
		InManagementMode:  false,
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
		case types.OrganizationLevel:
			result.VisibleOrgIDs = append(result.VisibleOrgIDs, orgUnit.ID.String())
		case types.ProjectLevel:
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

// getProjectIDsByOrganization 获取组织下的所有项目ID（返回项目ID的字符串列表）
func getProjectIDsByOrganization(ctx context.Context, db *gorm.DB, orgID types.UUID) ([]string, error) {
	// 查询组织下的所有项目
	projectMap, err := pmapi.GetProjectIDsByOrganization(ctx, db, orgID)
	if err != nil {
		return nil, fmt.Errorf("failed to get projects in organization %s: %w", orgID.String(), err)
	}

	// 转换为字符串格式：从 map 的 key 生成字符串列表
	result := make([]string, 0, len(projectMap))
	for projectID := range projectMap {
		result = append(result, projectID.String())
	}

	return result, nil
}

// CheckModelAccessPermission 检查模型访问权限
// 只检查模型归属和权限,不检查用户 membership 和组织项目是否 active
// 用于 header 中没有 org id 或 project id 的场景
// 参数:
//   - ctx: 上下文
//   - modelEntity: 模型实体
//   - currentUserID: 当前用户ID
//   - inManagementMode: 是否在管理模式
//   - authClient: 权限检查客户端
//
// 返回:
//   - bool: 是否有权限
//   - error: 检查失败时的错误信息
//
//nolint:gocyclo,funlen // 函数需要处理多种 OwnerType 和权限检查场景，复杂度合理
func CheckModelAccessPermission(
	ctx context.Context,
	modelEntity *domain.ModelEntity,
	currentUserID int64,
	inManagementMode bool,
	authClient clients.AuthClient,
) (bool, error) {
	if modelEntity == nil {
		return false, commonerrors.NewRPCErrorf(
			codes.InvalidArguments,
			"model entity is nil",
		)
	}

	ownerType := types.OwnerType(modelEntity.OwnerType)

	switch ownerType {
	case types.OwnerTypePlatform:
		// 平台级共享模型：所有用户都可以访问
		return true, nil

	case types.OwnerTypeOrganization:
		// 组织级共享模型：检查用户是否有该组织的 view shared model 权限
		if modelEntity.OrganizationID == nil {
			return false, commonerrors.NewRPCErrorf(
				codes.PermissionDenied,
				"organization model missing organization ID",
			)
		}
		// 检查authClient是否为nil，避免空指针错误
		if authClient == nil {
			trace.GetLogger(ctx).Errorf(
				"CheckModelAccessPermission: authClient is nil for organization model - modelID=%s",
				modelEntity.ID.String())
			return false, commonerrors.NewRPCErrorf(
				codes.UnknownInternalError,
				"auth client is not configured",
			)
		}
		// 检查用户是否有该组织的 view shared model 权限
		err := authClient.CheckOrganizationPermissions(
			ctx,
			inManagementMode,
			currentUserID,
			*modelEntity.OrganizationID,
			domain.PermissionViewSharedModel,
		)
		if err != nil {
			// 如果是权限被拒绝，这是正常的业务逻辑，返回 false, nil
			// 如果是其他系统错误（如数据库错误），需要向上传播
			if commonerrors.IsError(err, codes.PermissionDenied) {
				return false, nil
			}
			// 系统错误，向上传播
			return false, err
		}
		return true, nil

	case types.OwnerTypeProject:
		// 项目级共享模型：检查用户是否有该项目的 view shared model 权限
		if modelEntity.ProjectID == nil {
			return false, commonerrors.NewRPCErrorf(
				codes.PermissionDenied,
				"project model missing project ID",
			)
		}
		if modelEntity.OrganizationID == nil {
			return false, commonerrors.NewRPCErrorf(
				codes.PermissionDenied,
				"project model missing organization ID",
			)
		}
		// 检查authClient是否为nil，避免空指针错误
		if authClient == nil {
			trace.GetLogger(ctx).Errorf(
				"CheckModelAccessPermission: authClient is nil for project model - modelID=%s",
				modelEntity.ID.String())
			return false, commonerrors.NewRPCErrorf(
				codes.UnknownInternalError,
				"auth client is not configured",
			)
		}
		// 检查用户是否有该项目的 view shared model 权限
		err := authClient.CheckProjectPermissions(
			ctx,
			inManagementMode,
			currentUserID,
			modelEntity.OrganizationID,
			*modelEntity.ProjectID,
			domain.PermissionViewSharedModel,
		)
		if err != nil {
			// 如果是权限被拒绝，这是正常的业务逻辑，返回 false, nil
			// 如果是其他系统错误（如数据库错误），需要向上传播
			if commonerrors.IsError(err, codes.PermissionDenied) {
				return false, nil
			}
			// 系统错误，向上传播
			return false, err
		}
		return true, nil

	case types.OwnerTypeUser:
		// 个人模型：检查所有者权限
		if modelEntity.OwnerID == nil {
			return false, commonerrors.NewRPCErrorf(
				codes.PermissionDenied,
				"user model missing owner ID",
			)
		}
		if currentUserID == 0 {
			return false, commonerrors.NewRPCErrorf(
				codes.PermissionDenied,
				"current user id is empty",
			)
		}
		// 如果owner id和当前userid一致，权限通过
		if *modelEntity.OwnerID == currentUserID {
			return true, nil
		}

		// 如果不一致，根据管理模式进行权限检查
		if !inManagementMode {
			// 非管理模式：返回没有权限
			return false, nil
		}

		// 管理模式：使用模型的 ProjectID/OrganizationID 检查权限，透传 inManagementMode 参数
		// 对于 OwnerTypeUser 模型，ProjectID 和 OrganizationID 都必须存在
		if modelEntity.ProjectID == nil {
			return false, commonerrors.NewRPCErrorf(
				codes.PermissionDenied,
				"user model missing project ID",
			)
		}
		if modelEntity.OrganizationID == nil {
			return false, commonerrors.NewRPCErrorf(
				codes.PermissionDenied,
				"user model missing organization ID",
			)
		}
		// 检查authClient是否为nil，避免空指针错误
		if authClient == nil {
			trace.GetLogger(ctx).Errorf(
				"CheckModelAccessPermission: authClient is nil for user model in management mode - modelID=%s",
				modelEntity.ID.String())
			return false, commonerrors.NewRPCErrorf(
				codes.UnknownInternalError,
				"auth client is not configured",
			)
		}
		// 使用模型的 ProjectID 和 OrganizationID 检查权限，透传 inManagementMode 参数
		err := authClient.CheckProjectPermissions(
			ctx,
			inManagementMode,
			currentUserID,
			modelEntity.OrganizationID,
			*modelEntity.ProjectID,
			domain.PermissionViewUserModel,
		)
		if err != nil {
			// 如果是权限被拒绝，这是正常的业务逻辑，返回 false, nil
			if commonerrors.IsError(err, codes.PermissionDenied) {
				return false, nil
			}
			// 系统错误，向上传播
			return false, err
		}
		return true, nil

	default:
		return false, commonerrors.NewRPCErrorf(
			codes.InvalidArguments,
			"unknown owner type: %d",
			modelEntity.OwnerType,
		)
	}
}

// CheckModelBelongsTo 检查模型是否属于当前用户
// 验证模型的组织/项目ID是否与当前用户所属的组织/项目一致
// 根据模型的ownerType进行不同的归属检查
// 参数:
//   - modelEntity: 模型实体
//   - currentUserID: 当前用户ID
//   - currentOrgUUID: 当前用户所属的组织UUID（可能为空）
//   - currentProjectUUID: 当前用户所属的项目UUID（可能为空）
//   - inManagementMode: 是否在管理模式，会传递到底层的权限检查接口
//   - authClient: 权限客户端，用于检查用户是否属于模型的组织/项目
//   - failOnNonActive: 如果组织/项目不活跃时是否返回错误
//
// 返回:
//   - error: 归属检查失败时的错误信息
//
// 注意:
//   - 如果currentOrgUUID或currentProjectUUID为空，会检查用户是否属于模型的组织/项目
//   - inManagementMode 参数会传递到底层的 IAM 权限检查接口
func CheckModelBelongsTo(
	modelEntity *domain.ModelEntity,
	currentUserID int64,
	currentOrgUUID, currentProjectUUID types.UUID,
	inManagementMode bool,
	authClient clients.AuthClient,
	failOnNonActive bool,
) error {
	ownerType := types.OwnerType(modelEntity.OwnerType)

	switch ownerType {
	case types.OwnerTypePlatform:
		// 平台级共享模型：不需要检查归属，所有用户都可以访问
		return nil

	case types.OwnerTypeOrganization:
		// 组织级共享模型：只检查组织归属
		if err := checkOrganizationBelonging(modelEntity, currentUserID, currentOrgUUID, authClient, inManagementMode, failOnNonActive); err != nil {
			return err
		}
		return nil

	case types.OwnerTypeProject:
		// 项目级共享模型：先检查项目归属，再检查组织归属
		if err := checkProjectBelonging(modelEntity, currentUserID, currentProjectUUID, authClient, inManagementMode, failOnNonActive); err != nil {
			return err
		}
		if err := checkOrganizationBelonging(modelEntity, currentUserID, currentOrgUUID, authClient, inManagementMode, failOnNonActive); err != nil {
			return err
		}
		return nil

	case types.OwnerTypeUser:
		// 个人模型：先检查所有者归属，再检查项目归属，最后检查组织归属
		if err := checkOwnerBelonging(modelEntity, currentUserID, inManagementMode); err != nil {
			return err
		}
		if err := checkProjectBelonging(modelEntity, currentUserID, currentProjectUUID, authClient, inManagementMode, failOnNonActive); err != nil {
			return err
		}
		if err := checkOrganizationBelonging(modelEntity, currentUserID, currentOrgUUID, authClient, inManagementMode, failOnNonActive); err != nil {
			return err
		}
		return nil

	default:
		// 未知类型：直接报错
		return commonerrors.NewRPCErrorf(
			codes.InvalidArguments,
			"unknown owner type: %d",
			modelEntity.OwnerType,
		)
	}
}

// checkOrganizationBelonging 检查组织归属
// 如果模型的组织ID为空，返回错误
// 如果当前用户的组织ID为空，检查用户是否属于模型的组织
// 如果两者都不为空，检查是否匹配
func checkOrganizationBelonging(
	modelEntity *domain.ModelEntity,
	currentUserID int64,
	currentOrgUUID types.UUID,
	authClient clients.AuthClient,
	inManagementMode bool,
	failOnNonActive bool,
) error {
	// 如果模型的组织ID为空，返回错误
	if modelEntity.OrganizationID == nil {
		return commonerrors.NewRPCErrorf(
			codes.PermissionDenied,
			"model organization id is empty",
		)
	}

	modelOrgUUID := *modelEntity.OrganizationID

	// 如果当前用户的组织ID为空，检查用户是否属于模型的组织
	if currentOrgUUID.IsEmpty() {
		if authClient == nil {
			return commonerrors.NewRPCErrorf(
				codes.UnknownInternalError,
				"auth client is not configured",
			)
		}
		isOrgMember, err := authClient.IsOrganizationMember(
			currentUserID,
			modelOrgUUID,
			failOnNonActive,
			inManagementMode,
		)
		if err != nil {
			return commonerrors.NewRPCErrorf(
				codes.PermissionDenied,
				"failed to check organization membership: %v",
				err,
			)
		}
		if !isOrgMember {
			return commonerrors.NewRPCErrorf(
				codes.PermissionDenied,
				"user %d is not a member of organization %s",
				currentUserID,
				modelOrgUUID.String(),
			)
		}
		return nil
	}

	// 如果组织ID不匹配，返回错误
	if modelOrgUUID != currentOrgUUID {
		return commonerrors.NewRPCErrorf(
			codes.PermissionDenied,
			"model does not belong to your organization",
		)
	}

	return nil
}

// checkProjectBelonging 检查项目归属
// 如果模型的项目ID为空，返回错误
// 如果当前用户的项目ID为空，检查用户是否属于模型的项目
// 如果两者都不为空，检查是否匹配
func checkProjectBelonging(
	modelEntity *domain.ModelEntity,
	currentUserID int64,
	currentProjectUUID types.UUID,
	authClient clients.AuthClient,
	inManagementMode bool,
	failOnNonActive bool,
) error {
	// 如果模型的项目ID为空，返回错误
	if modelEntity.ProjectID == nil {
		return commonerrors.NewRPCErrorf(
			codes.PermissionDenied,
			"model project id is empty",
		)
	}

	modelProjectUUID := *modelEntity.ProjectID

	// 如果当前用户的项目ID为空，检查用户是否属于模型的项目
	if currentProjectUUID.IsEmpty() {
		if authClient == nil {
			return commonerrors.NewRPCErrorf(
				codes.UnknownInternalError,
				"auth client is not configured",
			)
		}
		isProjectMember, err := authClient.IsProjectMember(
			currentUserID,
			modelProjectUUID,
			failOnNonActive,
			inManagementMode,
		)
		if err != nil {
			return commonerrors.NewRPCErrorf(
				codes.PermissionDenied,
				"failed to check project membership: %v",
				err,
			)
		}
		if !isProjectMember {
			return commonerrors.NewRPCErrorf(
				codes.PermissionDenied,
				"user %d is not a member of project %s",
				currentUserID,
				modelProjectUUID.String(),
			)
		}
		return nil
	}

	// 如果项目ID不匹配，返回错误
	if modelProjectUUID != currentProjectUUID {
		return commonerrors.NewRPCErrorf(
			codes.PermissionDenied,
			"model does not belong to your project",
		)
	}

	return nil
}

// checkOwnerBelonging 检查所有者归属
// 检查模型的所有者是否与当前用户匹配
// 如果 inManagementMode 为 true，跳过所有者检查, 因为管理模式不需严格一致
func checkOwnerBelonging(modelEntity *domain.ModelEntity, currentUserID int64, inManagementMode bool) error {
	// 管理模式时跳过所有者检查
	if inManagementMode {
		return nil
	}

	if modelEntity.OwnerID == nil {
		return commonerrors.NewRPCErrorf(
			codes.PermissionDenied,
			"model owner id is empty",
		)
	}

	if currentUserID == 0 {
		return commonerrors.NewRPCErrorf(
			codes.PermissionDenied,
			"current user id is empty",
		)
	}

	// 所有者ID必须与当前用户ID一致
	if *modelEntity.OwnerID != currentUserID {
		return commonerrors.NewRPCErrorf(
			codes.PermissionDenied,
			"model does not belong to you",
		)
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
	permission domain.ModelPermission,
	authClient clients.AuthClient,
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
		if err := batchCheckProjectModelPermissions(ctx, modelInfosByOwnerType.ProjectModels, userID, orgUUID, projectUUID, permission, authClient); err != nil {
			return err
		}
	}

	// 3. 检查组织模型权限（OwnerTypeOrganization）
	if len(modelInfosByOwnerType.OrganizationModels) > 0 {
		trace.GetLogger(ctx).
			Infof("Checking permissions for %d organization models", len(modelInfosByOwnerType.OrganizationModels))
		if err := batchCheckOrganizationModelPermissions(ctx, modelInfosByOwnerType.OrganizationModels, userID, orgUUID, permission, authClient); err != nil {
			return err
		}
	}

	// 4. 检查平台模型权限（OwnerTypePlatform）：平台共享不需要检查权限
	// if len(modelInfosByOwnerType.PlatformModels) > 0 {
	// 	trace.GetLogger(ctx).
	// 		Infof("Checking permissions for %d platform models", len(modelInfosByOwnerType.PlatformModels))
	// 	if err := batchCheckPlatformModelPermissions(ctx, modelInfosByOwnerType.PlatformModels, userID, permission, authClient); err != nil {
	// 		return err
	// 	}
	// }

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
	permission domain.ModelPermission,
	authClient clients.AuthClient,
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

		// 调用 CheckProjectPermissions 检查权限
		if err := authClient.CheckProjectPermissions(ctx, false, userID, &orgUUID, targetProjectID, permission); err != nil {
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
	permission domain.ModelPermission,
	authClient clients.AuthClient,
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

		// 调用 CheckOrganizationPermissions 检查权限
		if err := authClient.CheckOrganizationPermissions(ctx, false, userID, targetOrgID, permission); err != nil {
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

// checkModelAccessPermission 检查用户是否有权限访问模型
// 根据模型的OwnerType进行不同的权限检查
// 参数:
//   - ctx: 上下文
//   - modelEntity: 模型实体
//   - userID: 当前用户ID
//   - currentOrgUUID: 当前用户所属的组织UUID
//   - currentProjectUUID: 当前用户所属的项目UUID
//   - inManagementMode: 是否在管理模式
//   - authClient: 权限检查客户端
//
// 返回:
//   - error: 权限检查失败时的错误信息
//
//nolint:funlen,gocyclo // 函数包含复杂的权限检查逻辑，需要处理多种模型类型和权限场景
func checkModelAccessPermission(
	ctx context.Context,
	modelEntity *domain.ModelEntity,
	userID int64,
	currentOrgUUID, currentProjectUUID types.UUID,
	inManagementMode bool,
	authClient clients.AuthClient,
) error {
	ownerType := types.OwnerType(modelEntity.OwnerType)

	switch ownerType {
	case types.OwnerTypePlatform:
		// 平台级公开模型：不做检查，所有用户都可以访问
		return nil

	case types.OwnerTypeOrganization:
		// 组织级公开模型：检查用户在当前组织是否有view shared model权限
		if currentOrgUUID.IsEmpty() {
			return commonerrors.NewRPCErrorf(
				codes.PermissionDenied,
				"you must belong to an organization to access organization models",
			)
		}
		// 检查authClient是否为nil，避免空指针错误
		if authClient == nil {
			trace.GetLogger(ctx).Errorf(
				"checkModelAccessPermission: authClient is nil for organization model - modelID=%s",
				modelEntity.ID.String())
			return commonerrors.NewRPCErrorf(
				codes.UnknownInternalError,
				"auth client is not configured",
			)
		}
		return authClient.CheckOrganizationPermissions(
			ctx,
			inManagementMode,
			userID,
			currentOrgUUID,
			domain.PermissionViewSharedModel,
		)

	case types.OwnerTypeProject:
		// 项目级公开模型：检查用户在当前项目是否有view shared model权限
		if currentProjectUUID.IsEmpty() {
			return commonerrors.NewRPCErrorf(
				codes.PermissionDenied,
				"you must belong to a project to access project models",
			)
		}
		// 检查authClient是否为nil，避免空指针错误
		if authClient == nil {
			trace.GetLogger(ctx).Errorf(
				"checkModelAccessPermission: authClient is nil for project model - modelID=%s",
				modelEntity.ID.String())
			return commonerrors.NewRPCErrorf(
				codes.UnknownInternalError,
				"auth client is not configured",
			)
		}
		return authClient.CheckProjectPermissions(
			ctx,
			inManagementMode,
			userID,
			&currentOrgUUID,
			currentProjectUUID,
			domain.PermissionViewSharedModel,
		)

	case types.OwnerTypeUser:
		// 个人模型：检查所有者权限
		if modelEntity.OwnerID == nil {
			return commonerrors.NewRPCErrorf(
				codes.InvalidArguments,
				"user model must have owner ID",
			)
		}

		// 如果owner id和当前userid一致，权限通过
		if *modelEntity.OwnerID == userID {
			return nil
		}

		// 如果不一致，根据管理模式进行权限检查
		if !inManagementMode {
			// 非管理模式：返回没有权限
			return commonerrors.NewRPCErrorf(
				codes.PermissionDenied,
				"you do not have permission to access this user model",
			)
		}

		// 管理模式：检查是否有view user model permission
		// 检查authClient是否为nil，避免空指针错误
		if authClient == nil {
			trace.GetLogger(ctx).Errorf(
				"checkModelAccessPermission: authClient is nil for user model in management mode - modelID=%s",
				modelEntity.ID.String())
			return commonerrors.NewRPCErrorf(
				codes.UnknownInternalError,
				"auth client is not configured",
			)
		}
		if !currentProjectUUID.IsEmpty() {
			// 优先检查项目权限
			return authClient.CheckProjectPermissions(
				ctx,
				inManagementMode,
				userID,
				&currentOrgUUID,
				currentProjectUUID,
				domain.PermissionViewUserModel,
			)
		} else if !currentOrgUUID.IsEmpty() {
			// 如果没有项目，检查组织权限
			return authClient.CheckOrganizationPermissions(
				ctx,
				inManagementMode,
				userID,
				currentOrgUUID,
				domain.PermissionViewUserModel,
			)
		}
		// 如果既没有项目也没有组织，使用平台级权限检查
		isAdminUser, err := authClient.IsPlatformAdmin(ctx, userID)
		if err != nil {
			return commonerrors.NewRPCErrorf(
				codes.UnknownInternalError,
				"failed to check platform admin permission: %v",
				err,
			)
		}
		if !isAdminUser {
			return commonerrors.NewRPCErrorf(
				codes.PermissionDenied,
				"platform admin permission required to view user model",
			)
		}
		return nil

	default:
		return commonerrors.NewRPCErrorf(
			codes.InvalidArguments,
			"unsupported owner type: %s",
			ownerType.String(),
		)
	}
}

// checkModelUpdatePermission 检查用户是否有权限更新模型
// 根据模型的OwnerType进行不同的权限检查
// 参数:
//   - ctx: 上下文
//   - modelEntity: 模型实体
//   - userID: 当前用户ID
//   - currentOrgUUID: 当前用户所属的组织UUID
//   - currentProjectUUID: 当前用户所属的项目UUID
//   - inManagementMode: 是否在管理模式
//   - authClient: 权限检查客户端
//
// 返回:
//   - error: 权限检查失败时的错误信息
//
//nolint:funlen // 函数包含多种模型类型的权限检查逻辑，需要处理所有场景
func checkModelUpdatePermission(
	ctx context.Context,
	modelEntity *domain.ModelEntity,
	userID int64,
	currentOrgUUID, currentProjectUUID types.UUID,
	inManagementMode bool,
	authClient clients.AuthClient,
) error {
	ownerType := types.OwnerType(modelEntity.OwnerType)

	trace.GetLogger(ctx).
		Infof("checkModelUpdatePermission: starting - modelID=%s, ownerType=%s, userID=%d, authClient=%v",
			modelEntity.ID.String(), ownerType.String(), userID, authClient != nil)

	switch ownerType {
	case types.OwnerTypePlatform:
		// 平台级公开模型：需要验证用户是否为平台管理员
		// 检查authClient是否为nil，避免空指针错误
		if authClient == nil {
			trace.GetLogger(ctx).
				Errorf("checkModelUpdatePermission: authClient is nil for platform model - modelID=%s", modelEntity.ID.String())
			return commonerrors.NewRPCErrorf(
				codes.UnknownInternalError,
				"auth client is not configured",
			)
		}
		trace.GetLogger(ctx).
			Infof("checkModelUpdatePermission: calling IsPlatformAdmin - modelID=%s, userID=%d", modelEntity.ID.String(), userID)
		isAdminUser, err := authClient.IsPlatformAdmin(ctx, userID)
		if err != nil {
			trace.GetLogger(ctx).
				Errorf("checkModelUpdatePermission: IsPlatformAdmin failed - modelID=%s, userID=%d, error=%v", modelEntity.ID.String(), userID, err)
			return commonerrors.NewRPCErrorf(
				codes.UnknownInternalError,
				"failed to check platform admin permission: %v",
				err,
			)
		}
		trace.GetLogger(ctx).
			Infof("checkModelUpdatePermission: IsPlatformAdmin result - modelID=%s, userID=%d, isAdmin=%v", modelEntity.ID.String(), userID, isAdminUser)
		if !isAdminUser {
			trace.GetLogger(ctx).
				Warnf("checkModelUpdatePermission: permission denied - modelID=%s, userID=%d is not platform admin", modelEntity.ID.String(), userID)
			return commonerrors.NewRPCErrorf(
				codes.PermissionDenied,
				"platform admin permission required to update platform models",
			)
		}
		trace.GetLogger(ctx).
			Infof("checkModelUpdatePermission: permission granted for platform model - modelID=%s, userID=%d", modelEntity.ID.String(), userID)
		return nil

	case types.OwnerTypeOrganization:
		// 组织级公开模型：检查用户在当前组织是否有modify shared model权限
		// 检查authClient是否为nil，避免空指针错误
		if authClient == nil {
			return commonerrors.NewRPCErrorf(
				codes.UnknownInternalError,
				"auth client is not configured",
			)
		}
		if currentOrgUUID.IsEmpty() {
			return commonerrors.NewRPCErrorf(
				codes.PermissionDenied,
				"you must belong to an organization to update organization models",
			)
		}
		return authClient.CheckOrganizationPermissions(
			ctx,
			inManagementMode,
			userID,
			currentOrgUUID,
			domain.PermissionModifySharedModelMeta,
		)

	case types.OwnerTypeProject:
		// 项目级公开模型：检查用户在当前项目是否有modify shared model权限
		// 检查authClient是否为nil，避免空指针错误
		if authClient == nil {
			return commonerrors.NewRPCErrorf(
				codes.UnknownInternalError,
				"auth client is not configured",
			)
		}
		if currentProjectUUID.IsEmpty() {
			return commonerrors.NewRPCErrorf(
				codes.PermissionDenied,
				"you must belong to a project to update project models",
			)
		}
		return authClient.CheckProjectPermissions(
			ctx,
			inManagementMode,
			userID,
			&currentOrgUUID,
			currentProjectUUID,
			domain.PermissionModifySharedModelMeta,
		)

	case types.OwnerTypeUser:
		// 个人模型：检查所有者权限
		if modelEntity.OwnerID == nil {
			return commonerrors.NewRPCErrorf(
				codes.InvalidArguments,
				"user model must have owner ID",
			)
		}

		// 如果owner id和当前userid一致，权限通过
		if *modelEntity.OwnerID == userID {
			return nil
		}

		// 如果不一致，返回没有权限
		return commonerrors.NewRPCErrorf(
			codes.PermissionDenied,
			"you do not have permission to update this user model",
		)

	default:
		return commonerrors.NewRPCErrorf(
			codes.InvalidArguments,
			"unsupported owner type: %s",
			ownerType.String(),
		)
	}
}

// checkModelDeletePermission 检查用户是否有权限删除模型
// 根据模型的OwnerType进行不同的权限检查
// 参数:
//   - ctx: 上下文
//   - modelEntity: 模型实体
//   - userID: 当前用户ID
//   - currentOrgUUID: 当前用户所属的组织UUID
//   - currentProjectUUID: 当前用户所属的项目UUID
//   - inManagementMode: 是否在管理模式
//   - authClient: 权限检查客户端
//
// 返回:
//   - error: 权限检查失败时的错误信息
//
//nolint:gocyclo,funlen // 函数包含复杂的权限检查逻辑，需要处理多种模型类型和权限场景
func checkModelDeletePermission(
	ctx context.Context,
	modelEntity *domain.ModelEntity,
	userID int64,
	currentOrgUUID, currentProjectUUID types.UUID,
	inManagementMode bool,
	authClient clients.AuthClient,
) error {
	ownerType := types.OwnerType(modelEntity.OwnerType)

	switch ownerType {
	case types.OwnerTypePlatform:
		// 平台级公开模型：需要验证用户是否为平台管理员
		// 检查authClient是否为nil，避免空指针错误
		if authClient == nil {
			trace.GetLogger(ctx).Errorf(
				"checkModelDeletePermission: authClient is nil for platform model - modelID=%s",
				modelEntity.ID.String())
			return commonerrors.NewRPCErrorf(
				codes.UnknownInternalError,
				"auth client is not configured",
			)
		}
		isAdminUser, err := authClient.IsPlatformAdmin(ctx, userID)
		if err != nil {
			return commonerrors.NewRPCErrorf(
				codes.UnknownInternalError,
				"failed to check platform admin permission: %v",
				err,
			)
		}
		if !isAdminUser {
			return commonerrors.NewRPCErrorf(
				codes.PermissionDenied,
				"platform admin permission required to delete platform models",
			)
		}
		return nil

	case types.OwnerTypeOrganization:
		// 组织级公开模型：检查用户在当前组织是否有delete shared model权限
		if currentOrgUUID.IsEmpty() {
			return commonerrors.NewRPCErrorf(
				codes.PermissionDenied,
				"you must belong to an organization to delete organization models",
			)
		}
		// 检查authClient是否为nil，避免空指针错误
		if authClient == nil {
			trace.GetLogger(ctx).Errorf(
				"checkModelDeletePermission: authClient is nil for organization model - modelID=%s",
				modelEntity.ID.String())
			return commonerrors.NewRPCErrorf(
				codes.UnknownInternalError,
				"auth client is not configured",
			)
		}
		return authClient.CheckOrganizationPermissions(
			ctx,
			inManagementMode,
			userID,
			currentOrgUUID,
			domain.PermissionDeleteSharedModel,
		)

	case types.OwnerTypeProject:
		// 项目级公开模型：检查用户在当前项目是否有delete shared model权限
		if currentProjectUUID.IsEmpty() {
			return commonerrors.NewRPCErrorf(
				codes.PermissionDenied,
				"you must belong to a project to delete project models",
			)
		}
		// 检查authClient是否为nil，避免空指针错误
		if authClient == nil {
			trace.GetLogger(ctx).Errorf(
				"checkModelDeletePermission: authClient is nil for project model - modelID=%s",
				modelEntity.ID.String())
			return commonerrors.NewRPCErrorf(
				codes.UnknownInternalError,
				"auth client is not configured",
			)
		}
		return authClient.CheckProjectPermissions(
			ctx,
			inManagementMode,
			userID,
			&currentOrgUUID,
			currentProjectUUID,
			domain.PermissionDeleteSharedModel,
		)

	case types.OwnerTypeUser:
		// 个人模型：检查所有者权限
		if modelEntity.OwnerID == nil {
			return commonerrors.NewRPCErrorf(
				codes.InvalidArguments,
				"user model must have owner ID",
			)
		}

		// 如果owner id和当前userid一致，权限通过
		if *modelEntity.OwnerID == userID {
			return nil
		}

		// 如果不一致，根据管理模式进行权限检查
		if !inManagementMode {
			// 非管理模式：返回没有权限
			return commonerrors.NewRPCErrorf(
				codes.PermissionDenied,
				"you do not have permission to delete this user model",
			)
		}

		// 管理模式：检查是否有delete user model permission
		// 检查authClient是否为nil，避免空指针错误
		if authClient == nil {
			trace.GetLogger(ctx).Errorf(
				"checkModelDeletePermission: authClient is nil for user model in management mode - modelID=%s",
				modelEntity.ID.String())
			return commonerrors.NewRPCErrorf(
				codes.UnknownInternalError,
				"auth client is not configured",
			)
		}
		if !currentProjectUUID.IsEmpty() {
			// 优先检查项目权限
			return authClient.CheckProjectPermissions(
				ctx,
				inManagementMode,
				userID,
				&currentOrgUUID,
				currentProjectUUID,
				domain.PermissionDeleteUserModel,
			)
		} else if !currentOrgUUID.IsEmpty() {
			// 如果没有项目，检查组织权限
			return authClient.CheckOrganizationPermissions(
				ctx,
				inManagementMode,
				userID,
				currentOrgUUID,
				domain.PermissionDeleteUserModel,
			)
		}
		// 如果既没有项目也没有组织，使用平台级权限检查
		isAdminUser, err := authClient.IsPlatformAdmin(ctx, userID)
		if err != nil {
			return commonerrors.NewRPCErrorf(
				codes.UnknownInternalError,
				"failed to check platform admin permission: %v",
				err,
			)
		}
		if !isAdminUser {
			return commonerrors.NewRPCErrorf(
				codes.PermissionDenied,
				"platform admin permission required to delete user model",
			)
		}
		return nil

	default:
		return commonerrors.NewRPCErrorf(
			codes.InvalidArguments,
			"unsupported owner type: %s",
			ownerType.String(),
		)
	}
}

// checkModelOwnership 校验用户是否拥有模型所有权
// 仅在分享模型时调用，确保只有模型的所有者才能分享模型
//
// 参数:
//   - ctx: 请求上下文
//   - modelEntity: 模型实体
//   - userID: 调用者用户 ID
//   - authClient: 权限检查客户端
//
// 返回值:
//   - error: 权限不足或校验失败时返回错误，成功时为 nil
//
// 处理流程:
// 1. 判断模型归属类型
// 2. 用户模型要求调用者与拥有者一致
// 3. 项目或组织模型要求调用者为对应管理员
// 4. 平台模型要求调用者为平台管理员
// 5. 返回校验结果
//
//nolint:gocyclo,funlen // 函数包含复杂的权限检查逻辑，需要处理多种模型类型和权限场景
func checkModelOwnership(
	ctx context.Context,
	modelEntity *domain.ModelEntity,
	userID int64,
	authClient clients.AuthClient,
) error {
	ownerType := types.OwnerType(modelEntity.OwnerType)

	switch ownerType {
	case types.OwnerTypeUser:
		// 用户模型：检查 OwnerID 是否等于 userID
		if modelEntity.OwnerID == nil {
			return commonerrors.NewRPCErrorf(
				codes.PermissionDenied,
				"user model must have owner ID",
			)
		}
		if *modelEntity.OwnerID != userID {
			return commonerrors.NewRPCErrorf(
				codes.PermissionDenied,
				"you do not own this model",
			)
		}
		return nil

	case types.OwnerTypeProject:
		// 项目模型：检查用户是否是项目管理员
		if modelEntity.ProjectID == nil {
			return commonerrors.NewRPCErrorf(
				codes.PermissionDenied,
				"project model must have project ID",
			)
		}
		if authClient == nil {
			return commonerrors.NewRPCErrorf(
				codes.UnknownInternalError,
				"auth client is not configured",
			)
		}
		isAdmin, err := authClient.IsProjectAdmin(ctx, userID, *modelEntity.ProjectID)
		if err != nil {
			return commonerrors.NewRPCErrorf(
				codes.UnknownInternalError,
				"failed to check project admin permission: %v",
				err,
			)
		}
		if !isAdmin {
			return commonerrors.NewRPCErrorf(
				codes.PermissionDenied,
				"you are not the admin of project %s",
				modelEntity.ProjectID.String(),
			)
		}
		return nil

	case types.OwnerTypeOrganization:
		// 组织模型：检查用户是否是组织管理员
		if modelEntity.OrganizationID == nil {
			return commonerrors.NewRPCErrorf(
				codes.PermissionDenied,
				"organization model must have organization ID",
			)
		}
		if authClient == nil {
			return commonerrors.NewRPCErrorf(
				codes.UnknownInternalError,
				"auth client is not configured",
			)
		}
		isAdmin, err := authClient.IsOrganizationAdmin(ctx, userID, *modelEntity.OrganizationID)
		if err != nil {
			return commonerrors.NewRPCErrorf(
				codes.UnknownInternalError,
				"failed to check organization admin permission: %v",
				err,
			)
		}
		if !isAdmin {
			return commonerrors.NewRPCErrorf(
				codes.PermissionDenied,
				"you are not the admin of organization %s",
				modelEntity.OrganizationID.String(),
			)
		}
		return nil

	case types.OwnerTypePlatform:
		// 平台模型：检查用户是否是平台管理员
		if authClient == nil {
			return commonerrors.NewRPCErrorf(
				codes.UnknownInternalError,
				"auth client is not configured",
			)
		}
		isAdmin, err := authClient.IsPlatformAdmin(ctx, userID)
		if err != nil {
			return commonerrors.NewRPCErrorf(
				codes.UnknownInternalError,
				"failed to check platform admin permission: %v",
				err,
			)
		}
		if !isAdmin {
			return commonerrors.NewRPCErrorf(
				codes.PermissionDenied,
				"platform admin permission required to share platform models",
			)
		}
		return nil

	default:
		return commonerrors.NewRPCErrorf(
			codes.InvalidArguments,
			"unsupported owner type: %s",
			ownerType.String(),
		)
	}
}

// checkModelShareToRegionPermission 检查模型分享权限
// 根据目标分享范围和源模型类型进行权限检查
// 参数:
//   - ctx: 上下文
//   - targetShareScope: 目标分享范围
//   - targetScopeID: 目标范围ID（组织ID或项目ID）
//   - userID: 当前用户ID

//   - authClient: 权限检查客户端
//
// 返回:
//   - error: 权限检查失败时的错误信息
func checkModelShareToRegionPermission(
	ctx context.Context,
	targetShareScope string,
	targetScopeID *string,
	userID int64,
	authClient clients.AuthClient,
) error {
	switch targetShareScope {
	case types.PlatformLevel:
		// 平台级分享：不需要平台管理员权限检查，任何人都可以分享到平台
		return nil

	case types.OrganizationLevel:
		if targetScopeID == nil {
			return commonerrors.NewRPCErrorf(
				codes.InvalidArguments,
				"target organization ID is required for organization share",
			)
		}
		targetOrgUUID, parseErr := types.ParseUUID(*targetScopeID)
		if parseErr != nil {
			return commonerrors.NewRPCErrorf(
				codes.InvalidArguments,
				"invalid target organization ID: %v",
				parseErr,
			)
		}
		return authClient.CheckOrganizationPermissions(
			ctx,
			false, // 分享权限检查不使用管理模式
			userID,
			targetOrgUUID,
			domain.PermissionCreateSharedModel,
		)
	case types.ProjectLevel:
		if targetScopeID == nil {
			return commonerrors.NewRPCErrorf(
				codes.InvalidArguments,
				"target project ID is required for project share",
			)
		}
		targetProjectUUID, parseErr := types.ParseUUID(*targetScopeID)
		if parseErr != nil {
			return commonerrors.NewRPCErrorf(
				codes.InvalidArguments,
				"invalid target project ID: %v",
				parseErr,
			)
		}

		return authClient.CheckProjectPermissions(
			ctx,
			false, // 分享权限检查不使用管理模式
			userID,
			nil,
			targetProjectUUID,
			domain.PermissionCreateSharedModel,
		)

	default:
		return commonerrors.NewRPCErrorf(
			codes.InvalidArguments,
			"unsupported share scope: %s",
			targetShareScope,
		)
	}
}
