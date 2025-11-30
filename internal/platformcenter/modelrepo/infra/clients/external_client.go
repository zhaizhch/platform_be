// Package clients 实现统一的外部服务客户端
package clients

import (
	"context"
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	commonerrors "gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	apiauth "gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/internalapi"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/domain"
	projectapi "gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/dbmodel"
	apipm "gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/internalapi"

	"gorm.io/gorm"
)

// realExternalClient 统一外部服务客户端的实际实现
//
// 该结构体组合了各个子模块的客户端，提供统一的接口访问。
// 遵循组合优于继承的设计原则，通过组合实现接口的统一。
type realExternalClient struct {
	db *gorm.DB
}

// 确保 realExternalClient 实现了所有子接口
var (
	_ ProjectManagerClient = (*realExternalClient)(nil)
	_ AuthClient           = (*realExternalClient)(nil)
)

// NewExternalClient 创建新的外部服务客户端实例
//
// 参数：
// - db: 数据库连接，用于需要数据库访问的外部接口
//
// 返回值：
// - ExternalClient：外部服务客户端接口的实现
func NewExternalClient(db *gorm.DB) ExternalClient {
	return &realExternalClient{
		db: db,
	}
}

// ===========================================
// ProjectManagerClient 接口实现
// ===========================================

// GetProjectsWithIDs 根据项目ID列表获取项目信息
func (c *realExternalClient) GetProjectsWithIDs(
	ctx context.Context,
	projectIDs []types.UUID,
) ([]*projectapi.SimplifiedOrgUnitInfo, error) {
	_ = ctx
	if len(projectIDs) == 0 {
		return nil, nil
	}

	// 使用ProjectManagementDBModel获取项目信息
	pmDBModel := dbmodel.NewDBModel(c.db)
	projects, err := pmDBModel.GetProjectsWithIDs(projectIDs)
	if err != nil {
		return nil, err
	}

	// 转换为客户端接口格式
	result := make([]*projectapi.SimplifiedOrgUnitInfo, 0, len(projects))
	for _, project := range projects {
		result = append(result, &projectapi.SimplifiedOrgUnitInfo{
			ID:       project.ID,
			Name:     project.Name,
			Status:   project.Status,
			ParentID: project.ParentID,
			OwnerID:  project.OwnerID,
		})
	}

	return result, nil
}

// CheckProjectActive 检查项目是否处于活跃状态
func (c *realExternalClient) CheckProjectActive(ctx context.Context, projectUUID types.UUID) (bool, error) {
	_ = ctx
	// 构造项目组织单元
	orgUnit := apipm.OrgUnit{
		Type: types.ProjectLevel,
		ID:   projectUUID,
	}
	// 调用 IsOrgUnitActive 检查项目状态
	return apipm.IsOrgUnitActive(c.db, orgUnit)
}

// CheckOrganizationActive 检查组织是否处于活跃状态
func (c *realExternalClient) CheckOrganizationActive(ctx context.Context, organizationUUID types.UUID) (bool, error) {
	_ = ctx
	// 构造组织单元
	orgUnit := apipm.OrgUnit{
		Type: types.OrganizationLevel,
		ID:   organizationUUID,
	}
	// 调用 IsOrgUnitActive 检查组织状态
	return apipm.IsOrgUnitActive(c.db, orgUnit)
}

// BatchGetOrgUnitNames 批量获取组织和项目名称
func (c *realExternalClient) BatchGetOrgUnitNames(
	ctx context.Context,
	orgIDs, projectIDs map[string]bool,
) (orgNames map[string]string, projectNames map[string]string, err error) {
	orgNames = make(map[string]string)
	projectNames = make(map[string]string)

	if len(orgIDs) == 0 && len(projectIDs) == 0 {
		return orgNames, projectNames, nil
	}

	// 构建OrgUnit列表用于批量查询
	orgUnits := make([]*apipm.OrgUnit, 0, len(orgIDs)+len(projectIDs))

	// 添加组织ID到查询列表
	for orgID := range orgIDs {
		uuid, parseErr := types.ParseUUID(orgID)
		if parseErr != nil {
			// 记录解析错误但继续处理其他ID
			continue
		}
		orgUnits = append(orgUnits, &apipm.OrgUnit{
			Type: types.OrganizationLevel,
			ID:   uuid,
		})
	}

	// 添加项目ID到查询列表
	for projectID := range projectIDs {
		uuid, parseErr := types.ParseUUID(projectID)
		if parseErr != nil {
			// 记录解析错误但继续处理其他ID
			continue
		}
		orgUnits = append(orgUnits, &apipm.OrgUnit{
			Type: types.ProjectLevel,
			ID:   uuid,
		})
	}

	// 如果没有有效的ID，直接返回
	if len(orgUnits) == 0 {
		return orgNames, projectNames, nil
	}

	// 调用ProjectManager的GetOrgUnitsWithIDs接口进行批量查询
	// returnParent设为false，因为我们只需要名称信息
	orgUnitMap, badIDs, err := apipm.GetOrgUnitsWithIDs(c.db, orgUnits, false)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to get org unit names: %w", err)
	}

	// 处理查询结果，将组织名称和项目名称分别存储到对应的map中
	for id, orgUnit := range orgUnitMap {
		switch orgUnit.Type {
		case types.OrganizationLevel:
			orgNames[id] = orgUnit.Name
		case types.ProjectLevel:
			projectNames[id] = orgUnit.Name
		}
	}

	// 记录未找到的ID（可选，用于调试）
	if len(badIDs) > 0 {
		trace.GetLogger(ctx).Errorf("[EXTERNAL_CLIENT] failed to get org unit names: badIDs: %v", badIDs)
	}

	return orgNames, projectNames, nil
}

// ===========================================
// AuthClient 接口实现
// ===========================================

// GetOrgUnitsUserHasPermission 获取用户有指定权限的组织单元列表
func (c *realExternalClient) GetOrgUnitsUserHasPermission(
	ctx context.Context,
	userID int64,
	permissionID int64,
	inManagementMode bool,
) ([]*apipm.OrgUnit, error) {
	_ = ctx

	// 直接调用 internalapi.GetOrgUnitsUserHasPermission
	return apiauth.GetOrgUnitsUserHasPermission(c.db, userID, permissionID, inManagementMode)
}

// IsProjectMember 检查用户是否是项目成员
func (c *realExternalClient) IsProjectMember(userID int64, projectID types.UUID, failOnNonActive bool) (bool, error) {
	// 构造请求参数
	inManagementMode := false
	permissions := []apiauth.VerifyPermissionItem{
		{
			OrgUnit: apipm.OrgUnit{
				Type: types.ProjectLevel,
				ID:   projectID,
			},
			PermissionIDs: []int64{
				api.PermissionIDMap[api.PermissionViewProjectMeta],
			},
		},
	}
	res, _, err := apiauth.VerifyPermissions(c.db, userID, permissions, inManagementMode, failOnNonActive)
	return res, err
}

// IsOrganizationMember 检查用户是否是组织成员
func (c *realExternalClient) IsOrganizationMember(
	userID int64,
	organizationID types.UUID,
	failOnNonActive bool,
) (bool, error) {
	// 构造请求参数
	inManagementMode := false
	permissions := []apiauth.VerifyPermissionItem{
		{
			OrgUnit: apipm.OrgUnit{
				Type: types.OrganizationLevel,
				ID:   organizationID,
			},
			PermissionIDs: []int64{
				api.PermissionIDMap[api.PermissionViewOrganizationMeta],
			},
		},
	}
	res, _, err := apiauth.VerifyPermissions(c.db, userID, permissions, inManagementMode, failOnNonActive)
	return res, err
}

// GetUserOrganizationsWithPermission 获取用户有指定权限的组织列表
func (c *realExternalClient) GetUserOrganizationsWithPermission(
	ctx context.Context,
	userID int64,
	permission domain.ModelPermission,
) ([]types.UUID, error) {
	// 根据权限类型获取权限ID
	permissionID, found := getPermissionID(permission)
	if !found {
		return []types.UUID{}, nil
	}

	orgUnits, err := c.GetOrgUnitsUserHasPermission(ctx, userID, permissionID, false)
	if err != nil {
		return nil, err
	}

	// 过滤出组织类型的组织单元
	var result []types.UUID
	for _, orgUnit := range orgUnits {
		if orgUnit.Type == types.OrganizationLevel {
			result = append(result, orgUnit.ID)
		}
	}
	return result, nil
}

// GetUserProjectsWithPermission 获取用户有指定权限的项目列表
func (c *realExternalClient) GetUserProjectsWithPermission(
	ctx context.Context,
	userID int64,
	permission domain.ModelPermission,
) ([]types.UUID, error) {
	// 根据权限类型获取权限ID
	permissionID, found := getPermissionID(permission)
	if !found {
		return []types.UUID{}, nil
	}

	orgUnits, err := c.GetOrgUnitsUserHasPermission(ctx, userID, permissionID, false)
	if err != nil {
		return nil, err
	}

	// 过滤出项目类型的组织单元
	var result []types.UUID
	for _, orgUnit := range orgUnits {
		if orgUnit.Type == types.ProjectLevel {
			result = append(result, orgUnit.ID)
		}
	}
	return result, nil
}

// GetUserAccessibleProjects 获取用户可访问的项目列表
// 这是一个快速接口，固定使用 PermissionViewProjectMeta 权限
func (c *realExternalClient) GetUserAccessibleProjects(ctx context.Context, userID int64) ([]types.UUID, error) {
	return c.GetUserProjectsWithPermission(ctx, userID, domain.PermissionViewProjectMeta)
}

// GetUserAccessibleOrganizations 获取用户可访问的组织列表
// 这是一个快速接口，固定使用 PermissionViewOrganizationMeta 权限
func (c *realExternalClient) GetUserAccessibleOrganizations(ctx context.Context, userID int64) ([]types.UUID, error) {
	return c.GetUserOrganizationsWithPermission(ctx, userID, domain.PermissionViewOrganizationMeta)
}

// checkUserHasAdminRole 检查用户是否在指定组织单元中拥有管理员角色
// 这是一个通用的辅助函数，用于检查用户是否拥有指定的管理员角色
//
// 参数:
//   - userID: 用户ID
//   - orgUnit: 组织单元（平台/组织/项目）
//   - adminRoleID: 管理员角色ID
//   - orgUnitType: 组织单元类型名称，用于错误消息
//
// 返回:
//   - bool: 是否拥有管理员角色
//   - error: 查询失败时的错误信息
func (c *realExternalClient) checkUserHasAdminRole(
	userID int64,
	orgUnit apipm.OrgUnit,
	adminRoleID int64,
	orgUnitType string,
) (bool, error) {
	// 获取用户在指定组织单元中的角色
	roles, err := apiauth.GetUserRolesInOrgUnit(c.db, userID, orgUnit)
	if err != nil {
		return false, fmt.Errorf("failed to get user roles in %s: %w", orgUnitType, err)
	}

	// 检查是否包含管理员角色
	for _, roleID := range roles {
		if roleID == adminRoleID {
			return true, nil
		}
	}

	return false, nil
}

// IsPlatformAdmin 检查用户是否为平台管理员
// 通过调用 GetUserRolesInOrgUnit 获取用户的全局角色，检查是否包含 admin 角色
func (c *realExternalClient) IsPlatformAdmin(ctx context.Context, userID int64) (bool, error) {
	_ = ctx
	// 构造平台级别的组织单元
	platformOrgUnit := apipm.OrgUnit{
		Type: "platform",
		ID:   types.UUID{}, // 平台级别不需要具体的ID
	}

	// 使用通用函数检查管理员角色
	adminRoleID := api.RoleIDMap[api.PlatformRoleAdmin]
	return c.checkUserHasAdminRole(userID, platformOrgUnit, adminRoleID, "platform")
}

// IsProjectAdmin 检查用户是否为项目管理员
// 通过调用 GetUserRolesInOrgUnit 获取用户在项目中的角色，检查是否包含项目管理员角色
func (c *realExternalClient) IsProjectAdmin(ctx context.Context, userID int64, projectID types.UUID) (bool, error) {
	_ = ctx
	// 构造项目级别的组织单元
	projectOrgUnit := apipm.OrgUnit{
		Type: types.ProjectLevel,
		ID:   projectID,
	}

	// 使用通用函数检查管理员角色
	adminRoleID := api.RoleIDMap[api.ProjectRoleAdmin]
	return c.checkUserHasAdminRole(userID, projectOrgUnit, adminRoleID, "project")
}

// IsOrganizationAdmin 检查用户是否为组织管理员
// 通过调用 GetUserRolesInOrgUnit 获取用户在组织中的角色，检查是否包含组织管理员角色
func (c *realExternalClient) IsOrganizationAdmin(ctx context.Context, userID int64, orgID types.UUID) (bool, error) {
	_ = ctx
	// 构造组织级别的组织单元
	orgUnit := apipm.OrgUnit{
		Type: types.OrganizationLevel,
		ID:   orgID,
	}

	// 使用通用函数检查管理员角色
	adminRoleID := api.RoleIDMap[api.OrganizationRoleAdmin]
	return c.checkUserHasAdminRole(userID, orgUnit, adminRoleID, "organization")
}

// getPermissionID 根据权限类型获取权限ID
func getPermissionID(permission domain.ModelPermission) (int64, bool) {
	switch permission {
	case domain.PermissionViewSharedModel:
		return api.PermissionIDMap[api.PermissionViewSharedModel], true
	case domain.PermissionCreateSharedModel:
		return api.PermissionIDMap[api.PermissionCreateSharedModel], true
	case domain.PermissionModifySharedModelMeta:
		return api.PermissionIDMap[api.PermissionModifySharedModelMeta], true
	case domain.PermissionDeleteSharedModel:
		return api.PermissionIDMap[api.PermissionDeleteSharedModel], true
	case domain.PermissionViewUserModel:
		return api.PermissionIDMap[api.PermissionViewUserModel], true
	case domain.PermissionDeleteUserModel:
		return api.PermissionIDMap[api.PermissionDeleteUserModel], true
	case domain.PermissionViewProjectMeta:
		return api.PermissionIDMap[api.PermissionViewProjectMeta], true
	case domain.PermissionViewOrganizationMeta:
		return api.PermissionIDMap[api.PermissionViewOrganizationMeta], true
	default:
		return 0, false
	}
}

// CheckProjectPermissions 检查项目级别的权限
func (c *realExternalClient) CheckProjectPermissions(
	ctx context.Context,
	inManagementMode bool,
	userID int64,
	orgID *types.UUID,
	projectID types.UUID,
	permission domain.ModelPermission,
) error {
	// 根据权限类型获取权限ID
	permissionID, found := getPermissionID(permission)
	if !found {
		// 对于未知权限，跳过检查
		return nil
	}

	// 检查用户在当前项目的权限
	allowedOrgUnits, err := c.GetOrgUnitsUserHasPermission(ctx, userID, permissionID, inManagementMode)
	if err != nil {
		return fmt.Errorf("failed to check project permission: %w", err)
	}

	// 验证当前项目是否在允许的列表中
	hasOrgPermission := true // 默认通过，如果传了orgID才检查
	hasProjectPermission := false

	for _, orgUnit := range allowedOrgUnits {
		// 如果传了orgID，检查组织权限
		if orgID != nil && orgUnit.Type == types.OrganizationLevel && orgUnit.ID == *orgID {
			hasOrgPermission = true
		}
		// 检查项目权限
		if orgUnit.Type == types.ProjectLevel && orgUnit.ID == projectID {
			hasProjectPermission = true
		}
	}

	// 如果传了orgID，需要检查组织权限
	if orgID != nil && !hasOrgPermission {
		return commonerrors.NewRPCErrorf(codes.PermissionDenied, "no permission in organization %s", orgID.String())
	}
	// 项目权限必须检查
	if !hasProjectPermission {
		return commonerrors.NewRPCErrorf(codes.PermissionDenied, "no permission in project %s", projectID.String())
	}

	return nil
}

// CheckOrganizationPermissions 检查组织级别的权限
func (c *realExternalClient) CheckOrganizationPermissions(
	ctx context.Context,
	inManagementMode bool,
	userID int64,
	orgID types.UUID,
	permission domain.ModelPermission,
) error {
	// 根据权限类型获取权限ID
	permissionID, found := getPermissionID(permission)
	if !found {
		// 对于未知权限，跳过检查
		return nil
	}

	// 检查用户在当前组织的权限
	allowedOrgUnits, err := c.GetOrgUnitsUserHasPermission(ctx, userID, permissionID, inManagementMode)
	if err != nil {
		return fmt.Errorf("failed to check organization permission: %w", err)
	}

	// 验证当前组织是否在允许的列表中
	hasPermission := false
	for _, orgUnit := range allowedOrgUnits {
		if orgUnit.Type == types.OrganizationLevel && orgUnit.ID == orgID {
			hasPermission = true
			break
		}
	}
	if !hasPermission {
		return commonerrors.NewRPCErrorf(codes.PermissionDenied, "no permission in organization %s", orgID.String())
	}

	return nil
}

// ResolveAdminScope 汇总管理员模式可访问的组织与项目范围
func (c *realExternalClient) ResolveAdminScope(userID int64) (apipm.AdminScope, error) {
	if c == nil || c.db == nil || userID <= 0 {
		return apipm.NewAdminScopeInfo(nil, 0)
	}
	return apipm.NewAdminScopeInfo(c.db, userID)
}
