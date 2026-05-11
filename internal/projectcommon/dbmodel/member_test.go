package dbmodel

import (
	"testing"
	"time"

	commonapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	iamapi "gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/api"
	"gitlab.bjuci.io/platform-be/internal/projectcommon/api"

	"github.com/stretchr/testify/suite"
)

type OrgMemberSuite struct {
	*types.DatabaseSuiteWithData
}

func TestOrgMember(t *testing.T) {
	s := types.NewDatabaseWithDataSuite([]string{"../../../deploy/platform/init/iam.sql"},
		&iamapi.User{},
		&iamapi.Role{},
		&api.Organization{},
		&api.Project{},
		&api.UserPeerRelation{},
		&api.UserRelationRoles{})

	suite.Run(t, &OrgMemberSuite{DatabaseSuiteWithData: s})
}

func (s *OrgMemberSuite) BeforeTest(suiteName, testName string) {
	s.DatabaseSuiteWithData.BeforeTest(suiteName, testName)
	s.InitTestData()
}

var testUsers map[int64]*commonapi.SimplifiedUserInfo

// testMembers mapping of userid+orgUnitID to user's info in that orgUnit
var testMembers map[string]*api.MemberInfo

// InitTestData initialize the following test data
/*
--Test-org1 (user:1 OrganizationAdmin 2 OrganizationUser)
 |----Test-org1-proj1 (user:1 ProjectAdmin)
 |----test-org1-proj2 (user:1 ProjectUser ProjectAnalyst)
--Test-org2 (user: 1 OrganizationUser ProjectAnalyst)
*/

func (s *OrgMemberSuite) InitTestData() {
	db := s.DB()

	guest := &iamapi.User{
		BaseModelIntID: types.BaseModelIntID{
			ID: 100,
		},
		Username:    "guest",
		DisplayName: "guest",
		Email:       "guest@test.com",
	}
	db.Create(&guest)

	testOrganizations = []*api.Organization{
		{
			BaseModel: types.BaseModel{
				ID: types.NewUUID(),
			},
			Name:    "Test-org1",
			Creator: 1,
			Owner:   1,
			Status:  "active",
		},
		{
			BaseModel: types.BaseModel{
				ID:        types.NewUUID(),
				CreatedAt: time.Now(),
			},
			Name:    "Test-org2",
			Creator: 1,
			Owner:   1,
			Status:  "active",
		},
	}

	testProjects = []*api.Project{
		{
			BaseModel: types.BaseModel{
				ID:        types.NewUUID(),
				CreatedAt: time.Now(),
			},
			Name:           "Test-org1-proj1",
			Creator:        1,
			Owner:          1,
			Description:    "处于active状态的Test-org1-proj1",
			Status:         "active",
			OrganizationID: testOrganizations[0].ID,
		},
		{
			BaseModel: types.BaseModel{
				ID:        types.NewUUID(),
				CreatedAt: time.Now().Add(time.Second),
			},
			Name:           "Test-org1-proj2",
			Creator:        1,
			Owner:          1,
			Description:    "处于active状态的Test-org1-proj2",
			Status:         "active",
			OrganizationID: testOrganizations[0].ID,
		},
	}

	testUserInOrgUnits := []api.UserPeerRelation{
		{
			BaseModel: types.BaseModel{
				CreatedAt: time.Now(),
			},
			UserID:   1,
			PeerType: types.OrganizationLevel,
			PeerID:   testOrganizations[0].ID,
		},
		{
			BaseModel: types.BaseModel{
				CreatedAt: time.Now(),
			},
			UserID:   1,
			PeerType: types.ProjectLevel,
			PeerID:   testProjects[0].ID,
		},
		{
			BaseModel: types.BaseModel{
				CreatedAt: time.Now(),
			},
			UserID:   1,
			PeerType: types.ProjectLevel,
			PeerID:   testProjects[1].ID,
		},
		{
			BaseModel: types.BaseModel{
				CreatedAt: time.Now(),
			},
			UserID:   1,
			PeerType: types.OrganizationLevel,
			PeerID:   testOrganizations[1].ID,
		},
		{
			BaseModel: types.BaseModel{
				CreatedAt: time.Now().Add(time.Second),
			},
			UserID:   100,
			PeerType: types.OrganizationLevel,
			PeerID:   testOrganizations[0].ID,
		},
	}

	db.CreateInBatches(&testOrganizations, 10)
	db.CreateInBatches(&testProjects, 10)
	db.CreateInBatches(&testUserInOrgUnits, 10)

	testUserRelationRoles := []api.UserRelationRoles{
		{
			UserPeerRelationID: testUserInOrgUnits[0].ID,
			RoleID:             commonapi.RoleIDMap[commonapi.OrganizationRoleAdmin],
		},
		{
			UserPeerRelationID: testUserInOrgUnits[1].ID,
			RoleID:             commonapi.RoleIDMap[commonapi.ProjectRoleAdmin],
		},
		{
			UserPeerRelationID: testUserInOrgUnits[2].ID,
			RoleID:             commonapi.RoleIDMap[commonapi.ProjectRoleUser],
		},
		{
			UserPeerRelationID: testUserInOrgUnits[2].ID,
			RoleID:             commonapi.RoleIDMap[commonapi.ProjectRoleAnalyst],
		},
		{
			UserPeerRelationID: testUserInOrgUnits[3].ID,
			RoleID:             commonapi.RoleIDMap[commonapi.OrganizationRoleUser],
		},
		{
			UserPeerRelationID: testUserInOrgUnits[4].ID,
			RoleID:             commonapi.RoleIDMap[commonapi.OrganizationRoleUser],
		},
	}
	db.CreateInBatches(&testUserRelationRoles, 10)

	testUsers = map[int64]*commonapi.SimplifiedUserInfo{
		1: {
			ID:          1,
			Username:    "admin",
			DisplayName: "admin",
			Email:       "admin@test.com",
		},
		100: {
			ID:          100,
			Username:    "guest",
			DisplayName: "guest",
			Email:       "guest@test.com",
		},
	}
	testMembers = map[string]*api.MemberInfo{
		"1," + testOrganizations[0].ID.String(): {
			SimplifiedUserInfo: *testUsers[1],
			RoleIDs:            []int64{commonapi.RoleIDMap[commonapi.OrganizationRoleAdmin]},
		},
		"1," + testOrganizations[1].ID.String(): {
			SimplifiedUserInfo: *testUsers[1],
			RoleIDs:            []int64{commonapi.RoleIDMap[commonapi.OrganizationRoleUser]},
		},
		"1," + testProjects[0].ID.String(): {
			SimplifiedUserInfo: *testUsers[1],
			RoleIDs:            []int64{commonapi.RoleIDMap[commonapi.ProjectRoleAdmin]},
		},
		"1," + testProjects[1].ID.String(): {
			SimplifiedUserInfo: *testUsers[1],
			RoleIDs: []int64{
				commonapi.RoleIDMap[commonapi.ProjectRoleUser],
				commonapi.RoleIDMap[commonapi.ProjectRoleAnalyst],
			},
		},
		"100," + testOrganizations[0].ID.String(): {
			SimplifiedUserInfo: *testUsers[100],
			RoleIDs:            []int64{commonapi.RoleIDMap[commonapi.OrganizationRoleUser]},
		},
	}
}

func (s *OrgMemberSuite) TestMember() {
	db := s.DB()
	pmDB := NewDBModel(db)

	tests := []struct {
		userID             int64
		expectedOrgIDList  map[string]bool
		expectedProjIDList map[string]string
	}{
		{
			userID: 1,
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
			userID: 100,
			expectedOrgIDList: map[string]bool{
				testOrganizations[0].ID.String(): true,
			},
			expectedProjIDList: map[string]string{},
		},
	}

	for _, test := range tests {
		gotOrgList, _, gotErr := pmDB.GetUserLocatedOrganizations(test.userID, &api.UserInOrgUnitQuery{
			Paging: types.NewNoPaging(),
		}, false)
		s.Equal(nil, gotErr)
		s.Equal(len(test.expectedOrgIDList), len(gotOrgList))
		gotProjList, gotErr := pmDB.GetUserLocatedProjects(test.userID, &api.UserInOrgUnitQuery{
			Paging: types.NewNoPaging(),
		}, false)
		s.Equal(nil, gotErr)
		s.Equal(len(test.expectedProjIDList), len(gotProjList))
		for _, org := range gotOrgList {
			s.Equal(true, test.expectedOrgIDList[org.ID.String()])
		}
		for _, proj := range gotProjList {
			s.Equal(test.expectedProjIDList[proj.ID.String()], proj.OrganizationID.String())
		}
	}
}

func (s *OrgMemberSuite) TestQueryMember() {
	db := s.DB()
	pmDB := NewDBModel(db)

	tests := []struct {
		orgUnitType    string
		orgUnitID      types.UUID
		queryParams    *api.MemberQuery
		expectedMember []*api.MemberInfo
		expectedErr    error
		expectedTotal  int64
	}{
		{
			orgUnitType: types.OrganizationLevel,
			orgUnitID:   testOrganizations[0].ID,
			queryParams: &api.MemberQuery{},
			expectedMember: []*api.MemberInfo{
				testMembers["100,"+testOrganizations[0].ID.String()],
				testMembers["1,"+testOrganizations[0].ID.String()],
			},
			expectedTotal: 2,
		},

		{
			orgUnitType: types.OrganizationLevel,
			orgUnitID:   testOrganizations[1].ID,
			queryParams: &api.MemberQuery{},
			expectedMember: []*api.MemberInfo{
				testMembers["1,"+testOrganizations[1].ID.String()],
			},
			expectedTotal: 1,
		},
		{
			orgUnitType: types.ProjectLevel,
			orgUnitID:   testProjects[0].ID,
			queryParams: &api.MemberQuery{},
			expectedMember: []*api.MemberInfo{
				testMembers["1,"+testProjects[0].ID.String()],
			},
			expectedTotal: 1,
		},
		{
			orgUnitType: types.ProjectLevel,
			orgUnitID:   testProjects[1].ID,
			queryParams: &api.MemberQuery{},
			expectedMember: []*api.MemberInfo{
				testMembers["1,"+testProjects[1].ID.String()],
			},
			expectedTotal: 1,
		},
		{
			orgUnitType: types.OrganizationLevel,
			orgUnitID:   testOrganizations[0].ID,
			queryParams: &api.MemberQuery{
				Paging: types.Paging{
					Page:     1,
					PageSize: 1,
				},
			},
			expectedMember: []*api.MemberInfo{
				testMembers["100,"+testOrganizations[0].ID.String()],
			},
			expectedTotal: 2,
		},
		{
			orgUnitType: types.OrganizationLevel,
			orgUnitID:   testOrganizations[0].ID,
			queryParams: &api.MemberQuery{
				Paging: types.Paging{
					Page:     1,
					PageSize: 1,
					Order:    "asc",
					Sort:     "id",
				},
			},
			expectedMember: []*api.MemberInfo{
				testMembers["1,"+testOrganizations[0].ID.String()],
			},
			expectedTotal: 2,
		},
		{
			orgUnitType: types.OrganizationLevel,
			orgUnitID:   testOrganizations[0].ID,
			queryParams: &api.MemberQuery{
				Paging: types.Paging{
					Page:     1,
					PageSize: 1,
					Order:    "asc",
					Sort:     "id",
				},
				UserName: "admin",
			},
			expectedMember: []*api.MemberInfo{
				testMembers["1,"+testOrganizations[0].ID.String()],
			},
			expectedTotal: 1,
		},
		{
			orgUnitType: types.OrganizationLevel,
			orgUnitID:   testOrganizations[1].ID,
			queryParams: &api.MemberQuery{
				UserName: "guest",
			},
			expectedErr: nil,
		},
		{
			orgUnitType: types.OrganizationLevel,
			orgUnitID:   testOrganizations[0].ID,
			queryParams: &api.MemberQuery{
				UserName: "ad_in",
			},
			expectedTotal: 0,
		},
	}

	for _, test := range tests {
		gotMemberList, gotTotal, gotErr := pmDB.GetMemberList(test.orgUnitType, test.orgUnitID, test.queryParams)
		s.Equal(test.expectedErr, gotErr)
		s.Equal(test.expectedTotal, gotTotal)
		s.Equal(len(test.expectedMember), len(gotMemberList))
		if test.expectedTotal > 0 {
			s.Equal(true, EqualMemberSlice(test.expectedMember, gotMemberList))
		}
	}
}

func (s *OrgMemberSuite) TestGetUserRecentJoinedProjects() {
	db := s.DB()
	pmDB := NewDBModel(db)

	// InitTestData leaves project relations without status; query requires active.
	s.NoError(db.Model(&api.UserPeerRelation{}).
		Where("user_id = ? AND peer_type = ?", int64(1), types.ProjectLevel).
		Update("status", commonapi.ACTIVE).Error)

	older := time.Now().Add(-3 * time.Hour)
	newer := time.Now().Add(-1 * time.Hour)
	s.NoError(db.Model(&api.UserPeerRelation{}).
		Where("user_id = ? AND peer_id = ?", int64(1), testProjects[0].ID).
		Update("created_at", older).Error)
	s.NoError(db.Model(&api.UserPeerRelation{}).
		Where("user_id = ? AND peer_id = ?", int64(1), testProjects[1].ID).
		Update("created_at", newer).Error)

	rows, total, err := pmDB.GetUserRecentJoinedProjects(1, &api.UserRecentJoinedProjectsQuery{
		Paging: types.Paging{Page: 1, PageSize: 10},
	})
	s.NoError(err)
	s.Equal(int64(2), total)
	s.Len(rows, 2)
	s.Equal(testProjects[1].ID, rows[0].ID)
	s.Equal(testProjects[0].ID, rows[1].ID)
	s.True(rows[0].JoinedAt.After(rows[1].JoinedAt))

	_, totalGuest, err := pmDB.GetUserRecentJoinedProjects(100, &api.UserRecentJoinedProjectsQuery{
		Paging: types.Paging{Page: 1, PageSize: 10},
	})
	s.NoError(err)
	s.Equal(int64(0), totalGuest)
}
