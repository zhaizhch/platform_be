package internalapi

import (
	apicommon "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"
)

// EqualOrgUnitSlice verify if the two OrgUnit slice contain exact same elements
// the order of elements is insensitive
func EqualOrgUnitSlice(a, b []OrgUnit) bool {
	if len(a) != len(b) {
		return false
	}

	counts := make(map[OrgUnit]int, len(a))
	for _, t := range a {
		counts[t]++
	}

	for _, t := range b {
		if counts[t] <= 0 {
			return false
		}
		counts[t]--
	}

	return true
}

// EqualOrgUnitInTree verify if the two OrgUnitInTree type inputs are same
func EqualOrgUnitInTree(a, b *OrgUnitInTree) bool {
	//a and b are the same object or both nil
	if a == b {
		return true
	}

	if a == nil || b == nil {
		return false
	}

	if a.Type != b.Type ||
		a.ID != b.ID ||
		a.Name != b.Name {
		return false
	}

	// check Parent and children recursively
	return EqualOrgUnitInTree(a.Parent, b.Parent) &&
		EqualOrgUnitInTreeMap(OrgUnitInTreeSliceToMap(a.Children), OrgUnitInTreeSliceToMap(b.Children))
}

// EqualOrgUnitInTreeMap verify if the two maps are same
func EqualOrgUnitInTreeMap(mapA, mapB map[string]*OrgUnitInTree) bool {
	if len(mapA) != len(mapB) {
		return false
	}

	for key, valA := range mapA {
		valB, exists := mapB[key]
		if !exists || !EqualOrgUnitInTree(valA, valB) {
			return false
		}
	}
	return true
}

// OrgUnitInTreeSliceToMap  convert the OrgUnitInTree type slice to map
func OrgUnitInTreeSliceToMap(slice []*OrgUnitInTree) map[string]*OrgUnitInTree {
	if slice == nil {
		return nil
	}

	result := make(map[string]*OrgUnitInTree, len(slice))
	for i := range slice {
		if slice[i] != nil {
			result[slice[i].ID.String()] = slice[i]
		}
	}
	return result
}

// ConvertToOrgUnitInTree convert the user located projects and organizations to []*OrgUnitInTree struct
func ConvertToOrgUnitInTree(projects []*api.Project, organizations []*api.Organization, returnFromTop bool) []*OrgUnitInTree {
	result := make([]*OrgUnitInTree, 0, len(projects)+len(organizations))

	if returnFromTop {
		orgProjMap := make(map[string][]*api.Project, len(organizations))
		for _, project := range projects {
			orgID := project.OrganizationID.String()
			orgProjMap[orgID] = append(orgProjMap[orgID], project)
		}

		//build from organization
		for _, organization := range organizations {
			orgUnit := &OrgUnitInTree{
				Type: string(apicommon.Organization),
				ID:   organization.ID,
				Name: organization.Name,
			}

			//find the projects under this organization
			orgID := organization.ID.String()
			if len(orgProjMap[orgID]) > 0 {
				orgUnit.Children = make([]*OrgUnitInTree, len(orgProjMap[orgID]))

				for _, project := range orgProjMap[orgID] {
					orgUnit.Children = append(orgUnit.Children, &OrgUnitInTree{
						Type: string(apicommon.Project),
						ID:   project.ID,
						Name: project.Name,
					})
				}
			}

			result = append(result, orgUnit)
		}
	} else {
		orgMap := make(map[string]*api.Organization, len(organizations))
		for _, organization := range organizations {
			orgMap[organization.ID.String()] = organization
		}

		projOrgMap := make(map[string]bool, len(organizations))

		//build from the projects and find each project's organization
		for _, project := range projects {
			parentOrg := orgMap[project.OrganizationID.String()]
			result = append(result, &OrgUnitInTree{
				Type: string(apicommon.Project),
				ID:   project.ID,
				Name: project.Name,
				Parent: &OrgUnitInTree{
					Type: string(apicommon.Organization),
					ID:   parentOrg.ID,
					Name: parentOrg.Name,
				},
			})
			projOrgMap[parentOrg.ID.String()] = true
		}

		//build the organizations which user locates but not in its any projects
		for _, organization := range orgMap {
			if projOrgMap[organization.ID.String()] {
				//this organization has been contained as project's ancestor
				continue
			}
			//build the located organizations
			result = append(result, &OrgUnitInTree{
				Type: string(apicommon.Organization),
				ID:   organization.ID,
				Name: organization.Name,
			})
		}
	}

	return result
}

func getSeparateLists(orgUnits []*OrgUnit) ([]types.UUID, []types.UUID, []types.UUID) {
	organizations := make([]types.UUID, 0, len(orgUnits))
	projects := make([]types.UUID, 0, len(orgUnits))
	queues := make([]types.UUID, 0, len(orgUnits))

	for _, orgUnit := range orgUnits {
		switch orgUnit.Type {
		case string(apicommon.Organization):
			organizations = append(organizations, orgUnit.ID)
		case string(apicommon.Project):
			projects = append(projects, orgUnit.ID)
		case string(apicommon.Queue):
			queues = append(queues, orgUnit.ID)
		}
	}
	return organizations, projects, queues
}

// getLackedIds get the ids which exist in sourceIds but not in resultList
func getLackedIds(sourceIds []types.UUID, resultList []*api.SimplifiedOrgUnitInfo) []types.UUID {
	resultIds := make(map[types.UUID]bool)
	for _, item := range resultList {
		resultIds[item.ID] = true
	}

	lackedIds := make([]types.UUID, 0, len(sourceIds))
	for _, id := range sourceIds {
		if _, exists := resultIds[id]; !exists {
			lackedIds = append(lackedIds, id)
		}
	}

	return lackedIds
}
