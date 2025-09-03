// Package node some util tools for computing quota node
package node

import (
	api2 "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/api"
)

// BuildComputingQuotaNode build a node with the given parameters
func BuildComputingQuotaNode(
	id, quotaID types.UUID,
	entityIntType api2.EntityIntType,
	quotaItemList []*api.QuotaComputingItem,
) *TreeNode[api.PriorityComputingQuotaMap, types.UUID] {
	quotaItems := api.ComputingQuotaItemList(quotaItemList)
	node := &TreeNode[api.PriorityComputingQuotaMap, types.UUID]{}
	node.SetID(id)
	node.SetQuotaID(quotaID)
	node.SetEntityIntType(entityIntType)
	node.SetQuota((&quotaItems).ToPriorityComputingResourceMap())
	return node
}
