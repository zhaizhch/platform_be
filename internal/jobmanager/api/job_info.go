package api

import (
	"sync"

	"gitlab.bjuci.io/platform-be/internal/api"
)

// JobInfo struct
type JobInfo struct {
	api.JobBasicInfo
	// Mutex lock
	Mutex sync.Mutex `json:"-"`
}
