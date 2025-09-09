package manager

import (
	"context"
	"fmt"

	commonapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/dbmodel"
	"gitlab.bjuci.io/platform-be/internal/quotamanager/cache/node"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/quotamanager"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// UpdateStorageQuota update storage quota
func (m *InternalQuotaManager) UpdateStorageQuota(ctx context.Context, request *pb.UpdateStorageQuotaRequest) error {
	logger := trace.GetLogger(ctx)
	logger.Info("update storage quota", zap.String("entityID", request.EntityId))
	// 1. check total storage quota
	totalQuota := node.StorageQuota{
		AssetStorageQuota:       request.StorageQuota.AssetQuota.TotalQuota,
		DevelopmentStorageQuota: request.StorageQuota.DevelopmentQuota.TotalQuota,
	}
	publicQuota := node.StorageQuota{
		AssetStorageQuota:       request.StorageQuota.AssetQuota.ShareQuota,
		DevelopmentStorageQuota: request.StorageQuota.DevelopmentQuota.ShareQuota,
	}
	if err := m.checkStorageQuota(totalQuota, publicQuota, request.EntityId); err != nil {
		return err
	}
	// 2. check public storage quota
	publicEntityID := node.GetPublicStorageID(request.EntityId)
	if err := m.checkStorageQuota(publicQuota, node.StorageQuota{}, publicEntityID); err != nil {
		return err
	}
	// 3. update db and cache
	currentNode := m.storageQuotaCache.GetCapabilityRootNode().FindNodeByID(request.EntityId)
	if currentNode == nil {
		zap.S().Error("storage quota node not found", zap.String("entityID", request.EntityId))
		return fmt.Errorf("storage quota node %s not found", request.EntityId)
	}
	if err := m.updateStorageQuota(request, currentNode); err != nil {
		return err
	}
	return nil
}

// checkStorageQuota checks if the new quota is valid
// 1. newQuota should be >= sum of children's quota
// 2. newQuota should be <= parent's available quota + current node's quota
// 3. for public or user's node, newQuota should be >= used quota
func (m *InternalQuotaManager) checkStorageQuota(newQuota, publicQuota node.StorageQuota, entityID string) error {
	// 1. get current node and lock it and its relatives
	capabilityNode := m.storageQuotaCache.GetCapabilityRootNode().FindNodeByID(entityID)
	if capabilityNode == nil {
		zap.S().Error("storage quota node not found", zap.String("entityID", entityID))
		return fmt.Errorf("storage quota node %s not found", entityID)
	}
	capabilityNode.LockNodeAndRelatives()
	defer capabilityNode.UnlockNodeAndRelatives()
	// 2. check parent and children quota
	if err := m.checkParentStorageQuota(capabilityNode, newQuota, entityID); err != nil {
		return err
	}
	// 3. check children quota
	if err := m.checkChildStorageQuota(capabilityNode, newQuota, publicQuota, entityID); err != nil {
		return err
	}
	return nil
}

// checkParentStorageQuota checks if the new quota is valid against its parent's available quota
func (m *InternalQuotaManager) checkParentStorageQuota(
	currentNode *node.TreeNode[*node.StorageQuota, string],
	newQuota node.StorageQuota,
	entityID string,
) error {
	// platform节点不需要检查父节点配额
	if currentNode.GetEntityIntType() == commonapi.EntityIntPlatform {
		return nil
	}
	// available = parent's quota - children' quota
	parentNodeID := currentNode.GetParent().GetID()
	parentAvailableQuota, err := m.GetAvailableStorageQuota(parentNodeID)
	if err != nil {
		zap.S().Error("get parent available storage quota failed", zap.String("entityID", entityID),
			zap.Error(err))
		return fmt.Errorf("get parent available storage quota failed, entityID: %s, err: %w", entityID, err)
	}
	// parent's available quota + current currentNode's quota should be >= new quota
	if parentAvailableQuota.AssetStorageQuota+currentNode.GetQuota().AssetStorageQuota < newQuota.AssetStorageQuota {
		zap.S().Error("new asset storage quota exceeds parent's available asset storage quota",
			zap.String("entityID", entityID))
		return fmt.Errorf("new asset storage quota exceeds parent's available asset storage quota, entityID: %s",
			entityID)
	}
	if parentAvailableQuota.DevelopmentStorageQuota+currentNode.GetQuota().DevelopmentStorageQuota <
		newQuota.DevelopmentStorageQuota {
		zap.S().Error("new development storage quota exceeds parent's available development storage quota",
			zap.String("entityID", entityID))
		return fmt.Errorf("new development storage quota exceeds parent's available development storage quota,"+
			" entityID: %s", entityID)
	}
	return nil
}

// GetAvailableStorageQuota gets available storage quota for an entity
func (m *InternalQuotaManager) GetAvailableStorageQuota(entityID string) (node.StorageQuota, error) {
	// available quota = total quota - sum(child quota)
	capabilityNode := m.storageQuotaCache.GetCapabilityRootNode().FindNodeByID(entityID)
	if capabilityNode == nil {
		zap.S().Errorf("get storage quota node failed, entityID: %s", entityID)
		return node.StorageQuota{}, fmt.Errorf("get storage quota node failed, entityID: %s", entityID)
	}
	availableStorageQuota := *capabilityNode.GetQuota()
	// subtract children's quota
	for _, child := range capabilityNode.GetChildren() {
		availableStorageQuota.AssetStorageQuota -= child.GetQuota().AssetStorageQuota
		availableStorageQuota.DevelopmentStorageQuota -= child.GetQuota().DevelopmentStorageQuota
	}
	return availableStorageQuota, nil
}

// checkChildStorageQuota checks if the new quota is valid against its children's quota and used quota
func (m *InternalQuotaManager) checkChildStorageQuota(
	currentNode *node.TreeNode[*node.StorageQuota, string],
	newQuota node.StorageQuota,
	publicQuota node.StorageQuota,
	entityID string,
) error {
	// newQuota should be bigger equal than  sum of children's quota
	for _, childNode := range currentNode.GetChildren() {
		// if child is public node, we should use new publicQuota instead of child's quota
		if node.IsPublicStorageID(childNode.GetID()) {
			newQuota.AssetStorageQuota -= publicQuota.AssetStorageQuota
			newQuota.DevelopmentStorageQuota -= publicQuota.DevelopmentStorageQuota
		} else {
			newQuota.AssetStorageQuota -= childNode.GetQuota().AssetStorageQuota
			newQuota.DevelopmentStorageQuota -= childNode.GetQuota().DevelopmentStorageQuota
		}
		if newQuota.AssetStorageQuota < 0 {
			zap.S().Error("new asset storage quota is less than sum of children's asset storage quota",
				zap.String("entityID", entityID))
			return fmt.Errorf("new asset storage quota is less than sum of children's asset storage quota, "+
				"entityID: %s", entityID)
		}
		if newQuota.DevelopmentStorageQuota < 0 {
			zap.S().Error("new development storage quota is less than sum of children's development storage "+
				"quota", zap.String("entityID", entityID))
			return fmt.Errorf("new development storage quota is less than sum of children's development s"+
				"torage quota, entityID: %s", entityID)
		}
	}
	// for public or user's node, newQuota should be >= used quota
	// only user and public node have used quota, other nodes' used quota is always 0,
	// so we only need to check user and public node
	if node.IsUserStorageID(entityID) || node.IsPublicStorageID(entityID) {
		if m.storageQuotaCache.GetUsedRootNode() == nil {
			return nil
		}
		usedNode := m.storageQuotaCache.GetUsedRootNode().FindNodeByID(entityID)
		// usedNode may be nil, if the user or public node has no used quota
		// in this case, we don't need to check used quota
		if usedNode == nil {
			return nil
		}
		// usedNode only has asset storage used, don't care about development storage used
		if newQuota.AssetStorageQuota < usedNode.GetQuota().AssetStorageUsed {
			zap.S().Error("new asset storage quota is less than used asset storage quota",
				zap.String("entityID", entityID))
			return fmt.Errorf("new asset storage quota is less than used asset storage quota, "+
				"entityID: %s", entityID)
		}
	}
	return nil
}

// updateStorageQuota updates storage quota in db and cache
func (m *InternalQuotaManager) updateStorageQuota(
	request *pb.UpdateStorageQuotaRequest,
	currentNode *node.TreeNode[*node.StorageQuota, string],
) error {
	err := m.db.Transaction(func(tx *gorm.DB) error {
		// update db
		// get storage quota list by entityID
		storageQuotaList, err := m.accessor.ListStorageQuotas(tx, &dbmodel.StorageQuotaQueryParam{
			BaseQueryParams: dbmodel.BaseQueryParams{
				EntityType: commonapi.EntityType(request.EntityType),
				EntityID:   types.MustParseUUIDContainEmptyStr(request.EntityId),
			},
		})
		if err != nil {
			zap.S().Error("list storage quota failed", zap.String("entityID", request.EntityId),
				zap.Error(err))
			return err
		}
		// update storage quota items
		for _, storageQuota := range storageQuotaList {
			switch storageQuota.StorageQuotaType {
			case string(api.StorageQuotaTypeDevelopment):
				storageQuota.StorageQuotaGiB = request.StorageQuota.DevelopmentQuota.TotalQuota
			case string(api.StorageQuotaTypeAsset):
				storageQuota.StorageQuotaGiB = request.StorageQuota.AssetQuota.TotalQuota
			case string(api.StorageQuotaTypeDevelopmentShare):
				storageQuota.StorageQuotaGiB = request.StorageQuota.DevelopmentQuota.ShareQuota
			case string(api.StorageQuotaTypeAssetShare):
				storageQuota.StorageQuotaGiB = request.StorageQuota.AssetQuota.ShareQuota
			}
		}
		err = m.accessor.SaveStorageQuotas(tx, storageQuotaList)
		if err != nil {
			zap.S().Error("save storage quota failed", zap.String("entityID",
				request.EntityId), zap.Error(err))
			return err
		}
		return nil
	})
	if err != nil {
		zap.S().Error("update storage quota failed", zap.String("entityID", request.EntityId),
			zap.Error(err))
		return err
	}
	// update cache
	currentNode.SetQuota(&node.StorageQuota{
		AssetStorageQuota:       request.StorageQuota.AssetQuota.TotalQuota,
		DevelopmentStorageQuota: request.StorageQuota.DevelopmentQuota.TotalQuota,
	})
	childPublicID := node.GetPublicStorageID(request.EntityId)
	childPublicNode := currentNode.FindNodeByID(childPublicID)
	// update public node quota
	childPublicNode.SetQuota(&node.StorageQuota{
		AssetStorageQuota:       request.StorageQuota.AssetQuota.ShareQuota,
		DevelopmentStorageQuota: request.StorageQuota.DevelopmentQuota.ShareQuota,
	})
	return nil
}
