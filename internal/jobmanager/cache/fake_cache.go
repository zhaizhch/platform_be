package cache

import (
	"gitlab.bjuci.io/platform-be/internal/common/client"
	"gitlab.bjuci.io/platform-be/internal/common/types"
)

// FakeCache struct
type FakeCache struct {
	UpdatePodInfos map[types.JobID]interface{}
}

// SetFakeInstance func
func SetFakeInstance() {
	instance = newFake()
}

func newFake() *FakeCache {
	cache := &FakeCache{
		UpdatePodInfos: make(map[types.JobID]interface{}),
	}
	return cache
}

// InitializeOrDie cache
func (fc *FakeCache) InitializeOrDie(client.ResourceClientOperation) {}

// Snapshot deep copy overall cache information into snapshot
func (fc *FakeCache) Snapshot() *ClusterInfo {
	return nil
}

// GetClient get resource client
func (fc *FakeCache) GetClient() client.ResourceClientOperation {
	return nil
}

// BackgroundCheck func
func (fc *FakeCache) BackgroundCheck() {
}
