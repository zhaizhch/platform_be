package accessor

import (
	"gitlab.bjuci.io/platform-be/internal/api"

	"gorm.io/gorm"
)

// JobManagerDBAccessor interface
type JobManagerDBAccessor interface {
	// CreateQueueInfo insert queue
	CreateQueueInfo(db *gorm.DB, queue *api.QueueInfo) error
}

type jobManagerDBAccessor struct{}

// New func
func New() JobManagerDBAccessor {
	return &jobManagerDBAccessor{}
}
