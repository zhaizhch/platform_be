// Package storagequotacache provides a caching mechanism for managing storage quotas in a hierarchical tree structure.
package storagequotacache

import (
	"sync"

	"gitlab.bjuci.io/platform-be/internal/quotamanager/cache/node"
)

var (
	instance Cache
	once     sync.Once
)

func init() {
	once.Do(func() {
		instance = newCache()
	})
}

// StorageQuotaCache implements the Cache interface for managing storage quota in a hierarchical tree structure.
type StorageQuotaCache struct { //nolint //structcheck
	sync.RWMutex

	// capabilityNode 保存的是配额信息，单位为GiB
	capabilityNode *node.TreeNode[*node.StorageQuota, string]
	// userNode 保存的是资产已使用量，单位是bytes
	usedNode *node.TreeNode[*node.UsedStorageQuota, string]
}

// newCache creates a new instance of ComputingQuotaCache.
func newCache() Cache {
	qc := &StorageQuotaCache{}
	return qc
}

// GetInstance returns the singleton instance of ComputingQuotaCache.
func GetInstance() Cache {
	return instance
}

// SetCapabilityRootNode sets the root node of the storage quota tree.
// This node typically represents the top-level entity in the hierarchy, such as the platform
func (c *StorageQuotaCache) SetCapabilityRootNode(rootNode *node.TreeNode[*node.StorageQuota, string]) {
	c.Lock()
	defer c.Unlock()
	c.capabilityNode = rootNode
}

// GetCapabilityRootNode retrieves the root node of the storage quota tree.
// This node typically represents the top-level entity in the hierarchy, such as the platform
func (c *StorageQuotaCache) GetCapabilityRootNode() *node.TreeNode[*node.StorageQuota, string] {
	return c.capabilityNode
}

// SetUsedRootNode sets the root node of the used storage quota tree.
func (c *StorageQuotaCache) SetUsedRootNode(rootNode *node.TreeNode[*node.UsedStorageQuota, string]) {
	c.Lock()
	defer c.Unlock()
	c.usedNode = rootNode
}

// GetUsedRootNode retrieves the root node of the used storage quota tree.
func (c *StorageQuotaCache) GetUsedRootNode() *node.TreeNode[*node.UsedStorageQuota, string] {
	return c.usedNode
}
