package manager

import (
	"context"

	api2 "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/api"
	"gitlab.bjuci.io/platform-be/internal/quotamanager/cache/node"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbcenter "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/quotamanager"
)

// ListQuotaTree 列出配额树.
// 1. 如果参数为空，返回整个配额树；
// 2. 如果参数不为空，返回指定节点和他的所有儿子节点。
func (m *InternalQuotaManager) ListQuotaTree(ctx context.Context,
	request *pbcenter.GetQuotaRequest,
) (*pbcenter.ListQuotaResponse, error) {
	var response *pbcenter.ListQuotaResponse
	if request.EntityId == "" && request.EntityType == "" {
		// 返回整棵树
		rootNode := m.computingQuotaCache.GetQuotaRootNode()
		entityType := api2.EntityIntProject
		response = m.buildQuotaTreeResponse(ctx, rootNode, nil, entityType)
	} else {
		computingNode := m.computingQuotaCache.GetQuotaRootNode().
			FindNodeByID(types.MustParseUUIDContainEmptyStr(request.EntityId))
		entityIntType := api2.EntityStringToIntMap[api2.EntityType(request.EntityType)] + 1
		response = m.buildQuotaTreeResponse(ctx, computingNode, nil, entityIntType)
	}
	return response, nil
}

func (m *InternalQuotaManager) buildQuotaTreeResponse(ctx context.Context,
	computingQuotaNode *node.TreeNode[api.PriorityComputingQuotaMap, types.UUID],
	wholeResponse *pbcenter.ListQuotaResponse,
	entityType api2.EntityIntType,
) *pbcenter.ListQuotaResponse {
	logger := trace.GetLogger(ctx)
	if computingQuotaNode == nil {
		logger.Panicf("quota node is nil")
	}
	computingQuotaNode.Lock()
	defer computingQuotaNode.Unlock()
	// 如果节点的实体类型大于请求的实体类型，则不返回该节点
	if computingQuotaNode.GetEntityIntType() > entityType {
		return nil
	}
	// 1. 获取实体的基本信息和计算配额信息
	// TODO:zhaizhicheng 从PM处获取entityname和entitystatus
	var entityName, entityStatus string
	response := &pbcenter.ListQuotaResponse{
		EntityName:   entityName,
		EntityStatus: entityStatus,
		EntityType:   string(api2.EntityIntToStringMap[computingQuotaNode.GetEntityIntType()]),
		Quota: &pbcenter.QuotaResponse{
			ComputingQuotaMap: computingQuotaNode.GetQuota().ToPbComputingQuota(),
		},
	}
	// 2. 获取机型套餐
	for machineModel, availableComputingQuota := range response.Quota.ComputingQuotaMap {
		quotaPackage, err := m.computingQuotaCache.GetQuotaPackageByMachineModel(machineModel)
		if err != nil {
			logger.Panicf("get computing quota package cache failed: %v", err)
		}
		availableComputingQuota.AcceleratorPackage = &pbcommon.ComputingResourceSpec{
			MachineModel:     machineModel,
			AcceleratorCount: quotaPackage.AcceleratorCount,
			CpuCores:         quotaPackage.CPUCores,
			HostMemMib:       quotaPackage.HostMemMib,
		}
	}
	// 3. 获取存储配额
	storageQuotaNode := m.storageQuotaCache.GetCapabilityRootNode().FindNodeByID(computingQuotaNode.GetID().String())
	if storageQuotaNode == nil {
		logger.Panicf("cannot find related storage quota node: entityID=%s",
			computingQuotaNode.GetID().String())
	}
	storageQuotaNode.Lock()
	defer storageQuotaNode.Unlock()
	storagePublicQuotaNode := storageQuotaNode.FindNodeByID(
		node.GetPublicStorageID(computingQuotaNode.GetID().String()))
	if storagePublicQuotaNode == nil {
		logger.Panicf("cannot find related public storage quota node: entityID=%s",
			computingQuotaNode.GetID().String())
	}
	storagePublicQuotaNode.Lock()
	defer storagePublicQuotaNode.Unlock()
	response.Quota.StorageQuota = &pbcommon.StorageQuota{
		DevelopmentQuota: &pbcommon.StorageQuotaMeta{
			TotalQuota: storageQuotaNode.GetQuota().DevelopmentStorageQuota,
			ShareQuota: storagePublicQuotaNode.GetQuota().DevelopmentStorageQuota,
		},
		AssetQuota: &pbcommon.StorageQuotaMeta{
			TotalQuota: storageQuotaNode.GetQuota().AssetStorageQuota,
			ShareQuota: storagePublicQuotaNode.GetQuota().AssetStorageQuota,
		},
	}

	if wholeResponse == nil {
		wholeResponse = response
	} else {
		wholeResponse.Children = append(wholeResponse.Children, response)
	}
	// 递归获取所有子节点
	for _, child := range computingQuotaNode.GetChildren() {
		m.buildQuotaTreeResponse(ctx, child, response, entityType)
	}
	logger.Infof("build quota tree response: %v", wholeResponse)
	return wholeResponse
}
