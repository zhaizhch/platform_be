package internalservice

import "gitlab.bjuci.io/platform-be/internal/common/types"

// AdminScopeInfo 汇总管理员模式下可见的组织与项目范围
// 提供访问器以便 service 层在不同场景下复用
// 内部采用去重集合避免重复插入
// 所有对外返回数据均为副本，防止调用方意外修改内部状态
type AdminScopeInfo struct {
	projectIDs        []types.UUID
	organizationIDs   []types.UUID
	projectsByOrg     map[types.UUID][]types.UUID
	projectNames      map[types.UUID]string
	organizationNames map[types.UUID]string
	projectIDSet      map[types.UUID]struct{}
	organizationIDSet map[types.UUID]struct{}
	projectsByOrgSet  map[types.UUID]map[types.UUID]struct{}
	isPlatformAdmin   bool
}

// newAdminScopeInfo 构建管理员范围信息实例
// 初始化内部映射容器以便后续收集组织与项目数据
//
// 参数:
// - 无
//
// 返回值:
// - *AdminScopeInfo: 已初始化的管理员范围信息
//
// 处理流程:
// 1. 创建组织、项目及映射所需的 map
// 2. 返回可供填充的 AdminScopeInfo 对象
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

// addOrganization 记录管理员可管理的组织范围
// 将组织 ID、名称及项目映射写入范围信息
//
// 参数:
// - id: 组织唯一标识
// - name: 组织名称
//
// 返回值:
// - 无
//
// 处理流程:
// 1. 校验参数并去重写入组织 ID
// 2. 存储组织名称
// 3. 初始化组织对应的项目集合容器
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
// - id: 项目唯一标识
// - name: 项目名称
// - organizationID: 所属组织 ID
//
// 返回值:
// - 无
//
// 处理流程:
// 1. 校验项目 ID 并去重记录
// 2. 存储项目名称
// 3. 如果存在组织 ID，则补充组织信息并挂载项目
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
// 通过内部集合判断项目是否在管理员范围内
//
// 参数:
// - id: 项目唯一标识
//
// 返回值:
// - bool: true 表示在管理员可管理范围内
//
// 处理流程:
// 1. 校验范围信息与项目 ID 是否有效
// 2. 在项目集合中查询目标项目
// 3. 返回查询结果
func (a *AdminScopeInfo) HasProject(id types.UUID) bool {
	if a == nil || id.IsEmpty() {
		return false
	}
	_, ok := a.projectIDSet[id]
	return ok
}

// HasOrganization 判断管理员是否可管理目标组织
// 通过内部集合判断组织是否在管理员范围内
//
// 参数:
// - id: 组织唯一标识
//
// 返回值:
// - bool: true 表示在管理员可管理范围内
//
// 处理流程:
// 1. 校验范围信息与组织 ID 是否有效
// 2. 在组织集合中查询目标组织
// 3. 返回查询结果
func (a *AdminScopeInfo) HasOrganization(id types.UUID) bool {
	if a == nil || id.IsEmpty() {
		return false
	}
	_, ok := a.organizationIDSet[id]
	return ok
}

// ProjectsForOrg 返回组织下可管理的项目副本
// 复制组织内的项目列表用于外部调用
//
// 参数:
// - id: 组织唯一标识
//
// 返回值:
// - []types.UUID: 组织下的项目列表副本
//
// 处理流程:
// 1. 校验范围信息与组织 ID
// 2. 获取组织对应的项目列表
// 3. 创建副本并返回
func (a *AdminScopeInfo) ProjectsForOrg(id types.UUID) []types.UUID {
	if a == nil || id.IsEmpty() {
		return nil
	}
	projects := a.projectsByOrg[id]
	if len(projects) == 0 {
		return nil
	}
	result := make([]types.UUID, len(projects))
	copy(result, projects)
	return result
}

// ProjectIDs 返回所有可管理项目 ID 的副本
// 复制管理员范围内的项目 ID 列表
//
// 参数:
// - 无
//
// 返回值:
// - []types.UUID: 项目 ID 副本，范围为空时返回 nil
//
// 处理流程:
// 1. 判空项目列表
// 2. 拷贝内部项目 ID 数据
// 3. 返回副本
func (a *AdminScopeInfo) ProjectIDs() []types.UUID {
	if a == nil || len(a.projectIDs) == 0 {
		return nil
	}
	result := make([]types.UUID, len(a.projectIDs))
	copy(result, a.projectIDs)
	return result
}

// OrganizationIDs 返回所有可管理组织 ID 的副本
// 复制管理员范围内的组织 ID 列表
//
// 参数:
// - 无
//
// 返回值:
// - []types.UUID: 组织 ID 副本，范围为空时返回 nil
//
// 处理流程:
// 1. 判空组织列表
// 2. 拷贝内部组织 ID 数据
// 3. 返回副本
func (a *AdminScopeInfo) OrganizationIDs() []types.UUID {
	if a == nil || len(a.organizationIDs) == 0 {
		return nil
	}
	result := make([]types.UUID, len(a.organizationIDs))
	copy(result, a.organizationIDs)
	return result
}

// OrganizationNames 返回组织 ID 与名称映射的副本
// 将内部维护的组织名称映射复制给调用方
//
// 参数:
// - 无
//
// 返回值:
// - map[types.UUID]string: 组织名称映射副本，范围为空时返回 nil
//
// 处理流程:
// 1. 判空组织名称映射
// 2. 构造新的映射并逐项复制
// 3. 返回复制结果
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
// 将内部维护的项目名称映射复制给调用方
//
// 参数:
// - 无
//
// 返回值:
// - map[types.UUID]string: 项目名称映射副本，范围为空时返回 nil
//
// 处理流程:
// 1. 判空项目名称映射
// 2. 构造新的映射并逐项复制
// 3. 返回复制结果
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

// IsPlatformAdmin 返回是否具备平台管理员权限
// 判断管理员范围信息中是否标记为平台管理员
//
// 参数:
// - 无
//
// 返回值:
// - bool: true 表示具备平台管理员权限
//
// 处理流程:
// 1. 校验范围信息是否为空
// 2. 返回内部平台管理员标记
func (a *AdminScopeInfo) IsPlatformAdmin() bool {
	if a == nil {
		return false
	}
	return a.isPlatformAdmin
}

// setPlatformAdmin 设置平台管理员标记
// 内部维护平台管理员权限状态
//
// 参数:
// - isAdmin: 平台管理员标记
//
// 返回值:
// - 无
//
// 处理流程:
// 1. 判空范围信息
// 2. 更新内部平台管理员标识
func (a *AdminScopeInfo) setPlatformAdmin(isAdmin bool) {
	if a == nil {
		return
	}
	a.isPlatformAdmin = isAdmin
}
