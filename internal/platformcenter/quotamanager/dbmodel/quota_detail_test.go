package dbmodel

import (
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/api"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/suite"
)

type QuotaDetailSuite struct {
	*types.DatabaseSuite
	accessor QuotaAccessor
}

func TestQuotaDetail(t *testing.T) {
	s := &QuotaDetailSuite{
		DatabaseSuite: types.NewDatabaseSuite(
			&api.QuotaOwnerBinding{},
			&api.QuotaComputingItem{},
		),
	}
	suite.Run(t, s)
}

func (suite *QuotaDetailSuite) SetupSuite() {
	suite.DatabaseSuite.SetupSuite()
	suite.accessor = NewQuotaAccessor()
}

func (suite *QuotaDetailSuite) TearDownSuite() {
	suite.DatabaseSuite.TearDownSuite()
}

func (suite *QuotaDetailSuite) TestListQuotaDetailByOwner() {
	// 构造测试数据
	quotaID := types.NewUUID()
	orgID := types.NewUUID()
	projectID := types.NewUUID()

	binding := &api.QuotaOwnerBinding{
		BaseModel:      types.BaseModel{ID: types.NewUUID()},
		QuotaID:        quotaID,
		OwnerID:        projectID,
		OwnerType:      types.OwnerTypeStringMap[types.OwnerTypeProject],
		OrganizationID: orgID,
		ProjectID:      projectID,
	}
	item := &api.QuotaComputingItem{
		BaseModel:        types.BaseModel{ID: types.NewUUID()},
		QuotaID:          quotaID,
		MachineModel:     "modelA",
		AcceleratorCount: 2,
		CpuCores:         8,
		HostMemMiB:       16384,
		Priority:         api.High,
	}
	item2 := &api.QuotaComputingItem{
		BaseModel:        types.BaseModel{ID: types.NewUUID()},
		QuotaID:          quotaID,
		MachineModel:     "modelA",
		AcceleratorCount: 2,
		CpuCores:         8,
		HostMemMiB:       16384,
		Priority:         api.Guaranteed,
	}
	err := suite.DB().Create(binding).Error
	assert.NoError(suite.T(), err)
	err = suite.DB().Create(item).Error
	assert.NoError(suite.T(), err)
	err = suite.DB().Create(item2).Error
	assert.NoError(suite.T(), err)

	// 查询场景1：按 owner_id 和 owner_type 查询
	params := &QuotaQueryParams{
		BaseQueryParams: BaseQueryParams{
			EntityType: types.OrgUnitTypeProject,
			EntityID:   projectID,
		},
	}
	result, err := suite.accessor.ListQuotaDetailByOwner(suite.DB(), params)
	assert.NoError(suite.T(), err)
	assert.NotEmpty(suite.T(), result)
	assert.Equal(suite.T(), 2, len(result))
	assert.Equal(suite.T(), "modelA", result[0].MachineModel)
	assert.Equal(suite.T(), int32(2), result[0].AcceleratorCount)

	// 查询场景2：按 priority 查询
	params = &QuotaQueryParams{
		Priority: api.High,
	}
	result, err = suite.accessor.ListQuotaDetailByOwner(suite.DB(), params)
	assert.NoError(suite.T(), err)
	assert.NotEmpty(suite.T(), result)
	assert.Equal(suite.T(), api.High, result[0].Priority)

	// 查询场景3：无匹配记录
	params = &QuotaQueryParams{
		BaseQueryParams: BaseQueryParams{
			EntityType: "group",
		},
	}
	result, err = suite.accessor.ListQuotaDetailByOwner(suite.DB(), params)
	assert.NoError(suite.T(), err)
	assert.Empty(suite.T(), result)
}

func (suite *QuotaDetailSuite) TestSumQuotaDetail() {
	// 构造测试数据
	quotaID := types.NewUUID()
	orgID := types.NewUUID()
	projectID := types.NewUUID()
	quotaID2 := types.NewUUID()
	projectID2 := types.NewUUID()

	binding := &api.QuotaOwnerBinding{
		BaseModel:      types.BaseModel{ID: types.NewUUID()},
		QuotaID:        quotaID,
		OwnerID:        projectID,
		OwnerType:      types.OwnerTypeStringMap[types.OwnerTypeProject],
		OrganizationID: orgID,
		ProjectID:      projectID,
	}
	binding2 := &api.QuotaOwnerBinding{
		BaseModel:      types.BaseModel{ID: types.NewUUID()},
		QuotaID:        quotaID2,
		OwnerID:        projectID2,
		OwnerType:      types.OwnerTypeStringMap[types.OwnerTypeProject],
		OrganizationID: orgID,
		ProjectID:      projectID2,
	}
	item := &api.QuotaComputingItem{
		BaseModel:        types.BaseModel{ID: types.NewUUID()},
		QuotaID:          quotaID,
		MachineModel:     "modelB",
		AcceleratorCount: 4,
		CpuCores:         16,
		HostMemMiB:       32768,
		Priority:         api.NonGuaranteed,
	}
	item2 := &api.QuotaComputingItem{
		BaseModel:        types.BaseModel{ID: types.NewUUID()},
		QuotaID:          quotaID2,
		MachineModel:     "modelB",
		AcceleratorCount: 4,
		CpuCores:         16,
		HostMemMiB:       32768,
		Priority:         api.NonGuaranteed,
	}
	err := suite.DB().Create(binding).Error
	assert.NoError(suite.T(), err)
	err = suite.DB().Create(item).Error
	assert.NoError(suite.T(), err)
	err = suite.DB().Create(binding2).Error
	assert.NoError(suite.T(), err)
	err = suite.DB().Create(item2).Error
	assert.NoError(suite.T(), err)

	// 查询场景1：按组织ID和项目ID分组汇总
	params := &QuotaQueryParams{
		BaseQueryParams: BaseQueryParams{
			OrganizationID: orgID,
			ProjectID:      projectID,
		},
	}
	result, err := suite.accessor.SumQuotaDetail(suite.DB(), params)
	assert.NoError(suite.T(), err)
	assert.NotEmpty(suite.T(), result)
	assert.Equal(suite.T(), int32(4), result[0].AcceleratorCount)
	assert.Equal(suite.T(), "modelB", result[0].MachineModel)

	params = &QuotaQueryParams{
		BaseQueryParams: BaseQueryParams{
			EntityType:     "project",
			OrganizationID: orgID,
		},
	}
	result, err = suite.accessor.SumQuotaDetail(suite.DB(), params)
	assert.NoError(suite.T(), err)
	assert.NotEmpty(suite.T(), result)
	assert.Equal(suite.T(), 1, len(result))
	assert.Equal(suite.T(), int32(8), result[0].AcceleratorCount)
	assert.Equal(suite.T(), "modelB", result[0].MachineModel)

	// 查询场景3：无匹配记录
	params = &QuotaQueryParams{
		BaseQueryParams: BaseQueryParams{
			OrganizationID: types.NewUUID(),
		},
	}
	result, err = suite.accessor.SumQuotaDetail(suite.DB(), params)
	assert.NoError(suite.T(), err)
	assert.Equal(suite.T(), 0, len(result))
}
