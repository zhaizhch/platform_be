// Package resources 定义了资源控制器
package resources

import (
	"context"
	"fmt"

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
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/repo"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/jobmanager"

	gerrors "github.com/pkg/errors"
	"go.uber.org/zap"
	"k8s.io/apimachinery/pkg/api/errors"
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

	eventHandlerInitializer *eventHandlerInitializer
	eventPostHandlers       map[ResourceEventType]EventPostHandler
	workQueueManager        *controller.WorkQueueManager[*ResourceEvent]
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

// Initialize use to setup controller
func (rc *ResourceController) Initialize(opt *framework.ControllerOption) error {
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
	rc.eventHandlerInitializer = newEventHandlerInitializer(rc)
	rc.initPostHandlers()
	rc.initWorkQueueManager(opt.WorkerNum)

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

	// start informers
	rc.eventHandlerInitializer.runInformers(stopCh)
	controller.WaitForCacheSync(stopCh)
	zap.S().Infof("resource-controller informers cache synced")

	rc.workQueueManager.Run(stopCh)

	rc.failover()

	zap.S().Infof("ResourceController is running ...... ")
}

// PostHandleResourceEvent 后处理资源事件
func (rc *ResourceController) PostHandleResourceEvent(event *ResourceEvent) {
	if !rc.needStart {
		zap.S().Infof("ResourceController not started, ignore handling %s", event)
		return
	}
	rc.workQueueManager.Handle(event)
}

func (rc *ResourceController) initPostHandlers() {
	base := EventPostHandlerBase{mq: rc.components.GetMQ()}
	podEventPostHandler := &PodEventPostHandler{EventPostHandlerBase: base}
	resourceEventPostHandler := &JobResourceEventPostHandler{EventPostHandlerBase: base}
	rc.eventPostHandlers = map[ResourceEventType]EventPostHandler{
		ResourceEventAdded:      resourceEventPostHandler,
		ResourceEventUpdated:    resourceEventPostHandler,
		ResourceEventDeleted:    resourceEventPostHandler,
		ResourceEventPodAdded:   podEventPostHandler,
		ResourceEventPodUpdated: podEventPostHandler,
		ResourceEventPodDeleted: podEventPostHandler,
	}
}

func (rc *ResourceController) initWorkQueueManager(workerNum uint64) {
	rc.workQueueManager = controller.NewWorkQueueManager[*ResourceEvent](
		uint32(workerNum), //nolint:gosec // ignore this
		func(item *ResourceEvent) string {
			return item.Job.ID.String()
		},
		func(_ *controller.WorkContext[*ResourceEvent], event *ResourceEvent) {
			rc.eventPostHandlers[event.Type].PostHandle(event)
		},
	)
}

func (rc *ResourceController) failover() {
	ctx := context.Background()
	rc.recoverJobs()
	rc.recoverPods(ctx)
}

func (rc *ResourceController) recoverPods(ctx context.Context) {
	rc.prunePods(ctx)
}

func (rc *ResourceController) prunePods(ctx context.Context) {
	pods, _, err := repo.PodRepo.ListPods(ctx, repo.DB(), &jobmanager.ListPodsRequest{})
	if err != nil {
		panic(fmt.Sprintf("resourceHandler.recoverPods panic: %v", err))
	}
	for _, pod := range pods {
		_, err := resource.Repo.GetPod(ctx, pod.Metadata.Name)
		if errors.IsNotFound(err) {
			if err1 := repo.PodRepo.DeletePod(ctx, repo.DB(), pod); err1 != nil {
				zap.S().Errorf("resourceHandler.recoverPods delete pod %s failed: %v", pod, err1)
			} else {
				zap.S().Infof("resourceHandler.recoverPods delete pod %s", pod)
			}
		} else if err != nil {
			zap.S().Errorf("resourceHandler.recoverPods get k8s pod %s failed: %v", pod, err)
		}
	}

	zap.S().Info("resourceHandler.recoverPods finished")
}

func (rc *ResourceController) recoverJobs() {
	for _, job := range cache.GetSortedJobs() {
		if job.Status.LatestOp == nil {
			// 忽略不合法记录
			zap.S().Errorf("resourceHandler.recoverJobs illegal job %s found", job)
			continue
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
					zap.S().Errorf("resourceHandler.failDisappearedJob %s failed: get crucialObj failed: %v", job, err)
				}
			}
		}

		// 对未完成的stop/stopAndDelete/succeed/fail操作，若已执行删除k8s资源，但还未释放配额
		// 此时唯一需要检验的事件是k8s资源是否已删除完成，因此在failover时主动生成一个DeleteEvent
		// 进行一次判断
		if op.IsCompleteOp() && op.Status.Executed && !op.Status.Scheduled {
			event := &ResourceEvent{
				Type: ResourceEventDeleted,
				Job:  job,
			}
			rc.PostHandleResourceEvent(event)
			continue
		}

		// 对其他未完成的操作，可能需要进行schedule等动作，送入队列进行处理
		// 这里要求任务按照创建时间有序地进行处理
		if !op.Finished() {
			operations.Handle(op)
		}
	}
	zap.S().Info("resourceHandler.recoverJobs finished")
}

func (rc *ResourceController) failDisappearedJob(job *domain.Job) {
	mInstance := &manager.JobManager{}
	if err2 := mInstance.CompleteJob(context.Background(), job,
		domain.JobStateExt{State: domain.JobStateFailed, StateReason: "K8sResourcesDisappeared"}); err2 != nil {
		if gerrors.Is(err2, domain.ErrInvalidJobTransition) {
			// 此种情况下，已有其他complete op在执行，忽略报错
			return
		}
		zap.S().Errorf("resourceHandler.failDisappearedJob  %s failed: %v", job, err2)
		return
	}
	zap.S().Infof("resourceHandler.failDisappearedJob %s", job)
}
