package framework

import (
	"time"

	"bjuci/internal/common/types"
)

// ControllerOption is the main context object for the controllers.
type ControllerOption struct {
	WorkerNum uint32
	// SchedulePeriod is period between each scheduling cycle
	SchedulePeriod time.Duration
	// ServerRole is the role of the server
	ServerRole types.ServerRole
}

// Controller is the interface of all controllers.
type Controller interface {
	// Name is controller name
	Name() string
	// Initialize use to initialize controller
	Initialize(opt *ControllerOption) error
	// Run start the controller
	Run(stopCh <-chan struct{})
}
