package manager

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/api"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/quotamanager"
)

func (suite *QuotaManagerSuite) preparePhysicalMachineData() {
	physicalMachines := []*api.PhysicalMachine{
		{
			BaseModel: types.BaseModel{
				ID: types.MustParseUUID("11111111-1111-1111-1111-111111111111"),
			},
			MachineModel:            "A100-1",
			AcceleratorModel:        "A100",
			AcceleratorCount:        8,
			CPUCores:                64,
			HostMemMiB:              512000,
			DeviceMemoryName:        "GPU_MEM",
			DeviceMemoryUnit:        40960,
			AcceleratorResourceName: "GPU",
			MachineCount:            10,
			CpuCoresLimit:           640,
		},
		{
			BaseModel: types.BaseModel{
				ID: types.MustParseUUID("22222222-2222-2222-2222-222222222222"),
			},
			MachineModel:            "V100-1",
			AcceleratorModel:        "V100",
			AcceleratorCount:        4,
			CPUCores:                32,
			HostMemMiB:              256000,
			DeviceMemoryName:        "GPU_MEM",
			DeviceMemoryUnit:        16384,
			AcceleratorResourceName: "GPU",
			MachineCount:            5,
			CpuCoresLimit:           160,
		},
	}
	err := suite.manager.db.Model(&api.PhysicalMachine{}).CreateInBatches(physicalMachines, 100).Error
	suite.Nil(err)
}

func (suite *QuotaManagerSuite) TestPhysicalMachineModel() {
	suite.preparePhysicalMachineData()
	// 场景一，查询所有的物理资源
	result, err := suite.manager.ListPhysicalMachineModel(context.Background(), &pb.ListPhysicalMachineModelRequest{
		MachineModel: "",
	})
	suite.Nil(err)
	suite.Equal(2, len(result.Items))
	suite.T().Logf("%+v", result.Items)
}
