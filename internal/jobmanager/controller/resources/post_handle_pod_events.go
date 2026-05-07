package resources

import (
	"context"
	"reflect"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/jobmanager/controller/operations"
	"gitlab.bjuci.io/platform-be/internal/jobmanager/resource"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/domain"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/repo"

	gerrors "github.com/pkg/errors"
	"go.uber.org/zap"
	"gorm.io/gorm"
	k8score "k8s.io/api/core/v1"
)

type (
	// PodEventPostHandler Pod事件处理器
	PodEventPostHandler struct {
		EventPostHandlerBase
	}
)

var _ EventPostHandler = new(PodEventPostHandler)

// PostHandle 后处理事件
func (p *PodEventPostHandler) PostHandle(event *ResourceEvent) {
	switch event.Type {
	case ResourceEventPodAdded:
		p.postHandleEventPodAdded(event)
	case ResourceEventPodUpdated:
		p.postHandleEventPodUpdated(event)
	case ResourceEventPodDeleted:
		p.postHandleEventPodDeleted(event)
	default:
		panic("wrong ResourceEventType for PodEventPostHandler")
	}
}

func (p *PodEventPostHandler) postHandleEventPodAdded(event *ResourceEvent) {
	k8sPod := event.Resource.(*k8score.Pod)
	meta, err := resource.Resolver.ResolvePodMeta(k8sPod)
	if err != nil {
		zap.S().Errorf("postHandleEventPodAdded.ResolvePodMeta failed: %v", err)
		return
	}
	status := resource.Resolver.ResolvePod(k8sPod)

	pod := &domain.Pod{
		BaseModel: types.NewBaseModel(types.NewUUID()),
		Metadata:  meta,
		Status:    status,
	}
	err = repo.PodRepo.AddPod(context.Background(), repo.DB(), pod)

	// 允许重复插入不报错
	if gerrors.Is(err, gorm.ErrDuplicatedKey) {
		zap.S().Infof("postHandleEventPodAdded %s duplicated", pod)
		return
	}

	if err != nil {
		zap.S().Errorf("postHandleEventPodAdded %s failed: %v", pod, err)
		return
	}

	zap.S().Infof("postHandleEventPodAdded %s ok: %s", pod, status)
}

func (p *PodEventPostHandler) postHandleEventPodUpdated(event *ResourceEvent) {
	k8sNewPod := event.Resource.(*k8score.Pod)
	k8sOldPod := event.OldResource.(*k8score.Pod)
	k8sNewStatus := resource.Resolver.ResolvePod(k8sNewPod)
	k8sOldStatus := resource.Resolver.ResolvePod(k8sOldPod)

	if reflect.DeepEqual(k8sNewStatus, k8sOldStatus) {
		return
	}

	meta, err := resource.Resolver.ResolvePodMeta(k8sNewPod)
	if err != nil {
		zap.S().Errorf("postHandleEventPodUpdated.ResolvePodMeta failed: %v", err)
		return
	}

	pod, err := repo.PodRepo.GetPod(context.Background(), repo.DB(), meta.Name)
	if err != nil {
		zap.S().Errorf("postHandleEventPodUpdated.GetPod %s failed: %v", pod, err)
		return
	}

	pod.Status = k8sNewStatus
	err = repo.PodRepo.UpdatePod(context.Background(), repo.DB(), pod)
	if err != nil {
		zap.S().Errorf("postHandleEventPodUpdated.UpdatePod %s failed: %v", pod, err)
		return
	}

	// try trigger job-running
	op := event.Job.Status.LatestOp
	if pod.Status.State == domain.PodStateAvailable {
		if event.Job.CanComplete() {
			// 若start操作还在执行中
			if op != nil && op.Spec.Type == domain.OperationTypeStart &&
				op.Status.Phase == domain.OperationPhaseReceived {
				op.Status.Started = true
				operations.Handle(op)
				zap.S().Infof("postHandleEventPodUpdated.Started %s", op)
			}
		}
	}

	zap.S().Infof("postHandleEventPodUpdated %s ok: %s", pod, k8sNewStatus)
}

func (p *PodEventPostHandler) postHandleEventPodDeleted(event *ResourceEvent) {
	k8sPod := event.Resource.(*k8score.Pod)

	meta, err := resource.Resolver.ResolvePodMeta(k8sPod)
	if err != nil {
		zap.S().Errorf("postHandleEventPodDeleted.ResolvePodMeta failed: %v", err)
		return
	}

	pod, err := repo.PodRepo.GetPod(context.Background(), repo.DB(), meta.Name)
	if err != nil {
		// 重复删除不报错
		if gerrors.Is(err, gorm.ErrRecordNotFound) {
			zap.S().Infof("postHandleEventPodDeleted %s failed: record not found", pod)
			return
		}

		zap.S().Errorf("postHandleEventPodDeleted.GetPod %s failed: %v", pod, err)
		return
	}

	err = repo.PodRepo.DeletePod(context.Background(), repo.DB(), pod)
	if err != nil {
		zap.S().Errorf("postHandleEventPodDeleted.DeletePod %s failed: %v", pod, err)
		return
	}

	zap.S().Infof("postHandleEventPodDeleted %s ok", pod)
}
