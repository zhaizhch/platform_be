// Package framework provides the framework for the controllers.
package framework

import (
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/client"
	"gitlab.bjuci.io/platform-be/internal/common/components"
)

// ControllerOption is the main context object for the controllers.
type ControllerOption struct {
	ResourceClient client.ResourceClientOperation
	Components     components.PlatformComponents
	WorkerNum      uint32
	// SchedulePeriod is period between each scheduling cycle
	SchedulePeriod time.Duration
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
