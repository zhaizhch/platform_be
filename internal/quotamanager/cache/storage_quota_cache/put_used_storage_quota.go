package storagequotacache

import (
	"fmt"

	commonapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/quotamanager/cache/node"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	"go.uber.org/zap"
)

// PutUsedStorageQuota updates the used storage quota in the cache based on the provided request.
/**
1. 事先知道AI资产明确大小的，直接执行扣减
2. 事先不知道AI资产大小的，大文件上传和数据预处理，先按照用户填入的数据预扣减，待上传完成后执行确认修正。修正行为为强行扣减（允许超额使用）
3. 数据集多批次上传，不知道AI资产的明确大小。先执行预检测（不做扣减），待完成后执行扣减。
*/
func (c *StorageQuotaCache) PutUsedStorageQuota(request *pbcommon.StorageQuotaUsage) error {
	// 0. get basic data from request, including nodeID, capabilityNode and usedNode
	nodeID, capabilityNode, usedNode, err := c.getBasicDataByStorageQuotaUsage(request)
	if err != nil {
		return err
	}
	capabilityNode.Lock()
	defer capabilityNode.Unlock()
	usedNode.Lock()
	defer usedNode.Unlock()
	// 2. check if the request can be satisfied by the capability node's quota
	err = c.checkUsedStorage(request, nodeID, capabilityNode)
	if err != nil {
		return err
	}
	if request.Precheck {
		return nil
	}
	// 3. update data in cache
	c.updateUsedStorageQuota(request, usedNode)
	return nil
}

// getBasicDataByStorageQuotaUsage retrieves the basic data required for processing the storage quota usage request,
// including node ID, capability node, and used node.
func (c *StorageQuotaCache) getBasicDataByStorageQuotaUsage(request *pbcommon.StorageQuotaUsage,
) (nodeID string,
	capabilityNode *node.TreeNode[*node.StorageQuota, string],
	usedNode *node.TreeNode[*node.UsedStorageQuota, string],
	err error,
) {
	// asset is public type
	if request.GetEntityId() != "" {
		nodeID = node.GetPublicStorageID(request.GetEntityId())
	} else { // asset is user type
		nodeID = node.GetUserStorageID(
			types.MustParseUUID(request.GetUserInfo().GetProjectId()), request.GetUserInfo().GetUserId())
	}
	// 1. get related capability node and used node from cache
	capabilityNode = c.capabilityNode.FindNodeByID(nodeID)
	if capabilityNode == nil {
		return "", nil, nil, fmt.Errorf("no such capability node %s", nodeID)
	}
	// if platform used quota is nil, create a new one with zero used storage quota
	c.buildUsedNodeByCapabilityNode(capabilityNode)
	usedNode = c.usedNode.FindNodeByID(nodeID)
	return nodeID, capabilityNode, usedNode, nil
}

// checkUsedStorage  check if the request can be satisfied by the capability node's quota, if not, return error directly
// enforce or usage is zero, don't need check but only update the cache
// if requested.UsageGib is zero, it means the asset storage quota is released, asset manager ensures it.
func (c *StorageQuotaCache) checkUsedStorage(request *pbcommon.StorageQuotaUsage,
	nodeID string,
	capabilityNode *node.TreeNode[*node.StorageQuota, string],
) error {
	if request.Enforce || request.UsageBytes == 0 {
		return nil
	}
	// get used node from cache, if used node is nil, create a new one with zero used storage quota
	var currentUsedNode *node.TreeNode[*node.UsedStorageQuota, string]
	if c.usedNode != nil {
		currentUsedNode = c.usedNode.FindNodeByID(nodeID)
	}
	if currentUsedNode == nil {
		currentUsedNode = node.BuildUsedStorageQuotaNode(nodeID)
	}
	// 查询该资产是否已经存在于usedNode中，存在则获取其已经使用的quota值
	// 如果不存在，则表示该资产是新创建的，已经使用的quota值为0
	var assetUsed int64
	if assets, exist := currentUsedNode.GetQuota().AssetStorageDetail[request.AssetType]; exist {
		if asset, assetExist := assets[types.MustParseUUID(request.GetAssetId())]; assetExist {
			assetUsed = asset
		}
	}
	// capability node's asset storage quota - current used asset storage quota < asset delta quota, return error
	// 每次资产模块传递过来的都是全量quota，之前可能已经扣减过部分，所以这里需要计算delta值。
	if (commonapi.GiBToBytes(capabilityNode.GetQuota().AssetStorageQuotaGiB) -
		currentUsedNode.GetQuota().AssetStorageUsedBytes) <
		(request.GetUsageBytes() - assetUsed) {
		zap.S().Errorf("Storage quota not enough for node %s", nodeID)
		return fmt.Errorf("insufficient asset storage quota for node %s", nodeID)
	}
	return nil
}

// updateUsedStorageQuota updates the used storage quota in the used storage quota tree based on request and used node.
func (c *StorageQuotaCache) updateUsedStorageQuota(request *pbcommon.StorageQuotaUsage,
	usedNode *node.TreeNode[*node.UsedStorageQuota, string],
) {
	defer SumUsedStorageQuota(usedNode) // defer is LIFO, so unlock will execute after SumUsedStorageQuota
	quota := usedNode.GetQuota()
	// if usage is 0, delete the asset id from the detail map
	if request.GetUsageBytes() == 0 {
		delete(quota.AssetStorageDetail[request.GetAssetType()], types.MustParseUUID(request.GetAssetId()))
	} else {
		if quota.AssetStorageDetail[request.GetAssetType()] == nil {
			quota.AssetStorageDetail[request.GetAssetType()] = make(map[types.UUID]int64)
		}
		quota.AssetStorageDetail[request.GetAssetType()][types.MustParseUUID(request.GetAssetId())] = request.GetUsageBytes()
	}
}

// buildUsedNodeByCapabilityNode builds the parent nodes of the used storage quota tree based on the provided capability node.
// 如果usedNode中没有对应的节点及其父节点、祖宗节点，则创建一个新的usedNode，并将其添加到usedNode树中。直到发现其祖宗节点。
// 比如用户、项目等usedNode没有，则创建相对应的用户和项目的节点。
// 如果该用户的usedNode已经存在，则直接返回不做任何操作。
func (c *StorageQuotaCache) buildUsedNodeByCapabilityNode(capabilityNode *node.TreeNode[*node.StorageQuota, string]) {
	currentNode := capabilityNode
	var usedNode *node.TreeNode[*node.UsedStorageQuota, string]
	for {
		var parentUsedNode *node.TreeNode[*node.UsedStorageQuota, string]
		if c.GetUsedRootNode() != nil {
			parentUsedNode = c.GetUsedRootNode().FindNodeByID(currentNode.GetID())
		}
		if currentNode != nil && parentUsedNode == nil {
			tmp := node.BuildUsedStorageQuotaNode(currentNode.GetID())
			tmp.AddChild(usedNode)
			usedNode = tmp
			currentNode = currentNode.GetParent()
		} else {
			if c.usedNode == nil {
				c.SetUsedRootNode(usedNode)
			} else if parentUsedNode != nil {
				parentUsedNode.AddChild(usedNode)
			}
			break
		}
	}
}

// SumUsedStorageQuota calculates the total used asset storage quota for the given node by assetStorageDetail
// and updates the AssetStorageUsedBytes field in the node's quota.
func SumUsedStorageQuota(node *node.TreeNode[*node.UsedStorageQuota, string]) {
	var assetQuotaUsed int64
	for _, assets := range node.GetQuota().AssetStorageDetail {
		for _, asset := range assets {
			assetQuotaUsed += asset
		}
	}
	node.GetQuota().AssetStorageUsedBytes = assetQuotaUsed
}
