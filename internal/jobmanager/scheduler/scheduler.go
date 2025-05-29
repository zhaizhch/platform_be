package scheduler

import (
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/controller/framework"
	"gitlab.bjuci.io/platform-be/internal/jobmanager/api"
	"gitlab.bjuci.io/platform-be/internal/jobmanager/cache"

	"k8s.io/apimachinery/pkg/util/wait"
)

func init() {
	err := framework.RegisterController(&scheduler{})
	if err != nil {
		panic(err)
	}
}

type scheduler struct {
	cache cache.Cache
	// SchedulePeriod is period between each scheduling cycle
	schedulePeriod time.Duration
}

// Name is scheduler name
func (sch *scheduler) Name() string {
	return "scheduler"
}

// Initialize use to initialize scheduler
func (sch *scheduler) Initialize(opt *framework.ControllerOption) error {
	sch.schedulePeriod = opt.SchedulePeriod
	sch.cache = cache.GetInstance()
	return nil
}

// Run start the scheduler
func (sch *scheduler) Run(stopCh <-chan struct{}) {
	go wait.Until(sch.backgroundCheck, time.Duration(api.DefaultBackgroundCheckPeriodSeconds)*time.Second, stopCh)
	go wait.Until(sch.runOnce, sch.schedulePeriod, stopCh)
}

func (sch *scheduler) runOnce() {
	// do snapshot
	//snapshot := sch.cache.Snapshot()

	// schedule job by priority and queue, schedule high priority job first than schedule oversold

	// launch job
}

func (sch *scheduler) backgroundCheck() {
	sch.cache.BackgroundCheck()
}
