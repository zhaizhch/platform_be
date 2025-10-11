package resources

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/mq"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/jobmanager/manager"
	"gitlab.bjuci.io/platform-be/internal/jobmanager/resource"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/domain"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/jmutil"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/repo"

	gerrors "github.com/pkg/errors"
	"go.uber.org/zap"
	"gorm.io/gorm"
	k8score "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	k8smeta "k8s.io/apimachinery/pkg/apis/meta/v1"
)

type (
	// jobResourceEvent 任务资源事件
	jobResourceEvent interface {
		Job() *domain.Job
		Resource() k8smeta.Object
		Handle() error
	}
	jobResourceEventBase struct {
		job      *domain.Job
		resource k8smeta.Object
		mq       mq.PlatformMQ
	}
)

type jobResourceUpdatedEvent struct {
	jobResourceEventBase
}

func (j *jobResourceEventBase) Job() *domain.Job {
	return j.job
}

func (j *jobResourceEventBase) Resource() k8smeta.Object {
	return j.resource
}

func (j *jobResourceEventBase) MQ() mq.PlatformMQ {
	return j.mq
}

// 从resourceRepo的各种lister中获取任务下所有k8s资源
// 计算新的jobReplicaStatus
// 与内存中job.Status比较
// 存在更新则落盘
// 若job.LatestOp为Start且replica已可用，设置op.Started = true, op.Reenque()
func (j *jobResourceUpdatedEvent) Handle() error {
	crucialObj := j.job.Spec.CrucialObject()

	newStatus, err := resource.Resolver.ResolveCrucial(crucialObj)
	if err != nil {
		zap.S().Errorf("jobResourceUpdatedEvent.Handle failed: Resolver.ResolveCrucial %s failed: %w", crucialObj, err)
		return err
	}

	op := j.job.Status.LatestOp

	switch newStatus.State {
	case domain.JobStateRunning:
		// 若start操作还在执行中
		if op.Spec.Type == domain.OperationTypeStart && op.Status.Phase == domain.OperationPhaseReceived {
			op.Status.Started = true
			op.Requeue()
			zap.S().Infof("jobResourceUpdatedEvent.Handle %s started", op)
		}
	case domain.JobStateFailed:
		j.HandleCompleteJobEvent(true)
	case domain.JobStateSucceeded:
		j.HandleCompleteJobEvent(false)
	default:
		// ignore it
	}

	// 更新status的非state字段
	j.HandleUpdateOthers(&newStatus)
	return nil
}

// HandleUpdateOthers 更新status的非state字段
// 目前只有ReadyReplicas字段
// 本方法的触发较为频繁，因此失败后不进行重试了
func (j *jobResourceUpdatedEvent) HandleUpdateOthers(newStatus *domain.JobStatus) {
	j.job.Lock.Lock()
	defer j.job.Lock.Unlock()

	// 若报错，恢复旧状态
	oldStatus := j.job.Status
	var err error
	defer func() {
		if err != nil {
			j.job.Status = oldStatus
		}
	}()

	// 状态未改变，直接返回
	if newStatus.ReadyReplicas == oldStatus.ReadyReplicas {
		return
	}

	j.job.Status.ReadyReplicas = newStatus.ReadyReplicas
	err = repo.JobRepo.UpdateJob(context.Background(), repo.DB(), j.job)
	if err != nil {
		zap.S().Errorf("jobResourceUpdatedEvent update %s readyReplicas failed: %v", j.job, err)
		return
	}

	jmutil.NotifyJobReplicasAsync(j.mq, j.job)

	zap.S().Infof("jobResourceUpdatedEvent update %s readyReplicas %v", j.job, newStatus.ReadyReplicas)
}

func (j *jobResourceUpdatedEvent) HandleCompleteJobEvent(jobFailed bool) {
	manager := &manager.JobManager{}
	err := manager.CompleteJob(context.Background(), j.job, true)
	if err != nil {
		if gerrors.Is(err, domain.ErrInvalidJobTransition) {
			// 此种情况下，已有其他complete op在执行，忽略报错
			return
		}
		zap.S().Errorf("jobResourceUpdatedEvent.CompleteJob <jobFailed:%v> %s failed: %v", jobFailed, j.job, err)
		return
	}
	zap.S().Infof("jobResourceUpdatedEvent.CompleteJob <jobFailed:%v> %s", jobFailed, j.job)
}

var _ jobResourceEvent = new(jobResourceUpdatedEvent)

type jobResourceDeletedEvent struct {
	jobResourceEventBase
}

// Handle 处理资源被删除事件
func (j *jobResourceDeletedEvent) Handle() error {
	op := j.job.Status.LatestOp
	// 若非stop/succeed/fail 3种op进行中，返回
	if !op.IsCompleteOp() {
		return nil
	}

	for _, obj := range j.job.Spec.K8sObjects {
		_, err := resource.Repo.Get(&obj)
		if errors.IsNotFound(err) {
			// 继续
			continue
		}
		if err == nil {
			// 没删干净，返回
			return nil
		}

		// 报错
		zap.S().Errorf("jobResourceDeletedEvent.Handle failed: Repo.Get %s failed: %w", obj, err)
		return err
	}
	op.Status.ResourceDeleted = true
	op.Requeue()
	zap.S().Infof("jobResourceDeletedEvent.Handle %s resources deleted", op)
	return nil
}

var _ jobResourceEvent = new(jobResourceDeletedEvent)

type podAddedEvent struct {
	jobResourceEventBase
}

// Handle 处理新增Pod事件
func (p *podAddedEvent) Handle() error {
	k8sPod := p.resource.(*k8score.Pod)
	meta, err := resource.Resolver.ResolvePodMeta(k8sPod)
	if err != nil {
		zap.S().Errorf("podAddedEvent.ResolvePodMeta failed: %w", err)
		return err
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
		zap.S().Infof("podAddedEvent %s duplicated", pod)
		return nil
	}

	if err != nil {
		zap.S().Errorf("podAddedEvent %s failed: %w", err)
		return err
	}

	zap.S().Infof("podAddedEvent %s ok: %s", pod, status)
	return nil
}

var _ jobResourceEvent = new(podAddedEvent)

type podUpdatedEvent struct {
	jobResourceEventBase
	oldPod *k8score.Pod
}

// Handle 处理更新Pod事件
func (p *podUpdatedEvent) Handle() error {
	k8sNewPod := p.resource.(*k8score.Pod)
	k8sOldPod := p.oldPod
	k8sNewStatus := resource.Resolver.ResolvePod(k8sNewPod)
	k8sOldStatus := resource.Resolver.ResolvePod(k8sOldPod)

	if k8sNewStatus == k8sOldStatus {
		return nil
	}

	meta, err := resource.Resolver.ResolvePodMeta(k8sNewPod)
	if err != nil {
		zap.S().Errorf("podUpdatedEvent.ResolvePodMeta failed: %w", err)
		return err
	}

	pod, err := repo.PodRepo.GetPod(context.Background(), repo.DB(), meta.Name)
	if err != nil {
		zap.S().Errorf("podUpdatedEvent.GetPod %s failed: %w", pod, err)
		return err
	}

	pod.Status = k8sNewStatus
	err = repo.PodRepo.UpdatePod(context.Background(), repo.DB(), pod)
	if err != nil {
		zap.S().Errorf("podUpdatedEvent.UpdatePod %s failed: %w", pod, err)
		return err
	}

	zap.S().Infof("podUpdatedEvent %s ok: %s", pod, k8sNewStatus)
	return nil
}

var _ jobResourceEvent = new(podUpdatedEvent)

type podDeletedEvent struct {
	jobResourceEventBase
}

// Handle 处理删除Pod事件
func (p *podDeletedEvent) Handle() error {
	k8sPod := p.resource.(*k8score.Pod)

	meta, err := resource.Resolver.ResolvePodMeta(k8sPod)
	if err != nil {
		zap.S().Errorf("podDeletedEvent.ResolvePodMeta failed: %w", err)
		return err
	}

	pod, err := repo.PodRepo.GetPod(context.Background(), repo.DB(), meta.Name)
	if err != nil {
		// 重复删除不报错
		if gerrors.Is(err, gorm.ErrRecordNotFound) {
			zap.S().Infof("podDeletedEvent %s failed: record not found", pod)
			return nil
		}

		zap.S().Errorf("podDeletedEvent.GetPod %s failed: %w", pod, err)
		return err
	}

	err = repo.PodRepo.DeletePod(context.Background(), repo.DB(), pod)
	if err != nil {
		zap.S().Errorf("podDeletedEvent.DeletePod %s failed: %w", pod, err)
		return err
	}

	zap.S().Infof("podDeletedEvent %s ok", pod)
	return nil
}

var _ jobResourceEvent = new(podDeletedEvent)
