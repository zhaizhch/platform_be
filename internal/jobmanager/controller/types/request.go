package types

import (
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/types"
)

// Request struct.
type Request struct {
	// Namespace as job namespace
	Namespace string
	// JobName as job name
	JobName string
	// JobID as job id
	JobID types.JobID
	// Event as event type
	Event Event
	// Obj target object
	Obj interface{}
}

// String function returns the request in string format.
func (r Request) String() string {
	return fmt.Sprintf(
		"Job: %s/%s, Event:%s", r.Namespace, r.JobName, r.Event)
}
