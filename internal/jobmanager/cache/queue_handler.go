package cache

import (
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/proto/platform/v1/platformcenter/jobmanager"
)

// CreateQueue func
func (sc *SchedulerCache) CreateQueue(req *jobmanager.CreateQueueRequest) (types.QueueID, error) {
	queueID := types.NewUUID()

	// TODO: create queue related

	return queueID, nil
}
