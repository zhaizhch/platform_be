package client

import (
	"context"

	commonapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	authz "gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/internalapi"
	apipm "gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/internalapi"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	"gorm.io/gorm"
)

// ModePermissions 定义模式权限结构
type ModePermissions struct {
	UserMode        commonapi.PlatformPermission // 用户模式下的权限
	ManagementMode  commonapi.PlatformPermission // 管理模式下的权限
	FailOnNonActive bool
}

// 定义动作和IAM权限映射表，支持用户模式和管理模式的不同权限
var actionToPermissionMap = map[string]ModePermissions{
	"CreateTask": {
		UserMode:        commonapi.PermissionUseQueueQuota,
		ManagementMode:  0,
		FailOnNonActive: true,
	},
	"CreateTask.Privileged": {
		UserMode:        commonapi.PermissionUseQueueHighPriorityQuota,
		ManagementMode:  0,
		FailOnNonActive: true,
	},
	"ViewTask": {
		UserMode:       commonapi.PermissionViewProjectMeta,
		ManagementMode: commonapi.PermissionViewUserTask,
	},
	"ModifyTask": {
		UserMode:        commonapi.PermissionUseQueueQuota,
		ManagementMode:  0,
		FailOnNonActive: true,
	},
	"ModifyTask.Privileged": {
		UserMode:        commonapi.PermissionUseQueueHighPriorityQuota,
		ManagementMode:  0,
		FailOnNonActive: true,
	},
	"StartTask": {
		UserMode:        commonapi.PermissionUseQueueQuota,
		ManagementMode:  0,
		FailOnNonActive: true,
	},
	"StartTask.Privileged": {
		UserMode:        commonapi.PermissionUseQueueHighPriorityQuota,
		ManagementMode:  0,
		FailOnNonActive: true,
	},
	"ScaleTask": {
		UserMode:        commonapi.PermissionUseQueueQuota,
		ManagementMode:  0,
		FailOnNonActive: true,
	},
	"ScaleTask.Privileged": {
		UserMode:        commonapi.PermissionUseQueueHighPriorityQuota,
		ManagementMode:  0,
		FailOnNonActive: true,
	},
	"StopTask": {
		UserMode:       commonapi.PermissionViewProjectMeta,
		ManagementMode: commonapi.PermissionOperateUserTask,
	},
	"DeleteTask": {
		UserMode:       commonapi.PermissionViewProjectMeta,
		ManagementMode: commonapi.PermissionOperateUserTask,
	},
	"PublishTask": {
		UserMode:        commonapi.PermissionViewProjectMeta,
		ManagementMode:  0,
		FailOnNonActive: true,
	},
	"CreateService": {
		UserMode:        commonapi.PermissionCreateSharedInferenceService,
		ManagementMode:  0,
		FailOnNonActive: true,
	},
	"ViewService": {
		UserMode:       commonapi.PermissionViewSharedInferenceService,
		ManagementMode: commonapi.PermissionModifySharedInferenceServiceMeta,
	},
	"ModifyService": {
		UserMode:       0,
		ManagementMode: commonapi.PermissionModifySharedInferenceServiceMeta,
	},
	"DeleteService": {
		UserMode:       0,
		ManagementMode: commonapi.PermissionDeleteSharedInferenceService,
	},
}

// getPermissionForAction 根据动作和模式获取对应权限
// 返回值：
// - commonapi.PlatformPermission：对应的权限名称，如果动作不存在则返回0
// - bool：是否校验组织单元的active状态
func getPermissionForAction(action string, inManagementMode bool) (commonapi.PlatformPermission, bool) {
	permissions, exists := actionToPermissionMap[action]
	if !exists {
		return 0, false
	}

	if inManagementMode {
		return permissions.ManagementMode, permissions.FailOnNonActive
	}

	return permissions.UserMode, permissions.FailOnNonActive
}

// CheckAuth 检查用户在当前组织单元中对指定操作的权限
//
// 该函数用于验证用户是否有权限在指定组织单元中执行特定操作。
// 通过调用 IAM 服务的接口来验证用户权限，支持细粒度的权限控制。
// 支持用户模式和管理模式两种权限校验模式。调用方必须保证header中包含正确的组织单元信息。
//
// 参数：
// - ctx context.Context：上下文，用于传递请求信息和超时控制
// - h *common.Header：请求头信息，包含用户身份和组织上下文
// - db *gorm.DB：数据库实例
// - action string：要检查的操作名称（如 "CreateTask", "ViewTask", "DeleteTask" 或 "ViewService.Organization"）
// - queueID *types.UUID：队列ID，不空时检查队列级别权限
//
// 返回值：
// - error：如果用户有权限则返回 nil；如果无权限或检查失败则返回相应错误
func CheckAuth(ctx context.Context, h *common.Header, db *gorm.DB, action string, queueID *types.UUID) error {
	// 根据动作和模式获取对应的权限
	mode := h.GetContext().InManagementMode
	permission, failOnNonActive := getPermissionForAction(action, mode)
	if permission == 0 {
		// 如果权限为0，则权限验证错误
		return errors.NewRPCErrorf(codes.PermissionDenied,
			"the operation  %s is not supported in this mode (management = %v)", action, mode)
	}

	logger := trace.GetLogger(ctx)
	// 构建权限验证项
	permissions := make([]authz.VerifyPermissionItem, 0)

	// 如果提供了队列ID，则检查队列级别的权限
	if queueID != nil && !queueID.IsEmpty() {
		logger.Debugf("[AuthManager] verify permission %s on Queue %s", permission, queueID)
		permissions = append(permissions, authz.VerifyPermissionItem{
			OrgUnit: apipm.OrgUnit{
				Type: types.QueueLevel,
				ID:   *queueID,
			},
			PermissionIDs: []int64{commonapi.PermissionIDMap[permission]},
		})
	} else {
		// 检查 action 是否以 .Organization 结尾
		// 如果包含，则检查组织级别权限；否则检查项目级别权限
		orgID, projID, scopeType := types.ExtractScopeTypeFromHeader(h)

		if scopeType == types.OwnerTypeOrganization {
			// 组织级别权限检查
			logger.Debugf("[AuthManager] verify permission %s on Organization %s", permission, orgID)
			permissions = append(permissions, authz.VerifyPermissionItem{
				OrgUnit: apipm.OrgUnit{
					Type: types.OrganizationLevel,
					ID:   orgID,
				},
				PermissionIDs: []int64{commonapi.PermissionIDMap[permission]},
			})
		} else if scopeType == types.OwnerTypeProject {
			// 项目级别权限检查（默认）
			logger.Debugf("[AuthManager] verify permission %s on Project %s", permission, projID)
			permissions = append(permissions, authz.VerifyPermissionItem{
				OrgUnit: apipm.OrgUnit{
					Type: types.ProjectLevel,
					ID:   projID,
				},
				PermissionIDs: []int64{commonapi.PermissionIDMap[permission]},
			})
		} else {
			// 平台级别权限检查 (目前直接忽略，在业务层继续考验权限)
			logger.Debugf("[AuthManager] ignore the permission %s on Platform", permission)
			return nil
		}
	}

	// 调用IAM的接口验证权限
	hasPermission, lackedItems, err := authz.VerifyPermissions(db, h.GetUser().Id, permissions, mode, failOnNonActive)
	if err != nil {
		return errors.NewRPCErrorf(codes.PermissionDenied, "failed to verify permissions: %v", err)
	}

	// 如果没有权限，返回相应的错误
	if !hasPermission {
		if len(lackedItems) > 0 {
			lackedItem := lackedItems[0]
			return errors.NewRPCErrorf(codes.PermissionDenied,
				"user lacks permission %s on %s %s",
				lackedItem.PermissionNames[0], lackedItem.OrgUnit.Type, lackedItem.OrgUnit.ID)
		}
		return errors.NewRPCError(codes.PermissionDenied, "user lacks required permissions")
	}

	logger.Debug("[AuthManager] verify permission successfully")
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
// - db *gorm.DB：数据库实例
// - action string：要检查的操作名称
// - param *api.ServingTaskPublishParams：发布参数包含目的组织单元信息
//
// 返回值：
// - error：如果用户有权限则返回 nil；如果无权限或检查失败则返回相应错误
func CheckPublishAuth(
	ctx context.Context,
	h *common.Header,
	db *gorm.DB,
	action string,
	param *api.ServingTaskPublishParams,
) error {
	// 根据动作和模式获取对应的权限
	mode := h.GetContext().InManagementMode
	permission, failOnNonActive := getPermissionForAction(action, mode)
	if permission == 0 {
		// 如果权限为0，则权限验证错误
		return errors.NewRPCErrorf(codes.PermissionDenied,
			"the operation  %s is not supported in this mode (management = %v)", action, mode)
	}

	logger := trace.GetLogger(ctx)
	// 构建权限验证项
	permissions := make([]authz.VerifyPermissionItem, 0)
	context := h.GetContext()

	// 1. 验证源组织权限 - 用户在当前项目中的发布权限
	projectID := types.MustParseUUID(context.GetProjectId())
	logger.Debugf("[AuthManager] verify source permission on Project %s", projectID)
	permissions = append(permissions, authz.VerifyPermissionItem{
		OrgUnit: apipm.OrgUnit{
			Type: types.ProjectLevel,
			ID:   projectID,
		},
		PermissionIDs: []int64{commonapi.PermissionIDMap[permission]},
	})

	// 2. 验证目标组织权限 - 用户对目标组织的创建共享推理服务权限
	targetPermission := commonapi.PermissionCreateSharedInferenceService
	var targetOrgUnit apipm.OrgUnit

	switch param.ScopeType {
	case types.OwnerTypeProject:
		// 发布到项目，需要验证对目标项目的创建共享推理服务权限
		if param.ProjectID.IsEmpty() {
			return errors.NewRPCErrorf(codes.InvalidArguments, "project ID is required when publishing to project")
		}
		targetOrgUnit = apipm.OrgUnit{
			Type: types.ProjectLevel,
			ID:   param.ProjectID,
		}
		OrgUnits, err := apipm.GetAncestorOrgUnits(db, &targetOrgUnit)
		if err != nil {
			return errors.NewRPCErrorf(codes.InvalidArguments, "failed to get ancestor org units: %v", err)
		}
		for _, orgUnit := range OrgUnits {
			param.OrganizationID = orgUnit.ID
		}

	case types.OwnerTypeOrganization:
		// 发布到组织，需要验证对目标组织的创建共享推理服务权限
		if param.OrganizationID.IsEmpty() {
			return errors.NewRPCErrorf(
				codes.InvalidArguments,
				"organization ID is required when publishing to organization",
			)
		}
		targetOrgUnit = apipm.OrgUnit{
			Type: types.OrganizationLevel,
			ID:   param.OrganizationID,
		}

	case types.OwnerTypePlatform:
		// 发布到平台，需要验证对平台的创建共享推理服务权限
		targetOrgUnit = apipm.OrgUnit{
			Type: types.PlatformLevel,
			ID:   types.UUID{}, // 平台级别不需要具体ID
		}

	default:
		return errors.NewRPCErrorf(codes.InvalidArguments, "unsupported target scope type: %v", param.ScopeType)
	}

	// TODO - 先禁用，目前IAM不支持分享到平台鉴权 （但这是个写权限， 后期考虑支持）
	if param.ScopeType != types.OwnerTypePlatform {
		logger.Debugf("[AuthManager] verify target permission on %s %s", targetOrgUnit.Type, targetOrgUnit.ID)
		permissions = append(permissions, authz.VerifyPermissionItem{
			OrgUnit:       targetOrgUnit,
			PermissionIDs: []int64{commonapi.PermissionIDMap[targetPermission]},
		})
	}

	// 3. 调用IAM的接口验证权限
	hasPermission, lackedItems, err := authz.VerifyPermissions(db, h.GetUser().Id, permissions, mode, failOnNonActive)
	if err != nil {
		return errors.NewRPCErrorf(codes.PermissionDenied, "failed to verify permissions: %v", err)
	}

	// 4. 如果没有权限，返回相应的错误
	if !hasPermission {
		if len(lackedItems) > 0 {
			lackedItem := lackedItems[0]
			return errors.NewRPCErrorf(codes.PermissionDenied,
				"user lacks permission %s on %s %s",
				lackedItem.PermissionNames[0], lackedItem.OrgUnit.Type, lackedItem.OrgUnit.ID)
		}
		return errors.NewRPCError(codes.PermissionDenied, "user lacks required permissions")
	}

	logger.Debug("[AuthManager] verify publish permission successfully")
	return nil
}

// CheckPlatformAuth 检查用户在平台级别对指定推理服务操作的权限
//
// 该函数用于验证用户是否有权限在平台级别执行特定操作。
// 仅支持管理模式的操作。
//
// 参数：
// - ctx context.Context：上下文，用于传递请求信息和超时控制
// - h *common.Header：请求头信息，包含用户身份和组织上下文
// - db *gorm.DB：数据库实例
// - action string：要检查的操作名称
//
// 返回值：
// - error：如果用户有权限则返回 nil；如果无权限或检查失败则返回相应错误
func CheckPlatformAuth(ctx context.Context, h *common.Header, db *gorm.DB, action string) error {
	_, _ = ctx, action // 暂时不使用ctx和action参数
	// 如果用户不是平台管理员，则返回权限拒绝
	// workround: 目前只能使用该接口，因为IAM并绑定对应权限到平台管理员的role上
	if !authz.IsGlobalAdmin(db, h.GetUser().Id) {
		return errors.NewRPCErrorf(codes.PermissionDenied, "user is not a platform admin")
	}

	return nil
}

// GetNamesByUserIDs 根据用户ID列表获取用户名称
func GetNamesByUserIDs(ctx context.Context, db *gorm.DB, userIDs []int64) (names map[int64]string, err error) {
	logger := trace.GetLogger(ctx)
	result, err := authz.GetUsersSimplifiedInfo(db, userIDs, false)
	if err != nil {
		logger.Errorf("[AuthManager] failed to fetch names on User: %v", err)
		return nil, err
	}

	names = make(map[int64]string)
	for _, user := range result {
		names[user.ID] = user.DisplayName
	}
	logger.Debugf("[AuthManager] fetch names successfully: %v", names)
	return names, err
}
