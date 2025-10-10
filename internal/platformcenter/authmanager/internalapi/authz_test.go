package internalapi

import (
	"slices"
	"testing"

	api "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/service"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/internalapi"

	"github.com/stretchr/testify/suite"
)

type AuthzTestSuite struct {
	*types.DatabaseSuiteWithData
	organizationIDs [2]types.UUID
	projectIDs      [4]types.UUID
}

func TestAuthz(t *testing.T) {
	ds := types.NewDatabaseWithDataSuite(
		[]string{
			"../../../../deploy/platform/schema/iam.sql",
			"../../../../deploy/platform/schema/project.sql",
			"../../../../deploy/platform/init/iam.sql",
			"../../../../deploy/platform/testdata/00-base.sql",
		},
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
	s.organizationIDs[0] = types.MustParseUUID("a1b2c3d4-e5f6-4890-abcd-ef1234567890")
	s.organizationIDs[1] = types.MustParseUUID("f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6")
	s.projectIDs[0] = types.MustParseUUID("b2c3d4e5-f6a7-4891-bcde-f23456789012")
	s.projectIDs[1] = types.MustParseUUID("f6a7b8c9-d0e1-4f23-abcd-ef1234567890")
	s.projectIDs[2] = types.MustParseUUID("1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7")
	s.projectIDs[3] = types.MustParseUUID("a1b2c3d4-e5f6-4789-b0c1-d2e3f4a5b6c7")
}

func (s *AuthzTestSuite) TestVerifyPermissionsPositive() {
	tests := []struct {
		name                   string
		userID                 int64
		permissionList         []VerifyPermissionItem
		expectLackedPermission []LackedPermissionItem
		inManagementMode       bool
	}{
		// TODO - add more test case after the tested API is implemented
		{
			name:   "verify testuser-7 permission on organization and project",
			userID: 9,
			permissionList: []VerifyPermissionItem{
				{
					OrgUnit: internalapi.OrgUnit{Type: "organization", ID: s.organizationIDs[1]},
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
					OrgUnit: internalapi.OrgUnit{Type: "project", ID: s.projectIDs[2]},
					PermissionIDs: []int64{
						api.PermissionIDMap[api.PermissionViewProjectMeta],
						api.PermissionIDMap[api.PermissionViewProject],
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
					OrgUnit: internalapi.OrgUnit{Type: "organization", ID: s.organizationIDs[1]},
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
					OrgUnit: internalapi.OrgUnit{Type: "project", ID: s.projectIDs[2]},
					PermissionIDs: []int64{
						api.PermissionIDMap[api.PermissionViewProjectMeta],
						api.PermissionIDMap[api.PermissionViewProject],
					},
				},
			},
			expectLackedPermission: []LackedPermissionItem{
				{
					OrgUnit: internalapi.OrgUnit{Type: "organization", ID: s.organizationIDs[1]},
					Permissions: []int64{
						api.PermissionIDMap[api.PermissionViewOrganization],
						api.PermissionIDMap[api.PermissionCreateProject],
						api.PermissionIDMap[api.PermissionDeleteProject],
						api.PermissionIDMap[api.PermissionFreezeProject],
						api.PermissionIDMap[api.PermissionUnfreezeProject],
					},
				},
				{
					OrgUnit: internalapi.OrgUnit{Type: "project", ID: s.projectIDs[2]},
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
					OrgUnit: internalapi.OrgUnit{Type: "organization", ID: s.organizationIDs[1]},
					PermissionIDs: []int64{
						api.PermissionIDMap[api.PermissionViewOrganizationMeta],
					},
				},
				{
					OrgUnit: internalapi.OrgUnit{Type: "project", ID: s.projectIDs[2]},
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
					OrgUnit: internalapi.OrgUnit{Type: "project", ID: s.projectIDs[2]},
					Permissions: []int64{
						api.PermissionIDMap[api.PermissionViewProject],
						api.PermissionIDMap[api.PermissionModifyProjectMeta],
						api.PermissionIDMap[api.PermissionCreateQueue],
					},
				},
			},
			inManagementMode: true,
		},
	}

	for _, tt := range tests {
		pass, gotLackedItems, gotErr := VerifyPermissions(
			s.DB(), tt.userID, tt.permissionList, tt.inManagementMode, false)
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
		name             string
		userID           int64
		permissionID     int64
		inManagementMode bool
		expectedTargets  []*internalapi.OrgUnit
	}{
		// TODO - add more test case after the tested API is implemented
		{
			name:             "get org-units that testuser-3 has ViewSharedDataset permission",
			userID:           5,
			permissionID:     api.PermissionIDMap[api.PermissionViewSharedDataset],
			inManagementMode: true,
			expectedTargets: []*internalapi.OrgUnit{
				{
					Type: "organization",
					ID:   s.organizationIDs[0],
				},
				{
					Type: "project",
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
					Type: "project",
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
					Type: "project",
					ID:   s.projectIDs[1],
				},
			},
		},
	}

	for _, tt := range tests {
		gotTargets, gotErr := GetOrgUnitsUserHasPermission(
			s.DB(), tt.userID, tt.permissionID, tt.inManagementMode)
		s.Assert().Equal(nil, gotErr)
		s.Assert().Equal(len(tt.expectedTargets), len(gotTargets))
		s.Assert().True(internalapi.EqualOrgUnitSlice(gotTargets, tt.expectedTargets))
	}
}
