// Package manager logic code for computing quota
package manager

import (
	"context"
	"fmt"

	api2 "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/dbmodel"
	"gitlab.bjuci.io/platform-be/internal/quotamanager/cache/node"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbcenter "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/quotamanager"

	"gorm.io/gorm"
)

// UpdateComputingQuota update computing quota
func (m *InternalQuotaManager) UpdateComputingQuota(
	ctx context.Context,
	req *pbcenter.UpdateComputingQuotaRequest,
) error {
	logger := trace.GetLogger(ctx)
	logger.Infof("start update computing quota: entityType=%s, entityID=%s", req.EntityType, req.EntityId)
	// 0. prepare related quota data
	var entityID types.UUID
	if req.EntityType == api2.Platform {
		entityID = api2.GetPlatformID()
	} else {
		entityID = types.MustParseUUID(req.EntityId)
	}
	entityQuota := &pbcenter.EntityQuota{
		QuotaInfo: &pbcommon.QuotaInfo{
			ComputingQuotaItemList: req.ComputingQuotaItems,
		},
	}
	newQuota := api.PbEntityQuotaToPriorityComputingQuotaMap(entityQuota)
	quotaNode := m.computingQuotaCache.GetQuotaRootNode().FindNodeByID(entityID)
	if quotaNode == nil {
		logger.Panicf("cannot find quota node in cache: entityID=%s", entityID.String())
	}
	// lock node and its parents and children
	quotaNode.LockNodeAndRelatives()
	defer quotaNode.UnlockNodeAndRelatives()
	originalQuota, parentAvailableQuota, childUsedQuota := m.getUpdateRelatedQuotaInfo(quotaNode)
	logger.Infof("get update related computing quota completedly: originalQuota=%v, parentAvailableQuota=%v,"+
		" childUsedQuota=%v", originalQuota, parentAvailableQuota, childUsedQuota)
	// 1. check if exceed parent's available quota. parent's available quota + original quota >= new quota
	if err := m.checkParentQuota(newQuota, originalQuota, parentAvailableQuota, req.EntityType); err != nil {
		logger.Errorf("check parent qota error: %v", err)
		return errors.NewRPCError(codes.QuotaCheckErr, err.Error())
	}
	// 2.check if children's used quota exceed the new quota. children's used quota <= new quota
	if err := m.checkChildrenUsedQuota(newQuota, childUsedQuota, req.EntityType); err != nil {
		logger.Errorf("check children used qota error: %v", err)
		return errors.NewRPCError(codes.QuotaCheckErr, err.Error())
	}
	logger.Infof("check related computing quota completedly")
	// 3. update quota
	if err := m.updateComputingQuota(ctx, quotaNode, newQuota, entityQuota); err != nil {
		logger.Errorf("update computing quota error: %v", err)
		return errors.NewRPCError(codes.QuotaUpdateErr, err.Error())
	}
	logger.Infof("update computing quota completedly")
	return nil
}

func (m *InternalQuotaManager) getUpdateRelatedQuotaInfo(
	node *node.TreeNode[api.PriorityComputingQuotaMap, types.UUID],
) (originalQuota, parentAvailableQuota, childUsedQuota api.PriorityComputingQuotaMap) {
	// get original quota
	originalQuota = node.GetQuota()
	// get parent's available quota
	if node.GetEntityIntType() != api2.EntityIntPlatform {
		parentNode := node.GetParent()
		parentQuota := parentNode.GetQuota()
		parentAvailableQuota = parentQuota.DeepCopy()
		for _, quotaNode := range parentNode.GetChildren() {
			parentAvailableQuota.Sub(quotaNode.GetQuota())
		}
	}
	// get children's used quota
	childUsedQuota = make(api.PriorityComputingQuotaMap)
	for _, child := range node.GetChildren() {
		childUsedQuota.Add(child.GetQuota())
	}
	if node.GetEntityIntType() == api2.EntityIntQueue {
		jobUsedQuota, ok := m.computingQuotaCache.GetUsedQuota()[node.GetQuotaID()]
		if ok {
			childUsedQuota.Add(jobUsedQuota)
		}
	}
	return originalQuota, parentAvailableQuota, childUsedQuota
}

func (m *InternalQuotaManager) checkParentQuota(
	newQuota, originalQuota, parentAvailableQuota api.PriorityComputingQuotaMap,
	entityType string,
) error {
	// parent's available quota + original quota >= new quota
	// if entityType is platform, skip this step. platform don't have parent
	if entityType == api2.Platform {
		return nil
	}
	// compare
	parentAvailableQuota.Add(originalQuota)
	if err := parentAvailableQuota.HasEnoughQuota(newQuota); err != nil {
		return fmt.Errorf("exceed parent's available quota: %w", err)
	}
	return nil
}

func (m *InternalQuotaManager) checkChildrenUsedQuota(
	newQuota, childUsedQuota api.PriorityComputingQuotaMap,
	entityType string,
) error {
	// if entityType is queue, need to consider active job's used quota
	if entityType == api2.Queue {
		capabilityQuota := newQuota.SumGuaranteedAndNonGuaranteedQuota()
		jobRealUsedQuota := childUsedQuota.SumGuaranteedAndNonGuaranteedQuota()

		if err := capabilityQuota.HasEnoughQuota(jobRealUsedQuota); err != nil {
			return fmt.Errorf("active job used quota exceed the new quota: %w", err)
		}
		return nil
	}
	// else if entityType is not queue, only need to consider children's used quota
	if err := newQuota.HasEnoughQuota(childUsedQuota); err != nil {
		return fmt.Errorf("children's used quota exceed the new quota: %w", err)
	}
	return nil
}

// updateComputingQuota update computing quota in db and cache
func (m *InternalQuotaManager) updateComputingQuota(
	ctx context.Context,
	node *node.TreeNode[api.PriorityComputingQuotaMap, types.UUID],
	newQuota api.PriorityComputingQuotaMap,
	entityQuota *pbcenter.EntityQuota,
) error {
	logger := trace.GetLogger(ctx)
	toDeleteItemIDs, toUpdateItems := m.getUpdateComputingQuota(node, newQuota)
	volcanoQueue, err := m.resourceClient.GetQueue(ctx, node.GetID().String(), true)
	if err != nil {
		logger.Errorf("get volcano queue error: %v", err)
		return fmt.Errorf("get volcano queue error: %w", err)
	}
	// update volcano queue
	deserved, capability := m.buildResourceSpec(entityQuota)
	if err = m.resourceClient.UpdateQueueResources(ctx, node.GetID().String(), &deserved, &capability); err != nil {
		logger.Errorf("update volcano queue's quota error: %v", err)
		return fmt.Errorf("update volcano queue's quota error: %w", err)
	}
	err = m.db.Transaction(func(tx *gorm.DB) error {
		if deleteErr := m.accessor.DeleteComputeQuotaItems(tx, &dbmodel.QuotaQueryParams{
			IDs: toDeleteItemIDs,
		}); deleteErr != nil {
			return deleteErr
		}
		if updateErr := m.accessor.UpdateComputeQuotaItems(tx, toUpdateItems); updateErr != nil {
			return updateErr
		}
		return nil
	})
	if err != nil {
		// rollback volcano queue
		m.rollbackUpdateQueue(ctx, node.GetID().String(), volcanoQueue)
		return err
	}
	// update quota in cache
	toUpdateItemList := api.ComputingQuotaItemList(toUpdateItems)
	quotaPriorityMap := toUpdateItemList.ToPriorityComputingResourceMap()
	m.computingQuotaCache.GetQuotaRootNode().FindNodeByID(node.GetID()).SetQuota(quotaPriorityMap)
	if node.GetEntityIntType() == api2.EntityIntQueue {
		m.computingQuotaCache.UpdateTotalQuotaOfQueue(node.GetQuotaID(), quotaPriorityMap)
	}
	return nil
}

// getUpdateComputingQuota get the to-be-deleted and to-be-updated computing quota items
// 1. original has but not in new -> delete
// 2. new has -> update (create is one of the case)
func (m *InternalQuotaManager) getUpdateComputingQuota(
	node *node.TreeNode[api.PriorityComputingQuotaMap, types.UUID],
	newQuota api.PriorityComputingQuotaMap,
) (toDeleteItemIDs []types.UUID, toUpdateItems []*api.QuotaComputingItem) {
	// original has but not in new -> delete
	toDeleteItemIDs = make([]types.UUID, 0)
	// new has -> update (create is one of the case)
	toUpdateItems = make([]*api.QuotaComputingItem, 0)
	for priority, originalQuota := range node.GetQuota() {
		newQuotaAtPriority, ok := newQuota[priority]
		if !ok {
			// machineModels' of the priority don't have, all originalQuota need to be deleted
			for _, item := range originalQuota {
				toDeleteItemIDs = append(toDeleteItemIDs, item.QuotaComputingItem.ID)
			}
			continue
		}
		for machineModel, originalDetail := range originalQuota {
			newDetail, ok := newQuotaAtPriority[machineModel]
			if !ok {
				// originalDetail need to be deleted
				toDeleteItemIDs = append(toDeleteItemIDs, originalDetail.QuotaComputingItem.ID)
				continue
			}
			// exist in both, update
			originalDetail.AcceleratorCount = newDetail.AcceleratorCount
			originalDetail.CpuCores = newDetail.CpuCores
			originalDetail.HostMemMiB = newDetail.HostMemMiB
			toUpdateItems = append(toUpdateItems, &originalDetail.QuotaComputingItem)
		}
	}
	// in new but not in original -> create
	for priority, newQuotaAtPriority := range newQuota {
		originalQuotaAtPriority, ok := node.GetQuota()[priority]
		if !ok {
			// all newQuotaAtPriority need to be created
			for _, item := range newQuotaAtPriority {
				toCreateItem := item.QuotaComputingItem
				toCreateItem.QuotaID = node.GetQuotaID()
				toUpdateItems = append(toUpdateItems, &toCreateItem)
			}
			continue
		}
		for machineModel, newDetail := range newQuotaAtPriority {
			_, ok = originalQuotaAtPriority[machineModel]
			if !ok {
				// newDetail need to be created
				toCreateItem := newDetail.QuotaComputingItem
				toCreateItem.QuotaID = node.GetQuotaID()
				toUpdateItems = append(toUpdateItems, &toCreateItem)
			}
		}
	}
	return toDeleteItemIDs, toUpdateItems
}
