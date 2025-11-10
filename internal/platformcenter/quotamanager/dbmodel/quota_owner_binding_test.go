package dbmodel

import (
	"reflect"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/api"

	"github.com/stretchr/testify/suite"
)

type QuotaOwnerBindingSuite struct {
	*types.DatabaseSuite
	accessor QuotaAccessor
}

func TestQuotaOwnerBinding(t *testing.T) {
	s := &QuotaOwnerBindingSuite{
		DatabaseSuite: types.NewDatabaseSuite(
			&api.QuotaOwnerBinding{},
		),
	}
	suite.Run(t, s)
}

func (suite *QuotaOwnerBindingSuite) SetupSuite() {
	suite.DatabaseSuite.SetupSuite()
	suite.accessor = NewQuotaAccessor()
}

func (suite *QuotaOwnerBindingSuite) TearDownSuite() {
	suite.DatabaseSuite.TearDownSuite()
}

func (suite *QuotaOwnerBindingSuite) TestQuotaOwnerBinding() {
	organizationID := types.NewUUID()
	projectID := types.NewUUID()
	quotaOwnerBindings := []*api.QuotaOwnerBinding{
		{
			BaseModel: types.BaseModel{
				ID: types.NewUUID(),
			},
			QuotaID:        types.NewUUID(),
			OwnerID:        projectID,
			OwnerType:      types.OwnerTypeStringMap[types.OwnerTypeProject],
			OrganizationID: organizationID,
			ProjectID:      projectID,
			CreatorID:      213921,
		},
		{
			BaseModel: types.BaseModel{
				ID: types.NewUUID(),
			},
			QuotaID:        types.NewUUID(),
			OwnerID:        organizationID,
			OwnerType:      types.OwnerTypeStringMap[types.OwnerTypeOrganization],
			OrganizationID: organizationID,
			ProjectID:      projectID,
			CreatorID:      213921,
		},
	}
	// create rel quota owner binding
	err := suite.accessor.CreateQuotaOwnerBinding(suite.DB(), quotaOwnerBindings[0])
	suite.Nil(err)
	err = suite.accessor.CreateQuotaOwnerBinding(suite.DB(), quotaOwnerBindings[1])
	suite.Nil(err)
	// query rel quota owner binding
	quotaOwnerBindings2, err := suite.accessor.ListQuotaOwnerBindings(suite.DB(), &QuotaQueryParams{})
	suite.Nil(err)
	suite.Equal(2, len(quotaOwnerBindings2))

	for i, quotaItem := range quotaOwnerBindings2 {
		suite.Equal(true, reflect.DeepEqual(quotaOwnerBindings[i], quotaItem))
		suite.T().Logf("quotaItem: %+v", quotaItem)
		suite.T().Logf("quotaOwnerBindings[i]: %+v", quotaOwnerBindings[i])
	}
	quotaOwnerBindings3, err := suite.accessor.ListQuotaOwnerBindings(suite.DB(), &QuotaQueryParams{
		QuotaID: quotaOwnerBindings[0].QuotaID,
	})
	suite.Nil(err)
	suite.Equal(1, len(quotaOwnerBindings3))
	suite.Equal(true, reflect.DeepEqual(quotaOwnerBindings[0], quotaOwnerBindings3[0]))
	quotaOwnerBindings4, err := suite.accessor.ListQuotaOwnerBindings(suite.DB(), &QuotaQueryParams{
		BaseQueryParams: BaseQueryParams{
			EntityID: projectID,
		},
	})
	suite.Nil(err)
	suite.Equal(1, len(quotaOwnerBindings4))
	suite.Equal(true, reflect.DeepEqual(quotaOwnerBindings[0], quotaOwnerBindings4[0]))
	quotaOwnerBindings5, err := suite.accessor.ListQuotaOwnerBindings(suite.DB(), &QuotaQueryParams{
		BaseQueryParams: BaseQueryParams{
			EntityType: types.OrgUnitTypeProject,
		},
	})
	suite.Nil(err)
	suite.Equal(1, len(quotaOwnerBindings5))
	suite.Equal(true, reflect.DeepEqual(quotaOwnerBindings[0], quotaOwnerBindings5[0]))
	quotaOwnerBindings7, err := suite.accessor.ListQuotaOwnerBindings(suite.DB(), &QuotaQueryParams{
		BaseQueryParams: BaseQueryParams{
			EntityType:     "project",
			EntityID:       projectID,
			OrganizationID: organizationID,
			ProjectID:      projectID,
		},
		QuotaID: quotaOwnerBindings[0].QuotaID,
	})
	suite.Nil(err)
	suite.Equal(1, len(quotaOwnerBindings7))
	// delete rel quota owner binding
	err = suite.accessor.DeleteQuotaOwnerBinding(suite.DB(), &QuotaQueryParams{QuotaID: quotaOwnerBindings[0].QuotaID})
	suite.Nil(err)
	quotaOwnerBindings8, err := suite.accessor.ListQuotaOwnerBindings(suite.DB(), &QuotaQueryParams{})
	suite.Nil(err)
	suite.Equal(1, len(quotaOwnerBindings8))
}
