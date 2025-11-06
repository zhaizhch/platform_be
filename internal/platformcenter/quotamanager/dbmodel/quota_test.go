package dbmodel

import (
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/api"

	"github.com/stretchr/testify/suite"
	"gorm.io/gorm"
)

type QuotaSuite struct {
	*types.DatabaseSuite
	accessor QuotaAccessor
}

func TestQuota(t *testing.T) {
	s := &QuotaSuite{
		DatabaseSuite: types.NewDatabaseSuite(
			&api.Quota{},
			&api.QuotaComputingItem{},
			&api.QuotaStorageItem{},
			&api.QuotaOwnerBinding{},
		),
	}
	suite.Run(t, s)
}

func (suite *QuotaSuite) SetupSuite() {
	suite.DatabaseSuite.SetupSuite()
	suite.accessor = NewQuotaAccessor()
}

func (suite *QuotaSuite) TearDownSuite() {
	suite.DatabaseSuite.TearDownSuite()
}

func (suite *QuotaSuite) TestQuota() {
	quota := &api.Quota{
		CreatorID: 1,
	}
	err := suite.accessor.CreateQuota(suite.DB(), quota)
	suite.NoError(err)
	suite.NotNil(quota.ID)
	var findQuota *api.Quota
	err = suite.DB().Model(&api.Quota{}).Where("id = ?", quota.ID).First(&findQuota).Error
	suite.NoError(err)
	suite.Equal(quota.ID, findQuota.ID)
	suite.Equal(quota.CreatorID, findQuota.CreatorID)
	suite.Equal(quota.CreatedAt, findQuota.CreatedAt)
	suite.Equal(quota.UpdatedAt, findQuota.UpdatedAt)
	suite.Equal(quota.DeletedAt, findQuota.DeletedAt)
	err = suite.accessor.DeleteQuota(suite.DB(), []types.UUID{quota.ID})
	suite.NoError(err)
	err = suite.DB().Model(&api.Quota{}).Where("id = ?", quota.ID).First(&findQuota).Error
	suite.Equal(gorm.ErrRecordNotFound, err)
	// duplicate create
	quota2 := &api.Quota{
		BaseModel: types.BaseModel{
			ID: types.NewUUID(),
		},
		CreatorID: 1,
	}
	err = suite.accessor.CreateQuota(suite.DB(), quota2)
	suite.Nil(err)
	err = suite.accessor.CreateQuota(suite.DB(), quota2)
	suite.NotNil(err)
	suite.T().Logf("duplicate create error: %+v", err.Error())
}
