package internalapi

import "gitlab.bjuci.io/platform-be/internal/common/types"

// this file defines some common project management related functions that can be called
// directly by other modules in platform-center API server

type OrgUnit struct {
	Type string
	ID   types.UUID
}

func (t OrgUnit) Hash() string {
	return t.Type + t.ID.String()
}

type OrgUnitWithAncestor struct {
	Type   string
	ID     types.UUID
	Name   string
	Parent *OrgUnitWithAncestor
}

// IsOrgUnitActive check if the provided organization/project/queue is active
//
// input params:
//   - orgUnit: the orgUnit to check, including its type and id. Its type supports: organization / project/ queue
//
// return values:
//   - true: when the organization/project/queue and all their ancestors are in active status
//   - false: other cases
func IsOrgUnitActive(orgUnit OrgUnit) bool {
	return true
}

// IsUserActiveInActiveOrgUnit check if the provided user is active in an active organization / project/ queue
//
// input params:
//   - userID: the user id
//   - orgUnit: the orgUnit to check, including its type and id. Its type supports: organization / project/ queue
//
// return values:
//   - true: when the user is active in the orgUnit and the orgUnit is also active
//   - false: other cases
func IsUserActiveInActiveOrgUnit(userID int64, orgUnit OrgUnit) bool {
	if !IsOrgUnitActive(orgUnit) {
		return false
	}
	//TODO - add user active related check

	return true
}

// GetOrgUnitsWithIDs return the specified orgUnit's id-info mapping for the provided orgUnits
//
// input params:
//   - orgUnits: the orgUnits to check, support type - organization / project / queue
//   - returnAncestor: specify true when need return the orgUnit's ancestor info together.
//     For example: if the target is a project, the returned info will include its parent organization info
//
// return values:
//   - orgUnitMap: the map of orgUnit's id-info. The map's key is the id, and its value is the orgUnit's info
//   - badIDs: when some provided orgUnits do not exist or have been deleted(soft), fill in the badIDs
func GetOrgUnitsWithIDs(orgUnits []OrgUnit, returnAncestor bool) (
	orgUnitMap map[string]OrgUnitWithAncestor, badIDs []string, err error) {

	return nil, nil, nil
}

// GetUserLocatedOrgUnitTree query the organization-project trees that the user locates
//
// return values:
// - []OrgUnitWithAncestor: the list of project-organization trees that the user locates.
// - The item in the slice can be an organization when the user locates in an organization but not in any under projects.
// - The highest level is organization level, not platform level.
func GetUserLocatedOrgUnitTree(userID int64) ([]OrgUnitWithAncestor, error) {
	return nil, nil
}
