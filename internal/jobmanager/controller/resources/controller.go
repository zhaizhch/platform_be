// Package resources 定义了资源控制器
package resources

import (
	"context"
	"hash"
	"hash/fnv"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/client"
	"gitlab.bjuci.io/platform-be/internal/common/components"
	"gitlab.bjuci.io/platform-be/internal/common/controller/framework"
	"gitlab.bjuci.io/platform-be/internal/common/env"
	"gitlab.bjuci.io/platform-be/internal/jobmanager/cache"
	"gitlab.bjuci.io/platform-be/internal/jobmanager/controller"
	"gitlab.bjuci.io/platform-be/internal/jobmanager/controller/operations"
	"gitlab.bjuci.io/platform-be/internal/jobmanager/manager"
	"gitlab.bjuci.io/platform-be/internal/jobmanager/resource"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/domain"

	gerrors "github.com/pkg/errors"
	"go.uber.org/zap"
	"k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/util/wait"
	"k8s.io/client-go/util/workqueue"
)

func init() {
	globalResourceController = &ResourceController{}
	err := framework.RegisterController(globalResourceController)
	if err != nil {
		panic(err)
	}
}

// ResourceController maintain all job related resource
type ResourceController struct {
	needStart      bool
	resourceClient client.ResourceClientOperation
	components     components.PlatformComponents

	handler *resourceHandler

	workerNum uint64
	// queue that need to sync up
	queueList []workqueue.TypedRateLimitingInterface[JobResourceEvent]
}

var globalResourceController *ResourceController

// Name is controller name
func (rc *ResourceController) Name() string {
	return "resource-controller"
}

// GetResourceController 获取资源控制器
func GetResourceController() *ResourceController {
	return globalResourceController
}

func (rc *ResourceController) initWorkers(opt *framework.ControllerOption) {
	rc.workerNum = opt.WorkerNum
	rc.queueList = make([]workqueue.TypedRateLimitingInterface[JobResourceEvent], rc.workerNum)
	var i uint64
	for i = 0; i < rc.workerNum; i++ {
		rc.queueList[i] = workqueue.NewTypedRateLimitingQueue[JobResourceEvent](
			workqueue.DefaultTypedControllerRateLimiter[JobResourceEvent](),
		)
	}
}

// Initialize use to setup controller
func (rc *ResourceController) Initialize(opt *framework.ControllerOption) error {
	rc.needStart = opt.ResourceClient.CanStartInformer()
	if !rc.needStart {
		return nil
	}
	zap.S().Infof("%s initializing...", rc.Name())
	rc.resourceClient = opt.ResourceClient
	rc.components = opt.Components
	rc.handler = newResourceHandler(rc)

	// dependencies
	controller.InitInformerFactories(opt)
	resource.InitRepo(opt.ResourceClient,
		controller.GetInformerFactories().Kubeflow(),
		controller.GetInformerFactories().Kubernetes(),
		controller.GetInformerFactories().AIBrix(),
		env.GetNamespace())

	rc.handler.initInformers()
	rc.initWorkers(opt)
	zap.S().Infof("%s initialized", rc.Name())

	return nil
}

// Run start the controller
func (rc *ResourceController) Run(stopCh <-chan struct{}) {
	if !rc.needStart {
		zap.S().Infof("No need to start resource controller")
		return
	}
	zap.S().Infof("%s try running", rc.Name())

	rc.handler.runInformers(stopCh)

	rc.failover()

	var i uint64
	for i = 0; i < rc.workerNum; i++ {
		go func(num uint64) {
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

// HandleResourceEvent 处理资源的(Update/Delete)事件
func (rc *ResourceController) HandleResourceEvent(event JobResourceEvent) {
	queue := rc.getWorkerQueue(event.GetJob().ID.String())
	queue.Add(event)
}

func (rc *ResourceController) getWorkerQueue(key string) workqueue.TypedRateLimitingInterface[JobResourceEvent] {
	var hashVal hash.Hash64
	var val uint64

	hashVal = fnv.New64()
	_, err := hashVal.Write([]byte(key))
	if err != nil {
		zap.S().Errorf("hashVal.Write %s failed: %w", key, err)
	}

	val = hashVal.Sum64()

	queue := rc.queueList[val%rc.workerNum]

	return queue
}

func (rc *ResourceController) worker(i uint64) {
	zap.S().Infof("worker %d start ...... ", i)

	for rc.processNextReq(i) {
	}
}

func (rc *ResourceController) processNextReq(count uint64) bool {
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

	zap.S().Infof("Try to handle request %s", obj)

	_ = obj.Handle()

	// If no error, forget it.
	queue.Forget(obj)
	return true
}

func (rc *ResourceController) failover() {
	for _, job := range cache.GetSortedJobs() {
		if job.Status.LatestOp == nil {
			// 忽略不合法记录
			zap.S().Errorf("resourceHandler.failover illegal job %s found", job)
			return
		}
		op := job.Status.LatestOp

		// 对最后一次操作是start/scale的任务，若该操作已经在k8s上执行，那么核心资源应该在k8s上存在
		// 否则，就是在宕机期间被管理员删除了，应该生成一个fail操作，让任务失败掉
		if (op.Spec.Type == domain.OperationTypeStart || op.Spec.Type == domain.OperationTypeScale) &&
			op.Status.Executed {
			crucialObj := job.Spec.CrucialObject()
			if _, err := resource.Repo.Get(crucialObj); err != nil {
				if errors.IsNotFound(err) {
					rc.failDisappearedJob(job)
				} else {
					zap.S().Errorf("resourceHandler.failDisappearedJob %s failed: get crucialObj failed: %w", job, err)
				}
			}
		}

		// 对未完成的stop/stopAndDelete/succeed/fail操作，若已执行删除k8s资源，但还未释放配额
		// 此时唯一需要检验的事件是k8s资源是否已删除完成，因此在failover时主动生成一个DeleteEvent
		// 进行一次判断
		if op.IsCompleteOp() && op.Status.Executed && !op.Status.Scheduled {
			rc.HandleResourceEvent(&JobResourceDeletedEvent{
				JobResourceEventBase: JobResourceEventBase{
					Job: job,
				},
			})
			return
		}

		// 对其他未完成的操作，可能需要进行schedule等动作，送入队列进行处理
		// 这里要求任务按照创建时间有序地进行处理
		if !op.Finished() {
			operations.HandleJobOperation(op)
		}
	}
	zap.S().Infof("%s failover finished", rc.Name())
}

func (rc *ResourceController) failDisappearedJob(job *domain.Job) {
	mInstance := &manager.JobManager{}
	if err2 := mInstance.CompleteJob(context.Background(), job, true); err2 != nil {
		if gerrors.Is(err2, domain.ErrInvalidJobTransition) {
			// 此种情况下，已有其他complete op在执行，忽略报错
			return
		}
		zap.S().Errorf("resourceHandler.failDisappearedJob  %s failed: %v", job, err2)
		return
	}
	zap.S().Infof("resourceHandler.failDisappearedJob %s", job)
}
