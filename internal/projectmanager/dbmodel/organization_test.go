package dbmodel

import (
	"errors"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	iamapi "gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"

	"github.com/stretchr/testify/suite"
)

type OrganizationTestSuite struct {
	*types.DatabaseSuiteWithData
}

func TestOrganization(t *testing.T) {
	s := types.NewDatabaseWithDataSuite("../../../../deploy/platform/init/iam.sql",
		&iamapi.User{},
		&iamapi.Role{})
	suite.Run(t, s)
}

func (s *OrganizationTestSuite) TestCreateOrganization() {
	db := s.DB()
	pmcDB := NewDBModel(db)

	tests := []struct {
		organization api.Organization
		expectedErr  error
	}{
		{
			organization: api.Organization{
				Name:        "Test-org-1",
				Owner:       1,
				Description: "创建组织Test-org-1",
			},
			expectedErr: nil,
		},
		{
			organization: api.Organization{
				Name:        "Test-org-2",
				Owner:       2,
				Description: "创建组织Test-org-2",
			},
			expectedErr: nil,
		},
		{
			organization: api.Organization{
				Name:        "测试组织-1",
				Owner:       2,
				Description: "创建测试组织-1",
			},
			expectedErr: nil,
		},
		{
			organization: api.Organization{
				Name:        "Test-org-2",
				Owner:       1,
				Description: "创建重复Test-org-2",
			},
			expectedErr: errors.New("failed to create organization"),
		},
		{
			organization: api.Organization{
				Name:        "测试组织-1",
				Owner:       3,
				Description: "组织owner为不存在用户",
			},
			expectedErr: errors.New("failed to create user organization relation"),
		},
	}

	for _, test := range tests {
		gotErr := pmcDB.CreateOrganization(&test.organization)
		if test.expectedErr != nil {
			s.ErrorContains(gotErr, test.expectedErr.Error())
		} else {
			s.NoError(gotErr)
		}
	}

}
