package computing_quota_cache

import (
	"sync"

	api2 "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/api"
)

// Node represents an entity in the hierarchy (platform, organization, project, queue, etc.)
type Node struct {
	sync.RWMutex
	ID       types.UUID
	QuotaID  types.UUID
	Type     api2.EntityIntType
	Parent   *Node
	Children []*Node
	Quota    api.PriorityComputingQuotaMap
}

// AddChild adds a child node to the current node
func (n *Node) AddChild(child *Node) {
	child.Parent = n
	n.Children = append(n.Children, child)
}

// FindNodeByID searches for a node with the specified ID in the subtree rooted at the current node
func (n *Node) FindNodeByID(id types.UUID) *Node {
	if n.ID == id {
		return n
	}
	for _, child := range n.Children {
		if found := child.FindNodeByID(id); found != nil {
			return found
		}
	}
	return nil
}

// BuildComputingQuotaNode build a node with the given parameters
func BuildComputingQuotaNode(ID, quotaID types.UUID, entityIntType api2.EntityIntType, quotaItemList []*api.QuotaComputingItem) *Node {
	quotaItems := api.ComputingQuotaItemList(quotaItemList)
	return &Node{
		ID:      ID,
		QuotaID: quotaID,
		Type:    entityIntType,
		Quota:   (&quotaItems).ToPriorityComputingResourceMap(),
	}
}

// UpdateQuota updates the quota of the node, Lock in the caller
func (n *Node) UpdateQuota(quota api.PriorityComputingQuotaMap) {
	n.Quota = quota
}
