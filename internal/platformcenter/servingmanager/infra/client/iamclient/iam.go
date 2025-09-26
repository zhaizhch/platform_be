// Package iamclient implements the IAM client.
package iamclient

import (
	"context"
	"fmt"

	commonapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/internalapi"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	"gorm.io/gorm"
)

// ModePermissions 定义模式权限结构
type ModePermissions struct {
	UserMode       string // 用户模式下的权限
	ManagementMode string // 管理模式下的权限
}

// 定义动作和IAM权限映射表，支持用户模式和管理模式的不同权限
var actionToPermissionMap = map[string]ModePermissions{
	"CreateTask": {
		UserMode:       "ViewProjectMeta",
		ManagementMode: "",
	},
	"ViewTask": {
		UserMode:       "ViewProjectMeta",
		ManagementMode: "ViewUserTask",
	},
	"ModifyTask": {
		UserMode:       "ViewProjectMeta",
		ManagementMode: "",
	},
	"StartTask": {
		UserMode:       "ViewProjectMeta",
		ManagementMode: "",
	},
	"ScaleTask": {
		UserMode:       "ViewProjectMeta",
		ManagementMode: "",
	},
	"StopTask": {
		UserMode:       "ViewProjectMeta",
		ManagementMode: "OperateUserTask",
	},
	"DeleteTask": {
		UserMode:       "ViewProjectMeta",
		ManagementMode: "OperateUserTask",
	},
	"PublishTask": {
		UserMode:       "ViewProjectMeta",
		ManagementMode: "",
	},
	"CreateService": {
		UserMode:       "CreateSharedInferenceService",
		ManagementMode: "",
	},
	"ViewService": {
		UserMode:       "ViewSharedInferenceService",
		ManagementMode: "ViewSharedInferenceService",
	},
	"ModifyService": {
		UserMode:       "",
		ManagementMode: "ModifySharedInferenceServiceMeta",
	},
	"DeleteService": {
		UserMode:       "",
		ManagementMode: "DeleteSharedInferenceService",
	},
}

// getPermissionForAction 根据动作和模式获取对应权限
// 返回值：
// - string：对应的权限名称，如果动作不存在则返回空字符串
// - bool：是否找到对应的动作权限配置
func getPermissionForAction(action string, inManagementMode bool) (string, bool) {
	permissions, exists := actionToPermissionMap[action]
	if !exists {
		return "", false
	}

	if inManagementMode {
		return permissions.ManagementMode, true
	}

	return permissions.UserMode, true
}

// CheckAuth 检查用户在当前组织单元中对指定操作的权限
//
// 该函数用于验证用户是否有权限在指定项目中执行特定操作。
// 通过调用 IAM 服务的接口来验证用户权限，支持细粒度的权限控制。
// 支持用户模式和管理模式两种权限校验模式。
//
// 参数：
// - ctx context.Context：上下文，用于传递请求信息和超时控制
// - h *common.Header：请求头信息，包含用户身份和组织上下文
// - action string：要检查的操作名称（如 "CreateTask", "ViewTask", "DeleteTask"）
// - queueID *types.UUID：队列ID，不空时检查队列级别权限
//
// 返回值：
// - error：如果用户有权限则返回 nil；如果无权限或检查失败则返回相应错误
func CheckAuth(ctx context.Context, h *common.Header, action string, queueID *types.UUID) error {
	// 根据动作和模式获取对应的权限
	permission, exists := getPermissionForAction(action, h.Context.InManagementMode)
	if !exists {
		// 如果找不到对应的权限配置，返回错误
		return errors.NewRPCError(codes.UnknownInternalError, fmt.Sprintf("not found the permission for %s", action))
	}

	// TODO - 调用IAM的接口验证权限，并在需要时转换错误返回
	// 这里应该调用实际的IAM服务来验证用户是否具有指定的权限
	_, _, _ = ctx, queueID, permission // 暂时忽略权限参数，等待实际实现
	return nil
}

// CheckPublishAuth 检查用户在当前组织单元和发布目的组织单元中对发布操作的权限
//
// 该函数用于验证用户是否有权限进行发布操作，并填充缺失字段
// 仅支持用户模式权限校验模式， 管理模式无法发布推理服务。
//
// 参数：
// - ctx context.Context：上下文，用于传递请求信息和超时控制
// - h *common.Header：请求头信息，包含用户身份和组织上下文
// - action string：要检查的操作名称
// - param *api.ServingTaskPublishParams：发布参数包含目的组织单元信息
//
// 返回值：
// - error：如果用户有权限则返回 nil；如果无权限或检查失败则返回相应错误
func CheckPublishAuth(ctx context.Context, h *common.Header, action string, param *api.ServingTaskPublishParams) error {
	// TODO - 需要同时校验源和目的权限，如果是发布到项目，还需要填充组织ID到param里
	_, _, _, _ = ctx, h, action, param
	return nil
}

// collectProjectsFromChildren 从子节点中收集项目信息
func collectProjectsFromChildren(children []*internalapi.OrgUnitInTree, projs map[types.UUID]string) {
	const projectType = string(commonapi.Project)
	for _, child := range children {
		if child.Type == projectType {
			projs[child.ID] = child.Name
		}
	}
}

// processOrganizationScope 处理组织模式下的数据收集
func processOrganizationScope(
	orgUnitTree []*internalapi.OrgUnitInTree,
	h *common.Header,
) (orgs, projs map[types.UUID]string, err error) {
	currentOrgID := types.MustParseUUIDContainEmptyStr(h.Context.OrganizationId)
	if currentOrgID.IsEmpty() {
		return nil, nil, fmt.Errorf("organization ID is not provided in header context")
	}

	// 预分配容量
	orgs = make(map[types.UUID]string, 1)
	projs = make(map[types.UUID]string)

	// 查找匹配的组织并收集其项目
	for _, orgUnit := range orgUnitTree {
		if orgUnit.ID == currentOrgID {
			orgs[orgUnit.ID] = orgUnit.Name
			collectProjectsFromChildren(orgUnit.Children, projs)
			break
		}
	}

	return orgs, projs, nil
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

	// 收集所有组织和项目
	for _, orgUnit := range orgUnitTree {
		orgs[orgUnit.ID] = orgUnit.Name
		collectProjectsFromChildren(orgUnit.Children, projs)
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
// - db *gorm.DB：数据库连接，用于获取组织单元树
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
	logger.Debug("fetch OrgUnit tree from project manager")

	orgUnitTree, err := internalapi.GetUserLocatedOrgUnitTree(db, h.User.Id, true, false, h.Context.InManagementMode)
	if err != nil {
		logger.Errorf("failed to fetch OrgUnit tree: %v", err)
		return nil, nil, err
	}

	// 根据scopeType决定处理逻辑
	if scopeType == types.OwnerTypeOrganization {
		return processOrganizationScope(orgUnitTree, h)
	}

	orgs, projs = processPlatformScope(orgUnitTree)
	return orgs, projs, nil
}
