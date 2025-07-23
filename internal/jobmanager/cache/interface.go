package cache

import (
	"gitlab.bjuci.io/platform-be/internal/common/client"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/proto/platform/v2/platformcenter/jobmanager"
)

// Cache interface
type Cache interface {
	// InitializeOrDie cache
	InitializeOrDie(client.ResourceClientOperation)

	// Snapshot deep copy overall cache information into snapshot
	Snapshot() *ClusterInfo

	// GetClient get resource client
	GetClient() client.ResourceClientOperation

	// CreateQueue control create queue flow
	CreateQueue(req *jobmanager.CreateQueueRequest) (types.QueueID, error)

	// BackgroundCheck func
	BackgroundCheck()
}
