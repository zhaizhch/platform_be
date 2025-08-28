package dbmodel

import (
	"log"
	"testing"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	iamapi "gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"

	"github.com/stretchr/testify/suite"
)

type OrgMemberSuite struct {
	*types.DatabaseSuiteWithData
}

func TestOrgMember(t *testing.T) {
	s := types.NewDatabaseWithDataSuite("../../../../deploy/platform/init/iam.sql",
		&iamapi.User{},
		&api.Organization{},
		&api.Project{},
		&api.UserPeerRelation{})

	suite.Run(t, &OrgMemberSuite{DatabaseSuiteWithData: s})
}

func (s *OrgMemberSuite) BeforeTest(suiteName, testName string) {
	s.DatabaseSuiteWithData.BeforeTest(suiteName, testName)
	s.InitTestData()
}

func (s *OrgMemberSuite) InitTestData() {
	db := s.DB()

	testOrganizations = []api.Organization{
		{
			BaseModel: types.BaseModel{
				ID: types.NewUUID(),
			},
			Name:    "Test-org-1",
			Creator: 1,
			Owner:   1,
			Status:  "active",
		},
		{
			BaseModel: types.BaseModel{
				ID:        types.NewUUID(),
				CreatedAt: time.Now(),
			},
			Name:    "Test-org-2",
			Creator: 1,
			Owner:   1,
			Status:  "active",
		},
	}

	testProjects = []api.Project{
		{
			BaseModel: types.BaseModel{
				ID:        types.NewUUID(),
				CreatedAt: time.Now(),
			},
			Name:           "Test-proj-1",
			Creator:        1,
			Owner:          1,
			Description:    "处于active状态的Test-proj-1",
			Status:         "active",
			OrganizationID: testOrganizations[0].ID,
		},
		{
			BaseModel: types.BaseModel{
				ID:        types.NewUUID(),
				CreatedAt: time.Now().Add(time.Second),
			},
			Name:           "Test-proj-2",
			Creator:        1,
			Owner:          1,
			Description:    "处于active状态的Test-proj-2",
			Status:         "active",
			OrganizationID: testOrganizations[0].ID,
		},
	}

	testUserInOrgUnits := []api.UserPeerRelation{
		{
			UserID:   1,
			PeerType: "organization",
			PeerID:   testOrganizations[0].ID,
		},
		{
			UserID:   1,
			PeerType: "project",
			PeerID:   testProjects[0].ID,
		},
		{
			UserID:   1,
			PeerType: "project",
			PeerID:   testProjects[1].ID,
		},
		{
			UserID:   1,
			PeerType: "organization",
			PeerID:   testOrganizations[1].ID,
		},
		{
			UserID:   2,
			PeerType: "organization",
			PeerID:   testOrganizations[0].ID,
		},
	}

	db.CreateInBatches(&testOrganizations, 10)
	db.CreateInBatches(&testProjects, 10)
	db.CreateInBatches(&testUserInOrgUnits, 10)

}
func (s *OrgMemberSuite) TestMember() {
	db := s.DB()
	pmDB := NewDBModel(db)

	tests := []struct {
		userId             int64
		expectedOrgIDList  map[string]bool
		expectedProjIDList map[string]string
	}{
		{
			userId: 1,
			expectedOrgIDList: map[string]bool{
				testOrganizations[0].ID.String(): true,
				testOrganizations[1].ID.String(): true,
			},
			expectedProjIDList: map[string]string{
				testProjects[0].ID.String(): testOrganizations[0].ID.String(),
				testProjects[1].ID.String(): testOrganizations[0].ID.String(),
			},
		},

		{
			userId: 2,
			expectedOrgIDList: map[string]bool{
				testOrganizations[0].ID.String(): true,
			},
			expectedProjIDList: map[string]string{},
		},
	}

	for _, test := range tests {
		gotOrgList, gotProjList, gotErr := pmDB.GetUserLocatedOrgUnits(test.userId)
		s.Equal(nil, gotErr)
		s.Equal(len(test.expectedOrgIDList), len(gotOrgList))
		s.Equal(len(test.expectedProjIDList), len(gotProjList))
		log.Printf("gotOrgList %v", gotOrgList)
		for _, org := range gotOrgList {
			s.Equal(true, test.expectedOrgIDList[org.ID.String()])
		}
		for _, proj := range gotProjList {
			s.Equal(test.expectedProjIDList[proj.ID.String()], proj.OrganizationID.String())
		}
	}
}
