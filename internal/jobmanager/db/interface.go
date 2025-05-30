package db

import (
	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/jobmanager/db/accessor"

	"gorm.io/gorm"
)

var instance JobManagerDBManager

func init() {
	instance = &jobManagerDBManager{
		accessor: accessor.New(),
	}
}

// JobManagerDBManager interface
type JobManagerDBManager interface {
	// Initialize func
	Initialize(db *gorm.DB)
	// CreateQueue insert queue
	CreateQueue(queue *api.QueueInfo) error
}

type jobManagerDBManager struct {
	db       *gorm.DB
	accessor accessor.JobManagerDBAccessor
}

// Initialize func
func (jmdba *jobManagerDBManager) Initialize(db *gorm.DB) {
	jmdba.db = db
}

// GetInstance func
func GetInstance() JobManagerDBManager {
	return instance
}
