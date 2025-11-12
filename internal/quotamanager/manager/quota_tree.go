package manager

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	authinternalapi "gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/internalapi"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/internalapi"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/api"
	"gitlab.bjuci.io/platform-be/internal/quotamanager/cache/node"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbcenter "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/quotamanager"

	"go.uber.org/zap"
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
		entityType := types.OwnerTypeProject
		response = m.buildQuotaTreeResponse(ctx, rootNode, nil, entityType)
	} else {
		computingNode := m.computingQuotaCache.GetQuotaRootNode().
			FindNodeByID(types.MustParseUUIDContainEmptyStr(request.EntityId))
		entityIntType := types.StringToOwnerTypeMap[request.EntityType] - 1
		response = m.buildQuotaTreeResponse(ctx, computingNode, nil, entityIntType)
	}
	if request.IncludeDeleting {
		response = m.supplementOrphanStorageQuota(response)
	}
	m.updateQuotaTreeEntityInfo(response)
	scope, err := internalapi.NewAdminScopeInfo(m.db, request.Header.User.Id)
	if err != nil {
		zap.S().Errorf("get admin scope info failed: %v", err)
		return nil, err
	}
	response = m.filterQuotaTreeByScope(response, request.Header.User.Id, scope)
	return response, nil
}

func (m *InternalQuotaManager) filterQuotaTreeByScope(response *pbcenter.ListQuotaResponse,
	userID int64,
	scope internalapi.AdminScope,
) *pbcenter.ListQuotaResponse {
	switch response.EntityType {
	case types.PlatformLevel:
		if authinternalapi.IsGlobalAdmin(m.db, userID) {
			return response
		} else if len(scope.OrganizationIDs()) == 0 && len(scope.ProjectIDs()) == 0 {
			return nil
		}
		var filteredChildren []*pbcenter.ListQuotaResponse
		for _, child := range response.Children {
			if filtered := m.filterQuotaTreeByScope(child, userID, scope); filtered != nil {
				filteredChildren = append(filteredChildren, filtered)
			}
		}
		response.Children = filteredChildren
		response.Quota = nil

	case types.OrganizationLevel:
		if scope.HasOrganization(types.MustParseUUID(response.EntityId)) {
			return response
		} else if len(scope.ProjectsForOrg(types.MustParseUUID(response.EntityId))) == 0 {
			return nil
		}
		var filteredChildren []*pbcenter.ListQuotaResponse
		for _, child := range response.Children {
			if filtered := m.filterQuotaTreeByScope(child, userID, scope); filtered != nil {
				filteredChildren = append(filteredChildren, filtered)
			}
		}
		response.Children = filteredChildren
		response.Quota = nil

	case types.ProjectLevel:
		if !scope.HasProject(types.MustParseUUID(response.EntityId)) {
			return nil
		}
		return response
	}
	return response
}

func (m *InternalQuotaManager) buildQuotaTreeResponse(ctx context.Context,
	computingQuotaNode *node.TreeNode[api.PriorityComputingQuotaMap, types.UUID],
	wholeResponse *pbcenter.ListQuotaResponse,
	entityType types.OwnerType,
) *pbcenter.ListQuotaResponse {
	logger := trace.GetLogger(ctx)
	if computingQuotaNode == nil {
		logger.Panicf("quota node is nil")
	}
	computingQuotaNode.Lock()
	defer computingQuotaNode.Unlock()
	// 如果节点的实体类型小于请求的实体类型，则不返回该节点
	if computingQuotaNode.GetEntityIntType() < entityType ||
		computingQuotaNode.GetEntityIntType() == types.OwnerTypeQueue {
		return nil
	}
	// 1. 获取实体的基本信息和计算配额信息
	response := &pbcenter.ListQuotaResponse{
		EntityType: types.OwnerTypeStringMap[computingQuotaNode.GetEntityIntType()],
		EntityId:   computingQuotaNode.GetID().String(),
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
			CpuCores:         quotaPackage.CpuCores,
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
			TotalQuota: storageQuotaNode.GetQuota().DevelopmentStorageQuotaGiB,
			ShareQuota: storagePublicQuotaNode.GetQuota().DevelopmentStorageQuotaGiB,
		},
		AssetQuota: &pbcommon.StorageQuotaMeta{
			TotalQuota: storageQuotaNode.GetQuota().AssetStorageQuotaGiB,
			ShareQuota: storagePublicQuotaNode.GetQuota().AssetStorageQuotaGiB,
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

func (m *InternalQuotaManager) supplementOrphanStorageQuota(wholeResponse *pbcenter.ListQuotaResponse,
) *pbcenter.ListQuotaResponse {
	if wholeResponse == nil || wholeResponse.EntityType == types.OwnerTypeStringMap[types.OwnerTypeProject] {
		return wholeResponse
	}
	// 1. 获取存储配额
	storageQuotaNode := m.storageQuotaCache.GetCapabilityRootNode().FindNodeByID(
		types.MustParseUUIDContainEmptyStr(wholeResponse.EntityId).String())
	if storageQuotaNode == nil {
		zap.S().Errorf("cannot find related storage quota node: entityID=%s",
			wholeResponse.EntityId)
		return wholeResponse
	}
	for _, child := range storageQuotaNode.GetChildren() {
		if node.IsPublicStorageID(child.GetID()) {
			continue
		}
		var exist bool
		for _, responseChild := range wholeResponse.Children {
			if child.GetID() == responseChild.EntityId {
				exist = true
				break
			}
		}
		if exist {
			continue
		}
		child.Lock()
		storagePublicQuotaNode := child.FindNodeByID(
			node.GetPublicStorageID(child.GetID()))
		if storagePublicQuotaNode == nil {
			zap.S().Panicf("cannot find related public storage quota node: entityID=%s",
				child.GetID())
		}
		storagePublicQuotaNode.Lock()
		wholeResponse.Children = append(wholeResponse.Children, &pbcenter.ListQuotaResponse{
			EntityId:   child.GetID(),
			EntityType: types.OwnerTypeStringMap[child.GetEntityIntType()],
			Quota: &pbcenter.QuotaResponse{
				StorageQuota: &pbcommon.StorageQuota{
					DevelopmentQuota: &pbcommon.StorageQuotaMeta{
						TotalQuota: child.GetQuota().DevelopmentStorageQuotaGiB,
						ShareQuota: storagePublicQuotaNode.GetQuota().DevelopmentStorageQuotaGiB,
					},
					AssetQuota: &pbcommon.StorageQuotaMeta{
						TotalQuota: child.GetQuota().AssetStorageQuotaGiB,
						ShareQuota: storagePublicQuotaNode.GetQuota().AssetStorageQuotaGiB,
					},
				},
			},
		})
		child.Unlock()
		storagePublicQuotaNode.Unlock()
	}
	for _, childResponse := range wholeResponse.Children {
		m.supplementOrphanStorageQuota(childResponse)
	}
	return wholeResponse
}

func (m *InternalQuotaManager) updateQuotaTreeEntityInfo(quotaTree *pbcenter.ListQuotaResponse) {
	var orgUnits []*internalapi.OrgUnit
	orgUnits = getOrgUnits(quotaTree, orgUnits)
	if len(orgUnits) == 0 {
		return
	}
	orgUnitMap, badIDs, err := internalapi.GetOrgUnitsWithIDs(m.db, orgUnits, false)
	if err != nil || len(badIDs) > 0 {
		zap.S().Errorf("get org units from pm failed: err=%v, badIDs=%v", err, badIDs)
	}
	updateEntityNameAndStatus(quotaTree, orgUnitMap)
}

func getOrgUnits(quotaTree *pbcenter.ListQuotaResponse,
	orgUnits []*internalapi.OrgUnit,
) []*internalapi.OrgUnit {
	if quotaTree == nil {
		return orgUnits
	}
	if quotaTree.EntityType == types.OwnerTypeStringMap[types.OwnerTypeOrganization] ||
		quotaTree.EntityType == types.OwnerTypeStringMap[types.OwnerTypeProject] {
		orgUnits = append(orgUnits, &internalapi.OrgUnit{
			Type: quotaTree.EntityType,
			ID:   types.MustParseUUIDContainEmptyStr(quotaTree.EntityId),
		})
	}
	for _, child := range quotaTree.Children {
		orgUnits = getOrgUnits(child, orgUnits)
	}
	return orgUnits
}

func updateEntityNameAndStatus(quotaTree *pbcenter.ListQuotaResponse,
	orgUnitMap map[string]*internalapi.OrgUnitInTree,
) {
	if quotaTree == nil {
		return
	}
	if orgUnit, exists := orgUnitMap[quotaTree.EntityId]; exists {
		quotaTree.EntityName = orgUnit.Name
		quotaTree.EntityStatus = orgUnit.Status
	} else if quotaTree.EntityType != types.PlatformLevel { // TODO: 平台名称和状态后续从配置表获取
		zap.S().Errorf("cannot find related related entity: entityID=%s, entityType: %s",
			quotaTree.EntityId, quotaTree.EntityType)
	}
	for _, child := range quotaTree.Children {
		updateEntityNameAndStatus(child, orgUnitMap)
	}
}
