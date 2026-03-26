// Package internalapi the internal apis for internal modules
package internalapi

import (
	"context"
	"errors"
	"fmt"

	apicommon "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/projectcommon/api"
	"gitlab.bjuci.io/platform-be/internal/projectcommon/dbmodel"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// this file defines some common project management related functions that can be called
// directly by other modules in platform-center API server

// OrgUnit the organization unit struct, whose type can be platform/organization/project/queue
type OrgUnit struct {
	Type string
	ID   types.UUID
}

// OrgUnitTreeRoleMode controls which membership roles are considered when building
// GetUserLocatedOrgUnitTree results. It replaces the former asManagementRoles bool.
type OrgUnitTreeRoleMode int

const (
	// OrgUnitTreeRoleModeAny no role filter; user appears if they have any relation
	// to the organization or project (same as empty UserAsRoles in db queries).
	OrgUnitTreeRoleModeAny OrgUnitTreeRoleMode = iota
	// OrgUnitTreeRoleModeNormalUser only organization/project normal user roles
	// (OrganizationNormalUser / ProjectNormalUser).
	OrgUnitTreeRoleModeNormalUser
	// OrgUnitTreeRoleModeManagement only organization/project admin roles.
	OrgUnitTreeRoleModeManagement
)

func userAsRolesForOrgUnitTree(roleMode OrgUnitTreeRoleMode, orgLevel bool) []int64 {
	switch roleMode {
	case OrgUnitTreeRoleModeNormalUser:
		// 资源可见性（如推理列表）需要「所在组织/项目」的完整成员视角：仅查 NormalUser
		// 会把仅有 ProjectAdmin / OrganizationAdmin 的单元排除在外（例如 testdata 里项目 A 的 owner
		// 只有 ProjectAdmin）。报表观察员（OrganizationRoleAnalyst / ProjectRoleAnalyst）仍为独立
		// role id，不会落入下列集合。
		if orgLevel {
			return []int64{
				apicommon.RoleIDMap[apicommon.OrganizationRoleUser],
				apicommon.RoleIDMap[apicommon.OrganizationRoleAdmin],
			}
		}
		return []int64{
			apicommon.RoleIDMap[apicommon.ProjectRoleUser],
			apicommon.RoleIDMap[apicommon.ProjectRoleAdmin],
		}
	case OrgUnitTreeRoleModeManagement:
		if orgLevel {
			return []int64{apicommon.RoleIDMap[apicommon.OrganizationRoleAdmin]}
		}
		return []int64{apicommon.RoleIDMap[apicommon.ProjectRoleAdmin]}
	default:
		return nil
	}
}

// Hash generate hash key with type and id
func (t OrgUnit) Hash() string {
	return t.Type + t.ID.String()
}

// OrgUnitInTree the organization/project/queue info with their parent/children
type OrgUnitInTree struct {
	Type     string
	ID       types.UUID
	Name     string
	Status   string
	Parent   *OrgUnitInTree
	Children []*OrgUnitInTree
}

// IsOrgUnitActive check if the provided organization/project/queue is active
//
// input params:
//   - orgUnit: the orgUnit to check, including its type and id. Its type supports: organization / project/ queue
//
// return values:
//   - true: when the organization/project/queue and all their ancestors are in active status
//   - false: other cases
func IsOrgUnitActive(db *gorm.DB, orgUnit OrgUnit) (bool, error) {
	if db == nil {
		return false, fmt.Errorf("bad db parameter")
	}
	dbModel := dbmodel.NewDBModel(db)

	switch orgUnit.Type {
	case types.QueueLevel:
		queueInfo, total, err := dbModel.GetQueueList(&api.QueueQuery{
			CommonQueryParam: api.CommonQueryParam{
				IDs:    []types.UUID{orgUnit.ID},
				Status: []string{apicommon.ACTIVE},
			},
		})
		if err != nil {
			return false, err
		}
		if total == 0 {
			return false, nil
		}
		// queue is active, query its project
		orgUnit.Type = types.ProjectLevel
		orgUnit.ID = queueInfo[0].ProjectID
		fallthrough
	case types.ProjectLevel:
		projectInfo, total, err := dbModel.GetProjectList(&api.ProjectQuery{
			CommonQueryParam: api.CommonQueryParam{
				IDs:    []types.UUID{orgUnit.ID},
				Status: []string{apicommon.ACTIVE},
			},
		})
		if err != nil {
			return false, err
		}
		if total == 0 {
			return false, nil
		}
		// project is active, query its organization
		orgUnit.Type = types.OrganizationLevel
		orgUnit.ID = projectInfo[0].OrganizationID
		fallthrough
	case types.OrganizationLevel:
		_, total, err := dbModel.GetOrganizationList(&api.OrganizationQuery{
			CommonQueryParam: api.CommonQueryParam{
				IDs:    []types.UUID{orgUnit.ID},
				Status: []string{apicommon.ACTIVE},
			},
		})
		if err != nil {
			return false, err
		}
		if total == 0 {
			return false, nil
		}
		return true, nil
	default:
		return false, fmt.Errorf("unknown orgUnit type")
	}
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
func IsUserActiveInActiveOrgUnit(db *gorm.DB, userID int64, orgUnit OrgUnit) (bool, error) {
	// check if the orgUnit and its ancestors are active
	isActive, err := IsOrgUnitActive(db, orgUnit)
	if err != nil {
		return false, err
	}
	if !isActive {
		return false, nil
	}

	dbModel := dbmodel.NewDBModel(db)
	memberRelations, err := dbModel.GetMemberRelation(orgUnit.Type, orgUnit.ID, userID)
	if err != nil || len(memberRelations) == 0 {
		return false, err
	}
	if memberRelations[0].Status != apicommon.ACTIVE {
		return false, nil
	}

	// checks if the user is active in ancestor orgUnits
	if orgUnit.Type != types.OrganizationLevel {
		orgUnitMap, badIDs, err := GetOrgUnitsWithIDs(db, []*OrgUnit{&orgUnit}, true)
		if err != nil || len(badIDs) > 0 {
			zap.S().Errorf("failed to get organization units with id %v, err %s badIDs %v",
				orgUnit.ID, err, badIDs)
			return false, nil
		}
		parent := orgUnitMap[orgUnit.ID.String()].Parent
		for parent != nil {
			memberRelations, err = dbModel.GetMemberRelation(orgUnit.Type, orgUnit.ID, userID)
			if err != nil {
				return false, err
			}
			if memberRelations[0].Status != apicommon.ACTIVE {
				return false, nil
			}
			parent = parent.Parent
		}
	}

	return true, nil
}

// IsMemberOfOrgUnit check if the provided user is a member of specified organization / project/ queue
//
// input params:
//   - userID: the user id
//   - orgUnit: the orgUnit to check, including its type and id. Its type supports: organization / project/ queue
//
// return values:
//   - true: when the user is a member of the orgUnit
func IsMemberOfOrgUnit(db *gorm.DB, userID int64, orgUnit OrgUnit) (bool, error) {
	dbModel := dbmodel.NewDBModel(db)
	memberRelations, err := dbModel.GetMemberRelation(orgUnit.Type, orgUnit.ID, userID)
	if err != nil || len(memberRelations) == 0 {
		return false, err
	}

	return true, nil
}

// IsMemberOfNextLevel check if the provided user is a member of specified organization / project's children
//
// input params:
//   - userID: the user id
//   - orgUnit: the orgUnit to check, including its type and id. Its type supports: organization / project
//
// return values:
//   - true: when the user is a member of the orgUnit's any children
func IsMemberOfNextLevel(db *gorm.DB, userID int64, orgUnit OrgUnit) (bool, error) {
	if orgUnit.Type != types.OrganizationLevel && orgUnit.Type != types.ProjectLevel {
		return false, nil
	}

	var IDs []types.UUID
	var err error
	dbModel := dbmodel.NewDBModel(db)
	switch orgUnit.Type {
	case types.OrganizationLevel:
		IDs, err = dbModel.GetProjectsInOrg(context.Background(), orgUnit.ID, false)
	case types.ProjectLevel:
		IDs, err = dbModel.GetQueuesInOrg(types.UUID{}, orgUnit.ID)
	}
	if err != nil {
		return false, err
	}
	if len(IDs) == 0 {
		return false, nil
	}

	var memberRelations []*api.UserPeerRelation
	memberRelations, _, err = dbModel.GetMemberRelations(&api.QueryMemberRelationParam{
		Paging:  types.NewNoPaging(),
		PeerIDs: IDs,
		UserIDs: []int64{userID},
	})
	if err != nil {
		return false, err
	}
	if len(memberRelations) > 0 {
		return true, nil
	}
	return false, nil
}

// GetOrgUnitsWithIDs return the specified orgUnit's id-info mapping for the provided orgUnits
//
// input params:
//   - orgUnits: the orgUnits to check, support type - organization / project / queue
//   - returnParent: specify "true" when need return the orgUnit's parent info together util the organization level.
//     It is not supported to return children in this API.
//     For example: if the target is a project, the returned info will include its parent organization info
//
// return values:
//   - orgUnitMap: the map of orgUnit's id-info. The map's key is the id, and its value is the orgUnit's info
//   - badIDs: when some provided orgUnits do not exist or have been deleted(soft), fill in the badIDs
//
/*
  Here is an output example when query a queue with returnParent=true
	{
		Type:   "queue",
		ID:     "xxxx-xxxx-xxxx-xxxx-xxxx",
		Name:   "test-org1-proj1-queue1",
		Status: "active",
		Parent: {
			Type: "project",
			ID:   "xxxx-xxxx-xxxx-xxxx-xxxx",
			Name: "test-org1-proj2",
			Status: "active",
			Parent: &OrgUnitInTree{
				Type: "organization",
				ID:   "xxxx-xxxx-xxxx-xxxx-xxxx",
				Name: "test-org1",
				Status: "active",
			},
		}
	}
*/
func GetOrgUnitsWithIDs(db *gorm.DB, orgUnits []*OrgUnit, returnParent bool) (
	orgUnitMap map[string]*OrgUnitInTree, badIDs []types.UUID, err error,
) {
	if db == nil {
		return nil, nil, fmt.Errorf("bad db parameter")
	}
	dbModel := dbmodel.NewDBModel(db)

	// group the queried org-units based on the types
	orgIDs, projIDs, queueIDs := getSeparateLists(orgUnits)
	ids := [][]types.UUID{
		queueIDs, projIDs, orgIDs,
	}

	queriedOrgUnitIDs := make(map[string]bool, len(orgUnits))
	for _, orgUnit := range orgUnits {
		queriedOrgUnitIDs[orgUnit.ID.String()] = true
	}
	// parentIDs record the queried org-units' parent id
	var parentIDs []types.UUID

	// the output params
	badIDs = make([]types.UUID, 0, len(orgUnits))
	orgUnitMap = make(map[string]*OrgUnitInTree, len(orgUnits))

	unitTypes := []string{types.QueueLevel, types.ProjectLevel, types.OrganizationLevel}
	queryFuncs := []func([]types.UUID) ([]*api.SimplifiedOrgUnitInfo, error){
		dbModel.GetQueuesWithIDs,
		dbModel.GetProjectsWithIDs,
		dbModel.GetOrganizationsWithIDs,
	}
	var newOrgUnitMap map[string]*OrgUnitInTree
	var newBadIDs []types.UUID
	// query from queue->project->organization
	for i := 0; i < len(unitTypes); i++ {
		getParent := false
		if returnParent && unitTypes[i] != types.OrganizationLevel {
			getParent = true
		}
		if len(parentIDs) > 0 {
			// if there are some parentIDs are filled in last round, query them together in current round
			// For example: when query queues in 1st round, queues' parent id ( that is project's id ) will be queried together
			// in 2nd round's project query; same for project query.
			ids[i] = append(ids[i], parentIDs...)
		}
		newOrgUnitMap, parentIDs, newBadIDs, err = processOrgUnitQuery(ids[i], queryFuncs[i], unitTypes[i], getParent)
		if err != nil {
			return nil, nil, err
		}
		if len(newBadIDs) > 0 {
			badIDs = append(badIDs, newBadIDs...)
		}
		for _, orgUnit := range newOrgUnitMap {
			orgUnitMap[orgUnit.ID.String()] = orgUnit
		}
	}

	if returnParent {
		// after all queried done, find each's parent info and fill them into the result map
		fillParentInfo(orgUnitMap)
		for key, orgUnit := range orgUnitMap {
			// as the orgUnitMap contains the parentIDs, so remove the items which are not queried by caller
			if _, exist := queriedOrgUnitIDs[orgUnit.ID.String()]; !exist {
				delete(orgUnitMap, key)
			}
		}
	}
	if len(badIDs) == 0 {
		badIDs = nil
	}
	return orgUnitMap, badIDs, nil
}

// processOrgUnitQuery defines the commons logic for querying the organization/project/queue
// and handle the result
func processOrgUnitQuery(
	idList []types.UUID,
	queryFunc func([]types.UUID) ([]*api.SimplifiedOrgUnitInfo, error),
	unitType string,
	returnParentIDs bool,
) (orgUnitMap map[string]*OrgUnitInTree, parentIDs []types.UUID, badIDs []types.UUID, err error) {
	// the output params
	badIDs = make([]types.UUID, 0, len(idList))
	orgUnitMap = make(map[string]*OrgUnitInTree, len(idList))

	if len(idList) == 0 {
		return orgUnitMap, parentIDs, badIDs, nil
	}

	var orgUnits []*api.SimplifiedOrgUnitInfo
	orgUnits, err = queryFunc(idList)
	if err != nil {
		return orgUnitMap, parentIDs, badIDs, fmt.Errorf("failed to query %s with ids: %w", unitType, err)
	}

	// queried items number is less than ids, got the ids which were not found and put into badIDs
	if len(orgUnits) < len(idList) {
		lackedIDs := getLackedIDs(idList, orgUnits)
		badIDs = append(badIDs, lackedIDs...)
	}

	if returnParentIDs {
		// return parent's id when need
		parentIDs = make([]types.UUID, 0, len(orgUnits))
		for _, orgUnit := range orgUnits {
			parentIDs = append(parentIDs, orgUnit.ParentID)
		}
	}

	// put the queried org-units into output map
	for _, orgUnit := range orgUnits {
		key := orgUnit.ID.String()
		orgUnitMap[key] = &OrgUnitInTree{
			Type:   unitType,
			ID:     orgUnit.ID,
			Name:   orgUnit.Name,
			Status: orgUnit.Status,
		}
		if returnParentIDs {
			// if need return parent, put parent id firstly and parent's other info will be filled at the end
			orgUnitMap[key].Parent = &OrgUnitInTree{
				ID: orgUnit.ParentID,
			}
		}
	}

	return orgUnitMap, parentIDs, badIDs, nil
}

func fillParentInfo(orgUnitMap map[string]*OrgUnitInTree) {
	for _, orgUnit := range orgUnitMap {
		if orgUnit.Parent == nil {
			continue
		}
		parentOrgUnit := orgUnitMap[orgUnit.Parent.ID.String()]
		orgUnit.Parent.Type = parentOrgUnit.Type
		orgUnit.Parent.Name = parentOrgUnit.Name
		orgUnit.Parent.Status = parentOrgUnit.Status
		orgUnit.Parent.Parent = parentOrgUnit.Parent
	}
}

// GetAncestorOrgUnits get the queried orgUnit's ancestors
func GetAncestorOrgUnits(db *gorm.DB, orgUnit *OrgUnit) ([]*OrgUnit, error) {
	var ancestorOrgUnits []*OrgUnit
	orgUnitMap, badIDs, err := GetOrgUnitsWithIDs(db, []*OrgUnit{orgUnit}, true)
	if err != nil || len(badIDs) > 0 {
		return nil, fmt.Errorf("failed on query %s %v and its ancestors DB operations", orgUnit.Type, orgUnit.ID)
	}
	parent := orgUnitMap[orgUnit.ID.String()].Parent
	for parent != nil {
		ancestorOrgUnits = append(ancestorOrgUnits,
			&OrgUnit{
				Type: parent.Type,
				ID:   parent.ID,
			})
		parent = parent.Parent
	}
	return ancestorOrgUnits, nil
}

// GetUserLocatedOrgUnitTree query the organization-project trees that the user locates
/*
 input params:
   - roleMode: OrgUnitTreeRoleModeAny (no role filter), OrgUnitTreeRoleModeNormalUser
     (OrganizationNormalUser / ProjectNormalUser only), or OrgUnitTreeRoleModeManagement
     (organization/project admin roles only).
   - returnFromTop: when it is true, return from organization to projects; otherwise, return from projects to organization.
     For example, when the user locates in following organizations and projects
     |--OrganizationA
        |--Project1
        |--Project2
     |--OrganizationB

   - If returnFromTop==false, returns:
	[
		{
			Type: "project",
			ID: project1-uuid,
			Name: Project1,
			Status: "active",
			Parent: {
				Type: "organization",
				ID: organizationA-uuid,
				Name: "OrganizationA",
				Status: "active",
			}
		},
		{
			Type: "project",
			ID: project2-uuid,
			Name: Project2,
			Status: "active",
			Parent: {
				Type: "organization",
				ID: organizationA-uuid,
				Name: "OrganizationA"
				Status: "active",
			}
		},
		{
			Type: "organization",
			ID: organizationB-uuid,
			Name: "OrganizationB"
			Status: "active",
		}
	]

   - If returnFromTop==true, returns:
	[
		{
			Type: "organization",
			ID: organizationA-uuid,
			Name: "OrganizationA",
			Status: "active",
			Children: [
				 {
					 Type: "project",
					 ID: project1-uuid,
					 Name: "Project1",
					 Status: "active",
				 },
				 {
					 Type: "project",
					 ID: project2-uuid,
					 Name: "Project2",
					 Status: "active",
				 },
			]
		},
		{
			Type: "organization",
			ID: organizationB-uuid,
			Name: "OrganizationB
			Status: "active",
		}
	]

 return values:
 - []*OrgUnitInTree: the list of project-organization / organization-project trees that the user locates.
 - The item in the slice can be an organization when the user locates in an organization but not in any under projects.
 - The highest level is organization level, not platform level.
*/
func GetUserLocatedOrgUnitTree(
	db *gorm.DB,
	userID int64,
	returnFromTop bool,
	returnQueues bool,
	roleMode OrgUnitTreeRoleMode,
) ([]*OrgUnitInTree, error) {
	if db == nil || userID <= 0 {
		return nil, errors.New("bad db or user id")
	}

	dbModel := dbmodel.NewDBModel(db)
	userAsRoles := userAsRolesForOrgUnitTree(roleMode, true)
	userOrganizations, _, err := dbModel.GetUserLocatedOrganizations(userID, &api.UserInOrgUnitQuery{
		Paging: types.Paging{
			Page:     -1,
			PageSize: -1,
		},
		UserAsRoles: userAsRoles,
	}, false)
	if err != nil {
		return nil, fmt.Errorf("failed on query user %d located organizations: %w", userID, err)
	}
	organizations := make([]*api.Organization, len(userOrganizations))
	for index, userOrganization := range userOrganizations {
		organizations[index] = &userOrganization.Organization
	}

	userAsRoles = userAsRolesForOrgUnitTree(roleMode, false)
	userProjects, err := dbModel.GetUserLocatedProjects(userID, &api.UserInOrgUnitQuery{
		Paging: types.Paging{
			Page:     -1,
			PageSize: -1,
		},
		UserAsRoles: userAsRoles,
	}, false)
	if err != nil {
		return nil, fmt.Errorf("failed on query user %d located projects: %w", userID, err)
	}

	projectIDs := make([]types.UUID, len(userProjects))
	projects := make([]*api.Project, len(userProjects))
	for index, userProject := range userProjects {
		projectIDs[index] = userProject.ID
		projects[index] = &userProject.Project
	}

	var userQueues []*api.UserQueue
	if returnQueues {
		userQueues, _, err = dbModel.GetUserLocatedQueues(userID,
			&api.UserInOrgUnitQuery{
				Paging: types.Paging{
					Page:     -1,
					PageSize: -1,
				},
				Parents: projectIDs,
			}, false)
		if err != nil {
			return nil, fmt.Errorf("failed on query user %d located queues: %w", userID, err)
		}
	}

	queues := make([]*api.Queue, len(userQueues))
	for index, userQueue := range userQueues {
		queues[index] = &userQueue.Queue
	}
	result := ConvertToOrgUnitInTree(projects, organizations, queues, returnFromTop)

	return result, nil
}

// GetUserOrgUnitsAsRole get the organizations and projects list in
// which the specified user located and with specified roles
func GetUserOrgUnitsAsRole(
	db *gorm.DB,
	userID int64,
	roleIDs []int64,
) ([]*OrgUnit, error) {
	if db == nil || userID <= 0 || len(roleIDs) == 0 {
		return nil, fmt.Errorf("bad db or userID or roleIDs parameter")
	}

	var orgUnits []*OrgUnit
	dbModel := dbmodel.NewDBModel(db)

	userOrganizations, _, err := dbModel.GetUserLocatedOrganizations(userID, &api.UserInOrgUnitQuery{
		Paging: types.Paging{
			Page:     -1,
			PageSize: -1,
		},
		UserAsRoles: roleIDs,
	}, false)
	if err != nil {
		return nil, fmt.Errorf("failed on query user %d located organizations: %w", userID, err)
	}
	if len(userOrganizations) > 0 {
		orgUnits = make([]*OrgUnit, len(userOrganizations))
		for index, userOrganization := range userOrganizations {
			orgUnits[index] = &OrgUnit{
				Type: types.OrganizationLevel,
				ID:   userOrganization.ID,
			}
		}
	}

	userProjects, err := dbModel.GetUserLocatedProjects(userID, &api.UserInOrgUnitQuery{
		Paging: types.Paging{
			Page:     -1,
			PageSize: -1,
		},
		UserAsRoles: roleIDs,
	}, false)
	if err != nil {
		return nil, fmt.Errorf("failed on query user %d located projects: %w", userID, err)
	}
	if len(userProjects) > 0 {
		for _, userProject := range userProjects {
			orgUnits = append(orgUnits, &OrgUnit{
				Type: types.ProjectLevel,
				ID:   userProject.ID,
			})
		}
	}

	userQueues, _, err := dbModel.GetUserLocatedQueues(userID, &api.UserInOrgUnitQuery{
		Paging: types.Paging{
			Page:     -1,
			PageSize: -1,
		},
		UserAsRoles: roleIDs,
	}, false)
	if err != nil {
		return nil, fmt.Errorf("failed on query user %d located queues: %w", userID, err)
	}
	if len(userQueues) > 0 {
		for _, userQueue := range userQueues {
			orgUnits = append(orgUnits, &OrgUnit{
				Type: types.QueueLevel,
				ID:   userQueue.ID,
			})
		}
	}

	return orgUnits, nil
}

// GetFullOrgUnitTree the internal API for QM to do recovery once fails over
func GetFullOrgUnitTree(db *gorm.DB) ([]*OrgUnitInTree, error) {
	dbModel := dbmodel.NewDBModel(db)

	allOrganizations, _, err := dbModel.GetOrganizationList(&api.OrganizationQuery{
		Paging: types.NewNoPaging(),
	})
	if err != nil {
		return nil, fmt.Errorf("failed on query all organizations: %w", err)
	}
	if len(allOrganizations) == 0 {
		return []*OrgUnitInTree{}, nil
	}

	organizations := make([]*api.Organization, len(allOrganizations))
	for index, organizationInfo := range allOrganizations {
		organizations[index] = &api.Organization{
			BaseModel: types.BaseModel{ID: organizationInfo.ID},
			Name:      organizationInfo.Name,
			Status:    organizationInfo.Status,
		}
	}

	allProjects, _, err := dbModel.GetProjectList(&api.ProjectQuery{
		Paging: types.NewNoPaging(),
	})
	if err != nil {
		return nil, fmt.Errorf("failed on query all projects: %w", err)
	}
	if len(allProjects) > 0 {
		projects := make([]*api.Project, len(allProjects))
		for index, projectInfo := range allProjects {
			projects[index] = &api.Project{
				BaseModel:      types.BaseModel{ID: projectInfo.ID},
				Name:           projectInfo.Name,
				Status:         projectInfo.Status,
				OrganizationID: projectInfo.OrganizationID,
			}
		}

		allQueues, _, err := dbModel.GetQueueList(&api.QueueQuery{
			Paging: types.NewNoPaging(),
		})
		if err != nil {
			return nil, fmt.Errorf("failed on query all queues: %w", err)
		}
		queues := make([]*api.Queue, len(allQueues))
		if len(allQueues) > 0 {
			for index, queueInfo := range allQueues {
				queues[index] = &api.Queue{
					BaseModel: types.BaseModel{ID: queueInfo.ID},
					Name:      queueInfo.Name,
					Status:    queueInfo.Status,
					ProjectID: queueInfo.ProjectID,
				}
			}
		}
		result := ConvertToOrgUnitInTree(projects, organizations, queues, true)
		return result, nil
	}

	result := ConvertToOrgUnitInTree([]*api.Project{}, organizations, []*api.Queue{}, true)
	return result, nil
}

// GetProjectIDsByOrganization 获取组织下的所有项目ID（不包括已软删除的项目）
// 参数:
//   - ctx context.Context: 上下文
//   - db *gorm.DB: 数据库连接
//   - orgID types.UUID: 组织ID
//
// 返回值:
//   - map[types.UUID]struct{}: 项目ID映射，用于判断项目是否存在
//   - error: 错误信息
func GetProjectIDsByOrganization(ctx context.Context, db *gorm.DB, orgID types.UUID) (map[types.UUID]struct{}, error) {
	if db == nil {
		return nil, fmt.Errorf("bad db parameter")
	}
	dbModel := dbmodel.NewDBModel(db)

	// 使用 Model(&api.Project{}) 以便 GORM 自动过滤软删除的记录
	projectIDs, err := dbModel.GetProjectsInOrg(ctx, orgID, false)
	if err != nil {
		return nil, fmt.Errorf("failed to get projects in organization %s: %w", orgID.String(), err)
	}

	// 转换为map格式，用于快速查找
	result := make(map[types.UUID]struct{}, len(projectIDs))
	for _, id := range projectIDs {
		result[id] = struct{}{}
	}

	return result, nil
}

// HasOwnerOfOrgUnit check if any of the provided user is the owner of specified org-unit and its descendants
//
// input params:
//   - userID: the user id
//   - orgUnit: the orgUnit to check, including its type and id.
//     Its type supports: platform / organization / project
//   - checkDescendants: whether check the org-unit's descendant
//
// return values:
//   - true: when the user is an owner of the orgUnit (or its descendants if checkDescendants is true)
func HasOwnerOfOrgUnit(db *gorm.DB, userIDs []int64, orgUnit OrgUnit, checkDescendants bool) (bool, error) {
	if db == nil {
		return false, fmt.Errorf("bad db parameter")
	}

	if orgUnit.Type == types.QueueLevel || (orgUnit.Type == types.PlatformLevel && !checkDescendants) {
		// when do not check descendant, there is no owner for platform level
		return false, nil
	}

	dbModel := dbmodel.NewDBModel(db)
	var hasOwner bool
	var err error
	queryParam := &api.QueryOrgUnitsParam{
		Paging:   types.NewNoPaging(),
		IDs:      []types.UUID{orgUnit.ID},
		OwnerIDs: userIDs,
	}
	if orgUnit.Type == types.PlatformLevel {
		queryParam.IDs = []types.UUID{}
	}

	if orgUnit.Type != types.ProjectLevel {
		// check if there is the owner of any organization
		hasOwner, err = hasOwnerOfOrgUnit(dbModel, types.OrganizationLevel, queryParam)
		if hasOwner || err != nil {
			return hasOwner, err
		}
		if !checkDescendants {
			return false, nil
		}
	}
	if orgUnit.Type == types.OrganizationLevel {
		// query projects under the organization
		queryParam.IDs, err = getProjIDsInOrg(db, orgUnit.ID)
		if err != nil {
			return false, fmt.Errorf("failed on projects in organization: %w", err)
		}
		if len(queryParam.IDs) == 0 {
			return false, nil
		}
	}

	hasOwner, err = hasOwnerOfOrgUnit(dbModel, types.ProjectLevel, queryParam)
	if hasOwner || err != nil {
		return hasOwner, err
	}

	return false, nil
}

func hasOwnerOfOrgUnit(
	dbModel dbmodel.ProjectManagementDBModel,
	orgUnitType string,
	queryParam *api.QueryOrgUnitsParam,
) (bool, error) {
	var total int64
	var err error
	if orgUnitType == types.OrganizationLevel {
		_, total, err = dbModel.GetOrganizations(queryParam)
	} else if orgUnitType == types.ProjectLevel {
		_, total, err = dbModel.GetProjects(queryParam)
	}
	if err != nil {
		return false, fmt.Errorf("failed on query %s: %w", orgUnitType, err)
	}
	if total > 0 {
		return true, nil
	}
	return false, nil
}

func getProjIDsInOrg(db *gorm.DB, orgID types.UUID) ([]types.UUID, error) {
	// query projects under the organization
	projectIDs, err := GetProjectIDsByOrganization(context.Background(), db, orgID)
	if err != nil {
		return []types.UUID{}, fmt.Errorf("failed on projects in organization: %w", err)
	}
	if len(projectIDs) == 0 {
		return []types.UUID{}, nil
	}

	projIDs := make([]types.UUID, 0, len(projectIDs))
	for projectID := range projectIDs {
		projIDs = append(projIDs, projectID)
	}
	return projIDs, nil
}
