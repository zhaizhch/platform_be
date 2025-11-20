// Package service quota manager related service
package service

import (
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/internalapi"
	apipm "gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/internalapi"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	"go.uber.org/zap"
)

var (
	// ViewAction the action related to view. eg: list, get
	ViewAction = "view"
	// EditAction the action related to edit. eg: update
	EditAction = "edit"
	// ViewMetaAction the action related to view meta info.
	ViewMetaAction = "view_meta"
)

func getPermissionIDs(action string, entityType string) []int64 {
	switch action {
	case ViewAction:
		switch entityType {
		case types.PlatformLevel:
			return []int64{int64(api.PermissionViewPlatform)}
		case types.OrganizationLevel:
			return []int64{int64(api.PermissionViewOrganization)}
		case types.ProjectLevel:
			return []int64{int64(api.PermissionViewProject)}
		case types.QueueLevel:
			return []int64{int64(api.PermissionViewQueue)}
		case types.UserLevel:
			return []int64{int64(api.PermissionViewMember)}
		}
	case EditAction:
		switch entityType {
		case types.PlatformLevel:
			return []int64{int64(api.PermissionModifyPlatform)}
		case types.OrganizationLevel:
			return []int64{int64(api.PermissionModifyOrganizationQuota)}
		case types.ProjectLevel:
			return []int64{int64(api.PermissionModifyProjectQuota)}
		case types.QueueLevel:
			return []int64{int64(api.PermissionModifyQueueQuota)}
		case types.UserLevel:
			return []int64{int64(api.PermissionManageMember)}
		}
	case ViewMetaAction:
		if entityType == types.ProjectLevel {
			return []int64{int64(api.PermissionViewProjectMeta)}
		}
	}
	return []int64{}
}

func (s *QuotaManagerService) getOrgUnit(entityID types.UUID,
	entityType string,
	action string,
) (apipm.OrgUnit, error) {
	if entityType == types.PlatformLevel {
		entityID = api.GetPlatformID()
	}
	// 如果是查看项目/组织/平台的配额，则直接使用该实体作为权限检查的org-unit
	// 如果是修改项目/组织的配额，则使用该实体的上级作为权限检查的org-unit
	// 因为修改项目/组织配额的权限是赋予给上级组织的
	// 平台的上级是平台本身
	// 注意：队列（计算配额）的上级是项目，用户（存储配额）的上级也是项目
	if action == ViewAction || action == ViewMetaAction || entityType == types.PlatformLevel {
		return apipm.OrgUnit{
			Type: entityType,
			ID:   entityID,
		}, nil
	} else if entityType != types.UserLevel {
		orgUnitMap, badIDs, err := apipm.GetOrgUnitsWithIDs(s.db, []*apipm.OrgUnit{
			{
				Type: entityType,
				ID:   entityID,
			},
		}, true)
		if len(badIDs) > 0 || err != nil {
			zap.S().Errorf("getOrgUnit GetOrgUnitsWithIDs failed, badIDs: %v, err: %v", badIDs, err)
			return apipm.OrgUnit{}, fmt.Errorf("getOrgUnit GetOrgUnitsWithIDs failed, badIDs: %v, err: %w",
				badIDs, err)
		}
		// PM那边没有平台相关的结构，所以这里需要特殊处理，否则.Parent会是空
		if entityType == types.OrganizationLevel {
			return apipm.OrgUnit{
				Type: types.PlatformLevel,
				ID:   api.GetPlatformID(),
			}, nil
		}
		return apipm.OrgUnit{
			Type: orgUnitMap[entityID.String()].Parent.Type,
			ID:   orgUnitMap[entityID.String()].Parent.ID,
		}, nil
	}
	return apipm.OrgUnit{
		Type: types.ProjectLevel,
		ID:   entityID,
	}, nil
}

func (s *QuotaManagerService) auth(header *pbcommon.Header,
	entityID types.UUID,
	entityType string,
	action string,
) bool {
	permissionIDs := getPermissionIDs(action, entityType)
	userID := header.GetUser().GetId()
	inManagementMode := header.GetContext().InManagementMode
	if entityType == types.PlatformLevel {
		entityID = api.GetPlatformID()
	}
	orgUnit, err := s.getOrgUnit(entityID, entityType, action)
	if err != nil {
		zap.S().Errorf("auth user %d on %s %s for action %s: get org unit failed, %v",
			userID, entityType, entityID, action, err)
		return false
	}
	hasPermission, lackedPermissions, err := internalapi.VerifyPermissions(s.db, userID,
		[]internalapi.VerifyPermissionItem{
			{
				OrgUnit:       orgUnit,
				PermissionIDs: permissionIDs,
			},
		}, inManagementMode, false)
	if !hasPermission {
		zap.S().Errorf("auth user %d on %s %s for action %s: hasPermission=%v, lackedPermissions=%v, err=%v",
			userID, entityType, entityID, action, hasPermission, lackedPermissions, err)
	}
	return hasPermission
}
