package dbmodel

import (
	"errors"
	"log"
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

	tests := []struct {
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

			org, err := pmDB.GetOrganizationsWithIDs([]types.UUID{test.organization.ID})
			log.Printf("id %v", test.organization.ID)
			s.Nil(err)
			s.Equal(1, len(org))

			if test.organization.Status == "active" {
				orgUnits, gotErr := pmDB.GetOrganizationsWithIDs([]types.UUID{test.organization.ID})
				s.NoError(gotErr)
				s.Equal("active", orgUnits[0].Status)
				gotErr = pmcDB.UpdateOrganizationStatus(test.organization.ID, "frozen", []string{"active"})
				s.NoError(gotErr)
				orgUnits, gotErr = pmDB.GetOrganizationsWithIDs([]types.UUID{test.organization.ID})
				s.NoError(gotErr)
				s.Equal("frozen", orgUnits[0].Status)
			} else if test.organization.Status == "frozen" {
				orgUnits, gotErr := pmDB.GetOrganizationsWithIDs([]types.UUID{test.organization.ID})
				s.NoError(gotErr)
				s.Equal("frozen", orgUnits[0].Status)
				gotErr = pmcDB.UpdateOrganizationStatus(test.organization.ID, "frozen", []string{"active"})
				s.Equal(gorm.ErrRecordNotFound, gotErr)
				orgUnits, gotErr = pmDB.GetOrganizationsWithIDs([]types.UUID{test.organization.ID})
				s.NoError(gotErr)
				s.Equal("frozen", orgUnits[0].Status)
			}

			if !test.organization.ID.IsEmpty() {
				gotLocatedOrganizations, _, _ := pmDB.GetUserLocatedOrganizations(test.organization.Owner,
					&api.UserInOrgUnitQuery{
						Paging: types.NewNoPaging(),
					}, false)
				inOrg := false
				for _, org := range gotLocatedOrganizations {
					if org.ID == test.organization.ID {
						inOrg = true
						break
					}
				}
				s.True(inOrg)

				gotErr := pmcDB.DeleteOrganization(test.organization.ID)
				s.NoError(gotErr)
				var orgUnits []*api.SimplifiedOrgUnitInfo
				orgUnits, gotErr = pmDB.GetOrganizationsWithIDs([]types.UUID{test.organization.ID})
				s.Equal(nil, gotErr)
				s.Equal(0, len(orgUnits))
				var total int64
				_, total, gotErr = pmDB.GetOrganizationList(&api.OrganizationQuery{
					CommonQueryParam: api.CommonQueryParam{
						Id: test.organization.ID,
					},
				})
				s.Equal(nil, gotErr)
				s.True(total == 0)
				gotLocatedOrganizations, _, _ = pmDB.GetUserLocatedOrganizations(test.organization.Owner,
					&api.UserInOrgUnitQuery{
						Paging: types.NewNoPaging(),
					}, false)
				for _, org := range gotLocatedOrganizations {
					s.NotEqual(org.ID, test.organization.ID)
				}
			}
		}
	}
}
