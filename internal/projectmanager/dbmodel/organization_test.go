package dbmodel

import (
	"errors"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	iamapi "gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"
	dbmodelapiserver "gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/dbmodel"

	"github.com/stretchr/testify/suite"
	"gorm.io/gorm"
)

type OrganizationTestSuite struct {
	*types.DatabaseSuiteWithData
}

func TestOrganization(t *testing.T) {
	s := types.NewDatabaseWithDataSuite([]string{
		"../../../deploy/platform/schema/iam.sql",
		"../../../deploy/platform/init/iam.sql",
	},
		&api.Organization{},
		&api.Project{},
		&api.Queue{},
		&api.UserPeerRelation{},
		&api.UserRelationRoles{})
	suite.Run(t, &OrganizationTestSuite{DatabaseSuiteWithData: s})
}

func (s *OrganizationTestSuite) SetupTest() {
	_ = s.DB().Migrator().DropTable(&iamapi.User{}, &api.Organization{}, &api.Project{}, &api.Queue{})
	s.DatabaseSuiteWithData.SetupTest()
}

func (s *OrganizationTestSuite) TestOrganization() {
	db := s.DB()
	pmcDB := NewDBModel(db)
	pmDB := dbmodelapiserver.NewDBModel(db)

	tests := []*struct {
		organization api.Organization
		expectedErr  error
	}{
		{
			organization: api.Organization{
				Name:        "Test-org-1",
				Creator:     1,
				Owner:       1,
				Description: "创建组织Test-org-1",
				Status:      "active",
			},
			expectedErr: nil,
		},
		{
			organization: api.Organization{
				Name:        "Test-org-2",
				Creator:     1,
				Owner:       2,
				Description: "创建组织Test-org-2",
				Status:      "frozen",
			},
			expectedErr: nil,
		},
		{
			organization: api.Organization{
				Name:        "测试组织-1",
				Creator:     1,
				Owner:       2,
				Description: "创建测试组织-1",
			},
			expectedErr: nil,
		},
		{
			organization: api.Organization{
				Name:        "Test-org-2",
				Creator:     1,
				Owner:       1,
				Description: "创建重复Test-org-2",
			},
			expectedErr: errors.New("failed to create organization"),
		},
		{
			organization: api.Organization{
				Name:        "Test-org-3",
				Creator:     1,
				Owner:       3,
				Description: "组织owner为不存在用户",
			},
			// expectedErr: errors.New("failed to create user organization relation"),
			expectedErr: nil,
		},
	}

	for i := range tests {
		test := tests[i]
		gotErr := pmcDB.CreateOrganization(&test.organization)
		if test.expectedErr != nil {
			s.ErrorContains(gotErr, test.expectedErr.Error())
		} else {
			s.NoError(gotErr)

			var orgUnits []*api.SimplifiedOrgUnitInfo
			orgUnits, gotErr = pmDB.GetOrganizationsWithIDs([]types.UUID{test.organization.ID})
			s.Nil(gotErr)
			s.Equal(1, len(orgUnits))
			s.Equal(test.organization.Status, orgUnits[0].Status)

			if test.organization.Status == "active" {
				gotErr = pmcDB.UpdateOrganizationStatus(test.organization.ID, "frozen", []string{"active"})
				s.NoError(gotErr)
				orgUnits, gotErr = pmDB.GetOrganizationsWithIDs([]types.UUID{test.organization.ID})
				s.NoError(gotErr)
				s.Equal("frozen", orgUnits[0].Status)
			} else if test.organization.Status == "frozen" {
				gotErr = pmcDB.UpdateOrganizationStatus(test.organization.ID, "frozen", []string{"active"})
				s.Equal(gorm.ErrRecordNotFound, gotErr)
				orgUnits, gotErr = pmDB.GetOrganizationsWithIDs([]types.UUID{test.organization.ID})
				s.NoError(gotErr)
				s.Equal("frozen", orgUnits[0].Status)
			}

			if !test.organization.ID.IsEmpty() {
				s.True(isUserInOrg(pmDB, test.organization.Owner, test.organization.ID))

				gotErr = pmcDB.DeleteOrganization(test.organization.ID)
				s.NoError(gotErr)
				orgUnits, gotErr = pmDB.GetOrganizationsWithIDs([]types.UUID{test.organization.ID})
				s.Equal(nil, gotErr)
				s.Equal(0, len(orgUnits))
				var total int64
				_, total, gotErr = pmDB.GetOrganizationList(&api.OrganizationQuery{
					CommonQueryParam: api.CommonQueryParam{
						IDs: []types.UUID{test.organization.ID},
					},
				})
				s.Equal(nil, gotErr)
				s.True(total == 0)
				s.False(isUserInOrg(pmDB, test.organization.Owner, test.organization.ID))
			}
		}
	}
}

func isUserInOrg(pmdb dbmodelapiserver.ProjectManagementDBModel, userID int64, orgUnitID types.UUID) bool {
	gotLocatedOrganizations, _, _ := pmdb.GetUserLocatedOrganizations(userID,
		&api.UserInOrgUnitQuery{
			Paging: types.NewNoPaging(),
		}, false)
	inOrg := false
	for _, org := range gotLocatedOrganizations {
		if org.ID == orgUnitID {
			inOrg = true
			break
		}
	}
	return inOrg
}
