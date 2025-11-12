package jmutil

import (
	"context"

	commonapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	authz "gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/internalapi"
	apipm "gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/internalapi"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	"gorm.io/gorm"
)

// CheckViewPodAuth 验证查看Pod的权限
func CheckViewPodAuth(_ context.Context, h *common.Header, db *gorm.DB) error {
	// 根据动作和模式获取对应的权限
	mode := h.GetContext().InManagementMode
	perm := commonapi.PermissionViewProjectMeta
	if mode {
		perm = commonapi.PermissionViewUserTask
	}
	// 构建权限验证项
	permissions := make([]authz.VerifyPermissionItem, 0)

	// 否则检查项目或组织级别的权限
	context := h.GetContext()

	// 如果提供了项目ID，则检查项目级别的权限
	if context.GetProjectId() != "" {
		projectID := types.MustParseUUID(context.GetProjectId())
		permissions = append(permissions, authz.VerifyPermissionItem{
			OrgUnit: apipm.OrgUnit{
				Type: types.ProjectLevel,
				ID:   projectID,
			},
			PermissionIDs: []int64{commonapi.PermissionIDMap[perm]},
		})
	} else {
		return errors.NewRPCErrorf(codes.PermissionDenied,
			"ViewPod is not supported in non-project scope (management = %v)", mode)
	}

	// 调用IAM的接口验证权限
	hasPermission, lackedItems, err := authz.VerifyPermissions(db, h.GetUser().Id, permissions, mode, false)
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

	return nil
}

// CheckCountJobsAuth 验证查看project/org/platform元数据的权限
func CheckCountJobsAuth(_ context.Context, h *common.Header, db *gorm.DB) error {
	// 根据动作和模式获取对应的权限
	mode := h.GetContext().InManagementMode
	// 构建权限验证项
	permissions := getCountJobsPermissions(h)

	// 调用IAM的接口验证权限
	hasPermission, lackedItems, err := authz.VerifyPermissions(db, h.GetUser().Id, permissions, mode, false)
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

	return nil
}

func getCountJobsPermissions(h *common.Header) (permissions []authz.VerifyPermissionItem) {
	context := h.GetContext()

	if context.GetProjectId() != "" {
		projectID := types.MustParseUUID(context.GetProjectId())
		perm := commonapi.PermissionViewProjectMeta
		permissions = append(permissions, authz.VerifyPermissionItem{
			OrgUnit: apipm.OrgUnit{
				Type: types.ProjectLevel,
				ID:   projectID,
			},
			PermissionIDs: []int64{commonapi.PermissionIDMap[perm]},
		})
		return permissions
	}

	if context.GetOrganizationId() != "" {
		orgID := types.MustParseUUID(context.GetOrganizationId())
		perm := commonapi.PermissionViewOrganizationMeta
		permissions = append(permissions, authz.VerifyPermissionItem{
			OrgUnit: apipm.OrgUnit{
				Type: types.OrganizationLevel,
				ID:   orgID,
			},
			PermissionIDs: []int64{commonapi.PermissionIDMap[perm]},
		})
		return permissions
	}

	// 默认验证平台权限
	perm := commonapi.PermissionViewPlatform
	permissions = append(permissions, authz.VerifyPermissionItem{
		OrgUnit: apipm.OrgUnit{
			Type: types.PlatformLevel,
			ID:   commonapi.GetPlatformID(),
		},
		PermissionIDs: []int64{commonapi.PermissionIDMap[perm]},
	})
	return permissions
}
