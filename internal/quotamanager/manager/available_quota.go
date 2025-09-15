package manager

import (
	"context"

	commonapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbcenter "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/quotamanager"
)

// GetAvailableQuota get available quota for create entity
func (m *InternalQuotaManager) GetAvailableQuota(ctx context.Context,
	request *pbcenter.GetQuotaRequest,
) (*pbcenter.AvailableQuotaResponse, error) {
	logger := trace.GetLogger(ctx)
	logger.Infof("GetAvailableQuota called with request: %v", request)
	reply := &pbcenter.AvailableQuotaResponse{
		ComputingQuotaMap: make(map[string]*pbcenter.AvailableComputingQuota),
	}
	// 1. get available computing quota by cache
	entityID := types.MustParseUUIDContainEmptyStr(request.EntityId)
	if request.EntityType == string(commonapi.Platform) {
		entityID = types.MustParseUUID(commonapi.PlatformEntityID)
	}
	computingNode := m.computingQuotaCache.GetQuotaRootNode().FindNodeByID(entityID)
	if computingNode == nil {
		logger.Panicf("not find related computing quota node: %v(%v)", request.EntityType, request.EntityId)
	}
	availableQuota := computingNode.GetQuota().DeepCopy()
	for _, child := range computingNode.GetChildren() {
		availableQuota.Sub(child.GetQuota())
	}
	reply.ComputingQuotaMap = availableQuota.ToPbAvailableQuota()
	// 2. get computing quota package by cache
	for machineModel, availableComputingQuota := range reply.ComputingQuotaMap {
		quotaPackage, err := m.computingQuotaCache.GetQuotaPackageByMachineModel(machineModel)
		if err != nil {
			logger.Errorf("get quota package by machine model error: %v", err)
			return nil, errors.NewRPCErrorf(codes.QueryQuotaErr, "get quota package by machine model error: %v",
				err)

		}
		availableComputingQuota.AcceleratorPackage = &pbcommon.ComputingResourceSpec{
			MachineModel:     machineModel,
			AcceleratorCount: quotaPackage.AcceleratorCount,
			CpuCores:         quotaPackage.CPUCores,
			HostMemMib:       quotaPackage.HostMemMib,
		}
	}
	// 3. get available storage quota by cache
	storageNode := m.storageQuotaCache.GetCapabilityRootNode().FindNodeByID(request.GetEntityId())
	if storageNode == nil {
		logger.Panicf("not find related storage quota node: %v(%v)", request.EntityType, request.EntityId)
	}
	storageAvailableQuota := *(storageNode.GetQuota())
	for _, child := range storageNode.GetChildren() {
		storageAvailableQuota.AssetStorageQuota -= child.GetQuota().AssetStorageQuota
		storageAvailableQuota.DevelopmentStorageQuota -= child.GetQuota().DevelopmentStorageQuota
	}
	// 共享存储配额不能超过总配额
	reply.StorageQuota = &pbcommon.StorageQuota{
		DevelopmentQuota: &pbcommon.StorageQuotaMeta{
			TotalQuota: storageAvailableQuota.DevelopmentStorageQuota,
		},
		AssetQuota: &pbcommon.StorageQuotaMeta{
			TotalQuota: storageAvailableQuota.AssetStorageQuota,
		},
	}
	logger.Infof("GetAvailableQuota reply: %v", reply)
	return reply, nil
}
