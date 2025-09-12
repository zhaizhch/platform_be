package internalapi

import (
	"log"
	"reflect"
	"testing"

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
	)
	suite.Run(t, &ProjectTestSuite{DatabaseSuiteWithData: ds})
}

func (s *ProjectTestSuite) BeforeTest(suiteName, testName string) {
	s.DatabaseSuiteWithData.BeforeTest(suiteName, testName)
	s.InitTestData()
}

// InitTestData initialize the following test data
/*
--test-org1
 |----test-org1-proj1 (user:1,2)
    |----test-org1-proj1-queue1 (user: 1)
    |----test-org1-proj1-queue2 (user: 2 - frozen)
 |----test-org1-proj2 (user:2 - deleting)
    |----test-org1-proj2-queue1 (user: 2)
--test-org2 (user: 1)

*/
func (s *ProjectTestSuite) InitTestData() {
	for i := 0; i < 3; i++ {
		s.organizationIDs[i] = types.NewUUID()
		s.projectIDs[i] = types.NewUUID()
		s.queueIDs[i] = types.NewUUID()
	}

	organizations := []pmapi.Organization{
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
			Status:    "active",
		},
	}
	projects := []pmapi.Project{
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
			Status:         "active",
			OrganizationID: s.organizationIDs[0],
		},
	}

	queues := []pmapi.Queue{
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
			Status:    "active",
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
			PeerType: "organization",
			PeerID:   s.organizationIDs[0],
			Status:   "active",
		},
		{
			UserID:   1,
			PeerType: "project",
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
			PeerType: "organization",
			PeerID:   s.organizationIDs[1],
			Status:   "active",
		},
		{
			UserID:   2,
			PeerType: "organization",
			PeerID:   s.organizationIDs[0],
			Status:   "active",
		},
		{
			UserID:   2,
			PeerType: "project",
			PeerID:   s.projectIDs[0],
			Status:   "active",
		},
		{
			UserID:   2,
			PeerType: "project",
			PeerID:   s.queueIDs[1],
			Status:   "frozen",
		},
		{
			UserID:   2,
			PeerType: "project",
			PeerID:   s.projectIDs[1],
			Status:   "deleting",
		},
		{
			UserID:   2,
			PeerType: "project",
			PeerID:   s.queueIDs[2],
			Status:   "active",
		},
	}

	s.DB().CreateInBatches(&organizations, len(organizations))
	s.DB().CreateInBatches(&projects, len(projects))
	s.DB().CreateInBatches(&queues, len(queues))
	s.DB().CreateInBatches(&userPeerRelation, len(userPeerRelation))

	s.unitMap = make(map[string]*OrgUnitInTree, 10)
	s.unitMap[s.organizationIDs[0].String()] = &OrgUnitInTree{
		Type: "organization",
		ID:   s.organizationIDs[0],
		Name: "test-org1",
	}
	s.unitMap[s.projectIDs[0].String()] = &OrgUnitInTree{
		Type: "project",
		ID:   s.projectIDs[0],
		Name: "test-org1-proj1",
		Parent: &OrgUnitInTree{
			Type: "organization",
			ID:   s.organizationIDs[0],
			Name: "test-org1",
		},
	}

	s.unitMap[s.projectIDs[1].String()] = &OrgUnitInTree{
		Type: "project",
		ID:   s.projectIDs[1],
		Name: "test-org1-proj2",
		Parent: &OrgUnitInTree{
			Type: "organization",
			ID:   s.organizationIDs[0],
			Name: "test-org1",
		},
	}

	s.unitMap[s.queueIDs[0].String()] = &OrgUnitInTree{
		Type:   "queue",
		ID:     s.queueIDs[0],
		Name:   "test-org1-proj1-queue1",
		Parent: s.unitMap[s.projectIDs[0].String()],
	}
	s.unitMap[s.queueIDs[1].String()] = &OrgUnitInTree{
		Type:   "queue",
		ID:     s.queueIDs[1],
		Name:   "test-org1-proj1-queue2",
		Parent: s.unitMap[s.projectIDs[0].String()],
	}
	s.unitMap[s.queueIDs[2].String()] = &OrgUnitInTree{
		Type:   "queue",
		ID:     s.queueIDs[2],
		Name:   "test-org1-proj2-queue1",
		Parent: s.unitMap[s.projectIDs[1].String()],
	}

}

func (s *ProjectTestSuite) TestIsOrgUnitActive() {
	tests := []struct {
		target OrgUnit
		expect bool
	}{
		//TODO - add more test case after the tested API is implemented
		{
			target: OrgUnit{
				Type: "organization",
				ID:   s.organizationIDs[0],
			},
			expect: true,
		},
		{
			target: OrgUnit{
				Type: "project",
				ID:   s.projectIDs[0],
			},
			expect: true,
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
		//TODO - add more test case after the tested API is implemented
		{
			target: OrgUnit{
				Type: "organization",
				ID:   s.organizationIDs[0],
			},
			userID: 1,
			expect: true,
		},
		{
			target: OrgUnit{
				Type: "project",
				ID:   s.projectIDs[0],
			},
			userID: 1,
			expect: true,
		},
		{
			target: OrgUnit{
				Type: "organization",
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
				Type: "project",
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

var testBadIds []types.UUID = []types.UUID{
	types.NewUUID(),
	types.NewUUID(),
}

func (s *ProjectTestSuite) TestGetOrgUnitsWithIDs() {
	tests := []struct {
		targets           []*OrgUnit
		returnAncestor    bool
		expectOrgUnitsMap map[string]*OrgUnitInTree
		expectBadIds      []types.UUID
	}{
		{
			targets: []*OrgUnit{
				{
					Type: "organization",
					ID:   s.organizationIDs[0],
				},
				{
					Type: "project",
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
					Type: "project",
					ID:   s.projectIDs[0],
				},
				{
					Type: "project",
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
					Type: "project",
					ID:   s.projectIDs[0],
				},
				{
					Type: "project",
					ID:   s.projectIDs[1],
				},
				{
					Type: "organization",
					ID:   s.organizationIDs[0],
				},
			},
			returnAncestor: false,
			expectOrgUnitsMap: map[string]*OrgUnitInTree{
				s.projectIDs[0].String(): &OrgUnitInTree{
					Type: "project",
					ID:   s.projectIDs[0],
					Name: "test-org1-proj1",
				},
				s.projectIDs[1].String(): &OrgUnitInTree{
					Type: "project",
					ID:   s.projectIDs[1],
					Name: "test-org1-proj2",
				},
				s.organizationIDs[0].String(): &OrgUnitInTree{
					Type: "organization",
					ID:   s.organizationIDs[0],
					Name: "test-org1",
				},
			},
		},
		{
			targets: []*OrgUnit{
				{
					Type: "project",
					ID:   s.projectIDs[0],
				},
				{
					Type: "project",
					ID:   s.projectIDs[1],
				},
				{
					Type: "project",
					ID:   testBadIds[0],
				},
				{
					Type: "organization",
					ID:   testBadIds[1],
				},
			},
			returnAncestor: false,
			expectOrgUnitsMap: map[string]*OrgUnitInTree{
				s.projectIDs[0].String(): &OrgUnitInTree{
					Type: "project",
					ID:   s.projectIDs[0],
					Name: "test-org1-proj1",
				},
				s.projectIDs[1].String(): &OrgUnitInTree{
					Type: "project",
					ID:   s.projectIDs[1],
					Name: "test-org1-proj2",
				},
			},
			expectBadIds: []types.UUID{
				testBadIds[0],
				testBadIds[1],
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
		log.Printf("gotOrgUnitsMap %v, expectMap %v", gotOrgUnitsMap, tt.expectOrgUnitsMap)
		s.Assert().True(EqualOrgUnitInTreeMap(tt.expectOrgUnitsMap, gotOrgUnitsMap))
		s.Assert().True(reflect.DeepEqual(gotBadIDs, tt.expectBadIds))

	}
}

func (s *ProjectTestSuite) TestGetUserLocatedOrgUnitTree() {

	tests := []struct {
		name                 string
		userID               int64
		returnFromTop        bool
		expectedOrgUnitsInfo []*OrgUnitInTree
	}{
		{
			name:   "get tree structure that user-1 locates",
			userID: 1,
			expectedOrgUnitsInfo: []*OrgUnitInTree{
				{
					Type: "project",
					ID:   s.projectIDs[0],
					Name: "test-org1-proj1",
					Parent: &OrgUnitInTree{
						Type: "organization",
						ID:   s.organizationIDs[0],
						Name: "test-org1",
					},
				},
				{
					Type: "organization",
					ID:   s.organizationIDs[1],
					Name: "test-org2",
				},
			},
		},
		{
			name:   "get tree structure that user-2 locates",
			userID: 2,
			expectedOrgUnitsInfo: []*OrgUnitInTree{
				{
					Type: "project",
					ID:   s.projectIDs[0],
					Name: "test-org1-proj1",
					Parent: &OrgUnitInTree{
						Type: "organization",
						ID:   s.organizationIDs[0],
						Name: "test-org1",
					},
				},
				{
					Type: "project",
					ID:   s.projectIDs[1],
					Name: "test-org1-proj2",
					Parent: &OrgUnitInTree{
						Type: "organization",
						ID:   s.organizationIDs[0],
						Name: "test-org1",
					},
				},
			},
		},
		{
			name:          "get tree structure that user-1 locates",
			userID:        1,
			returnFromTop: true,
			expectedOrgUnitsInfo: []*OrgUnitInTree{
				{
					Type: "organization",
					ID:   s.organizationIDs[1],
					Name: "test-org2",
				},
				{
					Type: "organization",
					ID:   s.organizationIDs[0],
					Name: "test-org1",
					Children: []*OrgUnitInTree{
						{
							Type: "project",
							ID:   s.projectIDs[0],
							Name: "test-org1-proj1",
						},
					},
				},
			},
		},
		{
			name:          "get tree structure that user-2 locates",
			userID:        2,
			returnFromTop: true,
			expectedOrgUnitsInfo: []*OrgUnitInTree{
				{
					Type: "organization",
					ID:   s.organizationIDs[0],
					Name: "test-org1",
					Children: []*OrgUnitInTree{
						{
							Type: "project",
							ID:   s.projectIDs[0],
							Name: "test-org1-proj1",
						},
						{
							Type: "project",
							ID:   s.projectIDs[1],
							Name: "test-org1-proj2",
						},
					},
				},
			},
		},
	}

	for _, tt := range tests {
		gotOrgUnits, gotErr := GetUserLocatedOrgUnitTree(s.DB(), tt.userID, tt.returnFromTop)
		s.Assert().Equal(nil, gotErr)
		s.Assert().True(
			EqualOrgUnitInTreeMap(
				OrgUnitInTreeSliceToMap(tt.expectedOrgUnitsInfo),
				OrgUnitInTreeSliceToMap(gotOrgUnits)),
		)

	}
}
