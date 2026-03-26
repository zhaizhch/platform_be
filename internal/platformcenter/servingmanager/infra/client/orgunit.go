package client

import (
	"context"
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/projectcommon/internalapi"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	"gorm.io/gorm"
)

// isProjectInSet 检查项目ID是否在集合中
func isProjectInSet(projectID types.UUID, projectIDSet map[types.UUID]struct{}) bool {
	_, exists := projectIDSet[projectID]
	return exists
}

// collectProjectsFromChildren 从子节点中收集项目信息
// 如果提供了 projectIDSet，则只收集在集合中的项目；否则收集所有项目
func collectProjectsFromChildren(
	children []*internalapi.OrgUnitInTree,
	projs map[types.UUID]string,
	projectIDSet map[types.UUID]struct{},
) {
	for _, child := range children {
		if child.Type != types.ProjectLevel {
			continue
		}

		// 如果没有提供过滤集合，或者项目在集合中，则收集该项目
		if projectIDSet == nil || isProjectInSet(child.ID, projectIDSet) {
			projs[child.ID] = child.Name
		}
	}
}

// findOrganizationInTree 在组织树中查找指定ID的组织
func findOrganizationInTree(
	orgUnitTree []*internalapi.OrgUnitInTree,
	organizationID types.UUID,
) *internalapi.OrgUnitInTree {
	for _, orgUnit := range orgUnitTree {
		if orgUnit.Type == types.OrganizationLevel && orgUnit.ID == organizationID {
			return orgUnit
		}
	}
	return nil
}

// collectProjectFromOrgUnit 从组织单元中收集项目（如果是项目类型）
func collectProjectFromOrgUnit(
	orgUnit *internalapi.OrgUnitInTree,
	projs map[types.UUID]string,
	projectIDSet map[types.UUID]struct{},
) {
	if orgUnit.Type == types.ProjectLevel {
		if projectIDSet == nil || isProjectInSet(orgUnit.ID, projectIDSet) {
			projs[orgUnit.ID] = orgUnit.Name
		}
	}
}

// processOrganizationScope 处理组织模式下的数据收集
func processOrganizationScope(
	orgUnitTree []*internalapi.OrgUnitInTree,
	organizationID types.UUID,
	projectIDSet map[types.UUID]struct{},
) (orgs, projs map[types.UUID]string) {
	orgs = make(map[types.UUID]string, 1)
	projs = make(map[types.UUID]string)

	// 查找匹配的组织
	matchedOrg := findOrganizationInTree(orgUnitTree, organizationID)
	if matchedOrg != nil {
		// 收集组织信息
		orgs[matchedOrg.ID] = matchedOrg.Name
		// 从组织的子节点中收集项目
		collectProjectsFromChildren(matchedOrg.Children, projs, projectIDSet)
		return orgs, projs
	}

	// 如果没找到组织，尝试直接从树中收集符合条件的项目
	for _, orgUnit := range orgUnitTree {
		collectProjectFromOrgUnit(orgUnit, projs, projectIDSet)
	}

	return orgs, projs
}

// processPlatformScope 处理平台模式下的数据收集
func processPlatformScope(orgUnitTree []*internalapi.OrgUnitInTree) (orgs, projs map[types.UUID]string) {
	// 提前计算总项目数量以优化内存分配
	totalProjects := 0
	for _, orgUnit := range orgUnitTree {
		totalProjects += len(orgUnit.Children)
	}

	// 预分配精确容量
	orgs = make(map[types.UUID]string, len(orgUnitTree))
	projs = make(map[types.UUID]string, totalProjects)

	// 收集所有组织和项目（平台模式下不进行过滤）
	for _, orgUnit := range orgUnitTree {
		switch orgUnit.Type {
		case types.OrganizationLevel:
			orgs[orgUnit.ID] = orgUnit.Name
			// 收集组织的所有子项目，不进行过滤
			collectProjectsFromChildren(orgUnit.Children, projs, nil)
		case types.ProjectLevel:
			// 直接收集项目
			projs[orgUnit.ID] = orgUnit.Name
		}
	}

	return orgs, projs
}

// GetOrgUnitUserTree 获取用户或管理员模式下的组织单元树结构
//
// 该接口用于获取当前用户在用户或管理员模式下可见的组织和项目信息。
// 返回的数据仅包含用户有权限访问的组织和项目，遵循最小权限原则。
//
// 参数：
// - ctx context.Context：上下文，用于传递请求信息和超时控制
// - h *common.Header：请求头信息，包含用户身份和组织上下文
// - scopeType types.OwnerType：指定获取组织信息范围
//
// 返回值：
// - orgs map[types.UUID]string：组织ID到组织名称的映射
// - projs map[types.UUID]string：项目ID到项目名称的映射
// - err error：获取失败时的错误信息
func GetOrgUnitUserTree(
	ctx context.Context,
	h *common.Header,
	db *gorm.DB,
	scopeType types.OwnerType,
) (orgs, projs map[types.UUID]string, err error) {
	if db == nil || h == nil || h.User == nil || h.Context == nil {
		return nil, nil, fmt.Errorf("input parameters are invalid")
	}

	logger := trace.GetLogger(ctx)
	logger.Debug("[ProjectManager] fetch OrgUnit tree from project manager")

	roleMode := internalapi.OrgUnitTreeRoleModeNormalUser
	if h.Context.InManagementMode {
		roleMode = internalapi.OrgUnitTreeRoleModeManagement
	}
	orgUnitTree, err := internalapi.GetUserLocatedOrgUnitTree(db, h.User.Id, true, false, roleMode)
	if err != nil {
		logger.Errorf("[ProjectManager] failed to fetch OrgUnit tree: %v", err)
		return nil, nil, err
	}
	if len(orgUnitTree) == 0 {
		logger.Debugf("[ProjectManager] fetched empty OrgUnit tree")
	}

	// 根据scopeType决定处理逻辑
	if scopeType == types.OwnerTypeOrganization {
		organizationID := types.MustParseUUIDContainEmptyStr(h.Context.OrganizationId)
		projectIDs, err := internalapi.GetProjectIDsByOrganization(ctx, db, organizationID)
		if err != nil {
			logger.Errorf("[ProjectManager] failed to get project IDs: %v", err)
			return nil, nil, err
		}
		orgs, projs = processOrganizationScope(orgUnitTree, organizationID, projectIDs)
	} else {
		orgs, projs = processPlatformScope(orgUnitTree)
	}

	return orgs, projs, nil
}

// CheckQueueWithParentID 检查队列ID对应的组织单元的父级组织单元ID
func CheckQueueWithParentID(
	ctx context.Context,
	h *common.Header,
	db *gorm.DB,
	projectID types.UUID,
	queueID types.UUID,
) (string, error) {
	if db == nil || queueID.IsEmpty() || h == nil || h.Context == nil {
		return "", fmt.Errorf("input parameters are invalid")
	}

	logger := trace.GetLogger(ctx)
	logger.Debugf("[ProjectManager] fetch Queue %s information", queueID)

	orgUnitMap, badIDs, err := internalapi.GetOrgUnitsWithIDs(db, []*internalapi.OrgUnit{
		{
			Type: types.QueueLevel,
			ID:   queueID,
		},
	}, true)
	if err != nil {
		logger.Errorf("[ProjectManager] failed to fetch Queue %s information: %v", queueID, err)
		return "", fmt.Errorf("queue %s not available: %w", queueID, err)
	}

	if len(orgUnitMap) == 0 {
		return "", fmt.Errorf("queue %s not found, badIDs: %v", queueID, badIDs)
	}

	orgUnit := orgUnitMap[queueID.String()]
	if orgUnit.Parent == nil || orgUnit.Parent.ID != projectID {
		return "", fmt.Errorf("queue %s has no parent or parent is not project %s", queueID, projectID)
	}

	logger.Debugf("[ProjectManager] fetch Queue %s information: %s", queueID, orgUnit.Name)
	return orgUnit.Name, nil // Return the name of the queue organization unit
}
