//go:build test

package internalapi

import (
	"slices"
	"testing"

	api "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	iamapi "gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/service"
	pmapi "gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/internalapi"

	"github.com/stretchr/testify/suite"
)

type AuthzTestSuite struct {
	*types.DatabaseSuiteWithData

	testData        *TestData
	organizationIDs []types.UUID
	projectIDs      []types.UUID
	queueIDs        []types.UUID
}

func TestAuthz(t *testing.T) {
	ds := types.NewDatabaseWithDataSuite(
		[]string{
			"../../../../deploy/platform/init/iam.sql",
		},
		&iamapi.User{},
		&iamapi.Role{},
		&iamapi.Permission{},
		&iamapi.RolePermission{},
		&pmapi.Organization{},
		&pmapi.Project{},
		&pmapi.Queue{},
		&pmapi.UserPeerRelation{},
		&pmapi.UserRelationRoles{},
	)
	suite.Run(t, &AuthzTestSuite{DatabaseSuiteWithData: ds})
}

func (s *AuthzTestSuite) BeforeTest(suiteName, testName string) {
	s.DatabaseSuiteWithData.BeforeTest(suiteName, testName)
	iamService := service.New(s.DB())
	_ = iamService.LoadBuildInRolePermissions()
	s.InitTestData()
}

// InitTestData initialize the test data using the data created in 00-base.sql
func (s *AuthzTestSuite) InitTestData() {
	s.testData = InitAndGetTestData(s.DB())
	s.organizationIDs, s.projectIDs, s.queueIDs = s.testData.GetIDs()
}

func (s *AuthzTestSuite) TestVerifyPermissionsPositive() {
	tests := []struct {
		name                   string
		userID                 int64
		permissionList         []VerifyPermissionItem
		expectLackedPermission []LackedPermissionItem
		inManagementMode       bool
		failOnNonActive        bool
	}{
		{
			name:   "verify testuser-7 permission on organization and project",
			userID: 9,
			permissionList: []VerifyPermissionItem{
				{
					OrgUnit: internalapi.OrgUnit{Type: types.OrganizationLevel, ID: s.organizationIDs[1]},
					PermissionIDs: []int64{
						api.PermissionIDMap[api.PermissionViewOrganization],
						api.PermissionIDMap[api.PermissionViewOrganizationMeta],
						api.PermissionIDMap[api.PermissionCreateProject],
						api.PermissionIDMap[api.PermissionDeleteProject],
						api.PermissionIDMap[api.PermissionFreezeProject],
						api.PermissionIDMap[api.PermissionUnfreezeProject],
						api.PermissionIDMap[api.PermissionFreezeOrganization],
						api.PermissionIDMap[api.PermissionUnfreezeOrganization],
						api.PermissionIDMap[api.PermissionDeleteOrganization],
					},
				},
				{
					OrgUnit: internalapi.OrgUnit{Type: types.ProjectLevel, ID: s.projectIDs[2]},
					PermissionIDs: []int64{
						api.PermissionIDMap[api.PermissionViewProjectMeta],
						api.PermissionIDMap[api.PermissionViewProject],
					},
				},
			},
			expectLackedPermission: []LackedPermissionItem{
				{
					OrgUnit: internalapi.OrgUnit{Type: types.OrganizationLevel, ID: s.organizationIDs[1]},
					Permissions: []int64{
						api.PermissionIDMap[api.PermissionFreezeOrganization],
						api.PermissionIDMap[api.PermissionUnfreezeOrganization],
						api.PermissionIDMap[api.PermissionDeleteOrganization],
					},
				},
			},
			inManagementMode: true,
		},

		{
			name:   "verify testuser-7 permission on organization and project on non-management mode",
			userID: 9,
			permissionList: []VerifyPermissionItem{
				{
					OrgUnit: internalapi.OrgUnit{Type: types.OrganizationLevel, ID: s.organizationIDs[1]},
					PermissionIDs: []int64{
						api.PermissionIDMap[api.PermissionViewOrganization],
						api.PermissionIDMap[api.PermissionViewOrganizationMeta],
						api.PermissionIDMap[api.PermissionCreateProject],
						api.PermissionIDMap[api.PermissionDeleteProject],
						api.PermissionIDMap[api.PermissionFreezeProject],
						api.PermissionIDMap[api.PermissionUnfreezeProject],
					},
				},
				{
					OrgUnit: internalapi.OrgUnit{Type: types.ProjectLevel, ID: s.projectIDs[2]},
					PermissionIDs: []int64{
						api.PermissionIDMap[api.PermissionViewProjectMeta],
						api.PermissionIDMap[api.PermissionViewProject],
					},
				},
			},
			expectLackedPermission: []LackedPermissionItem{
				{
					OrgUnit: internalapi.OrgUnit{Type: types.OrganizationLevel, ID: s.organizationIDs[1]},
					Permissions: []int64{
						api.PermissionIDMap[api.PermissionViewOrganization],
						api.PermissionIDMap[api.PermissionCreateProject],
						api.PermissionIDMap[api.PermissionDeleteProject],
						api.PermissionIDMap[api.PermissionFreezeProject],
						api.PermissionIDMap[api.PermissionUnfreezeProject],
					},
				},
				{
					OrgUnit: internalapi.OrgUnit{Type: types.ProjectLevel, ID: s.projectIDs[2]},
					Permissions: []int64{
						api.PermissionIDMap[api.PermissionViewProject],
					},
				},
			},
			inManagementMode: false,
		},

		{
			name:   "verify testuser-9 permission on organization and project",
			userID: 11,
			permissionList: []VerifyPermissionItem{
				{
					OrgUnit: internalapi.OrgUnit{Type: types.OrganizationLevel, ID: s.organizationIDs[1]},
					PermissionIDs: []int64{
						api.PermissionIDMap[api.PermissionViewOrganizationMeta],
					},
				},
				{
					OrgUnit: internalapi.OrgUnit{Type: types.ProjectLevel, ID: s.projectIDs[2]},
					PermissionIDs: []int64{
						api.PermissionIDMap[api.PermissionViewProjectMeta],
						api.PermissionIDMap[api.PermissionViewProject],
						api.PermissionIDMap[api.PermissionModifyProjectMeta],
						api.PermissionIDMap[api.PermissionCreateQueue],
					},
				},
			},
			expectLackedPermission: []LackedPermissionItem{
				{
					OrgUnit: internalapi.OrgUnit{Type: types.ProjectLevel, ID: s.projectIDs[2]},
					Permissions: []int64{
						api.PermissionIDMap[api.PermissionViewProject],
						api.PermissionIDMap[api.PermissionModifyProjectMeta],
						api.PermissionIDMap[api.PermissionCreateQueue],
					},
				},
			},
			inManagementMode: true,
		},
		{
			name:   "verify testuser-1 permission on project",
			userID: 3,
			permissionList: []VerifyPermissionItem{
				{
					OrgUnit: internalapi.OrgUnit{Type: "project", ID: s.projectIDs[0]},
					PermissionIDs: []int64{
						api.PermissionIDMap[api.PermissionViewProject],
					},
				},
			},
			inManagementMode: true,
		},
		{
			name:   "verify admin permission on queue",
			userID: 3,
			permissionList: []VerifyPermissionItem{
				{
					OrgUnit: internalapi.OrgUnit{Type: "queue", ID: s.queueIDs[0]},
					PermissionIDs: []int64{
						api.PermissionIDMap[api.PermissionViewQueue],
					},
				},
			},
			inManagementMode: true,
		},
		{
			name:   "verify admin permission on platform",
			userID: 1,
			permissionList: []VerifyPermissionItem{
				{
					OrgUnit: internalapi.OrgUnit{Type: types.PlatformLevel, ID: api.GetPlatformID()},
					PermissionIDs: []int64{
						api.PermissionIDMap[api.PermissionViewPlatform],
						api.PermissionIDMap[api.PermissionModifyPlatform],
					},
				},
			},
			inManagementMode: true,
			failOnNonActive:  true,
		},
		{
			name:   "verify admin permission on platform in non-management model",
			userID: 1,
			permissionList: []VerifyPermissionItem{
				{
					OrgUnit: internalapi.OrgUnit{Type: types.PlatformLevel, ID: api.GetPlatformID()},
					PermissionIDs: []int64{
						api.PermissionIDMap[api.PermissionViewPlatform],
						api.PermissionIDMap[api.PermissionModifyPlatform],
					},
				},
			},
			inManagementMode: false,
			failOnNonActive:  true,
			expectLackedPermission: []LackedPermissionItem{
				{
					OrgUnit: internalapi.OrgUnit{Type: types.PlatformLevel, ID: api.GetPlatformID()},
					Permissions: []int64{
						api.PermissionIDMap[api.PermissionViewPlatform],
						api.PermissionIDMap[api.PermissionModifyPlatform],
					},
				},
			},
		},
	}

	for _, tt := range tests {
		pass, gotLackedItems, gotErr := VerifyPermissions(
			s.DB(), tt.userID, tt.permissionList, tt.inManagementMode, tt.failOnNonActive)
		s.Assert().Equal(len(tt.expectLackedPermission) == 0, pass)
		s.Assert().Equal(nil, gotErr)
		s.Assert().Equal(len(tt.expectLackedPermission), len(gotLackedItems))
		if len(tt.expectLackedPermission) > 0 {
			for i, lackedItem := range gotLackedItems {
				s.Assert().True(slices.Equal(tt.expectLackedPermission[i].Permissions, lackedItem.Permissions))
			}
		}
	}
}

func (s *AuthzTestSuite) TestGetTargetsUserHasPermissionPositive() {
	tests := []struct {
		name               string
		userID             int64
		permissionID       int64
		inManagementMode   bool
		includeDescendants bool
		expectedTargets    []*internalapi.OrgUnit
	}{
		{
			name:             "get org-units that testuser-3 has ViewSharedDataset permission",
			userID:           5,
			permissionID:     api.PermissionIDMap[api.PermissionViewSharedDataset],
			inManagementMode: true,
			expectedTargets: []*internalapi.OrgUnit{
				{
					Type: types.OrganizationLevel,
					ID:   s.organizationIDs[0],
				},
				{
					Type: types.ProjectLevel,
					ID:   s.projectIDs[0],
				},
			},
		},
		{
			name:             "get org-units that testuser-3 has ViewUserDataset permission",
			userID:           5,
			permissionID:     api.PermissionIDMap[api.PermissionViewUserDataset],
			inManagementMode: true,
			expectedTargets: []*internalapi.OrgUnit{
				{
					Type: types.ProjectLevel,
					ID:   s.projectIDs[0],
				},
			},
		},
		{
			name:             "get org-units that testuser-3 has ViewUserDataset permission in non-management mode",
			userID:           5,
			permissionID:     api.PermissionIDMap[api.PermissionViewUserDataset],
			inManagementMode: false,
			expectedTargets:  []*internalapi.OrgUnit{},
		},
		{
			name:             "get org-units that testuser-4 has CreateQueue permissions",
			userID:           6,
			permissionID:     api.PermissionIDMap[api.PermissionCreateQueue],
			inManagementMode: true,
			expectedTargets: []*internalapi.OrgUnit{
				{
					Type: types.ProjectLevel,
					ID:   s.projectIDs[1],
				},
			},
		},
		{
			name:             "get org-units that testuser-7 has ViewProject permission",
			userID:           9,
			permissionID:     api.PermissionIDMap[api.PermissionViewProjectMeta],
			inManagementMode: false,
			expectedTargets: []*internalapi.OrgUnit{
				{
					Type: types.ProjectLevel,
					ID:   s.projectIDs[2],
				},
			},
		},
		{
			name:             "get org-units that testuser-3 has DeleteProject permission",
			userID:           5,
			permissionID:     api.PermissionIDMap[api.PermissionDeleteProject],
			inManagementMode: true,
			expectedTargets: []*internalapi.OrgUnit{
				{
					Type: types.OrganizationLevel,
					ID:   s.organizationIDs[0],
				},
			},
		},
		{
			name:               "get org-units that admin has ViewAnalytics permission",
			userID:             1,
			permissionID:       api.PermissionIDMap[api.PermissionViewAnalytics],
			inManagementMode:   true,
			includeDescendants: true,
			expectedTargets: []*internalapi.OrgUnit{
				{
					Type: types.PlatformLevel,
					ID:   api.GetPlatformID(),
				},
				{
					Type: types.OrganizationLevel,
					ID:   s.organizationIDs[0],
				},
				{
					Type: types.OrganizationLevel,
					ID:   s.organizationIDs[1],
				},
				{
					Type: types.ProjectLevel,
					ID:   s.projectIDs[0],
				},
				{
					Type: types.ProjectLevel,
					ID:   s.projectIDs[1],
				},
				{
					Type: types.ProjectLevel,
					ID:   s.projectIDs[2],
				},
				{
					Type: types.ProjectLevel,
					ID:   s.projectIDs[3],
				},
				{
					Type: types.QueueLevel,
					ID:   s.queueIDs[0],
				},
				{
					Type: types.QueueLevel,
					ID:   s.queueIDs[1],
				},
			},
		},
		{
			name:               "get org-units that testuser-1 has ViewAnalytics permission",
			userID:             3,
			permissionID:       api.PermissionIDMap[api.PermissionViewAnalytics],
			inManagementMode:   true,
			includeDescendants: true,
			expectedTargets: []*internalapi.OrgUnit{
				{
					Type: types.OrganizationLevel,
					ID:   s.organizationIDs[0],
				},
				{
					Type: types.ProjectLevel,
					ID:   s.projectIDs[0],
				},
				{
					Type: types.ProjectLevel,
					ID:   s.projectIDs[1],
				},
				{
					Type: types.QueueLevel,
					ID:   s.queueIDs[0],
				},
				{
					Type: types.QueueLevel,
					ID:   s.queueIDs[1],
				},
			},
		},
		{
			name:               "get org-units that testuser-4 has ViewAnalytics permission",
			userID:             6,
			permissionID:       api.PermissionIDMap[api.PermissionViewAnalytics],
			inManagementMode:   true,
			includeDescendants: true,
			expectedTargets: []*internalapi.OrgUnit{
				{
					Type: types.ProjectLevel,
					ID:   s.projectIDs[1],
				},
				{
					Type: types.QueueLevel,
					ID:   s.queueIDs[1],
				},
			},
		},
		{
			name:               "get org-units that testuser-9 has ViewAnalytics permission",
			userID:             11,
			permissionID:       api.PermissionIDMap[api.PermissionViewAnalytics],
			inManagementMode:   true,
			includeDescendants: true,
			expectedTargets: []*internalapi.OrgUnit{
				{
					Type: types.OrganizationLevel,
					ID:   s.organizationIDs[0],
				},
				{
					Type: types.ProjectLevel,
					ID:   s.projectIDs[0],
				},
				{
					Type: types.ProjectLevel,
					ID:   s.projectIDs[1],
				},
				{
					Type: types.QueueLevel,
					ID:   s.queueIDs[0],
				},
				{
					Type: types.QueueLevel,
					ID:   s.queueIDs[1],
				},
				{
					Type: types.ProjectLevel,
					ID:   s.projectIDs[3],
				},
			},
		},
		{
			name:               "get org-units that testuser-9 has ViewAnalytics permission without including descendants",
			userID:             11,
			permissionID:       api.PermissionIDMap[api.PermissionViewAnalytics],
			inManagementMode:   true,
			includeDescendants: false,
			expectedTargets: []*internalapi.OrgUnit{
				{
					Type: types.OrganizationLevel,
					ID:   s.organizationIDs[0],
				},
				{
					Type: types.ProjectLevel,
					ID:   s.projectIDs[3],
				},
			},
		},
	}

	for _, tt := range tests {
		gotTargets, gotErr := GetOrgUnitsUserHasPermission(
			s.DB(), tt.userID, tt.permissionID, tt.inManagementMode, tt.includeDescendants)
		s.Assert().Equal(nil, gotErr)
		s.Assert().Equal(len(tt.expectedTargets), len(gotTargets))
		s.Assert().True(internalapi.EqualOrgUnitSlice(gotTargets, tt.expectedTargets))
	}
}
