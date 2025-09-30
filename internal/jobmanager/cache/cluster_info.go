package cache

import "gitlab.bjuci.io/platform-be/internal/common/types"

// ClusterInfo is the snapshot for scheduling
type ClusterInfo struct {
	// Jobs
	Jobs map[types.QueueID]map[types.JobPriority][]*SchedulingJobInfo
	// Queues
	Queues map[types.QueueID]*SchedulingQueueInfo
	// ToLaunchJobs are the jobs which already pass quota check
	ToLaunchJobs []types.JobID
}

// SchedulingJobInfo store job info
type SchedulingJobInfo struct {
	// JobID
	JobID types.JobID
	// QueueID
	QueueID types.QueueID
	// QuotaID
	QuotaID types.QuotaID
	// JobPriority
	JobPriority types.JobPriority
	// InternalJobPriority to adjust job order in queue
	InternalJobPriority int32
	// CreatedTime
	CreatedTime types.Datetime
}

// SchedulingQueueInfo store queue info
type SchedulingQueueInfo struct {
	// QueueID
	QueueID types.QueueID
	// QuotaID
	// QuotaID types.QuotaID
	// AvailableQuotaInfo TODO: add quota related info later
}
