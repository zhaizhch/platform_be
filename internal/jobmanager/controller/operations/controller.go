// Package operations 任务操作相关实现
package operations

import (
	"hash"
	"hash/fnv"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/client"
	"gitlab.bjuci.io/platform-be/internal/common/components"
	"gitlab.bjuci.io/platform-be/internal/common/controller/framework"
	"gitlab.bjuci.io/platform-be/internal/common/env"
	"gitlab.bjuci.io/platform-be/internal/jobmanager/controller"
	"gitlab.bjuci.io/platform-be/internal/jobmanager/resource"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/domain"

	"go.uber.org/zap"
	"k8s.io/apimachinery/pkg/util/wait"
	"k8s.io/client-go/util/workqueue"
)

type (
	// opController maintain all job operations
	opController struct {
		needStart      bool
		resourceClient client.ResourceClientOperation
		components     components.PlatformComponents

		workerNum uint64
		// queue that need to sync up
		queueList []workqueue.TypedRateLimitingInterface[*domain.JobOperation]

		typedOpHandlers map[domain.OperationType]OpHandlerInterface
	}
	// OpHandlerInterface 操作处理器接口
	OpHandlerInterface interface {
		Handle(op *domain.JobOperation)
	}
)

func init() {
	globalOpController = &opController{}

	err := framework.RegisterController(globalOpController)
	if err != nil {
		panic(err)
	}
}

var globalOpController *opController

// Name is controller name
func (rc *opController) Name() string {
	return "job-operation-controller"
}

// HandleJobOperation 异步处理任务操作
func HandleJobOperation(op *domain.JobOperation) {
	queue := globalOpController.getWorkerQueue(op.Metadata.JobID.String())
	if queue != nil {
		queue.Add(op)
	}
}

// Initialize use to setup controller
func (rc *opController) Initialize(opt *framework.ControllerOption) error {
	rc.needStart = opt.ResourceClient.CanStartInformer()
	if !rc.needStart {
		return nil
	}
	zap.S().Infof("%s initializing...", rc.Name())
	rc.resourceClient = opt.ResourceClient
	rc.components = opt.Components

	controller.InitInformerFactories(opt)
	resource.InitRepo(opt.ResourceClient,
		controller.GetInformerFactories().Kubeflow(),
		controller.GetInformerFactories().Kubernetes(),
		controller.GetInformerFactories().AIBrix(),
		env.GetNamespace())

	rc.workerNum = opt.WorkerNum
	rc.queueList = make([]workqueue.TypedRateLimitingInterface[*domain.JobOperation], rc.workerNum)
	var i uint64
	for i = 0; i < rc.workerNum; i++ {
		rc.queueList[i] = workqueue.NewTypedRateLimitingQueue(
			workqueue.DefaultTypedControllerRateLimiter[*domain.JobOperation](),
		)
	}

	commonOpHandler := commonOpHandler{mq: rc.components.GetMQ()}
	rc.typedOpHandlers = map[domain.OperationType]OpHandlerInterface{
		domain.OperationTypeStart: &startOpHandler{commonOpHandler},
		domain.OperationTypeScale: &scaleOpHandler{commonOpHandler},
		domain.OperationTypeStop: &stopOpHandler{
			commonOpHandler: commonOpHandler,
		},
		domain.OperationTypeStopAndDelete: &stopOpHandler{
			andDelete:       true,
			commonOpHandler: commonOpHandler,
		},
		domain.OperationTypeFail: &completeOpHandler{
			CompleteOpType:  CompleteOpTypeFail,
			commonOpHandler: commonOpHandler,
		},
		domain.OperationTypeSucceed: &completeOpHandler{
			CompleteOpType:  CompleteOpTypeSucceed,
			commonOpHandler: commonOpHandler,
		},
	}

	zap.S().Infof("%s initialized", rc.Name())

	return nil
}

// Run start the controller
func (rc *opController) Run(stopCh <-chan struct{}) {
	if !rc.needStart {
		zap.S().Infof("No need to start %s", rc.Name())
		return
	}
	zap.S().Infof("%s try running", rc.Name())
	controller.WaitForCacheSync(stopCh)
	zap.S().Infof("%s informers cache synced", rc.Name())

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

	zap.S().Infof("%s is running ...... ", rc.Name())
}

func (rc *opController) getWorkerQueue(key string) workqueue.TypedRateLimitingInterface[*domain.JobOperation] {
	if rc.workerNum == 0 {
		return nil
	}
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

func (rc *opController) worker(i uint64) {
	zap.S().Infof("%s worker %d start ...... ", rc.Name(), i)

	for rc.processNextReq(i) {
	}
}

func (rc *opController) processNextReq(index uint64) bool {
	queue := rc.queueList[index]
	op, shutdown := queue.Get()
	if shutdown {
		zap.S().Errorf("Fail to pop item from queue")
		return false
	}

	if op == nil {
		zap.S().Errorf("Fail to cast request, ignore it")
		return true
	}

	defer queue.Done(op)

	op.BindingQueue(queue)

	rc.typedOpHandlers[op.Spec.Type].Handle(op)

	queue.Forget(op)
	return true
}
