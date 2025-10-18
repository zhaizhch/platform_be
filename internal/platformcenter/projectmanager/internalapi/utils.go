package internalapi

import (
	"fmt"

	apicommon "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"

	"gorm.io/gorm"
)

// EqualOrgUnitSlice verify if the two OrgUnit slice contain exact same elements
// the order of elements is insensitive
func EqualOrgUnitSlice(a, b []*OrgUnit) bool {
	if len(a) != len(b) {
		return false
	}

	counts := make(map[OrgUnit]int, len(a))
	for _, t := range a {
		counts[*t]++
	}

	for _, t := range b {
		if counts[*t] <= 0 {
			return false
		}
		counts[*t]--
	}

	return true
}

// EqualOrgUnitInTree verify if the two OrgUnitInTree type inputs are same
func EqualOrgUnitInTree(a, b *OrgUnitInTree, checkAncestors bool, checkChildren bool) bool {
	// a and b are the same object or both nil
	if a == b {
		return true
	}

	if a == nil || b == nil {
		return false
	}

	if a.Type != b.Type ||
		a.ID != b.ID ||
		a.Name != b.Name ||
		a.Status != b.Status {
		return false
	}

	if checkAncestors {
		return EqualOrgUnitInTree(a.Parent, b.Parent, true, false)
	}
	if checkChildren {
		return EqualOrgUnitInTreeMap(
			OrgUnitInTreeSliceToMap(a.Children),
			OrgUnitInTreeSliceToMap(b.Children),
			false,
			true,
		)
	}

	return true
}

// EqualOrgUnitInTreeMap verify if the two maps are same
func EqualOrgUnitInTreeMap(mapA, mapB map[string]*OrgUnitInTree, checkAncestors bool, checkChildren bool) bool {
	if len(mapA) != len(mapB) {
		return false
	}

	for key, valA := range mapA {
		valB, exists := mapB[key]
		if !exists || !EqualOrgUnitInTree(valA, valB, checkAncestors, checkChildren) {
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
func ConvertToOrgUnitInTree(
	projects []*api.Project,
	organizations []*api.Organization,
	queues []*api.Queue,
	returnFromTop bool,
) []*OrgUnitInTree {
	if returnFromTop {
		// 1. build organization-projects tree
		orgProjectTree := buildOrgProjectTree(organizations, projects)
		if len(queues) == 0 {
			return orgProjectTree
		}
		// 2. add queues into above tree
		return addQueuesToTree(orgProjectTree, queues)
	}

	// build from bottom to top
	// build project-organization tree
	projectOrgTree := buildProjectOrgTree(projects, organizations)
	if len(queues) == 0 {
		return projectOrgTree
	}

	// 2. add queues into above tree
	return addQueuesToBottomUpTree(projectOrgTree, queues)
}

func buildOrgProjectTree(organizations []*api.Organization, projects []*api.Project) []*OrgUnitInTree {
	result := make([]*OrgUnitInTree, 0, len(organizations))

	orgProjMap := make(map[string][]*api.Project)
	for _, project := range projects {
		orgID := project.OrganizationID.String()
		orgProjMap[orgID] = append(orgProjMap[orgID], project)
	}

	for _, organization := range organizations {
		orgUnit := &OrgUnitInTree{
			Type:   string(apicommon.Organization),
			ID:     organization.ID,
			Name:   organization.Name,
			Status: organization.Status,
		}

		orgID := organization.ID.String()
		if orgProjects, exists := orgProjMap[orgID]; exists {
			orgUnit.Children = make([]*OrgUnitInTree, 0, len(orgProjects))
			for _, project := range orgProjects {
				orgUnit.Children = append(orgUnit.Children, &OrgUnitInTree{
					Type:   string(apicommon.Project),
					ID:     project.ID,
					Name:   project.Name,
					Status: project.Status,
				})
			}
		}

		result = append(result, orgUnit)
		delete(orgProjMap, orgID)
	}

	// it is possible that a project doesn't have a prent organization when they are the list that user has
	// management permissions
	// add the projects which doesn't have a prent
	for _, projectNodes := range orgProjMap {
		for _, projectNode := range projectNodes {
			result = append(result, &OrgUnitInTree{
				Type:   string(apicommon.Project),
				ID:     projectNode.ID,
				Name:   projectNode.Name,
				Status: projectNode.Status,
			})
		}
	}

	return result
}

func addQueuesToTree(orgProjectTree []*OrgUnitInTree, queues []*api.Queue) []*OrgUnitInTree {
	// add the queues into the organization-projects tree
	projectQueuesMap := make(map[string][]*api.Queue)
	for _, queue := range queues {
		projectID := queue.ProjectID.String()
		projectQueuesMap[projectID] = append(projectQueuesMap[projectID], queue)
	}

	// loop the tree and find and set the queue nodes for each project
	for _, orgUnit := range orgProjectTree {
		for i, projectUnit := range orgUnit.Children {
			projectID := projectUnit.ID.String()
			if queues, exists := projectQueuesMap[projectID]; exists {
				projectUnit.Children = make([]*OrgUnitInTree, 0, len(queues))
				for _, queue := range queues {
					projectUnit.Children = append(projectUnit.Children, &OrgUnitInTree{
						Type:   string(apicommon.Queue),
						ID:     queue.ID,
						Name:   queue.Name,
						Status: queue.Status,
					})
				}
				orgUnit.Children[i] = projectUnit
			}
		}
	}

	return orgProjectTree
}

func buildProjectOrgTree(projects []*api.Project, organizations []*api.Organization) []*OrgUnitInTree {
	result := make([]*OrgUnitInTree, 0, len(projects)+len(organizations))

	organizationMap := make(map[types.UUID]*api.Organization, len(organizations))
	for _, organization := range organizations {
		organizationMap[organization.ID] = organization
	}

	// tmpOrganizationNodeMap is used to store the organization node that has project nodes
	tmpOrganizationNodeMap := make(map[types.UUID]*OrgUnitInTree, len(organizations))

	// build from the projects and find each project's organization
	for _, project := range projects {
		projectNode := &OrgUnitInTree{
			Type:   string(apicommon.Project),
			ID:     project.ID,
			Name:   project.Name,
			Status: project.Status,
		}

		organization, exists := organizationMap[project.OrganizationID]
		if exists {
			projectNode.Parent = &OrgUnitInTree{
				Type:   string(apicommon.Organization),
				ID:     organization.ID,
				Name:   organization.Name,
				Status: organization.Status,
			}
			tmpOrganizationNodeMap[organization.ID] = projectNode.Parent
			// remove the project node from the tree as it should be referenced by its queue
			delete(organizationMap, organization.ID)
		} else {
			// it is possible that a project doesn't have a prent organization when they are the list that user has
			// management permissions
			organizationNode, exists := tmpOrganizationNodeMap[project.OrganizationID]
			if exists {
				projectNode.Parent = organizationNode
			}
		}

		result = append(result, projectNode)
	}

	// add the organizations which user locates but not in its any projects
	for _, organization := range organizationMap {
		// add the projects which don't have a queue into the tree
		result = append(result, &OrgUnitInTree{
			Type:   string(apicommon.Organization),
			ID:     organization.ID,
			Name:   organization.Name,
			Status: organization.Status,
		})
	}
	return result
}

// addQueuesToBottomUpTree add queues into the bottom-up tree "projectOrgTree" which has included the projects and organizations levels
func addQueuesToBottomUpTree(projectOrgTree []*OrgUnitInTree, queues []*api.Queue) []*OrgUnitInTree {
	result := make([]*OrgUnitInTree, 0, len(queues)+len(projectOrgTree))

	// build the map of project id to project OrgUnit
	projectOrgNodeMap := make(map[types.UUID]*OrgUnitInTree, len(projectOrgTree))
	for _, node := range projectOrgTree {
		projectOrgNodeMap[node.ID] = node
	}

	// tmpProjectNodeMap is used to store the projects node that has queue nodes
	tmpProjectOrgNodeMap := make(map[types.UUID]*OrgUnitInTree, len(projectOrgNodeMap))
	// loop all the queues and add its project as its parent
	for _, queue := range queues {
		queueNode := &OrgUnitInTree{
			Type:   string(apicommon.Queue),
			ID:     queue.ID,
			Name:   queue.Name,
			Status: queue.Status,
		}

		// set the queue's parent
		projectNode, exists := projectOrgNodeMap[queue.ProjectID]
		if exists {
			queueNode.Parent = projectNode
			tmpProjectOrgNodeMap[projectNode.ID] = projectNode
			// remove the project node from the tree as it should be referenced by its queue
			delete(projectOrgNodeMap, queue.ProjectID)
		} else {
			if projectNode, exists = tmpProjectOrgNodeMap[queue.ProjectID]; !exists {
				panic("find a queue node which doesn't has a parent project")
			}
			queueNode.Parent = projectNode
		}

		result = append(result, queueNode)
	}

	// add the projects which don't have a queue into the tree
	for _, node := range projectOrgNodeMap {
		result = append(result, node)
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

// GetParentOrgUnitType get parent orgunit's type
func GetParentOrgUnitType(orgUnitType apicommon.EntityType) apicommon.EntityType {
	switch orgUnitType {
	case apicommon.Organization:
		return apicommon.Platform
	case apicommon.Project:
		return apicommon.Organization
	case apicommon.Queue:
		return apicommon.Project
	default:
		return ""
	}
}

// GetParentOrgUnit get an orgunit's parent
func GetParentOrgUnit(
	db *gorm.DB,
	orgUnit *OrgUnit,
) (*OrgUnit, error) {
	if orgUnit.Type == apicommon.Platform {
		return nil, fmt.Errorf("cannot get parent of platform type")
	}
	parentType := GetParentOrgUnitType(orgUnit.Type)
	if parentType == apicommon.Platform {
		// parent type is platform, set platform id
		return &OrgUnit{
			Type: apicommon.Platform,
			ID:   apicommon.GetPlatformID(),
		}, nil
	}

	ancestorOrgUnits, err := GetAncestorOrgUnits(db, &OrgUnit{
		Type: orgUnit.Type,
		ID:   orgUnit.ID,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to query ancestors of %s %v", orgUnit.Type, orgUnit.ID)
	}

	return &OrgUnit{
		Type: parentType,
		ID:   ancestorOrgUnits[0].ID,
	}, nil
}
