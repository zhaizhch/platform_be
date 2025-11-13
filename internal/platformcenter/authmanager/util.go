package authmanager

import (
	apicommon "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/internalapi"
	apipm "gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/internalapi"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	"go.uber.org/zap"
)

func getRoleInfoFromIDs(roleIDs []int64) []*api.RoleSimplifiedInfo {
	roleInfo := make([]*api.RoleSimplifiedInfo, len(roleIDs))
	for index, roleID := range roleIDs {
		roleBasicInfo := apicommon.RoleInfoMap[roleID]
		roleInfo[index] = &api.RoleSimplifiedInfo{
			RoleID:          roleBasicInfo.Id,
			RoleName:        roleBasicInfo.Name,
			RoleDisplayName: roleBasicInfo.DisplayName,
		}
	}
	return roleInfo
}

func getOrgUnit(context *common.Context, roleType string) (apipm.OrgUnit, error) {
	switch roleType {
	case types.PlatformLevel, "":
		return apipm.OrgUnit{Type: "platform", ID: apicommon.GetPlatformID()}, nil
	case types.OrganizationLevel:
		if context.OrganizationId == "" {
			return apipm.OrgUnit{}, errors.NewRPCErrorf(codes.InvalidParams,
				"organization ID is required for organization role")
		}
		return apipm.OrgUnit{Type: "organization", ID: types.MustParseUUID(context.OrganizationId)}, nil
	case types.ProjectLevel:
		if context.ProjectId == "" {
			return apipm.OrgUnit{}, errors.NewRPCErrorf(codes.InvalidParams,
				"project ID is required for project role")
		}
		return apipm.OrgUnit{Type: "project", ID: types.MustParseUUIDContainEmptyStr(context.ProjectId)}, nil
	default:
		return apipm.OrgUnit{}, errors.NewRPCErrorf(codes.InvalidParams, "invalid role type: %s", roleType)
	}
}

func (s *PlatformAuthService) auth(context *common.Context, roleType string, userID int64) (bool, error) {
	orgUnit, err := getOrgUnit(context, roleType)
	if err != nil {
		zap.S().Errorf("failed to get org unit: %v", err)
		return false, err
	}
	hasPermission, lackedPermissions, err := internalapi.VerifyPermissions(s.db, userID,
		[]internalapi.VerifyPermissionItem{
			{
				OrgUnit:       orgUnit,
				PermissionIDs: []int64{int64(apicommon.PermissionViewRole)},
			},
		}, true, false)
	if err != nil {
		zap.S().Errorf("failed to verify permissions: %v", err)
		return false, err
	}
	if !hasPermission {
		zap.S().Errorf("user %d lacks permissions %+v in %s %s", userID, lackedPermissions,
			orgUnit.Type, orgUnit.ID.String())
		return false, errors.NewRPCErrorf(codes.PermissionDenied,
			"user has no permission to view roles")
	}
	return true, nil
}

func (s *PlatformAuthService) authUser(
	inManagementMode bool,
	userID int64,
	permission apicommon.PlatformPermission,
	msg string,
) error {
	if !inManagementMode {
		return errors.NewRPCError(codes.PermissionDenied, "user has no permission to "+msg)
	}
	hasPermission, lackedPermissions, err := internalapi.VerifyPermissions(s.db, userID,
		[]internalapi.VerifyPermissionItem{{
			OrgUnit:       apipm.OrgUnit{Type: types.PlatformLevel, ID: apicommon.GetPlatformID()},
			PermissionIDs: []int64{int64(permission)},
		}}, true, false)
	if err != nil {
		zap.S().Errorf("failed to verify permissions: %v", err)
		return errors.NewRPCError(codes.FailCheckPermissions, "failed to verify permissions")
	}
	if !hasPermission {
		zap.S().Errorf("user %d lacks permissions %+v to %s", userID, lackedPermissions, msg)
		return errors.NewRPCError(codes.PermissionDenied, "user has no permission to "+msg)
	}
	return nil
}
