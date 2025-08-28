package internalapi

// this file defines some common permission check related functions that can be used by
// other modules in platform-center API server

type VerifyPermissionItem struct {
	//the target  to verify the permissions against
	OrgUnit OrgUnit
	//the permissions to check
	Permissions []string
}

type LackedPermissionItem struct {
	OrgUnit            OrgUnit
	PermissionNameList []string
}

// VerifyPermissions verify if the user has the specified permissions
// input params:
//   - inManagementMode: specify whether check the user's permissions in management mode
//   - failOnNonActive:  specify to "true" when caller want to treat the user do NOT have the permissions when the
//     user is not active in the org-unit or org-unit is not active.
//
// return values:
// - bool: return true when the user has all the provided permissions
// - error: return error when failed to verify permissions
// - []api.LackedPermissionItem: when the user lacks some permissions, return the lacked permission list
func VerifyPermissions(userID int64, VerifyPermissionList []VerifyPermissionItem, inManagementMode bool, failOnNonActive bool) (
	bool, []LackedPermissionItem, error) {

	return true, nil, nil
}

// GetOrgUnitsUserHasPermission query the organizations and projects that the user has the specified permission
//
// return values:
// - []OrgUnit: the list of organization ids and project ids that the user has the permission
func GetOrgUnitsUserHasPermission(userID int64, permissionName string, inManagementMode bool) ([]OrgUnit, error) {
	return nil, nil
}
