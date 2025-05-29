package cache

import (
	"sync"

	commonapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/client"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/jobmanager/api"
)

var instance Cache

func init() {
	instance = new()
}

// SchedulerCache use to contain all jobs/queues
type SchedulerCache struct {
	sync.Mutex

	// Contain client. like quota manager client
	client client.ResourceClientOperation

	// Jobs
	Jobs map[types.JobID]*api.JobInfo
	// Queues
	Queues map[types.QueueID]*commonapi.QueueInfo

	backgroundCheckLock sync.Mutex
}

// GetInstance get instance
func GetInstance() Cache {
	return instance
}

// InitializeOrDie func
func (sc *SchedulerCache) InitializeOrDie(cli client.ResourceClientOperation) {
	sc.client = cli
	// TODO: do failover related
}

func new() Cache {
	sc := &SchedulerCache{
		Jobs:   make(map[types.JobID]*api.JobInfo),
		Queues: make(map[types.QueueID]*commonapi.QueueInfo),
	}

	return sc
}

// Snapshot cut snapshot for scheduling zone by zone
func (sc *SchedulerCache) Snapshot() *ClusterInfo {
	sc.Mutex.Lock()
	defer sc.Mutex.Unlock()

	snapshot := &ClusterInfo{
		Jobs:   make(map[types.QueueID]map[types.JobPriority][]*SchedulingJobInfo),
		Queues: make(map[types.QueueID]*SchedulingQueueInfo),
	}

	// TODO: clone job info into scheduling info

	return snapshot
}

// GetClient func
func (sc *SchedulerCache) GetClient() client.ResourceClientOperation {
	return sc.client
}

// BackgroundCheck func
func (sc *SchedulerCache) BackgroundCheck() {
	sc.backgroundCheckLock.Lock()
	defer sc.backgroundCheckLock.Unlock()

	//TODO: do some background check
}
