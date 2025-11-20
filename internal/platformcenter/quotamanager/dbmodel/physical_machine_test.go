package dbmodel

import (
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/api"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/suite"
)

type PhysicalMachineSuite struct {
	*types.DatabaseSuite
	accessor QuotaAccessor
}

func TestPhysicalMachine(t *testing.T) {
	s := &PhysicalMachineSuite{
		DatabaseSuite: types.NewDatabaseSuite(
			&api.PhysicalMachine{},
		),
	}
	suite.Run(t, s)
}

func (suite *PhysicalMachineSuite) SetupSuite() {
	suite.DatabaseSuite.SetupSuite()
	suite.accessor = NewQuotaAccessor()
}

func (suite *PhysicalMachineSuite) TearDownSuite() {
	suite.DatabaseSuite.TearDownSuite()
}

func (suite *PhysicalMachineSuite) TestSaveAndListPhysicalMachines() {
	// 准备测试数据
	testMachines := []*api.PhysicalMachine{
		{
			BaseModel: types.BaseModel{
				ID: types.NewUUID(),
			},
			ClusterID:               types.NewUUID(),
			MachineModel:            "model1",
			AcceleratorResourceName: "gpu1",
			AcceleratorModel:        "nvidia-a100",
			MachineCount:            1, // 添加初始机器数量
			Vendor:                  "nvidia",
			RDMASharedCount:         1000,
		},
		{
			BaseModel: types.BaseModel{
				ID: types.NewUUID(),
			},
			ClusterID:               types.NewUUID(),
			MachineModel:            "model2",
			AcceleratorResourceName: "gpu2",
			AcceleratorModel:        "nvidia-v100",
			MachineCount:            2, // 添加初始机器数量
			Vendor:                  "nvidia",
			RDMASharedCount:         1000,
		},
	}

	// 测试保存物理机列表
	suite.Run("UpdatePhysicalMachines", func() {
		err := suite.accessor.UpdatePhysicalMachines(suite.DB(), testMachines)
		assert.NoError(suite.T(), err)
	})

	// 测试场景1：查询所有物理机
	suite.Run("ListAll", func() {
		machines, err := suite.accessor.ListPhysicalMachines(suite.DB(), "", types.Paging{})
		assert.NoError(suite.T(), err)
		assert.Len(suite.T(), machines, 2)
	})

	suite.Run("ListWithPaging", func() {
		// 测试分页查询
		paging := types.Paging{Page: 1, PageSize: 1}
		machines, err := suite.accessor.ListPhysicalMachines(suite.DB(), "", paging)
		assert.NoError(suite.T(), err)
		assert.Len(suite.T(), machines, 1)

		// 验证分页结果
		assert.Equal(suite.T(), "model1", machines[0].MachineModel)

		// 测试第二页
		paging.Page = 2
		machines, err = suite.accessor.ListPhysicalMachines(suite.DB(), "", paging)
		assert.NoError(suite.T(), err)
		assert.Len(suite.T(), machines, 1)
		// 验证第二页结果
		assert.Equal(suite.T(), "model2", machines[0].MachineModel)
	})

	// 测试场景2：按机器型号查询
	suite.Run("ListByMachineModel", func() {
		machines, err := suite.accessor.ListPhysicalMachines(suite.DB(), "model1", types.Paging{})
		assert.NoError(suite.T(), err)
		assert.Len(suite.T(), machines, 1)
		for _, machine := range machines {
			assert.Equal(suite.T(), "model1", machine.MachineModel)
			assert.Equal(suite.T(), "nvidia", machine.Vendor)
			assert.Equal(suite.T(), int32(1000), machine.RDMASharedCount)
		}
	})

	// 测试场景3：查询不存在的记录
	suite.Run("ListNonExistent", func() {
		machines, err := suite.accessor.ListPhysicalMachines(suite.DB(), "non-existent", types.Paging{})
		assert.NoError(suite.T(), err)
		assert.Len(suite.T(), machines, 0)
	})

	// 测试场景4：修改机器数量
	suite.Run("UpdateMachineCount", func() {
		// 先获取原始数据
		machines, err := suite.accessor.ListPhysicalMachines(suite.DB(), "model1", types.Paging{})
		assert.NoError(suite.T(), err)
		assert.Len(suite.T(), machines, 1)

		// 修改机器数量
		for _, machine := range machines {
			machine.MachineCount = 5
		}

		// 保存修改
		err = suite.accessor.UpdatePhysicalMachines(suite.DB(), machines)
		assert.NoError(suite.T(), err)

		// 验证修改结果
		updatedMachines, err := suite.accessor.ListPhysicalMachines(suite.DB(), "model1", types.Paging{})
		assert.NoError(suite.T(), err)
		assert.Len(suite.T(), updatedMachines, 1)
		for _, machine := range updatedMachines {
			assert.Equal(suite.T(), int32(5), machine.MachineCount)
		}
	})

	// 测试场景5：批量更新不同机器数量
	suite.Run("BatchUpdateDifferentMachineCounts", func() {
		// 准备更新数据
		updateMachines := []*api.PhysicalMachine{
			{
				BaseModel: types.BaseModel{
					ID: testMachines[0].ID,
				},
				MachineModel: "model1",
				MachineCount: 3,
			},
			{
				BaseModel: types.BaseModel{
					ID: testMachines[1].ID,
				},
				MachineModel: "model2",
				MachineCount: 4,
			},
		}

		// 执行更新
		err := suite.accessor.UpdatePhysicalMachines(suite.DB(), updateMachines)
		assert.NoError(suite.T(), err)

		// 验证更新结果
		for _, updateMachine := range updateMachines {
			machines, err := suite.accessor.ListPhysicalMachines(suite.DB(), updateMachine.MachineModel, types.Paging{})
			assert.NoError(suite.T(), err)
			//nolint:gocritic  // keep commented code for reference
			// assert.Len(suite.T(), machines, 1)
			assert.Equal(suite.T(), updateMachine.MachineCount, machines[0].MachineCount)
		}
	})

	// 测试场景6：更新机器数量为0
	suite.Run("UpdateMachineCountToZero", func() {
		machine := testMachines[1]
		machine.MachineCount = 0

		err := suite.accessor.UpdatePhysicalMachines(suite.DB(), []*api.PhysicalMachine{machine})
		assert.NoError(suite.T(), err)

		// 验证更新
		updatedMachines, err := suite.accessor.ListPhysicalMachines(suite.DB(), machine.MachineModel, types.Paging{})
		assert.NoError(suite.T(), err)
		assert.Len(suite.T(), updatedMachines, 1)
		assert.Equal(suite.T(), int32(0), updatedMachines[0].MachineCount)
	})
}
