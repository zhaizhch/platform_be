// Package storagequotacache provides an interface for managing storage quota in a hierarchical tree structure.
package storagequotacache

import (
	"gitlab.bjuci.io/platform-be/internal/quotamanager/cache/node"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
)

// Cache defines the interface for managing storage quota in a hierarchical tree structure.
type Cache interface {
	// SetCapabilityRootNode sets the root node of the storage quota tree.
	// This node typically represents the top-level entity in the hierarchy, such as the platform
	SetCapabilityRootNode(rootNode *node.TreeNode[*node.StorageQuota, string])

	// GetCapabilityRootNode retrieves the root node of the storage quota tree.
	// This node typically represents the top-level entity in the hierarchy, such as the platform
	GetCapabilityRootNode() *node.TreeNode[*node.StorageQuota, string]

	// SetUsedRootNode adds a used storage node to the used storage tree.
	SetUsedRootNode(usedNode *node.TreeNode[*node.UsedStorageQuota, string])

	// GetUsedRootNode retrieves the root node of the used storage tree.
	GetUsedRootNode() *node.TreeNode[*node.UsedStorageQuota, string]

	// PutUsedStorageQuota updates the used storage quota based on the provided request.
	PutUsedStorageQuota(request *pbcommon.StorageQuotaUsage) error
}
