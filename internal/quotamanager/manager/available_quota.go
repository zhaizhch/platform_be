// Package manager Description: quota manager service implementation
package manager

import (
	"context"

	commonapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/api"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbcenter "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/quotamanager"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/quotamanager"
)

// GetAvailableQuota get available quota for create entity
func (m *InternalQuotaManager) GetAvailableQuota(ctx context.Context,
	request *pbcenter.GetQuotaRequest,
) (*pbcenter.QuotaResponse, error) {
	logger := trace.GetLogger(ctx)
	logger.Infof("GetAvailableQuota called with request: %v", request)
	reply := &pbcenter.QuotaResponse{
		ComputingQuotaMap: make(map[string]*pbcenter.ComputingQuota),
	}
	// 1. get available computing quota by cache
	entityID := types.MustParseUUIDContainEmptyStr(request.EntityId)
	if request.EntityType == types.PlatformLevel {
		entityID = commonapi.GetPlatformID()
	}
	computingNode := m.computingQuotaCache.GetQuotaRootNode().FindNodeByID(entityID)
	if computingNode == nil {
		logger.Errorf("not find related computing quota node: %v(%v)", request.EntityType, request.EntityId)
		return nil, errors.NewRPCErrorf(codes.InvalidArguments,
			"not find related computing quota node: %v(%v)", request.EntityType, request.EntityId)
	}
	computingNode.Lock()
	defer computingNode.Unlock()
	availableQuota := computingNode.GetQuota().DeepCopy()
	for _, child := range computingNode.GetChildren() {
		availableQuota.Sub(child.GetQuota())
	}
	reply.ComputingQuotaMap = availableQuota.ToPbComputingQuota()
	// 2. get computing quota package by cache
	for machineModel, availableComputingQuota := range reply.ComputingQuotaMap {
		quotaPackage, err := m.computingQuotaCache.GetQuotaPackageByMachineModel(machineModel)
		if err != nil {
			logger.Errorf("get quota package by machine model error: %v", err)
			return nil, errors.NewRPCErrorf(codes.InvalidArguments, "get quota package by machine model error: %v",
				err)

		}
		availableComputingQuota.AcceleratorPackage = &pbcommon.ComputingResourceSpec{
			MachineModel:     machineModel,
			AcceleratorCount: quotaPackage.AcceleratorCount,
			CpuCores:         quotaPackage.CpuCores,
			HostMemMib:       quotaPackage.HostMemMiB,
		}
	}
	// 3. get available storage quota by cache
	storageNode := m.storageQuotaCache.GetCapabilityRootNode().FindNodeByID(entityID.String())
	if storageNode == nil {
		logger.Panicf("not find related storage quota node: %v(%v)", request.EntityType, entityID.String())
	}
	storageNode.Lock()
	defer storageNode.Unlock()
	// 可用配额 等于 总配额 减去 已分配配额
	storageAvailableQuota := *(storageNode.GetQuota())
	for _, child := range storageNode.GetChildren() {
		storageAvailableQuota.AssetStorageQuotaGiB -= child.GetQuota().AssetStorageQuotaGiB
		storageAvailableQuota.DevelopmentStorageQuotaGiB -= child.GetQuota().DevelopmentStorageQuotaGiB
	}
	// 共享存储配额不能超过总配额
	reply.StorageQuota = &pbcommon.StorageQuota{
		DevelopmentQuota: &pbcommon.StorageQuotaMeta{
			TotalQuota: storageAvailableQuota.DevelopmentStorageQuotaGiB,
		},
		AssetQuota: &pbcommon.StorageQuotaMeta{
			TotalQuota: storageAvailableQuota.AssetStorageQuotaGiB,
		},
	}
	logger.Infof("GetAvailableQuota reply: %v", reply)
	return reply, nil
}

// ListComputingQuota list quota for given entity ids
func (m *InternalQuotaManager) ListComputingQuota(ctx context.Context,
	request *pb.ListComputingQuotaRequest,
) (*pb.ListComputingQuotaResponse, error) {
	logger := trace.GetLogger(ctx)
	logger.Infof("ListComputingQuota called with request: %v", request)
	reply := &pb.ListComputingQuotaResponse{
		EntityQuotaMap: make(map[string]*pbcenter.QuotaDetail),
	}
	// 1. list quota by entity id
	for _, entityID := range request.EntityIds {
		quotaDetail := m.listQuotaByEntityID(ctx, entityID)
		reply.EntityQuotaMap[entityID] = quotaDetail
	}
	return reply, nil
}

// listQuotaByEntityID lists quota by entity id
func (m *InternalQuotaManager) listQuotaByEntityID(ctx context.Context, entityID string) *pbcenter.QuotaDetail {
	var quota, available, used api.PriorityComputingQuotaMap
	logger := trace.GetLogger(ctx)
	// 1. get computing quota by cache
	computingQuotaNode := m.computingQuotaCache.GetQuotaRootNode().FindNodeByID(types.MustParseUUID(entityID))
	if computingQuotaNode == nil {
		logger.Panicf("not find related computing quota node: %v", entityID)
	}
	computingQuotaNode.Lock()
	defer computingQuotaNode.Unlock()
	quota = computingQuotaNode.GetQuota()
	// 2. get used computing quota by cache
	if computingQuotaNode.GetEntityIntType() == types.StringToOwnerTypeMap[types.QueueLevel] {
		queueQuotaID, err := m.computingQuotaCache.GetQuotaIDByEntityID(entityID)
		if err != nil {
			logger.Panicf("get computing quota by entity id error: %v", err)
		}
		used = m.computingQuotaCache.GetUsedQuota()[types.MustParseUUID(queueQuotaID)]
	} else {
		used = make(api.PriorityComputingQuotaMap)
		for _, child := range computingQuotaNode.GetChildren() {
			used.Add(child.GetQuota())
		}
	}
	// 3. get available computing quota. available 等于 quota 减去 used
	available = quota.DeepCopy()
	if computingQuotaNode.GetEntityIntType() == types.StringToOwnerTypeMap[types.QueueLevel] {
		// 对于队列而言，低优任务可使用的资源为 非保障资源 + 保障资源
		available = available.SumGuaranteedAndNonGuaranteedQuota()
	}
	available.Sub(used)
	reply := &pbcenter.QuotaDetail{
		Quota: &pbcenter.QuotaResponse{
			ComputingQuotaMap: quota.ToPbComputingQuota(),
		},
		Used: &pbcenter.QuotaResponse{
			ComputingQuotaMap: used.ToPbComputingQuota(),
		},
		Available: &pbcenter.QuotaResponse{
			ComputingQuotaMap: available.ToPbComputingQuota(),
		},
	}
	return reply
}
