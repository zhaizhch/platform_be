// Package resources 定义了资源控制器
package resources

import (
	"hash"
	"hash/fnv"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/client"
	"gitlab.bjuci.io/platform-be/internal/common/components"
	"gitlab.bjuci.io/platform-be/internal/common/controller/framework"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/jobmanager/controller"
	"gitlab.bjuci.io/platform-be/internal/jobmanager/resource"

	"go.uber.org/zap"
	"k8s.io/apimachinery/pkg/util/wait"
	"k8s.io/client-go/util/workqueue"
)

func init() {
	err := framework.RegisterController(&resourceController{})
	if err != nil {
		panic(err)
	}
}

// resourceController maintain all job related resource
type resourceController struct {
	needStart      bool
	resourceClient client.ResourceClientOperation
	components     components.PlatformComponents

	handler *resourceHandler

	workerNum uint32
	// queue that need to sync up
	queueList []workqueue.TypedRateLimitingInterface[jobResourceEvent]
}

// Name is controller name
func (rc *resourceController) Name() string {
	return "resource-controller"
}

func (rc *resourceController) initWorkers(opt *framework.ControllerOption) {
	rc.workerNum = opt.WorkerNum
	rc.queueList = make([]workqueue.TypedRateLimitingInterface[jobResourceEvent], rc.workerNum)
	var i uint32
	for i = 0; i < rc.workerNum; i++ {
		rc.queueList[i] = workqueue.NewTypedRateLimitingQueue[jobResourceEvent](
			workqueue.DefaultTypedControllerRateLimiter[jobResourceEvent](),
		)
	}
}

// Initialize use to setup controller
func (rc *resourceController) Initialize(opt *framework.ControllerOption) error {
	rc.needStart = opt.ResourceClient.CanStartInformer()
	if !rc.needStart {
		return nil
	}
	rc.resourceClient = opt.ResourceClient
	rc.components = opt.Components
	rc.handler = newResourceHandler(rc)

	// dependencies
	controller.InitInformerFactories(opt)
	resource.InitRepo(opt.ResourceClient,
		controller.GetInformerFactories().Kubeflow(),
		controller.GetInformerFactories().Kubernetes(),
		controller.GetInformerFactories().AIBrix(),
		types.Namespace)

	rc.handler.initInformers()
	rc.initWorkers(opt)

	return nil
}

// Run start the controller
func (rc *resourceController) Run(stopCh <-chan struct{}) {
	if !rc.needStart {
		zap.S().Infof("No need to start resource controller")
		return
	}

	rc.handler.runInformers(stopCh)

	var i uint32
	for i = 0; i < rc.workerNum; i++ {
		go func(num uint32) {
			wait.Until(
				func() {
					rc.worker(num)
				},
				time.Second,
				stopCh)
		}(i)
	}

	zap.S().Infof("ResourceController is running ...... ")
}

func (rc *resourceController) handleResourceEvent(event jobResourceEvent) {
	queue := rc.getWorkerQueue(event.Job().ID.String())
	queue.Add(event)
}

func (rc *resourceController) getWorkerQueue(key string) workqueue.TypedRateLimitingInterface[jobResourceEvent] {
	var hashVal hash.Hash32
	var val uint32

	hashVal = fnv.New32()
	_, err := hashVal.Write([]byte(key))
	if err != nil {
		zap.S().Errorf("hashVal.Write %s failed: %w", key, err)
	}

	val = hashVal.Sum32()

	queue := rc.queueList[val%rc.workerNum]

	return queue
}

func (rc *resourceController) worker(i uint32) {
	zap.S().Infof("worker %d start ...... ", i)

	for rc.processNextReq(i) {
	}
}

func (rc *resourceController) processNextReq(count uint32) bool {
	queue := rc.queueList[count]
	obj, shutdown := queue.Get()
	if shutdown {
		zap.S().Errorf("Fail to pop item from queue")
		return false
	}

	if obj == nil {
		zap.S().Errorf("Fail to cast request, ignore it")
		return true
	}

	defer queue.Done(obj)

	zap.S().Infof("Try to handle request <%v>", obj)

	_ = obj.Handle()

	// If no error, forget it.
	queue.Forget(obj)
	return true
}
