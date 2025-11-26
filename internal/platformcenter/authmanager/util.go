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
	"gorm.io/gorm"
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
	header *common.Header,
	userID int64,
	permission apicommon.PlatformPermission,
	msg string,
) error {
	inManagementMode := header.GetContext().GetInManagementMode()
	if !inManagementMode {
		return errors.NewRPCError(codes.PermissionDenied, "user has no permission to "+msg)
	}
	// check platform level permission
	hasPermission, err := hasPermissionOnOrgUnit(
		s.db,
		userID,
		permission,
		apipm.OrgUnit{Type: types.PlatformLevel, ID: apicommon.GetPlatformID()},
	)
	if err != nil {
		return err
	}
	if hasPermission {
		return nil
	}

	// check organization level permission for view user
	if permission == apicommon.PermissionViewUser {
		orgID := header.GetContext().GetOrganizationId()
		if orgID == "" {
			zap.S().Errorf("user %d has no permission to %s: organization ID is empty", userID, msg)
			return errors.NewRPCError(codes.PermissionDenied, "user has no permission to "+msg)
		}
		hasPermission, err := hasPermissionOnOrgUnit(
			s.db,
			userID,
			permission,
			apipm.OrgUnit{Type: types.OrganizationLevel, ID: types.MustParseUUID(orgID)},
		)
		if err != nil {
			return err
		}
		if hasPermission {
			return nil
		}
	}
	zap.S().Errorf("user %d has no permission to %s", userID, msg)
	return errors.NewRPCError(codes.PermissionDenied, "user has no permission to "+msg)
}

func hasPermissionOnOrgUnit(
	db *gorm.DB,
	userID int64,
	permission apicommon.PlatformPermission,
	orgUnit apipm.OrgUnit,
) (bool, error) {
	hasPermission, _, err := internalapi.VerifyPermissions(db, userID,
		[]internalapi.VerifyPermissionItem{{
			OrgUnit:       orgUnit,
			PermissionIDs: []int64{int64(permission)},
		}}, true, false)
	if err != nil {
		zap.S().Errorf("failed to verify permissions: %v", err)
		return false, errors.NewRPCError(codes.FailCheckPermissions, "failed to verify permissions")
	}
	return hasPermission, nil
}
