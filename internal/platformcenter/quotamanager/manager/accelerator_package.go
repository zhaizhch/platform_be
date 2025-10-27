// Package manager main logic code of quota manager
package manager

import (
	"context"
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/dbmodel"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/quotamanager"

	"go.uber.org/zap"
)

// ListAcceleratorPackage lists accelerator packages based on the request parameters.
func (qm *QuotaManager) ListAcceleratorPackage(
	ctx context.Context,
	request *pb.ListAcceleratorPackageRequest,
) (reply *pb.ListAcceleratorPackageResponse, err error) {
	_ = ctx
	// query quota packages based on the request parameters
	acceleratorPackageList, err := qm.accessor.ListQuotaPackages(qm.db, &dbmodel.QuotaPackageQueryParam{
		PackageModel: request.GetPackageModel(),
		MachineModel: request.GetMachineModel(),
		Paging:       types.NewPagingFromRequest(request.GetPaging()),
	})
	if err != nil {
		zap.S().Errorf("list accelerator package failed,err:%v", err)
		return nil, fmt.Errorf("list accelerator package failed")
	}
	// query physical_machine
	physicalMachineList, err := qm.accessor.ListPhysicalMachines(qm.db, "", types.Paging{
		Page:     -1,
		PageSize: -1,
	})
	if err != nil {
		zap.S().Errorf("list physical machine failed,err:%v", err)
		return nil, fmt.Errorf("list physical machine failed")
	}
	physicalMachineMap := make(map[string]*api.PhysicalMachine, len(physicalMachineList))
	for _, pm := range physicalMachineList {
		physicalMachineMap[pm.MachineModel] = pm
	}
	// convert quota package to pb.AcceleratorPackage
	reply = &pb.ListAcceleratorPackageResponse{
		Items: make([]*pb.AcceleratorPackage, 0, len(acceleratorPackageList)),
	}
	for _, ap := range acceleratorPackageList {
		pm, ok := physicalMachineMap[ap.MachineModel]
		if !ok {
			zap.S().Errorf("physical machine not found for machine model:%s", ap.MachineModel)
		}
		reply.Items = append(reply.Items, &pb.AcceleratorPackage{
			PackageModel:        ap.PackageModel,
			MaxAcceleratorCount: pm.AcceleratorCount,
			ResourceSpec: &pbcommon.ComputingResourceSpec{
				MachineModel:     ap.MachineModel,
				AcceleratorCount: ap.AcceleratorCount,
				CpuCores:         ap.CpuCores,
				HostMemMib:       ap.HostMemMib,
			},
		})
	}
	return reply, nil
}
