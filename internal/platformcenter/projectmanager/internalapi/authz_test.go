package internalapi

import (
	"testing"

	api "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	iamapi "gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/api"
	pmapi "gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"

	"github.com/stretchr/testify/suite"
)

type AuthzTestSuite struct {
	*types.DatabaseSuiteWithData
	organizationID types.UUID
	projectID      types.UUID
}

func TestAuthz(t *testing.T) {
	ds := types.NewDatabaseWithDataSuite(
		"../../../deploy/platform/init/iam.sql",
		&iamapi.User{},
		&pmapi.OrganizationProject{},
		&pmapi.UserPeerRelation{},
		&pmapi.UserRelationRoles{},
	)
	suite.Run(t, &AuthzTestSuite{DatabaseSuiteWithData: ds})
}

func (s *AuthzTestSuite) BeforeTest(suiteName, testName string) {
	s.DatabaseSuiteWithData.BeforeTest(suiteName, testName)
	s.InitTestData()
}

// InitTestData initialize the following test data - to add more for real test cases
// - add user with id '1' and '2' to an organization and project
// - user with id '1' is organization's admin and project's normal user
// - user with id '2' is organization's normal user and project's admin
func (s *AuthzTestSuite) InitTestData() {

	s.organizationID = types.NewUUID()
	s.projectID = types.NewUUID()

	organizationProject := []pmapi.OrganizationProject{
		pmapi.OrganizationProject{
			OrganizationID: s.organizationID,
			ProjectID:      s.projectID,
		},
	}
	userPeerRelations := []pmapi.UserPeerRelation{
		pmapi.UserPeerRelation{
			UserID:   1,
			PeerType: "organization",
			PeerID:   s.organizationID,
			Status:   "active",
		},
		pmapi.UserPeerRelation{
			UserID:   1,
			PeerType: "project",
			PeerID:   s.projectID,
			Status:   "active",
		},
		pmapi.UserPeerRelation{
			UserID:   2,
			PeerType: "organization",
			PeerID:   s.organizationID,
			Status:   "active",
		},
		pmapi.UserPeerRelation{
			UserID:   2,
			PeerType: "project",
			PeerID:   s.projectID,
			Status:   "active",
		},
	}

	userRelationRoles := []pmapi.UserRelationRoles{
		pmapi.UserRelationRoles{
			UserPeerRelationID: userPeerRelations[0].ID,
			RoleId:             api.RoleIdMap[api.ORGANIZATION_ROLE_ADMIN],
		},
		pmapi.UserRelationRoles{
			UserPeerRelationID: userPeerRelations[1].ID,
			RoleId:             api.RoleIdMap[api.PROJECT_ROLE_USER],
		},
		pmapi.UserRelationRoles{
			UserPeerRelationID: userPeerRelations[2].ID,
			RoleId:             api.RoleIdMap[api.ORGANIZATION_ROLE_USER],
		},
		pmapi.UserRelationRoles{
			UserPeerRelationID: userPeerRelations[3].ID,
			RoleId:             api.RoleIdMap[api.PROJECT_ROLE_ADMIN],
		},
	}

	s.DB().Create(&organizationProject)
	s.DB().CreateInBatches(&userPeerRelations, len(userPeerRelations))
	s.DB().CreateInBatches(&userRelationRoles, len(userRelationRoles))
}

func (s *AuthzTestSuite) TestVerifyPermissionsPositive() {
	tests := []struct {
		name             string
		userID           int64
		permissionList   []VerifyPermissionItem
		inManagementMode bool
	}{
		//TODO - add more test case after the tested API is implemented
		{
			name:   "verify user-1 permission on organization and project",
			userID: 1,
			permissionList: []VerifyPermissionItem{
				{
					OrgUnit:     OrgUnit{Type: "organization", ID: s.organizationID},
					Permissions: []string{"ViewOrganization", "ViewOrganizationMeta", "CreateProject"},
				},
				{
					OrgUnit:     OrgUnit{Type: "project", ID: s.projectID},
					Permissions: []string{"ViewProjectMeta", "ViewProject", "DeleteProject", "FreezeProject", "UnfreezeProject"},
				},
			},
			inManagementMode: true,
		},
		{
			name:   "verify user-2 permission on organization and project",
			userID: 2,
			permissionList: []VerifyPermissionItem{
				{
					OrgUnit:     OrgUnit{Type: "organization", ID: s.organizationID},
					Permissions: []string{"ViewOrganizationMeta"},
				},
				{
					OrgUnit:     OrgUnit{Type: "project", ID: s.projectID},
					Permissions: []string{"ViewProject", "ViewProjectMeta", "ModifyProject", "CreateQueue"},
				},
			},
			inManagementMode: true,
		},
	}

	for _, tt := range tests {
		pass, gotLackedItems, gotErr := VerifyPermissions(tt.userID, tt.permissionList, tt.inManagementMode)

		s.Assert().Equal(true, pass)
		s.Assert().Equal(nil, gotErr)
		s.Assert().True(gotLackedItems == nil)
	}
}

func (s *AuthzTestSuite) TestGetTargetsUserHasPermissionPositive() {

	tests := []struct {
		name             string
		userID           int64
		permissionName   string
		inManagementMode bool
		expectedTargets  []OrgUnit
	}{
		//TODO - add more test case after the tested API is implemented
		{
			name:             "get tree structure that user-1 has ViewSharedDataset permission",
			userID:           1,
			permissionName:   "ViewSharedDataset",
			inManagementMode: true,
			expectedTargets: []OrgUnit{
				{
					Type: "organization",
					ID:   s.organizationID,
				},
				{
					Type: "project",
					ID:   s.projectID,
				},
			},
		},
		{
			name:             "get tree structure that user-1 has ViewUserDataset permission",
			userID:           1,
			permissionName:   "ViewUserDataset",
			inManagementMode: true,
			expectedTargets:  []OrgUnit{},
		},
		{
			name:             "get  tree structure that user-2 has ViewUserDataset permissions",
			userID:           2,
			permissionName:   "ViewUserDataset",
			inManagementMode: true,
			expectedTargets: []OrgUnit{
				{
					Type: "project",
					ID:   s.projectID,
				},
			},
		},
	}

	for _, tt := range tests {
		gotTargets, gotErr := GetOrgUnitsUserHasPermission(tt.userID, tt.permissionName, tt.inManagementMode)
		s.Assert().Equal(nil, gotErr)

		//replace this check to following real check after the tested api is implemented
		s.Assert().True(gotTargets == nil)
		//s.Assert().True(EqualOrgUnitSlice(gotTargets, tt.expectedTargets))
	}
}
