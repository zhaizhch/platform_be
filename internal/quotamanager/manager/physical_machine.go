package manager

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/api"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/quotamanager"

	"go.uber.org/zap"
)

// UpdatePhysicalMachine update physical machine's machine_count by machine_model
func (m *InternalQuotaManager) UpdatePhysicalMachine(
	ctx context.Context,
	request *pb.UpdatePhysicalMachineModelRequest,
) error {
	_ = ctx
	// 获取数据库中的原始数据并转换成map
	physicalMachines, err := m.accessor.ListPhysicalMachines(m.db, "", types.Paging{})
	if err != nil {
		zap.S().Errorf("list physical machine model failed, err: %v", err)
		return errors.NewRPCErrorf(codes.PhysicalMachineQueryErr, "list physical machine model failed")
	}
	physicalMachineMap := make(map[string]*api.PhysicalMachine)
	for _, pm := range physicalMachines {
		physicalMachineMap[pm.MachineModel] = pm
	}
	// 遍历请求中的数据，更新对应的机器数量
	// 如果请求中的机器型号在数据库中不存在，则返回错误
	updateMachineModes := make([]*api.PhysicalMachine, 0)
	for _, physicalMachine := range request.GetPhysicalMachineModelList() {
		target, exists := physicalMachineMap[physicalMachine.MachineModel]
		if !exists {
			zap.S().Errorf("physical machine model %s not exists", physicalMachine.MachineModel)
			return errors.NewRPCErrorf(codes.PhysicalMachineQueryErr, "physical machine model %s not exists",
				physicalMachine.MachineModel)
		}
		target.MachineCount = physicalMachine.MachineCount
		updateMachineModes = append(updateMachineModes, target)
	}
	// 批量更新
	err = m.accessor.UpdatePhysicalMachines(m.db, updateMachineModes)
	if err != nil {
		return errors.NewRPCErrorf(codes.PhysicalMachineUpdateErr, "update physical machine model failed")
	}
	return nil
}
