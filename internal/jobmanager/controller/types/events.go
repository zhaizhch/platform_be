package types

// Event represent the phase of resource
type Event string

const (
	// UpdateJobInfoEvent is triggered by job status update
	UpdateJobInfoEvent Event = "UpdateJobInfo"

	// UpdatePodInfoEvent is triggered by pod status update
	UpdatePodInfoEvent Event = "PodUpdated"

	// DeleteJobEvent is triggered by job delete
	DeleteJobEvent Event = "DeleteJob"
)
