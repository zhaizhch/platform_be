// Package clients 包含连接其他模块或服务的客户端实现
package clients

import (
	"fmt"
	"slices"

	api "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	iamAPI "gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/internalapi"
	projectAPI "gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/internalapi"

	"gorm.io/gorm"
)

// IAMClient 是与IAM服务交互的客户端，函数调用
type IAMClient struct {
	db *gorm.DB
}

// OrgUnitTreeNode 表示项目管理模块返回的组织单元树节点
// 仅保留镜像服务所需的字段，避免直接依赖内部 API 的数据结构
type OrgUnitTreeNode struct {
	Type       string
	ID         types.UUID
	Name       string
	Status     string
	ParentType string
	ParentID   types.UUID
	ParentName string
	Children   []*OrgUnitTreeNode
}

// GetUserOrgTreeForManagement 查询用户在管理模式下可见的组织单元树
// 将项目模块返回的组织树转换为本地节点结构供业务层复用
//
// 参数:
// - userID: 用户唯一标识
//
// 返回值:
// - []*OrgUnitTreeNode: 转换后的组织树节点切片，未获取到时返回 nil
// - error: 查询或转换失败时返回的错误
//
// 处理流程:
// 1. 校验客户端与 userID 是否有效
// 2. 调用项目内部 API 获取管理模式的组织单元树
// 3. 调用 convertOrgUnitTreeList 转换为本地节点结构
// 4. 返回转换结果或错误
func (c *IAMClient) GetUserOrgTreeForManagement(userID int64) ([]*OrgUnitTreeNode, error) {
	if c == nil || c.db == nil {
		return nil, fmt.Errorf("iam client is not initialized")
	}
	if userID <= 0 {
		return nil, nil
	}

	rawTree, err := projectAPI.GetUserLocatedOrgUnitTree(c.db, userID, true, false, true)
	if err != nil {
		return nil, err
	}

	return convertOrgUnitTreeList(rawTree), nil
}

// IsGlobalAdmin 判断用户是否为平台管理员
// 通过 IAM 模块校验用户是否具备平台级别的管理权限
//
// 参数:
// - userID: 用户唯一标识
//
// 返回值:
// - bool: true 表示用户具备平台管理员权限
//
// 处理流程:
// 1. 校验客户端实例与 userID 是否有效
// 2. 调用 IAM 内部 API 判断是否为全局管理员
// 3. 返回鉴权结果
func (c *IAMClient) IsGlobalAdmin(userID int64) bool {
	if c == nil || c.db == nil || userID <= 0 {
		return false
	}
	return iamAPI.IsGlobalAdmin(c.db, userID)
}

// NewIAMClient 构建 IAM 客户端
// 用于与权限系统交互
//
// 参数:
// - db: gorm DB 连接，不能为空
//
// 返回值:
// - *IAMClient: 初始化完成的客户端实例
//
// 处理流程:
// 1. 将数据库句柄保存到结构体
// 2. 返回新的 IAMClient 对象
func NewIAMClient(db *gorm.DB) *IAMClient {
	return &IAMClient{
		db: db,
	}
}

// CanCreateImageInProject 校验项目内创建镜像权限
// 判断用户在目标项目中是否具备创建镜像所需的访问权限
//
// 参数:
// - userID: 用户唯一标识
// - projectID: 项目唯一标识
// - inManagementMode: 是否以管理模式执行校验
// - failOnNonActive: 是否在组织/项目未激活时返回错误
//
// 返回值:
// - bool: true 表示具备成员权限
// - error: 调用 IAM 服务失败时返回错误
//
// 处理流程:
// 1. 构造查看项目元数据的权限校验请求
// 2. 调用 IAM 内部 API VerifyPermissions
// 3. 返回校验结果与错误
func (c *IAMClient) CanCreateImageInProject(
	userID int64,
	projectID types.UUID,
	inManagementMode bool,
	failOnNonActive bool,
) (bool, error) {
	// 构造请求参数
	permissions := []iamAPI.VerifyPermissionItem{
		{
			OrgUnit: projectAPI.OrgUnit{
				Type: api.Project,
				ID:   projectID,
			},
			PermissionIDs: []int64{
				api.PermissionIDMap[api.PermissionViewProjectMeta],
			},
		},
	}
	res, _, err := iamAPI.VerifyPermissions(
		c.db,
		userID,
		permissions,
		inManagementMode,
		failOnNonActive,
	)
	return res, err
}

// CanCreateImageInOrganization 校验组织内创建镜像权限
//
// 参数:
// - userID: 用户唯一标识
// - orgID: 组织唯一标识
// - inManagementMode: 是否以管理模式执行校验
// - failOnNonActive: 是否在组织未激活时返回错误
//
// 返回值:
// - bool: true 表示具备成员权限
// - error: 调用 IAM 服务失败时返回错误
//
// 处理流程:
// 1. 构造查看组织元数据的权限请求
// 2. 调用 VerifyPermissions 校验权限
// 3. 返回校验结果与错误
func (c *IAMClient) CanCreateImageInOrganization(
	userID int64,
	orgID types.UUID,
	inManagementMode bool,
	failOnNonActive bool,
) (bool, error) {
	// 构造请求参数
	permissions := []iamAPI.VerifyPermissionItem{
		{
			OrgUnit: projectAPI.OrgUnit{
				Type: api.Organization,
				ID:   orgID,
			},
			PermissionIDs: []int64{
				api.PermissionIDMap[api.PermissionViewOrganizationMeta],
			},
		},
	}
	res, _, err := iamAPI.VerifyPermissions(
		c.db,
		userID,
		permissions,
		inManagementMode,
		failOnNonActive,
	)
	return res, err
}

// CanManageImage 判断用户是否拥有镜像管理所需的管理员角色
// 支持平台、组织、项目等多层级
//
// 参数:
// - userID: 用户唯一标识
// - targetID: 目标组织单元 ID
// - targetType: 目标组织单元类型
//
// 返回值:
// - bool: true 表示用户拥有对应管理员角色
// - error: 查询角色信息失败时返回错误
//
// 处理流程:
// 1. 校验目标类型是否合法
// 2. 解析目标单元并获取其管理员角色 ID
// 3. 查询用户在目标单元下的角色集合并判断是否包含管理员角色
func (c *IAMClient) CanManageImage(
	userID int64,
	targetID types.UUID,
	targetType string,
) (bool, error) {
	validOrgUnitTypes := map[string]bool{
		api.Platform:     true,
		api.Organization: true,
		api.Project:      true,
		api.Queue:        true,
	}
	if !validOrgUnitTypes[targetType] {
		return false, fmt.Errorf("unsupported target type %s", targetType)
	}

	adminRoleIDs := map[string]int64{
		api.Platform:     api.RoleIDMap[api.PlatformRoleAdmin],
		api.Organization: api.RoleIDMap[api.OrganizationRoleAdmin],
		api.Project:      api.RoleIDMap[api.ProjectRoleAdmin],
	}

	currentOrgUnit := projectAPI.OrgUnit{Type: targetType, ID: targetID}
	if currentOrgUnit.Type == api.Platform && currentOrgUnit.ID.IsEmpty() {
		currentOrgUnit.ID = api.GetPlatformID()
	}

	if adminRoleID, ok := adminRoleIDs[currentOrgUnit.Type]; ok {
		roleIDs, err := iamAPI.GetUserRolesInOrgUnit(c.db, userID, currentOrgUnit)
		if err != nil {
			return false, err
		}
		if slices.Contains(roleIDs, adminRoleID) {
			return true, nil
		}
	}

	return false, nil
}

// CanShareImage 校验分享镜像权限
// 判断用户在目标范围是否拥有创建共享镜像的能力
//
// 参数:
// - userID: 用户唯一标识
// - targetID: 目标组织单元 ID
// - targetType: 组织单元类型
// - inManagementMode: 是否以管理模式校验
// - failOnNonActive: 目标未激活时是否视为失败
//
// 返回值:
// - bool: true 表示具备权限
// - error: 调用内部 API 失败时返回错误
//
// 处理流程:
// 1. 构造 PermissionCreateSharedImage 权限请求
// 2. 调用 VerifyPermissions 校验权限
// 3. 返回校验结果
func (c *IAMClient) CanShareImage(
	userID int64,
	targetID types.UUID,
	targetType string,
	inManagementMode bool,
	failOnNonActive bool,
) (bool, error) {
	// 构造请求参数
	permissions := []iamAPI.VerifyPermissionItem{
		{
			OrgUnit: projectAPI.OrgUnit{
				Type: targetType,
				ID:   targetID,
			},
			PermissionIDs: []int64{
				api.PermissionIDMap[api.PermissionCreateSharedImage],
			},
		},
	}
	res, _, err := iamAPI.VerifyPermissions(
		c.db,
		userID,
		permissions,
		inManagementMode,
		failOnNonActive,
	)
	return res, err
}

// CanDeleteSharedImage 校验删除共享镜像权限
//
// 参数:
// - userID: 用户唯一标识
// - ownerID: 镜像归属组织单元 ID
// - ownerType: 组织单元类型
// - inManagementMode: 是否以管理模式校验
// - failOnNonActive: 目标未激活时是否视为失败
//
// 返回值:
// - bool: true 表示具备权限
// - error: 调用 VerifyPermissions 失败时返回错误
//
// 处理流程:
// 1. 构造 PermissionDeleteSharedImage 权限项
// 2. 调用 IAM 校验权限
// 3. 返回结果与错误
func (c *IAMClient) CanDeleteSharedImage(
	userID int64,
	ownerID types.UUID,
	ownerType string,
	inManagementMode bool,
	failOnNonActive bool,
) (bool, error) {
	permissions := []iamAPI.VerifyPermissionItem{
		{
			OrgUnit: projectAPI.OrgUnit{
				Type: ownerType,
				ID:   ownerID,
			},
			PermissionIDs: []int64{
				api.PermissionIDMap[api.PermissionDeleteSharedImage],
			},
		},
	}
	res, _, err := iamAPI.VerifyPermissions(
		c.db,
		userID,
		permissions,
		inManagementMode,
		failOnNonActive,
	)
	return res, err
}

// CanDeleteUserImage 校验删除用户镜像权限
//
// 参数:
// - userID: 用户唯一标识
// - ownerID: 目标组织单元 ID
// - ownerType: 组织单元类型
// - inManagementMode: 是否以管理模式校验
// - failOnNonActive: 目标未激活时是否视为失败
//
// 返回值:
// - bool: true 表示具备权限
// - error: 调用 VerifyPermissions 失败时返回错误
//
// 处理流程:
// 1. 构造 PermissionDeleteUserImage 权限项
// 2. 调用 IAM 校验权限
// 3. 返回结果
func (c *IAMClient) CanDeleteUserImage(
	userID int64,
	ownerID types.UUID,
	ownerType string,
	inManagementMode bool,
	failOnNonActive bool,
) (bool, error) {
	permissions := []iamAPI.VerifyPermissionItem{
		{
			OrgUnit: projectAPI.OrgUnit{
				Type: ownerType,
				ID:   ownerID,
			},
			PermissionIDs: []int64{
				api.PermissionIDMap[api.PermissionDeleteUserImage],
			},
		},
	}
	res, _, err := iamAPI.VerifyPermissions(
		c.db,
		userID,
		permissions,
		inManagementMode,
		failOnNonActive,
	)
	return res, err
}

// CanModifySharedImageMeta 校验修改共享镜像元数据权限
//
// 参数:
// - userID: 用户唯一标识
// - ownerID: 目标组织单元 ID
// - ownerType: 组织单元类型
// - inManagementMode: 是否以管理模式校验
// - failOnNonActive: 目标未激活时是否视为失败
//
// 返回值:
// - bool: true 表示拥有元数据修改权限
// - error: 调用 VerifyPermissions 失败时返回错误
//
// 处理流程:
// 1. 构造 PermissionModifySharedImageMeta 权限项
// 2. 调用 IAM 校验权限
// 3. 返回校验结果
func (c *IAMClient) CanModifySharedImageMeta(
	userID int64,
	ownerID types.UUID,
	ownerType string,
	inManagementMode bool,
	failOnNonActive bool,
) (bool, error) {
	permissions := []iamAPI.VerifyPermissionItem{
		{
			OrgUnit: projectAPI.OrgUnit{
				Type: ownerType,
				ID:   ownerID,
			},
			PermissionIDs: []int64{
				api.PermissionIDMap[api.PermissionModifySharedImageMeta],
			},
		},
	}
	res, _, err := iamAPI.VerifyPermissions(
		c.db,
		userID,
		permissions,
		inManagementMode,
		failOnNonActive,
	)
	return res, err
}

// CanViewUserImage 校验查看用户镜像权限
//
// 参数:
// - viewerID: 查看者用户 ID
// - projectID: 项目 ID
// - inManagementMode: 是否以管理模式校验
// - failOnNonActive: 目标未激活时是否视为失败
//
// 返回值:
// - bool: true 表示具备查看权限
// - error: 调用 VerifyPermissions 失败时返回错误
//
// 处理流程:
// 1. 构造 PermissionViewUserImage 权限项
// 2. 调用 IAM 校验权限
// 3. 返回结果
func (c *IAMClient) CanViewUserImage(
	viewerID int64,
	projectID types.UUID,
	inManagementMode bool,
	failOnNonActive bool,
) (bool, error) {
	// 构造请求参数
	permissions := []iamAPI.VerifyPermissionItem{
		{
			OrgUnit: projectAPI.OrgUnit{
				Type: api.Project,
				ID:   projectID,
			},
			PermissionIDs: []int64{
				api.PermissionIDMap[api.PermissionViewUserImage],
			},
		},
	}
	res, _, err := iamAPI.VerifyPermissions(
		c.db,
		viewerID,
		permissions,
		inManagementMode,
		failOnNonActive,
	)
	return res, err
}

// CanViewSharedImage 校验查看共享镜像权限
//
// 参数:
// - viewerID: 查看者用户 ID
// - ownerID: 镜像归属组织单元 ID
// - ownerType: 组织单元类型
// - inManagementMode: 是否以管理模式校验
// - failOnNonActive: 目标未激活时是否视为失败
//
// 返回值:
// - bool: true 表示具备权限
// - error: 调用 VerifyPermissions 失败时返回错误
//
// 处理流程:
// 1. 构造 PermissionViewSharedImage 权限项
// 2. 调用 IAM 校验权限
// 3. 返回结果
func (c *IAMClient) CanViewSharedImage(
	viewerID int64,
	ownerID types.UUID,
	ownerType string,
	inManagementMode bool,
	failOnNonActive bool,
) (bool, error) {
	// 构造请求参数
	permissions := []iamAPI.VerifyPermissionItem{
		{
			OrgUnit: projectAPI.OrgUnit{
				Type: ownerType,
				ID:   ownerID,
			},
			PermissionIDs: []int64{
				api.PermissionIDMap[api.PermissionViewSharedImage],
			},
		},
	}
	res, _, err := iamAPI.VerifyPermissions(
		c.db,
		viewerID,
		permissions,
		inManagementMode,
		failOnNonActive,
	)
	return res, err
}

// GetOrgIDForProject 查询项目所属组织
//
// 参数:
// - projectID: 项目唯一标识
//
// 返回值:
// - types.UUID: 组织唯一标识
// - error: 查询或校验失败时返回错误
//
// 处理流程:
// 1. 校验 client 和 projectID 合法性
// 2. 获取项目的父组织单元
// 3. 校验父单元类型并返回组织 ID
func (c *IAMClient) GetOrgIDForProject(projectID types.UUID) (types.UUID, error) {
	if c == nil || c.db == nil {
		return types.UUID{}, fmt.Errorf("iam client db is nil")
	}
	if projectID.IsEmpty() {
		return types.UUID{}, fmt.Errorf("project id cannot be empty")
	}

	parentOrgUnit, err := projectAPI.GetParentOrgUnit(c.db, &projectAPI.OrgUnit{
		Type: api.Project,
		ID:   projectID,
	})
	if err != nil {
		return types.UUID{}, fmt.Errorf(
			"failed to get parent organization for project %s: %w",
			projectID,
			err,
		)
	}

	if parentOrgUnit == nil {
		return types.UUID{}, fmt.Errorf("project %s has no parent organization", projectID)
	}

	if parentOrgUnit.Type != api.Organization {
		return types.UUID{}, fmt.Errorf(
			"unexpected parent type %s for project %s",
			parentOrgUnit.Type,
			projectID,
		)
	}

	if parentOrgUnit.ID.IsEmpty() {
		return types.UUID{}, fmt.Errorf("empty organization id for project %s", projectID)
	}

	return parentOrgUnit.ID, nil
}

// GetOrgUnitIDNameMap 获取可访问镜像的组织/项目名称
//
// 参数:
// - userID: 用户唯一标识
// - inManagementMode: 是否以管理模式执行查询
//
// 返回值:
// - map[string]string: 组织/项目 ID 与名称映射
// - error: 查询失败时返回错误
//
// 处理流程:
// 1. 获取用户具备查看共享镜像权限的组织单元集合
// 2. 去重并查询对应的组织单元信息
// 3. 汇总 ID 与名称并返回
func (c *IAMClient) GetOrgUnitIDNameMap(
	userID int64,
	inManagementMode bool,
) (map[string]string, error) {
	permissionID := api.PermissionIDMap[api.PermissionViewSharedImage]
	orgUnits, err := iamAPI.GetOrgUnitsUserHasPermission(
		c.db,
		userID,
		permissionID,
		inManagementMode,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch org units for user %d: %w", userID, err)
	}

	uniqueUnits := collectUniqueOrgUnits(orgUnits)
	if len(uniqueUnits) == 0 {
		return nil, nil
	}

	orgUnitInfo, _, err := projectAPI.GetOrgUnitsWithIDs(c.db, uniqueUnits, false)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch org unit details: %w", err)
	}

	result := make(map[string]string, len(orgUnitInfo))
	for _, unit := range uniqueUnits {
		if unit == nil {
			continue
		}
		id := unit.ID.String()
		if id == "" {
			continue
		}
		if info, ok := orgUnitInfo[id]; ok && info != nil {
			result[id] = info.Name
		} else {
			result[id] = ""
		}
	}

	if len(result) == 0 {
		return nil, nil
	}

	return result, nil
}

// GetUserDisplayNameMap 查询用户显示名称映射
//
// 参数:
// - userIDs: 待查询的用户 ID 列表
//
// 返回值:
// - map[int64]string: 用户 ID 与显示名称映射
// - error: 查询失败时返回错误
//
// 处理流程:
// 1. 去重过滤空 ID 列表
// 2. 调用 IAM 内部 API 获取用户信息
// 3. 构建展示名称映射并返回
func (c *IAMClient) GetUserDisplayNameMap(userIDs []int64) (map[int64]string, error) {
	uniqueIDs := deduplicateInt64(userIDs)
	if len(uniqueIDs) == 0 {
		return nil, nil
	}

	users, err := iamAPI.GetUsersSimplifiedInfo(c.db, uniqueIDs, true)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch user infos: %w", err)
	}

	if len(users) == 0 {
		return nil, nil
	}

	result := make(map[int64]string, len(users))
	for id, info := range users {
		if info == nil {
			continue
		}
		name := info.DisplayName
		if name == "" {
			name = info.Username
		}
		if name == "" {
			continue
		}
		result[id] = name
	}

	if len(result) == 0 {
		return nil, nil
	}

	return result, nil
}

// convertOrgUnitTreeList 将项目模块的组织树列表转换为 IAM 客户端的节点表示
//
// 参数:
// - nodes: 项目模块返回的组织树节点切片
//
// 返回值:
// - []*OrgUnitTreeNode: 转换后的组织树节点切片，空输入时返回 nil
//
// 处理流程:
// 1. 判空并初始化结果切片
// 2. 逐个节点调用 convertOrgUnitTree 进行转换
// 3. 过滤掉转换失败的节点
// 4. 返回转换后的节点列表
func convertOrgUnitTreeList(nodes []*projectAPI.OrgUnitInTree) []*OrgUnitTreeNode {
	if len(nodes) == 0 {
		return nil
	}

	result := make([]*OrgUnitTreeNode, 0, len(nodes))
	for _, node := range nodes {
		if converted := convertOrgUnitTree(node); converted != nil {
			result = append(result, converted)
		}
	}

	if len(result) == 0 {
		return nil
	}

	return result
}

// convertOrgUnitTree 将项目模块的组织树节点转换为 IAM 客户端节点
//
// 参数:
// - node: 项目模块返回的组织树节点
//
// 返回值:
// - *OrgUnitTreeNode: 转换后的节点，输入为空时返回 nil
//
// 处理流程:
// 1. 判空并创建目标节点结构
// 2. 拷贝节点自身及父级的关键信息
// 3. 递归转换子节点并挂载到目标节点
// 4. 返回构建完成的节点
func convertOrgUnitTree(node *projectAPI.OrgUnitInTree) *OrgUnitTreeNode {
	if node == nil {
		return nil
	}

	converted := &OrgUnitTreeNode{
		Type:   node.Type,
		ID:     node.ID,
		Name:   node.Name,
		Status: node.Status,
	}

	if node.Parent != nil {
		converted.ParentType = node.Parent.Type
		converted.ParentID = node.Parent.ID
		converted.ParentName = node.Parent.Name
	}

	if len(node.Children) > 0 {
		converted.Children = make([]*OrgUnitTreeNode, 0, len(node.Children))
		for _, child := range node.Children {
			if childNode := convertOrgUnitTree(child); childNode != nil {
				converted.Children = append(converted.Children, childNode)
			}
		}
	}

	return converted
}

// collectUniqueOrgUnits 去重组织单元列表
//
// 参数:
// - orgUnits: 组织单元数组
//
// 返回值:
// - []*projectAPI.OrgUnit: 去重后的组织单元切片
//
// 处理流程:
// 1. 遍历输入并按类型过滤组织/项目
// 2. 使用 map 记录唯一键避免重复
// 3. 返回去重后的结果
func collectUniqueOrgUnits(orgUnits []*projectAPI.OrgUnit) []*projectAPI.OrgUnit {
	if len(orgUnits) == 0 {
		return nil
	}

	seen := make(map[string]struct{}, len(orgUnits))
	unique := make([]*projectAPI.OrgUnit, 0, len(orgUnits))

	for _, unit := range orgUnits {
		if unit == nil {
			continue
		}

		if unit.Type != api.Organization && unit.Type != api.Project {
			continue
		}

		id := unit.ID.String()
		if id == "" {
			continue
		}

		key := unit.Type + ":" + id
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		unique = append(unique, &projectAPI.OrgUnit{Type: unit.Type, ID: unit.ID})
	}

	if len(unique) == 0 {
		return nil
	}

	return unique
}

// deduplicateInt64 去重整数切片
//
// 参数:
// - ids: 待去重的整数列表
//
// 返回值:
// - []int64: 去重后的整数切片
//
// 处理流程:
// 1. 使用 map 记录已见过的 ID
// 2. 跳过 0 或重复值
// 3. 返回唯一列表
func deduplicateInt64(ids []int64) []int64 {
	if len(ids) == 0 {
		return nil
	}

	seen := make(map[int64]struct{}, len(ids))
	unique := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id == 0 {
			continue
		}
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		unique = append(unique, id)
	}

	if len(unique) == 0 {
		return nil
	}

	return unique
}
