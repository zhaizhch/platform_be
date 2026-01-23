// Package operations 任务操作相关实现
package operations

import (
	"gitlab.bjuci.io/platform-be/internal/common/client"
	"gitlab.bjuci.io/platform-be/internal/common/components"
	"gitlab.bjuci.io/platform-be/internal/common/controller/framework"
	"gitlab.bjuci.io/platform-be/internal/common/env"
	"gitlab.bjuci.io/platform-be/internal/jobmanager/controller"
	"gitlab.bjuci.io/platform-be/internal/jobmanager/resource"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/domain"

	"go.uber.org/zap"
)

type (
	// opController maintain all job operations
	opController struct {
		needStart      bool
		resourceClient client.ResourceClientOperation
		components     components.PlatformComponents

		workQueueManager *controller.WorkQueueManager[*domain.JobOperation]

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

// Handle 异步处理任务操作
func Handle(op *domain.JobOperation) {
	if !globalOpController.needStart {
		zap.S().Infof("opController not started, ignore handling %s", op)
		return
	}
	globalOpController.workQueueManager.Handle(op)
}

// Initialize use to setup controller
func (rc *opController) Initialize(opt *framework.ControllerOption) error {
	rc.needStart = opt.ResourceClient.CanStartInformer()
	if !rc.needStart {
		return nil
	}

	zap.S().Infof("%s initializing...", rc.Name())

	// dependencies
	controller.InitInformerFactories(opt)
	resource.InitRepo(opt.ResourceClient,
		controller.GetInformerFactories().Kubeflow(),
		controller.GetInformerFactories().Kubernetes(),
		controller.GetInformerFactories().AIBrix(),
		controller.GetInformerFactories().Gateway(),
		env.GetNamespace())

	rc.resourceClient = opt.ResourceClient
	rc.components = opt.Components
	rc.initHandlers()
	rc.initWorkQueueManager(opt.WorkerNum)

	zap.S().Infof("%s initialized", rc.Name())

	return nil
}

func (rc *opController) initHandlers() {
	commonOpHandler := controller.CommonOpHandler{MQ: rc.components.GetMQ()}
	rc.typedOpHandlers = map[domain.OperationType]OpHandlerInterface{
		domain.OperationTypeStart: &startOpHandler{commonOpHandler},
		domain.OperationTypeScale: &scaleOpHandler{commonOpHandler},
		domain.OperationTypeStop: &stopOpHandler{
			CommonOpHandler: commonOpHandler,
		},
		domain.OperationTypeStopAndDelete: &stopOpHandler{
			andDelete:       true,
			CommonOpHandler: commonOpHandler,
		},
		domain.OperationTypeFail: &completeOpHandler{
			CompleteOpType:  CompleteOpTypeFail,
			CommonOpHandler: commonOpHandler,
		},
		domain.OperationTypeSucceed: &completeOpHandler{
			CompleteOpType:  CompleteOpTypeSucceed,
			CommonOpHandler: commonOpHandler,
		},
	}
}

func (rc *opController) initWorkQueueManager(workerNum uint64) {
	rc.workQueueManager = controller.NewWorkQueueManager[*domain.JobOperation](
		uint32(workerNum), //nolint:gosec // ignore this
		func(op *domain.JobOperation) string {
			return op.Metadata.JobID.String()
		},
		func(ctx *controller.WorkContext[*domain.JobOperation], op *domain.JobOperation) {
			op.BindingQueue(ctx.Queue)
			rc.typedOpHandlers[op.Spec.Type].Handle(op)
		},
	)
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

	rc.workQueueManager.Run(stopCh)

	zap.S().Infof("%s is running ...... ", rc.Name())
}
