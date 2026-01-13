package internalapi

import (
	"fmt"
	"slices"

	apicommon "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/dbmodel"
	apipm "gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/internalapi"

	"github.com/samber/lo"
	"gorm.io/gorm"
)

// this file defines some common permission check related functions that can be used by
// other modules in platform-center API server

// VerifyPermissionItem the permission item to verify, which includes the org-unit to check the permissions against
// and the permission ids list
// To get the permission's id, caller can get from the PermissionIDMap (iam_vars.go) with the PlatformPermission enum
type VerifyPermissionItem struct {
	// the target to verify the permissions against
	OrgUnit apipm.OrgUnit
	// the permission ids to check
	PermissionIDs []int64
}

// LackedPermissionItem the lacked permission item which includes the org-unit and permission ids list and names list
type LackedPermissionItem struct {
	OrgUnit         apipm.OrgUnit
	Permissions     []int64
	PermissionNames []string
}

var inheritablePermissions = []apicommon.PlatformPermission{
	apicommon.PermissionViewUser,
	apicommon.PermissionViewRole,
	apicommon.PermissionManageUserRole,
	apicommon.PermissionViewMember,
	apicommon.PermissionManageMember,
	apicommon.PermissionViewOrganization,
	apicommon.PermissionViewOrganizationMeta,
	apicommon.PermissionModifyOrganizationMeta,
	apicommon.PermissionViewProjectMeta,
	apicommon.PermissionViewProject,
	apicommon.PermissionCreateProject,
	apicommon.PermissionModifyProjectMeta,
	apicommon.PermissionFreezeProject,
	apicommon.PermissionUnfreezeProject,
	apicommon.PermissionDeleteProject,
	apicommon.PermissionModifyProjectQuota,
	apicommon.PermissionViewQueue,
	apicommon.PermissionCreateQueue,
	apicommon.PermissionModifyQueue,
	apicommon.PermissionFreezeQueue,
	apicommon.PermissionUnfreezeQueue,
	apicommon.PermissionDeleteQueue,
	apicommon.PermissionModifyQueueQuota,
	apicommon.PermissionViewAnalytics,
}

// IsServiceUser check if the provided userName or userID is the service token bound user
func IsServiceUser(userID int64, userName string) bool {
	if userName == apicommon.ServiceTokenUserName {
		return true
	}
	if userID == apicommon.BuildInUserIDMap[apicommon.ServiceTokenUserName] {
		return true
	}

	return false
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
func VerifyPermissions(
	db *gorm.DB,
	userID int64,
	verifyPermissionList []VerifyPermissionItem,
	inManagementMode bool,
	failOnNonActive bool,
) (bool, []*LackedPermissionItem, error) {
	if db == nil || userID <= 0 || len(verifyPermissionList) == 0 {
		return false, nil, fmt.Errorf("bad parameter, the db / userID / permissionList cannot be nil or empty")
	}

	//  service token bound user
	if IsServiceUser(userID, "") {
		return true, nil, nil
	}

	lackedItems := make([]*LackedPermissionItem, 0, len(verifyPermissionList))
	for _, permission := range verifyPermissionList {
		if failOnNonActive && permission.OrgUnit.Type != types.PlatformLevel {
			active, err := apipm.IsOrgUnitActive(db, permission.OrgUnit)
			if err != nil {
				return false, nil, fmt.Errorf("failed on querying status of %s %v: %w",
					permission.OrgUnit.Type, permission.OrgUnit.ID, err)
			}
			if !active {
				// treat as no permission when the org-unit is inactive
				lackedItems = append(lackedItems, &LackedPermissionItem{
					OrgUnit:         permission.OrgUnit,
					Permissions:     permission.PermissionIDs,
					PermissionNames: getPermissionNamesFromIDs(permission.PermissionIDs),
				})
				continue
			}
		}
		pass, lackedPermissionIDs, err := verifyPermissionsOnOrgUnit(
			db, userID, permission.OrgUnit, permission.PermissionIDs, inManagementMode)
		if err != nil {
			return false, nil, fmt.Errorf("failed on permissions query for user %d on %s %v: %w",
				userID, permission.OrgUnit.Type, permission.OrgUnit.ID, err)
		}
		if !pass {
			lackedItems = append(lackedItems, &LackedPermissionItem{
				OrgUnit:         permission.OrgUnit,
				Permissions:     lackedPermissionIDs,
				PermissionNames: getPermissionNamesFromIDs(lackedPermissionIDs),
			})
		}
	}

	if len(lackedItems) == 0 {
		return true, nil, nil
	}

	return false, lackedItems, nil
}

// GetOrgUnitsUserHasPermission query the platform,
// organizations and projects that the user has the specified permission
// input param:
//   - permissionID: the permission ID to check. To get the permission's id, caller can get from the
//     PermissionIDMap (iam_vars.go) with the PlatformPermission enum
//   - includeDescendants: when the permission can be inherited from upper level to lower level, return
//     the descendants org-units. For example, for user with "ViewAnalytics" permission on platform level,
//     the API should return all organizations & projects & queues when "includeDescendants" is true.
//
// return values:
// - []OrgUnit: the list of platform, organization ids and project ids that the user has the permission
func GetOrgUnitsUserHasPermission(
	db *gorm.DB,
	userID int64,
	permissionID int64,
	inManagementMode bool,
	includeDescendants bool,
) ([]*apipm.OrgUnit, error) {
	// get the roles which have the permission
	roleIDs := getRolesHasPermission(permissionID)
	if len(roleIDs) == 0 {
		return nil, nil
	}

	if !inManagementMode {
		roleIDsToQuery := make([]int64, 0, len(roleIDs))

		for _, roleID := range roleIDs {
			// if a management role's correspond normal role has the same permission, then it means the user
			// also has this permission in non-management mode
			nonManagementRoleID := replaceManageRolesToNormalRoles([]int64{roleID})
			if len(nonManagementRoleID) == 1 && slices.Contains(roleIDs, nonManagementRoleID[0]) {
				roleIDsToQuery = append(roleIDsToQuery, roleID)
			}
		}
		if len(roleIDsToQuery) == 0 {
			return nil, nil
		}

		roleIDs = roleIDsToQuery
	}

	orgUnits, err := apipm.GetUserOrgUnitsAsRole(db, userID, roleIDs)
	if err != nil {
		return nil, err
	}

	// handle the platform level roles
	var globalRoleIDs []int64
	containPlatformLevel := false
	orgUnitPlatform := apipm.OrgUnit{
		Type: types.PlatformLevel,
		ID:   apicommon.GetPlatformID(),
	}
	globalRoleIDs, err = GetUserRolesInOrgUnit(db, userID, orgUnitPlatform)
	if err != nil {
		return nil, err
	}
	for _, roleID := range roleIDs {
		if slices.Contains(globalRoleIDs, roleID) {
			orgUnits = append(orgUnits, &orgUnitPlatform)
			containPlatformLevel = true
			break
		}
	}

	if includeDescendants && slices.Contains(inheritablePermissions, apicommon.GetPermissionFromID(permissionID)) {
		if containPlatformLevel {
			orgUnits = []*apipm.OrgUnit{&orgUnitPlatform}
		}
		orgUnits, err = fillDescendants(db, orgUnits)
		if err != nil {
			return nil, err
		}
	}

	return orgUnits, nil
}

// GetUserRolesInOrgUnit get a specified user's role ids in specified org-unit
//   - input params:
//     orgUnit: support platform / organization / project /queue
func GetUserRolesInOrgUnit(
	db *gorm.DB,
	userID int64,
	orgUnit apipm.OrgUnit,
) ([]int64, error) {
	iamDB := dbmodel.NewIAMDB()
	roleIDs, err := iamDB.GetUserRoleList(db, userID, orgUnit.Type, orgUnit.ID)
	if err != nil {
		return nil, fmt.Errorf("failed to query roles: %w", err)
	}
	return roleIDs, nil
}

func verifyPermissionsOnOrgUnit(
	db *gorm.DB,
	userID int64,
	orgUnit apipm.OrgUnit,
	permissionList []int64,
	inManagementMode bool,
) (bool, []int64, error) {
	iamDB := dbmodel.NewIAMDB()
	lackedPermissionIDs := make([]int64, 0, len(permissionList))

	// get user's role ids in the orgUnit
	roleIDs, err := iamDB.GetUserRoleList(db, userID, orgUnit.Type, orgUnit.ID)
	if err != nil {
		return false, nil, fmt.Errorf("failed to query roles: %w", err)
	}

	pass := false
	if len(roleIDs) == 0 {
		if orgUnit.Type == types.PlatformLevel {
			return false, permissionList, nil
		}

		// when the user doesn't have the permission on the specified org-unit,
		// try to check if the user has it on the parent org-unit
		pass, lackedPermissionIDs, err = getAndCheckPermissionsOnParent(
			db, userID, orgUnit, permissionList, inManagementMode)
		return pass, lackedPermissionIDs, err
	}

	if !inManagementMode {
		// replace the management roles to correspond normal user roles
		roleIDs = replaceManageRolesToNormalRoles(roleIDs)
	}

	// build the map of user's permission ids
	permissionsMap := make(map[int64]bool)
	for _, roleID := range roleIDs {
		permissions := apicommon.RolePermissionsMap[roleID]
		for _, permission := range permissions {
			permissionsMap[permission] = true
		}
	}
	// loop each permission to check and fill the lacked permission ids
	for _, permissionIDToCheck := range permissionList {
		if _, exist := permissionsMap[permissionIDToCheck]; !exist {
			lackedPermissionIDs = append(lackedPermissionIDs, permissionIDToCheck)
		}
	}

	if len(lackedPermissionIDs) != 0 && orgUnit.Type != types.PlatformLevel {
		// when the user lacks some permissions on the specified org-unit,
		// try to check if the user has them on the parent org-unit
		pass, lackedPermissionIDs, err = getAndCheckPermissionsOnParent(
			db, userID, orgUnit, lackedPermissionIDs, inManagementMode)
		return pass, lackedPermissionIDs, err
	}

	if len(lackedPermissionIDs) > 0 {
		return false, lackedPermissionIDs, nil
	}

	return true, nil, nil
}

// replaceManageRolesToNormalRoles replace the management role to correspond normal user role
func replaceManageRolesToNormalRoles(roleIDs []int64) []int64 {
	resultRoleIDs := make([]int64, 0, len(roleIDs))
	for _, roleID := range roleIDs {
		switch roleID {
		case apicommon.RoleIDMap[apicommon.PlatformRoleAdmin]:
			continue
		case apicommon.RoleIDMap[apicommon.OrganizationRoleAdmin]:
			resultRoleIDs = append(resultRoleIDs, apicommon.RoleIDMap[apicommon.OrganizationRoleUser])
		case apicommon.RoleIDMap[apicommon.ProjectRoleAdmin]:
			resultRoleIDs = append(resultRoleIDs, apicommon.RoleIDMap[apicommon.ProjectRoleUser])
		default:
			resultRoleIDs = append(resultRoleIDs, roleID)
		}
	}
	return resultRoleIDs
}

func getPermissionNamesFromIDs(permissionIDs []int64) []string {
	permissionNames := make([]string, len(permissionIDs))
	for index, permissionID := range permissionIDs {
		permissionNames[index] = apicommon.PermissionInfoMap[permissionID].Name
	}
	return permissionNames
}

func getRolesHasPermission(permissionID int64) []int64 {
	roleIDs := make([]int64, 0, len(apicommon.RolePermissionsMap))
	for roleID, rolePermissions := range apicommon.RolePermissionsMap {
		if slices.Contains(rolePermissions, permissionID) {
			roleIDs = append(roleIDs, roleID)
		}
	}
	return roleIDs
}

// getAndCheckPermissionsOnParent
// For the permission which is inheritable from parent org-unit, when it is not on an org-unit,
// check whether it is on its parent org-unit.
func getAndCheckPermissionsOnParent(
	db *gorm.DB,
	userID int64,
	orgUnit apipm.OrgUnit,
	permissionList []int64,
	inManagementMode bool,
) (pass bool, lackedPermissionIDs []int64, err error) {
	lackedPermissionIDs = make([]int64, 0, len(permissionList))
	permissionListToCheck := make([]int64, 0, len(permissionList))
	for _, permissionID := range permissionList {
		// for permission which cannot be inherited from parent, do not need check on parent org-unit
		if !slices.Contains(inheritablePermissions, apicommon.GetPermissionFromID(permissionID)) {
			lackedPermissionIDs = append(lackedPermissionIDs, permissionID)
			continue
		}
		permissionListToCheck = append(permissionListToCheck, permissionID)
	}

	if len(permissionListToCheck) == 0 {
		return false, permissionList, nil
	}

	parentOrgUnit, _ := apipm.GetParentOrgUnit(db, &orgUnit, false)
	if parentOrgUnit == nil {
		return false, permissionList, nil
	}
	// check the permissions on parent org-unit
	pass, lackedPermissionsOnParent, err := verifyPermissionsOnOrgUnit(
		db, userID, *parentOrgUnit, permissionListToCheck, inManagementMode)
	if err != nil {
		return false, nil, err
	}
	if !pass {
		lackedPermissionIDs = append(lackedPermissionIDs, lackedPermissionsOnParent...)
	}
	if len(lackedPermissionIDs) != 0 {
		return false, lackedPermissionIDs, nil
	}

	return true, nil, nil
}

// IsGlobalAdmin check whether the user is a global admin
func IsGlobalAdmin(db *gorm.DB, userID int64) bool {
	roleIDs, err := GetUserRolesInOrgUnit(
		db,
		userID,
		apipm.OrgUnit{
			Type: types.PlatformLevel,
			ID:   apicommon.GetPlatformID(),
		})
	if err != nil {
		return false
	}
	if len(roleIDs) == 0 || !slices.Contains(roleIDs, apicommon.RoleIDMap[apicommon.PlatformRoleAdmin]) {
		return false
	}
	return true
}

// fillDescendants fill each org-unit's descendants to the result, including the org-unit itself
func fillDescendants(db *gorm.DB, orgUnits []*apipm.OrgUnit) ([]*apipm.OrgUnit, error) {
	if len(orgUnits) == 0 {
		return []*apipm.OrgUnit{}, nil
	}

	// get the full org-unit tree
	fullOrgUnitTree, err := apipm.GetFullOrgUnitTree(db)
	if err != nil {
		return nil, err
	}

	if orgUnits[0].Type == types.PlatformLevel {
		childOrgUnits := convertTreeToOrgUnits(fullOrgUnitTree)

		result := make([]*apipm.OrgUnit, 1, len(childOrgUnits)+1)
		result[0] = orgUnits[0]
		result = append(result, childOrgUnits...)

		return result, nil
	}

	// build the map from id to node in the tree
	idToNodeMap := buildIDToNodeMap(fullOrgUnitTree)

	allDescendants := make(map[types.UUID]*apipm.OrgUnit)
	for _, orgUnit := range orgUnits {
		allDescendants[orgUnit.ID] = orgUnit

		node := idToNodeMap[orgUnit.ID]
		// get all descendants
		collectDescendants(node, allDescendants)
	}

	result := lo.Values(allDescendants)

	return result, nil
}

// build the map of org-unit's id to the node in tree
func buildIDToNodeMap(tree []*apipm.OrgUnitInTree) map[types.UUID]*apipm.OrgUnitInTree {
	result := make(map[types.UUID]*apipm.OrgUnitInTree)

	var traverse func(node *apipm.OrgUnitInTree)
	traverse = func(node *apipm.OrgUnitInTree) {
		if node == nil {
			return
		}
		result[node.ID] = node
		for _, child := range node.Children {
			traverse(child)
		}
	}

	for _, root := range tree {
		traverse(root)
	}

	return result
}

// get all descendants of node
func collectDescendants(node *apipm.OrgUnitInTree, result map[types.UUID]*apipm.OrgUnit) {
	if node == nil {
		return
	}

	// get all descendants recursively
	for _, child := range node.Children {
		result[child.ID] = &apipm.OrgUnit{
			Type: child.Type,
			ID:   child.ID,
		}
		collectDescendants(child, result)
	}
}

// convertTreeToOrgUnits convert the tree to OrgUnit slice
// The tree is from the organization level, not platform level
func convertTreeToOrgUnits(tree []*apipm.OrgUnitInTree) []*apipm.OrgUnit {
	var result []*apipm.OrgUnit

	for _, root := range tree {
		stack := []*apipm.OrgUnitInTree{root}

		for len(stack) > 0 {
			// handle the top of stack
			node := stack[len(stack)-1]
			stack = stack[:len(stack)-1]

			result = append(result, &apipm.OrgUnit{
				Type: node.Type,
				ID:   node.ID,
			})

			// add the node's all children to stack
			for i := len(node.Children) - 1; i >= 0; i-- {
				stack = append(stack, node.Children[i])
			}
		}
	}

	return result
}
