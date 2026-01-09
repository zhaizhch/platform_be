package manager

import (
	"context"
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/quotamanager"

	"go.uber.org/zap"
)

// ListPhysicalMachineModel list physical machine model
func (qm *QuotaManager) ListPhysicalMachineModel(
	ctx context.Context,
	request *pb.ListPhysicalMachineModelRequest,
) (reply *pb.ListPhysicalMachineModelResponse, err error) {
	_ = ctx
	paging := types.NewPagingFromRequest(request.GetPaging())
	physicalMachineList, err := qm.accessor.ListPhysicalMachines(qm.db, request.GetMachineModel(), paging)
	if err != nil {
		zap.S().Errorf("list physical machine model failed, err: %v", err)
		return nil, fmt.Errorf("list physical machine model failed")
	}
	reply = &pb.ListPhysicalMachineModelResponse{
		Items: make([]*pb.PhysicalMachineModel, 0, len(physicalMachineList)),
	}
	for _, pm := range physicalMachineList {
		reply.Items = append(reply.Items, &pb.PhysicalMachineModel{
			Id: pm.ID.String(),
			ResourceDetail: &pbcommon.ComputingResourceDetail{
				ResourceSpec: &pbcommon.ComputingResourceSpec{
					MachineModel:     pm.MachineModel,
					AcceleratorCount: pm.AcceleratorCount,
					CpuCores:         pm.CpuCores,
					HostMemMib:       pm.HostMemMiB,
				},
				DeviceMemGib:            pm.DeviceMemGiB,
				AcceleratorResourceName: pm.AcceleratorResourceName,
				DeviceMemResourceName:   pm.DeviceMemoryName,
				DeviceMemUnitMib:        pm.DeviceMemoryUnit,
				Vendor:                  pm.Vendor,
				RdmaSharedCount:         pm.RDMASharedCount,
				Arch:                    pm.Arch,
			},
			AcceleratorModel: pm.AcceleratorModel,
			MachineCount:     pm.MachineCount,
			CpuCoresLimit:    pm.CpuCoresLimit,
			HostMemMibLimit:  pm.HostMemMiB,
		})
	}
	return reply, nil
}
