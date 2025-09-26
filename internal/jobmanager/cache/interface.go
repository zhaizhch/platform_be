package cache

import (
	"gitlab.bjuci.io/platform-be/internal/common/client"
)

// Cache interface
type Cache interface {
	// InitializeOrDie cache
	InitializeOrDie(client.ResourceClientOperation)

	// Snapshot deep copy overall cache information into snapshot
	Snapshot() *ClusterInfo

	// GetClient get resource client
	GetClient() client.ResourceClientOperation

	// BackgroundCheck func
	BackgroundCheck()
}
