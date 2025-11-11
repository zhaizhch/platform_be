// Package node Description: tree node structure for quota management
// it can represent different entity types such as organization, project, or queue.
// It holds a generic quota of type T and an ID of type V (which can be either string or types.UUID).
// the quota can be computing resources, storage resources, etc.
package node

import (
	"sync"

	api2 "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"

	"go.uber.org/zap"
)

// StringOrUUID is a constraint that allows either string or types.UUID types.
// the id's type
// computing quota node's id is types.UUID
// storage quota node's id is string, like user id
type StringOrUUID interface {
	types.UUID | ~string
}

// TreeNode represents a node in a tree structure.
// it can represent different entity types such as organization, project, or queue.
// It holds a generic quota of type T and an ID of type V (which can be either string or types.UUID).
// the quota can be computing resources, storage resources, etc.
type TreeNode[T any, V StringOrUUID] struct { //nolint // embedded read-write mutex for thread-safe operations
	sync.RWMutex
	id            V          // entity id, platformID, organizationID, projectID, queueID, userID(used for storage).
	quotaID       types.UUID // storage quota don't have it
	entityIntType api2.EntityIntType
	parent        *TreeNode[T, V]
	children      []*TreeNode[T, V]
	quota         T
}

// AddChild adds a child node to the current node.
func (n *TreeNode[T, V]) AddChild(child *TreeNode[T, V]) {
	if child == nil {
		return
	}
	child.parent = n
	n.children = append(n.children, child)
}

// RemoveChild removes a child node from the current node.
func (n *TreeNode[T, V]) RemoveChild(child *TreeNode[T, V]) {
	for i, c := range n.children {
		if c.GetID() == child.GetID() {
			n.children = append(n.children[:i], n.children[i+1:]...)
			return
		}
	}
}

// FindNodeByID searches for a node with the specified id in the tree rooted at the current node.
func (n *TreeNode[T, V]) FindNodeByID(id V) *TreeNode[T, V] {
	if n.id == id {
		return n
	}
	for _, child := range n.children {
		if found := child.FindNodeByID(id); found != nil {
			return found
		}
	}
	return nil
}

// SetQuota set the quota of the current node.
func (n *TreeNode[T, V]) SetQuota(quota T) {
	n.quota = quota
}

// LockNodeAndRelatives locks the current node, its parent, and all its children.
func (n *TreeNode[T, V]) LockNodeAndRelatives() {
	// 先锁定父节点（如果存在）
	if n.parent != nil {
		n.parent.Lock()
	}

	// 然后锁定当前节点
	n.Lock()

	// 最后锁定所有子节点
	for _, child := range n.children {
		child.Lock()
	}
}

// UnlockNodeAndRelatives unlocks the current node, its parent, and all its children.
func (n *TreeNode[T, V]) UnlockNodeAndRelatives() {
	// 先解锁所有子节点
	for _, child := range n.children {
		child.Unlock()
	}

	// 然后解锁当前节点
	n.Unlock()

	// 最后解锁父节点（如果存在）
	if n.parent != nil {
		n.parent.Unlock()
	}
}

// ToMap converts the tree rooted at the current node into a map of id to TreeNode.
func (n *TreeNode[T, V]) ToMap() map[V]*TreeNode[T, V] {
	result := make(map[V]*TreeNode[T, V])
	if n == nil {
		return result
	}
	var traverse func(node *TreeNode[T, V])
	traverse = func(node *TreeNode[T, V]) {
		if node == nil {
			return
		}
		result[node.id] = node
		for _, child := range node.children {
			traverse(child)
		}
	}
	traverse(n)
	return result
}

// PrintTree prints the tree structure starting from the current node.
func (n *TreeNode[T, V]) PrintTree(level int) {
	if n == nil {
		return
	}
	indent := ""
	for i := 0; i < level; i++ {
		indent += "  "
	}
	zap.S().Infof("%s Node ID: %v, Quota: %v \n", indent, n.id, n.quota)
	for _, child := range n.children {
		child.PrintTree(level + 1)
	}
}

// GetParent returns the parent node of the current node.
func (n *TreeNode[T, V]) GetParent() *TreeNode[T, V] {
	return n.parent
}

// GetChildren returns the child nodes of the current node.
func (n *TreeNode[T, V]) GetChildren() []*TreeNode[T, V] {
	return n.children
}

// GetQuota returns the quota of the current node.
func (n *TreeNode[T, V]) GetQuota() T {
	return n.quota
}

// GetQuotaID returns the quotaID of the current node.
func (n *TreeNode[T, V]) GetQuotaID() types.UUID {
	return n.quotaID
}

// SetQuotaID sets the quotaID of the current node.
func (n *TreeNode[T, V]) SetQuotaID(quotaID types.UUID) {
	n.quotaID = quotaID
}

// GetEntityIntType returns the entityIntType of the current node.
func (n *TreeNode[T, V]) GetEntityIntType() api2.EntityIntType {
	return n.entityIntType
}

// SetEntityIntType sets the entityIntType of the current node.
func (n *TreeNode[T, V]) SetEntityIntType(entityIntType api2.EntityIntType) {
	n.entityIntType = entityIntType
}

// GetID returns the id of the current node.
func (n *TreeNode[T, V]) GetID() V {
	return n.id
}

// SetID sets the id of the current node.
func (n *TreeNode[T, V]) SetID(id V) {
	n.id = id
}
