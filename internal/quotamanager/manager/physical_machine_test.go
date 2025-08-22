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

func (suite *QuotaManagerSuite) TestPhysicalMachine() {
	suite.preparePhysicalMachineData()
	// 场景一，查询指定机型的物理资源
	result, err := suite.externalManager.ListPhysicalMachineModel(context.Background(), &pb.ListPhysicalMachineModelRequest{
		MachineModel: "A100-1",
	})
	suite.Nil(err)
	suite.Equal(1, len(result.Items))
	suite.Equal("A100-1", result.Items[0].ResourceDetail.ResourceSpec.MachineModel)
	// 场景二，更新物理资源的机器数量
	err = suite.manager.UpdatePhysicalMachine(context.Background(), &pb.UpdatePhysicalMachineModelRequest{
		PhysicalMachineModelList: []*pb.UpdatePhysicalMachineDetail{
			&pb.UpdatePhysicalMachineDetail{
				MachineModel: "A100-1",
				MachineCount: 20,
			},
		},
	})
	suite.Nil(err)
	result, err = suite.externalManager.ListPhysicalMachineModel(context.Background(), &pb.ListPhysicalMachineModelRequest{
		MachineModel: "A100-1",
	})
	suite.Nil(err)
	suite.Equal(1, len(result.Items))
	suite.Equal(int32(20), result.Items[0].MachineCount)
	// 场景三，更新不存在的物理资源
	err = suite.manager.UpdatePhysicalMachine(context.Background(), &pb.UpdatePhysicalMachineModelRequest{
		PhysicalMachineModelList: []*pb.UpdatePhysicalMachineDetail{
			&pb.UpdatePhysicalMachineDetail{
				MachineModel: "A100-2",
			},
		},
	})
	suite.NotNil(err)
	suite.Contains(err.Error(), "not exists")

}
