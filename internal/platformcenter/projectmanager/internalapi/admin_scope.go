package internalapi

import (
	"context"
	"fmt"

	apicommon "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"

	"gorm.io/gorm"
)

// AdminScope 定义管理员范围的对外访问接口
// 提供镜像等模块所需的管理范围只读能力
type AdminScope interface {
	// HasProject 判断用户是否可管理目标项目
	//
	// 参数:
	// - id: 目标项目 ID
	//
	// 返回值:
	// - bool: true 表示用户具备目标项目的管理权限
	HasProject(id types.UUID) bool

	// HasOrganization 判断用户是否可管理目标组织
	//
	// 参数:
	// - id: 目标组织 ID
	//
	// 返回值:
	// - bool: true 表示用户具备目标组织的管理权限
	HasOrganization(id types.UUID) bool

	// ProjectsForOrg 返回指定组织下用户可管理的项目ID列表的副本
	// 防止调用方修改内部切片导致数据污染
	//
	// 参数:
	// - id: 组织 ID
	//
	// 返回值:
	// - []types.UUID: 组织下项目 ID 列表，若无则返回 nil
	ProjectsForOrg(id types.UUID) []types.UUID

	// ProjectIDs 返回用户可管理的所有项目 ID 列表的副本
	//
	// 参数:
	// - 无
	//
	// 返回值:
	// - []types.UUID: 用户可管理的项目 ID 列表
	ProjectIDs() []types.UUID

	// OrganizationIDs 返回用户所有可管理组织 ID 列表的副本
	//
	// 参数:
	// - 无
	//
	// 返回值:
	// - []types.UUID: 用户可管理的组织 ID 列表
	OrganizationIDs() []types.UUID

	// OrganizationNames 返回组织 ID 与名称映射的副本
	// 用于界面展示或日志输出
	//
	// 参数:
	// - 无
	//
	// 返回值:
	// - map[types.UUID]string: 组织 ID 对应的名称映射
	OrganizationNames() map[types.UUID]string

	// ProjectNames 返回项目 ID 与名称映射的副本
	// 支撑前端展示管理员可管理的项目名称
	//
	// 参数:
	// - 无
	//
	// 返回值:
	// - map[types.UUID]string: 项目 ID 到名称的映射
	ProjectNames() map[types.UUID]string
}

// AdminScopeInfo 汇总管理员模式下用户可见的组织与项目范围
type AdminScopeInfo struct {
	db                *gorm.DB
	projectIDs        []types.UUID
	organizationIDs   []types.UUID
	projectsByOrg     map[types.UUID][]types.UUID
	projectNames      map[types.UUID]string
	organizationNames map[types.UUID]string
	projectIDSet      map[types.UUID]struct{}
	organizationIDSet map[types.UUID]struct{}
	projectsByOrgSet  map[types.UUID]map[types.UUID]struct{}
}

// newAdminScopeInfo 初始化管理员范围内部存储
// 返回空范围实例供构建流程填充
//
// 参数:
// - 无
//
// 返回值:
// - *AdminScopeInfo: 预初始化完成的管理员范围实例
//
// 处理流程:
// 1. 创建去重集合与映射存储结构
// 2. 返回指向新范围的指针
// 3. 供内部函数按需填充数据
func newAdminScopeInfo() *AdminScopeInfo {
	return &AdminScopeInfo{
		projectsByOrg:     make(map[types.UUID][]types.UUID),
		projectNames:      make(map[types.UUID]string),
		organizationNames: make(map[types.UUID]string),
		projectIDSet:      make(map[types.UUID]struct{}),
		organizationIDSet: make(map[types.UUID]struct{}),
		projectsByOrgSet:  make(map[types.UUID]map[types.UUID]struct{}),
	}
}

// NewAdminScopeInfo 构建管理员范围信息实例
// 统一从数据库加载组织树并转换为范围数据
//
// 参数:
// - db: gorm 数据库连接实例，可为 nil 表示返回空范围
// - userID: 用户 ID，当小于等于 0 时返回空范围
//
// 返回值:
// - AdminScope: 构建完成的管理员范围接口实现
// - error: 查询组织树失败时返回错误
//
// 处理流程:
// 1. 当 db 或 userID 非法时直接返回空范围
// 2. 调用 GetUserOrgTreeForManagement 获取管理模式组织树
// 3. 构建 AdminScope 并返回
func NewAdminScopeInfo(db *gorm.DB, userID int64) (AdminScope, error) {
	scope := newAdminScopeInfo()
	scope.db = db
	if db == nil || userID <= 0 {
		return scope, nil
	}

	tree, err := GetUserOrgTreeForManagement(db, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to get org tree for management: %w", err)
	}

	built := BuildAdminScopeFromOrgTree(tree)
	if info, ok := built.(*AdminScopeInfo); ok {
		info.db = db
	}
	return built, nil
}

// addOrganization 记录管理员可管理的组织范围
// 将组织 ID、名称及项目映射写入范围信息
//
// 参数:
// - id: 组织 ID
// - name: 组织名称，允许为空
//
// 返回值:
// - 无
//
// 处理流程:
// 1. 校验范围实例与组织 ID 合法性
// 2. 去重后写入 ID、名称及项目映射
// 3. 确保关联项目映射表已初始化
func (a *AdminScopeInfo) addOrganization(id types.UUID, name string) {
	if a == nil || id.IsEmpty() {
		return
	}
	if _, exists := a.organizationIDSet[id]; !exists {
		a.organizationIDSet[id] = struct{}{}
		a.organizationIDs = append(a.organizationIDs, id)
	}
	if name != "" {
		a.organizationNames[id] = name
	}
	if _, ok := a.projectsByOrg[id]; !ok {
		a.projectsByOrg[id] = []types.UUID{}
	}
	if _, ok := a.projectsByOrgSet[id]; !ok {
		a.projectsByOrgSet[id] = make(map[types.UUID]struct{})
	}
}

// addProject 记录管理员可管理的项目范围
// 同步维护项目名称及其所属组织的映射关系
//
// 参数:
// - id: 项目 ID
// - name: 项目名称
// - organizationID: 所属组织 ID，可为空
//
// 返回值:
// - 无
//
// 处理流程:
// 1. 校验项目 ID 合法性
// 2. 去重并记录项目基本信息
// 3. 若组织有效则建立组织与项目的关联
func (a *AdminScopeInfo) addProject(id types.UUID, name string, organizationID types.UUID) {
	if a == nil || id.IsEmpty() {
		return
	}
	if _, exists := a.projectIDSet[id]; !exists {
		a.projectIDSet[id] = struct{}{}
		a.projectIDs = append(a.projectIDs, id)
	}
	if name != "" {
		a.projectNames[id] = name
	}
	if !organizationID.IsEmpty() {
		a.addOrganization(organizationID, "")
		if _, ok := a.projectsByOrgSet[organizationID][id]; !ok {
			a.projectsByOrg[organizationID] = append(a.projectsByOrg[organizationID], id)
			a.projectsByOrgSet[organizationID][id] = struct{}{}
		}
	}
}

// HasProject 判断管理员是否可管理目标项目
// 通过项目去重集合确认权限覆盖范围
//
// 参数:
// - id: 目标项目 ID
//
// 返回值:
// - bool: true 表示管理员具备目标项目的管理权限
//
// 处理流程:
// 1. 校验范围实例与项目 ID 合法性
// 2. 查询项目去重集合是否包含目标 ID
// 3. 返回判断结果
func (a *AdminScopeInfo) HasProject(id types.UUID) bool {
	if a == nil || id.IsEmpty() {
		return false
	}
	_, ok := a.projectIDSet[id]
	return ok
}

// HasOrganization 判断管理员是否可管理目标组织
// 通过组织去重集合确认管理员权限
//
// 参数:
// - id: 目标组织 ID
//
// 返回值:
// - bool: true 表示管理员具备目标组织的管理权限
//
// 处理流程:
// 1. 校验范围实例与组织 ID 合法性
// 2. 查询组织去重集合是否包含目标 ID
// 3. 返回判断结果
func (a *AdminScopeInfo) HasOrganization(id types.UUID) bool {
	if a == nil || id.IsEmpty() {
		return false
	}
	_, ok := a.organizationIDSet[id]
	return ok
}

// ProjectsForOrg 返回组织下可管理的项目副本
// 防止调用方修改内部切片导致数据污染
//
// 参数:
// - id: 组织 ID
//
// 返回值:
// - []types.UUID: 组织下项目 ID 列表，若无则返回 nil
//
// 处理流程:
// 1. 校验范围实例与组织 ID
// 2. 获取组织关联的项目切片
// 3. 拷贝数据后返回副本
func (a *AdminScopeInfo) ProjectsForOrg(id types.UUID) []types.UUID {
	if a == nil || id.IsEmpty() {
		return nil
	}

	if _, ok := a.organizationIDSet[id]; ok {
		projects := a.projectsByOrg[id]
		if len(projects) == 0 {
			return nil
		}
		result := make([]types.UUID, len(projects))
		copy(result, projects)
		return result
	}

	if a.db == nil || len(a.projectIDs) == 0 {
		return nil
	}

	// Query latest projects for organizations not tracked in the scope snapshot.
	projectMap, err := GetProjectIDsByOrganization(context.Background(), a.db, id)
	if err != nil || len(projectMap) == 0 {
		return nil
	}

	result := make([]types.UUID, 0, len(projectMap))
	for _, projectID := range a.projectIDs {
		if _, exists := projectMap[projectID]; exists {
			result = append(result, projectID)
		}
	}

	if len(result) == 0 {
		return nil
	}
	return result
}

// ProjectIDs 返回所有可管理项目 ID 的副本
// 供调用方快速判断项目权限范围
//
// 参数:
// - 无
//
// 返回值:
// - []types.UUID: 管理员可管理的项目 ID 列表
//
// 处理流程:
// 1. 校验范围实例与项目列表是否为空
// 2. 拷贝内部项目 ID 切片
// 3. 返回副本避免外部修改
func (a *AdminScopeInfo) ProjectIDs() []types.UUID {
	if a == nil || len(a.projectIDs) == 0 {
		return nil
	}
	result := make([]types.UUID, len(a.projectIDs))
	copy(result, a.projectIDs)
	return result
}

// OrganizationIDs 返回所有可管理组织 ID 的副本
// 提供组织级权限判定所需的数据
//
// 参数:
// - 无
//
// 返回值:
// - []types.UUID: 管理员可管理的组织 ID 列表
//
// 处理流程:
// 1. 校验范围实例与组织列表是否为空
// 2. 拷贝内部组织 ID 列表
// 3. 返回副本以避免外部修改
func (a *AdminScopeInfo) OrganizationIDs() []types.UUID {
	if a == nil || len(a.organizationIDs) == 0 {
		return nil
	}
	result := make([]types.UUID, len(a.organizationIDs))
	copy(result, a.organizationIDs)
	return result
}

// OrganizationNames 返回组织 ID 与名称映射的副本
// 用于界面展示或日志输出
//
// 参数:
// - 无
//
// 返回值:
// - map[types.UUID]string: 组织 ID 对应的名称映射
//
// 处理流程:
// 1. 校验范围实例与映射是否为空
// 2. 拷贝内部映射到新字典
// 3. 返回副本避免对内部状态造成影响
func (a *AdminScopeInfo) OrganizationNames() map[types.UUID]string {
	if a == nil || len(a.organizationNames) == 0 {
		return nil
	}
	result := make(map[types.UUID]string, len(a.organizationNames))
	for id, name := range a.organizationNames {
		result[id] = name
	}
	return result
}

// ProjectNames 返回项目 ID 与名称映射的副本
// 支撑前端展示管理员可管理的项目名称
//
// 参数:
// - 无
//
// 返回值:
// - map[types.UUID]string: 项目 ID 到名称的映射
//
// 处理流程:
// 1. 校验范围实例与映射是否为空
// 2. 拷贝内部映射到新字典
// 3. 返回副本防止调用方修改内部状态
func (a *AdminScopeInfo) ProjectNames() map[types.UUID]string {
	if a == nil || len(a.projectNames) == 0 {
		return nil
	}
	result := make(map[types.UUID]string, len(a.projectNames))
	for id, name := range a.projectNames {
		result[id] = name
	}
	return result
}

// GetUserOrgTreeForManagement 查询用户在管理模式下的组织树
// 等价于从组织顶点返回组织-项目结构，不包含队列信息
func GetUserOrgTreeForManagement(db *gorm.DB, userID int64) ([]*OrgUnitInTree, error) {
	return GetUserLocatedOrgUnitTree(db, userID, true, false, true)
}

// BuildAdminScopeFromOrgTree 根据组织树构建管理员范围信息
// tree 参数应为管理模式下返回的组织/项目结构
//
// 参数:
// - tree: 管理模式组织树
//
// 返回值:
// - AdminScope: 构建完成的管理员范围信息
//
// 处理流程:
// 1. 初始化空范围并准备 DFS 遍历
// 2. 遍历组织树填充组织与项目数据
// 3. 返回范围信息
func BuildAdminScopeFromOrgTree(tree []*OrgUnitInTree) AdminScope {
	scope := newAdminScopeInfo()
	if len(tree) == 0 {
		return scope
	}

	var walk func(node *OrgUnitInTree, parentOrg types.UUID, parentOrgName string)
	walk = func(node *OrgUnitInTree, parentOrg types.UUID, parentOrgName string) {
		if node == nil {
			return
		}
		switch node.Type {
		case apicommon.Organization:
			currentOrg := node.ID
			scope.addOrganization(currentOrg, node.Name)
			for _, child := range node.Children {
				walk(child, currentOrg, node.Name)
			}
		case apicommon.Project:
			orgID := parentOrg
			orgName := parentOrgName
			if orgID.IsEmpty() && node.Parent != nil && node.Parent.Type == apicommon.Organization {
				orgID = node.Parent.ID
				orgName = node.Parent.Name
			}
			if !orgID.IsEmpty() && orgName != "" {
				scope.addOrganization(orgID, orgName)
			}
			scope.addProject(node.ID, node.Name, orgID)
			for _, child := range node.Children {
				walk(child, orgID, orgName)
			}
		default:
			for _, child := range node.Children {
				walk(child, parentOrg, parentOrgName)
			}
		}
	}

	for _, root := range tree {
		walk(root, types.UUID{}, "")
	}
	return scope
}
