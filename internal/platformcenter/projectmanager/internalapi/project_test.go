package internalapi

import (
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	iamapi "gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/api"
	pmapi "gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"

	"github.com/stretchr/testify/suite"
)

type ProjectTestSuite struct {
	*types.DatabaseSuiteWithData
	organizationIDs [2]types.UUID
	projectIDs      [2]types.UUID
}

func TestProjectAPI(t *testing.T) {
	ds := types.NewDatabaseWithDataSuite(
		"../../../deploy/platform/init/iam.sql",
		&iamapi.User{},
		&pmapi.Organization{},
		&pmapi.Project{},
		&pmapi.OrganizationProject{},
		&pmapi.UserPeerRelation{},
	)
	suite.Run(t, &ProjectTestSuite{DatabaseSuiteWithData: ds})
}

func (s *ProjectTestSuite) BeforeTest(suiteName, testName string) {
	s.DatabaseSuiteWithData.BeforeTest(suiteName, testName)
	s.InitTestData()
}

// InitTestData initialize the following test data - to add more for real test cases
// - an active organization with name "test-org1"
// - an active organization with name "test-org2"
// - an active project with name "test-org1-proj1" under the organization "test-org1"
// - a user with id '1' in organization "test-org1" "test-org2" and project "test-org1-proj1"
func (s *ProjectTestSuite) InitTestData() {
	for i := 0; i < 2; i++ {
		s.organizationIDs[i] = types.NewUUID()
	}
	for i := 0; i < 2; i++ {
		s.projectIDs[i] = types.NewUUID()
	}

	organizations := []pmapi.Organization{
		pmapi.Organization{
			BaseModel: types.BaseModel{ID: s.organizationIDs[0]},
			Name:      "test-org1",
			Creator:   1,
			Owner:     1,
			Status:    "active",
		},
		pmapi.Organization{
			BaseModel: types.BaseModel{ID: s.organizationIDs[1]},
			Name:      "test-org2",
			Creator:   1,
			Owner:     1,
			Status:    "active",
		},
	}
	projects := []pmapi.Project{
		pmapi.Project{
			BaseModel: types.BaseModel{ID: s.projectIDs[0]},
			Name:      "test-org1-proj1",
			Creator:   1,
			Owner:     1,
			Status:    "active",
		},
	}
	orgProjects := []pmapi.OrganizationProject{
		pmapi.OrganizationProject{
			OrganizationID: s.organizationIDs[0],
			ProjectID:      s.projectIDs[0],
		},
	}

	userPeerRelation := []pmapi.UserPeerRelation{
		pmapi.UserPeerRelation{
			UserID:   1,
			PeerType: "project",
			PeerID:   s.projectIDs[0],
			Status:   "active",
		},
		pmapi.UserPeerRelation{
			UserID:   1,
			PeerType: "organization",
			PeerID:   s.organizationIDs[0],
			Status:   "active",
		},
		pmapi.UserPeerRelation{
			UserID:   1,
			PeerType: "organization",
			PeerID:   s.organizationIDs[1],
			Status:   "active",
		},
	}

	s.DB().CreateInBatches(&organizations, len(organizations))
	s.DB().CreateInBatches(&projects, len(projects))
	s.DB().CreateInBatches(&orgProjects, len(orgProjects))
	s.DB().CreateInBatches(&userPeerRelation, len(userPeerRelation))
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
		gotBool := IsOrgUnitActive(tt.target)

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
	}

	for _, tt := range tests {
		gotBool := IsUserActiveInActiveOrgUnit(tt.userID, tt.target)

		s.Assert().Equal(tt.expect, gotBool)
	}
}

func (s *ProjectTestSuite) TestGetOrgNamesWithIDs() {
	tests := []struct {
		targets           []OrgUnit
		returnAncestor    bool
		expectOrgUnitsMap map[string]OrgUnitWithAncestor
	}{
		//TODO - add more test case after the tested API is implemented
		{
			targets: []OrgUnit{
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
			expectOrgUnitsMap: map[string]OrgUnitWithAncestor{
				s.organizationIDs[0].String(): OrgUnitWithAncestor{
					Type: "organization",
					ID:   s.organizationIDs[0],
					Name: "test-org1",
				},

				s.projectIDs[0].String(): OrgUnitWithAncestor{
					Type: "project",
					ID:   s.projectIDs[0],
					Name: "test-org1-proj1",
					Parent: &OrgUnitWithAncestor{
						Type: "organization",
						ID:   s.organizationIDs[0],
						Name: "test-org1",
					},
				},
			},
		},
	}

	for _, tt := range tests {
		gotOrgUnitsMap, badIDs, err := GetOrgUnitsWithIDs(tt.targets, tt.returnAncestor)
		s.Assert().Equal(nil, err)
		s.Assert().True(badIDs == nil)
		//replace this check to following real check after the tested api is implemented
		s.Assert().True(gotOrgUnitsMap == nil)
		//s.Assert().True(EqualOrgUnitWithAncestorMap(tt.expectOrgUnitsMap, gotOrgUnitsMap))
	}
}

func (s *ProjectTestSuite) TestGetUserLocatedOrgUnitTree() {

	tests := []struct {
		name                 string
		userID               int64
		expectedOrgUnitsInfo []OrgUnitWithAncestor
	}{
		//TODO - add more test case after the tested API is implemented
		{
			name:   "get tree structure that user-1 locates",
			userID: 1,
			expectedOrgUnitsInfo: []OrgUnitWithAncestor{
				{
					Type: "project",
					ID:   s.projectIDs[0],
					Name: "test-org1-proj1",
					Parent: &OrgUnitWithAncestor{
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
	}

	for _, tt := range tests {
		gotOrgUnits, gotErr := GetUserLocatedOrgUnitTree(tt.userID)
		s.Assert().Equal(nil, gotErr)

		//replace this check to following real check after the tested api is implemented
		s.Assert().True(gotOrgUnits == nil)
		/*
			s.Assert().True(
				EqualOrgUnitWithAncestorMap(
					OrgUnitWithAncestorSliceToMap(tt.expectedOrgUnitsInfo),
					OrgUnitWithAncestorSliceToMap(gotOrgUnits)),
				)
		*/
	}
}
