package dbmodel

import (
	"reflect"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/api"

	"github.com/stretchr/testify/suite"
)

type QuotaItemSuite struct {
	*types.DatabaseSuite
	accessor QuotaAccessor
}

func TestQuotaItem(t *testing.T) {
	s := &QuotaItemSuite{
		DatabaseSuite: types.NewDatabaseSuite(
			&api.QuotaComputingItem{},
		),
	}
	suite.Run(t, s)
}

func (suite *QuotaItemSuite) SetupSuite() {
	suite.DatabaseSuite.SetupSuite()
	suite.accessor = NewQuotaAccessor()
}

func (suite *QuotaItemSuite) TestQuotaItem() {
	quotaItemID1 := types.NewUUID()
	quotaItemID2 := types.NewUUID()
	quotaID := types.NewUUID()
	quotaItems := []*api.QuotaComputingItem{
		{
			BaseModel: types.BaseModel{
				ID: quotaItemID1,
			},
			QuotaID:          quotaID,
			MachineModel:     "V100",
			CpuCores:         4,
			HostMemMiB:       8,
			AcceleratorCount: 1,
			Priority:         api.High,
			CreatorID:        1,
		},
		{
			BaseModel: types.BaseModel{
				ID: quotaItemID2,
			},
			QuotaID:          quotaID,
			MachineModel:     "A100",
			CpuCores:         12,
			HostMemMiB:       24,
			AcceleratorCount: 3,
			Priority:         api.Guaranteed,
			CreatorID:        1,
		},
	}

	// Create quota items
	err := suite.accessor.CreateComputeQuotaItems(suite.DB(), quotaItems)
	suite.Nil(err)
	// query quota items
	quotaItemList, err := suite.accessor.ListComputeQuotaItems(suite.DB(), &QuotaQueryParams{})
	suite.Nil(err)
	suite.Equal(2, len(quotaItemList))
	for i, quotaItem := range quotaItemList {
		suite.Equal(true, reflect.DeepEqual(quotaItems[i], quotaItem))
		suite.T().Logf("quotaItem: %+v", quotaItem)
		suite.T().Logf("origin quota item: %+v", quotaItems[i])
	}
	quotaItemList2, err := suite.accessor.ListComputeQuotaItems(suite.DB(), &QuotaQueryParams{
		Priority:     api.High,
		MachineModel: "V100",
		QuotaID:      quotaID,
	})
	suite.Nil(err)
	suite.Equal(1, len(quotaItemList2))
	// update quota items
	quotaItems[0].MachineModel = "new model"
	quotaItems[1].CpuCores = 2
	err = suite.accessor.UpdateComputeQuotaItems(suite.DB(), quotaItems)
	suite.Nil(err)
	// query quota items
	quotaItemList, err = suite.accessor.ListComputeQuotaItems(suite.DB(), &QuotaQueryParams{})
	suite.Nil(err)
	suite.Equal(2, len(quotaItemList))
	for i, quotaItem := range quotaItemList {
		suite.Equal(true, reflect.DeepEqual(quotaItems[i], quotaItem))
		suite.T().Logf("quotaItem: %+v", quotaItem)
		suite.T().Logf("origin quota item: %+v", quotaItems[i])
	}
	// delete quota item by ids
	err = suite.accessor.DeleteComputeQuotaItems(suite.DB(), &QuotaQueryParams{
		IDs: []types.UUID{quotaItemID1, quotaItemID2},
	})
	suite.Nil(err)
	quotaItemList, err = suite.accessor.ListComputeQuotaItems(suite.DB(), &QuotaQueryParams{})
	suite.Nil(err)
	suite.Equal(0, len(quotaItemList))
	// Create quota items
	quotaItems[0].ID = types.NewUUID()
	quotaItems[1].ID = types.NewUUID()
	err = suite.accessor.CreateComputeQuotaItems(suite.DB(), quotaItems)
	suite.Nil(err)
	// query quota items
	quotaItemList, err = suite.accessor.ListComputeQuotaItems(suite.DB(), &QuotaQueryParams{})
	suite.Nil(err)
	suite.Equal(2, len(quotaItemList))
	// delete quota item by quotaID
	err = suite.accessor.DeleteComputeQuotaItems(suite.DB(), &QuotaQueryParams{
		QuotaID: quotaID,
	})
	suite.Nil(err)
	quotaItemList, err = suite.accessor.ListComputeQuotaItems(suite.DB(), &QuotaQueryParams{})
	suite.Nil(err)
	suite.Equal(0, len(quotaItemList))

}
