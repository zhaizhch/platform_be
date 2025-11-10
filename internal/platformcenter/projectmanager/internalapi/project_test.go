package internalapi

import (
	"reflect"
	"testing"

	apicommon "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	iamapi "gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/api"
	pmapi "gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"

	"github.com/stretchr/testify/suite"
)

type ProjectTestSuite struct {
	*types.DatabaseSuiteWithData
	organizationIDs [3]types.UUID
	projectIDs      [3]types.UUID
	queueIDs        [3]types.UUID
	organizations   []*pmapi.Organization
	projects        []*pmapi.Project
	queues          []*pmapi.Queue
	unitMap         map[string]*OrgUnitInTree
}

func TestProjectAPI(t *testing.T) {
	ds := types.NewDatabaseWithDataSuite(
		[]string{"../../../deploy/platform/init/iam.sql"},
		&iamapi.User{},
		&pmapi.Organization{},
		&pmapi.Project{},
		&pmapi.Queue{},
		&pmapi.UserPeerRelation{},
		&pmapi.UserRelationRoles{},
	)
	suite.Run(t, &ProjectTestSuite{DatabaseSuiteWithData: ds})
}

func (s *ProjectTestSuite) BeforeTest(suiteName, testName string) {
	s.DatabaseSuiteWithData.BeforeTest(suiteName, testName)
	s.InitTestData()
}

// InitTestData initialize the following test data
/*
--test-org1 (user: 1 - OrganizationUser, 2 - OrganizationAdmin)
 |----test-org1-proj1 (user:1 - ProjectAdmin,2 - ProjectAdmin)
    |----test-org1-proj1-queue1 (user: 1)
    |----test-org1-proj1-queue2 (user: 2 - frozen)
 |----test-org1-proj2 (user:2 - deleting)
    |----test-org1-proj2-queue1 (user: 2)
--test-org2 (user: 1 - OrganizationAdmin)

*/
func (s *ProjectTestSuite) InitTestData() {
	for i := 0; i < 3; i++ {
		s.organizationIDs[i] = types.NewUUID()
		s.projectIDs[i] = types.NewUUID()
		s.queueIDs[i] = types.NewUUID()
	}

	s.organizations = []*pmapi.Organization{
		{
			BaseModel: types.BaseModel{ID: s.organizationIDs[0]},
			Name:      "test-org1",
			Creator:   1,
			Owner:     1,
			Status:    "active",
		},
		{
			BaseModel: types.BaseModel{ID: s.organizationIDs[1]},
			Name:      "test-org2",
			Creator:   1,
			Owner:     1,
			Status:    "frozen",
		},
	}
	s.projects = []*pmapi.Project{
		{
			BaseModel:      types.BaseModel{ID: s.projectIDs[0]},
			Name:           "test-org1-proj1",
			Creator:        1,
			Owner:          1,
			Status:         "active",
			OrganizationID: s.organizationIDs[0],
		},
		{
			BaseModel:      types.BaseModel{ID: s.projectIDs[1]},
			Name:           "test-org1-proj2",
			Creator:        1,
			Owner:          1,
			Status:         "frozen",
			OrganizationID: s.organizationIDs[0],
		},
	}

	s.queues = []*pmapi.Queue{
		{
			BaseModel: types.BaseModel{ID: s.queueIDs[0]},
			Name:      "test-org1-proj1-queue1",
			Creator:   1,
			Status:    "active",
			ProjectID: s.projectIDs[0],
		},
		{
			BaseModel: types.BaseModel{ID: s.queueIDs[1]},
			Name:      "test-org1-proj1-queue2",
			Creator:   1,
			Status:    "frozen",
			ProjectID: s.projectIDs[0],
		},
		{
			BaseModel: types.BaseModel{ID: s.queueIDs[2]},
			Name:      "test-org1-proj2-queue1",
			Creator:   1,
			Status:    "active",
			ProjectID: s.projectIDs[1],
		},
	}

	userPeerRelation := []pmapi.UserPeerRelation{
		{
			UserID:   1,
			PeerType: types.OrgUnitTypeOrganization,
			PeerID:   s.organizationIDs[0],
			Status:   "active",
		},
		{
			UserID:   1,
			PeerType: types.OrgUnitTypeProject,
			PeerID:   s.projectIDs[0],
			Status:   "active",
		},
		{
			UserID:   1,
			PeerType: "queue",
			PeerID:   s.queueIDs[0],
			Status:   "active",
		},
		{
			UserID:   1,
			PeerType: types.OrgUnitTypeOrganization,
			PeerID:   s.organizationIDs[1],
			Status:   "active",
		},
		{
			UserID:   2,
			PeerType: types.OrgUnitTypeOrganization,
			PeerID:   s.organizationIDs[0],
			Status:   "active",
		},
		{
			UserID:   2,
			PeerType: types.OrgUnitTypeProject,
			PeerID:   s.projectIDs[0],
			Status:   "active",
		},
		{
			UserID:   2,
			PeerType: "queue",
			PeerID:   s.queueIDs[1],
			Status:   "frozen",
		},
		{
			UserID:   2,
			PeerType: types.OrgUnitTypeProject,
			PeerID:   s.projectIDs[1],
			Status:   "deleting",
		},
		{
			UserID:   2,
			PeerType: "queue",
			PeerID:   s.queueIDs[2],
			Status:   "active",
		},
	}

	s.DB().CreateInBatches(&s.organizations, len(s.organizations))
	s.DB().CreateInBatches(&s.projects, len(s.projects))
	s.DB().CreateInBatches(&s.queues, len(s.queues))
	s.DB().CreateInBatches(&userPeerRelation, len(userPeerRelation))

	userRolesInRelations := []pmapi.UserRelationRoles{
		{
			UserPeerRelationID: userPeerRelation[0].ID,
			RoleID:             apicommon.RoleIDMap[apicommon.OrganizationRoleUser],
		},
		{
			UserPeerRelationID: userPeerRelation[1].ID,
			RoleID:             apicommon.RoleIDMap[apicommon.ProjectRoleAdmin],
		},
		{
			UserPeerRelationID: userPeerRelation[3].ID,
			RoleID:             apicommon.RoleIDMap[apicommon.OrganizationRoleAdmin],
		},
		{
			UserPeerRelationID: userPeerRelation[4].ID,
			RoleID:             apicommon.RoleIDMap[apicommon.OrganizationRoleAdmin],
		},
		{
			UserPeerRelationID: userPeerRelation[5].ID,
			RoleID:             apicommon.RoleIDMap[apicommon.ProjectRoleAdmin],
		},
		{
			UserPeerRelationID: userPeerRelation[7].ID,
			RoleID:             apicommon.RoleIDMap[apicommon.ProjectRoleUser],
		},
	}
	s.DB().CreateInBatches(&userRolesInRelations, len(userRolesInRelations))

	s.unitMap = make(map[string]*OrgUnitInTree, 10)
	s.unitMap[s.organizationIDs[0].String()] = s.buildOrgInTreeFromOrg(s.organizations[0])
	s.unitMap[s.organizationIDs[1].String()] = s.buildOrgInTreeFromOrg(s.organizations[1])
	s.unitMap[s.projectIDs[0].String()] = s.buildOrgInTreeFromProject(s.projects[0])
	s.unitMap[s.projectIDs[1].String()] = s.buildOrgInTreeFromProject(s.projects[1])
	s.unitMap[s.queueIDs[0].String()] = s.buildOrgInTreeFromQueue(s.queues[0])
	s.unitMap[s.queueIDs[1].String()] = s.buildOrgInTreeFromQueue(s.queues[1])
	s.unitMap[s.queueIDs[2].String()] = s.buildOrgInTreeFromQueue(s.queues[2])
}

func (s *ProjectTestSuite) buildOrgInTreeFromOrg(organization *pmapi.Organization) *OrgUnitInTree {
	return &OrgUnitInTree{
		Type:   types.OrgUnitTypeOrganization,
		ID:     organization.ID,
		Name:   organization.Name,
		Status: organization.Status,
	}
}

func (s *ProjectTestSuite) buildOrgInTreeFromProject(project *pmapi.Project) *OrgUnitInTree {
	projectNode := &OrgUnitInTree{
		Type:   types.OrgUnitTypeProject,
		ID:     project.ID,
		Name:   project.Name,
		Status: project.Status,
	}
	projectNode.Parent = s.unitMap[project.OrganizationID.String()]
	projectNode.Parent.Children = append(projectNode.Parent.Children, projectNode)
	return projectNode
}

func (s *ProjectTestSuite) buildOrgInTreeFromQueue(queue *pmapi.Queue) *OrgUnitInTree {
	queueNode := &OrgUnitInTree{
		Type:   "queue",
		ID:     queue.ID,
		Name:   queue.Name,
		Status: queue.Status,
	}
	queueNode.Parent = s.unitMap[queue.ProjectID.String()]
	queueNode.Parent.Children = append(queueNode.Parent.Children, queueNode)
	return queueNode
}

func (s *ProjectTestSuite) TestIsOrgUnitActive() {
	tests := []struct {
		target OrgUnit
		expect bool
	}{
		{
			target: OrgUnit{
				Type: types.OrgUnitTypeOrganization,
				ID:   s.organizationIDs[0],
			},
			expect: s.organizations[0].Status == "active",
		},
		{
			target: OrgUnit{
				Type: types.OrgUnitTypeProject,
				ID:   s.projectIDs[0],
			},
			expect: s.projects[0].Status == "active",
		},
		{
			target: OrgUnit{
				Type: types.OrgUnitTypeOrganization,
				ID:   s.organizationIDs[1],
			},
			expect: s.organizations[1].Status == "active",
		},
		{
			target: OrgUnit{
				Type: types.OrgUnitTypeProject,
				ID:   s.projectIDs[1],
			},
			expect: s.projects[1].Status == "active",
		},
		{
			target: OrgUnit{
				Type: types.OrgUnitTypeProject,
				ID:   s.projectIDs[1],
			},
			expect: s.projects[1].Status == "active",
		},
		{
			target: OrgUnit{
				Type: "queue",
				ID:   s.queues[0].ID,
			},
			expect: s.queues[0].Status == "active" && s.projects[0].Status == "active",
		},
	}

	for _, tt := range tests {
		gotBool, _ := IsOrgUnitActive(s.DB(), tt.target)

		s.Assert().Equal(tt.expect, gotBool)
	}
}

func (s *ProjectTestSuite) TestIsUserActiveInOrgUnit() {
	tests := []struct {
		target OrgUnit
		userID int64
		expect bool
	}{
		{
			target: OrgUnit{
				Type: types.OrgUnitTypeOrganization,
				ID:   s.organizationIDs[0],
			},
			userID: 1,
			expect: true,
		},
		{
			target: OrgUnit{
				Type: types.OrgUnitTypeProject,
				ID:   s.projectIDs[0],
			},
			userID: 1,
			expect: true,
		},
		{
			target: OrgUnit{
				Type: types.OrgUnitTypeOrganization,
				ID:   s.organizationIDs[1],
			},
			userID: 1,
			expect: false,
		},

		{
			target: OrgUnit{
				Type: "queue",
				ID:   s.queueIDs[0],
			},
			userID: 1,
			expect: true,
		},
		{
			target: OrgUnit{
				Type: types.OrgUnitTypeProject,
				ID:   s.projectIDs[0],
			},
			userID: 2,
			expect: true,
		},
		{
			target: OrgUnit{
				Type: "queue",
				ID:   s.queueIDs[1],
			},
			userID: 2,
			expect: false,
		},
		{
			target: OrgUnit{
				Type: "queue",
				ID:   s.queueIDs[2],
			},
			userID: 2,
			expect: false,
		},
	}

	for _, tt := range tests {
		gotBool, _ := IsUserActiveInActiveOrgUnit(s.DB(), tt.userID, tt.target)

		s.Assert().Equal(tt.expect, gotBool)
	}
}

func (s *ProjectTestSuite) TestIsMemberOfOrgUnit() {
	tests := []struct {
		target OrgUnit
		userID int64
		expect bool
	}{
		{
			target: OrgUnit{
				Type: types.OrgUnitTypeOrganization,
				ID:   s.organizationIDs[0],
			},
			userID: 1,
			expect: true,
		},
		{
			target: OrgUnit{
				Type: types.OrgUnitTypeProject,
				ID:   s.projectIDs[0],
			},
			userID: 1,
			expect: true,
		},
		{
			target: OrgUnit{
				Type: types.OrgUnitTypeOrganization,
				ID:   s.organizationIDs[1],
			},
			userID: 1,
			expect: true,
		},
		{
			target: OrgUnit{
				Type: "queue",
				ID:   s.queueIDs[0],
			},
			userID: 1,
			expect: true,
		},
		{
			target: OrgUnit{
				Type: "queue",
				ID:   s.queueIDs[1],
			},
			userID: 1,
			expect: false,
		},
		{
			target: OrgUnit{
				Type: types.OrgUnitTypeProject,
				ID:   s.projectIDs[0],
			},
			userID: 2,
			expect: true,
		},
		{
			target: OrgUnit{
				Type: "queue",
				ID:   s.queueIDs[1],
			},
			userID: 2,
			expect: true,
		},
		{
			target: OrgUnit{
				Type: "queue",
				ID:   s.queueIDs[2],
			},
			userID: 2,
			expect: true,
		},
		{
			target: OrgUnit{
				Type: types.OrgUnitTypeOrganization,
				ID:   s.organizationIDs[1],
			},
			userID: 2,
			expect: false,
		},
	}

	for _, tt := range tests {
		gotBool, _ := IsMemberOfOrgUnit(s.DB(), tt.userID, tt.target)

		s.Assert().Equal(tt.expect, gotBool)
	}
}

var testBadIDs = []types.UUID{
	types.NewUUID(),
	types.NewUUID(),
}

func (s *ProjectTestSuite) TestGetOrgUnitsWithIDs() {
	tests := []struct {
		targets           []*OrgUnit
		returnAncestor    bool
		expectOrgUnitsMap map[string]*OrgUnitInTree
		expectBadIDs      []types.UUID
	}{
		{
			targets: []*OrgUnit{
				{
					Type: types.OrgUnitTypeOrganization,
					ID:   s.organizationIDs[0],
				},
				{
					Type: types.OrgUnitTypeProject,
					ID:   s.projectIDs[0],
				},
			},
			returnAncestor: true,
			expectOrgUnitsMap: map[string]*OrgUnitInTree{
				s.organizationIDs[0].String(): s.unitMap[s.organizationIDs[0].String()],
				s.projectIDs[0].String():      s.unitMap[s.projectIDs[0].String()],
			},
		},
		{
			targets: []*OrgUnit{
				{
					Type: types.OrgUnitTypeProject,
					ID:   s.projectIDs[0],
				},
				{
					Type: types.OrgUnitTypeProject,
					ID:   s.projectIDs[1],
				},
			},
			returnAncestor: true,
			expectOrgUnitsMap: map[string]*OrgUnitInTree{
				s.projectIDs[0].String(): s.unitMap[s.projectIDs[0].String()],
				s.projectIDs[1].String(): s.unitMap[s.projectIDs[1].String()],
			},
		},
		{
			targets: []*OrgUnit{
				{
					Type: types.OrgUnitTypeProject,
					ID:   s.projectIDs[0],
				},
				{
					Type: types.OrgUnitTypeProject,
					ID:   s.projectIDs[1],
				},
				{
					Type: types.OrgUnitTypeOrganization,
					ID:   s.organizationIDs[0],
				},
			},
			returnAncestor: false,
			expectOrgUnitsMap: map[string]*OrgUnitInTree{
				s.projectIDs[0].String():      s.unitMap[s.projectIDs[0].String()],
				s.projectIDs[1].String():      s.unitMap[s.projectIDs[1].String()],
				s.organizationIDs[0].String(): s.unitMap[s.organizationIDs[0].String()],
			},
		},
		{
			targets: []*OrgUnit{
				{
					Type: types.OrgUnitTypeProject,
					ID:   s.projectIDs[0],
				},
				{
					Type: types.OrgUnitTypeProject,
					ID:   s.projectIDs[1],
				},
				{
					Type: types.OrgUnitTypeProject,
					ID:   testBadIDs[0],
				},
				{
					Type: types.OrgUnitTypeOrganization,
					ID:   testBadIDs[1],
				},
			},
			returnAncestor: false,
			expectOrgUnitsMap: map[string]*OrgUnitInTree{
				s.projectIDs[0].String(): s.unitMap[s.projectIDs[0].String()],
				s.projectIDs[1].String(): s.unitMap[s.projectIDs[1].String()],
			},
			expectBadIDs: []types.UUID{
				testBadIDs[0],
				testBadIDs[1],
			},
		},
		{
			targets: []*OrgUnit{
				{
					Type: "queue",
					ID:   s.queueIDs[0],
				},
				{
					Type: "queue",
					ID:   s.queueIDs[1],
				},
				{
					Type: "queue",
					ID:   s.queueIDs[2],
				},
			},
			returnAncestor: true,
			expectOrgUnitsMap: map[string]*OrgUnitInTree{
				s.queueIDs[0].String(): s.unitMap[s.queueIDs[0].String()],
				s.queueIDs[1].String(): s.unitMap[s.queueIDs[1].String()],
				s.queueIDs[2].String(): s.unitMap[s.queueIDs[2].String()],
			},
		},
	}

	for _, tt := range tests {
		gotOrgUnitsMap, gotBadIDs, err := GetOrgUnitsWithIDs(s.DB(), tt.targets, tt.returnAncestor)
		s.Assert().Equal(nil, err)
		s.Assert().True(EqualOrgUnitInTreeMap(tt.expectOrgUnitsMap, gotOrgUnitsMap, tt.returnAncestor == true, false))
		s.Assert().True(reflect.DeepEqual(gotBadIDs, tt.expectBadIDs))

	}
}

func (s *ProjectTestSuite) TestGetUserLocatedOrgUnitTree() {
	tests := []struct {
		name                 string
		userID               int64
		returnFromTop        bool
		returnQueues         bool
		asManagementRoles    bool
		expectedOrgUnitsInfo []*OrgUnitInTree
	}{
		{
			name:   "get tree structure that user-1 locates",
			userID: 1,
			expectedOrgUnitsInfo: []*OrgUnitInTree{
				s.unitMap[s.projectIDs[0].String()],
				s.unitMap[s.organizationIDs[1].String()],
			},
		},

		{
			name:         "get tree structure (including queue level) that user-1 locates",
			userID:       1,
			returnQueues: true,
			expectedOrgUnitsInfo: []*OrgUnitInTree{
				s.unitMap[s.queueIDs[0].String()],
				s.unitMap[s.organizationIDs[1].String()],
			},
		},
		{
			name:   "get tree structure that user-2 locates",
			userID: 2,
			expectedOrgUnitsInfo: []*OrgUnitInTree{
				s.unitMap[s.projectIDs[0].String()],
				s.unitMap[s.projectIDs[1].String()],
			},
		},
		{
			name:          "get tree structure that user-1 locates with queues",
			userID:        1,
			returnFromTop: true,
			returnQueues:  true,
			expectedOrgUnitsInfo: []*OrgUnitInTree{
				s.unitMap[s.organizationIDs[1].String()],
				{
					Type:   types.OrgUnitTypeOrganization,
					ID:     s.organizations[0].ID,
					Name:   s.organizations[0].Name,
					Status: s.organizations[0].Status,
					Children: []*OrgUnitInTree{
						{
							Type:   types.OrgUnitTypeProject,
							ID:     s.projects[0].ID,
							Name:   s.projects[0].Name,
							Status: s.projects[0].Status,
							Children: []*OrgUnitInTree{
								{
									Type:   "queue",
									ID:     s.queues[0].ID,
									Name:   s.queues[0].Name,
									Status: s.queues[0].Status,
								},
							},
						},
					},
				},
			},
		},

		{
			name:          "get tree structure that user-2 locates from top to bottom",
			userID:        2,
			returnFromTop: true,
			expectedOrgUnitsInfo: []*OrgUnitInTree{
				{
					Type:   types.OrgUnitTypeOrganization,
					ID:     s.organizations[0].ID,
					Name:   s.organizations[0].Name,
					Status: s.organizations[0].Status,
					Children: []*OrgUnitInTree{
						{
							Type:   types.OrgUnitTypeProject,
							ID:     s.projects[0].ID,
							Name:   s.projects[0].Name,
							Status: s.projects[0].Status,
						},
						{
							Type:   types.OrgUnitTypeProject,
							ID:     s.projects[1].ID,
							Name:   s.projects[1].Name,
							Status: s.projects[1].Status,
						},
					},
				},
			},
		},

		{
			name:              "get tree structure that user-2 locates with queues and as management roles",
			userID:            2,
			returnFromTop:     true,
			returnQueues:      true,
			asManagementRoles: true,
			expectedOrgUnitsInfo: []*OrgUnitInTree{
				{
					Type:   types.OrgUnitTypeOrganization,
					ID:     s.organizations[0].ID,
					Name:   s.organizations[0].Name,
					Status: s.organizations[0].Status,
					Children: []*OrgUnitInTree{
						{
							Type:   types.OrgUnitTypeProject,
							ID:     s.projects[0].ID,
							Name:   s.projects[0].Name,
							Status: s.projects[0].Status,
							Children: []*OrgUnitInTree{
								{
									Type:   "queue",
									ID:     s.queues[1].ID,
									Name:   s.queues[1].Name,
									Status: s.queues[1].Status,
								},
							},
						},
					},
				},
			},
		},
		{
			name:              "get tree structure that user-1 locates and as management roles",
			userID:            1,
			returnFromTop:     true,
			asManagementRoles: true,
			expectedOrgUnitsInfo: []*OrgUnitInTree{
				{
					Type:   types.OrgUnitTypeProject,
					ID:     s.projects[0].ID,
					Name:   s.projects[0].Name,
					Status: s.projects[0].Status,
				},
				{
					Type:   types.OrgUnitTypeOrganization,
					ID:     s.organizations[1].ID,
					Name:   s.organizations[1].Name,
					Status: s.organizations[1].Status,
				},
			},
		},
		{
			name:              "get tree structure that user-1 locates and as management roles",
			userID:            1,
			returnFromTop:     false,
			asManagementRoles: true,
			expectedOrgUnitsInfo: []*OrgUnitInTree{
				{
					Type:   types.OrgUnitTypeProject,
					ID:     s.projects[0].ID,
					Name:   s.projects[0].Name,
					Status: s.projects[0].Status,
				},
				{
					Type:   types.OrgUnitTypeOrganization,
					ID:     s.organizations[1].ID,
					Name:   s.organizations[1].Name,
					Status: s.organizations[1].Status,
				},
			},
		},
	}

	for _, tt := range tests {
		gotOrgUnits, gotErr := GetUserLocatedOrgUnitTree(
			s.DB(),
			tt.userID,
			tt.returnFromTop,
			tt.returnQueues,
			tt.asManagementRoles,
		)
		s.Assert().Equal(nil, gotErr)
		s.Assert().True(
			EqualOrgUnitInTreeMap(
				OrgUnitInTreeSliceToMap(tt.expectedOrgUnitsInfo),
				OrgUnitInTreeSliceToMap(gotOrgUnits),
				tt.returnFromTop == false,
				tt.returnFromTop == true),
		)
	}
}

func (s *ProjectTestSuite) TestGetFullOrgUnitTree() {
	tests := []struct {
		name                 string
		expectedOrgUnitsInfo []*OrgUnitInTree
	}{
		{
			name: "get full tree structure",
			expectedOrgUnitsInfo: []*OrgUnitInTree{
				s.unitMap[s.organizationIDs[0].String()],
				s.unitMap[s.organizationIDs[1].String()],
			},
		},
	}

	for _, tt := range tests {
		gotOrgUnits, gotErr := GetFullOrgUnitTree(
			s.DB(),
		)
		s.Assert().Equal(nil, gotErr)
		s.Assert().True(
			EqualOrgUnitInTreeMap(
				OrgUnitInTreeSliceToMap(tt.expectedOrgUnitsInfo),
				OrgUnitInTreeSliceToMap(gotOrgUnits),
				false,
				true),
		)
	}
}
