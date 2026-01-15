package resources

import (
	"context"
	"reflect"

	"gitlab.bjuci.io/platform-be/internal/jobmanager/controller/operations"
	"gitlab.bjuci.io/platform-be/internal/jobmanager/manager"
	"gitlab.bjuci.io/platform-be/internal/jobmanager/resource"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/domain"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/jmutil"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/repo"

	gerrors "github.com/pkg/errors"
	"go.uber.org/zap"
	"k8s.io/apimachinery/pkg/api/errors"
)

type (
	// JobResourceEventPostHandler 任务资源(任务创建出来的k8s资源)事件处理器
	JobResourceEventPostHandler struct {
		EventPostHandlerBase
	}
)

var _ EventPostHandler = new(JobResourceEventPostHandler)

// PostHandle 处理事件
func (j *JobResourceEventPostHandler) PostHandle(event *ResourceEvent) {
	switch event.Type {
	case ResourceEventAdded:
		j.postHandleEventUpserted(event)
	case ResourceEventUpdated:
		j.postHandleEventUpserted(event)
	case ResourceEventDeleted:
		j.postHandleEventDeleted(event)
	default:
		panic("wrong ResourceEventType for JobResourceEventPostHandler")
	}
}

func (j *JobResourceEventPostHandler) postHandleEventUpserted(event *ResourceEvent) {
	crucialObj := event.Job.Spec.CrucialObject()

	newStatus, err := resource.Resolver.ResolveCrucial(crucialObj)
	if err != nil {
		zap.S().Errorf("postHandleEventUpdated.ResolveCrucial %s failed: %v", crucialObj, err)
		return
	}

	op := event.Job.Status.LatestOp

	switch newStatus.State {
	case domain.JobStateRunning:
		// 若start操作还在执行中
		if op.Spec.Type == domain.OperationTypeStart && op.Status.Phase == domain.OperationPhaseReceived {
			op.Status.Started = true
			operations.Handle(op)
			zap.S().Infof("postHandleEventUpdated %s started", op)
		}
	case domain.JobStateFailed:
		j.completeJob(event.Job, domain.NewStateExt(&newStatus))
	case domain.JobStateSucceeded:
		j.completeJob(event.Job, domain.NewStateExt(&newStatus))
	default:
		// ignore it
	}

	// 更新status的非state字段
	j.updateJobStatusOthers(event.Job, &newStatus)
}

// updateJobStatusOthers 更新status的非state字段
// 目前只有ReadyReplicas/ReplicaStatus字段
// 本方法的触发较为频繁，因此失败后不进行重试了
func (j *JobResourceEventPostHandler) updateJobStatusOthers(job *domain.Job, newStatus *domain.JobStatus) {
	job.Lock.Lock()
	defer job.Lock.Unlock()

	// 若报错，恢复旧状态
	oldStatus := job.Status
	var err error
	defer func() {
		if err != nil {
			job.Status = oldStatus
		}
	}()

	// 状态未改变，直接返回
	if newStatus.ReadyReplicas == oldStatus.ReadyReplicas &&
		reflect.DeepEqual(newStatus.ReadyReplicas, oldStatus.ReadyReplicas) {
		return
	}

	job.Status.ReadyReplicas = newStatus.ReadyReplicas
	job.Status.ReplicaStatus = newStatus.ReplicaStatus
	err = repo.JobRepo.UpdateJob(context.Background(), repo.DB(), job)
	if err != nil {
		zap.S().Errorf("updateJobStatusOthers update %s failed: %v", job, err)
		return
	}

	jmutil.NotifyJobReplicasAsync(j.mq, job)

	zap.S().Infof("updateJobStatusOthers update %s: readyReplicas %v, replicaStatus %+v", job,
		newStatus.ReadyReplicas, newStatus.ReplicaStatus)
}

func (j *JobResourceEventPostHandler) completeJob(job *domain.Job, stateExt domain.JobStateExt) {
	mInstance := &manager.JobManager{}
	jobFailed := stateExt.State == domain.JobStateFailed
	err := mInstance.CompleteJob(context.Background(), job, stateExt)
	if err != nil {
		if gerrors.Is(err, domain.ErrInvalidJobTransition) {
			// 此种情况下，已有其他complete op在执行，忽略报错
			return
		}
		zap.S().Errorf("JobResourceEventPostHandler.complteJob <jobFailed:%v> %s failed: %v", jobFailed, job, err)
		return
	}
	zap.S().Infof("JobResourceEventPostHandler.complteJob <jobFailed:%v> %s", jobFailed, job)
}

// postHandleEventDeleted 注意，本方法会遍历job中所有k8sObjs，不使用Resource字段
func (j *JobResourceEventPostHandler) postHandleEventDeleted(event *ResourceEvent) {
	for _, obj := range event.Job.Spec.K8sObjects {
		_, err := resource.Repo.Get(&obj)
		if errors.IsNotFound(err) {
			// 继续
			continue
		}
		if err == nil {
			// 没删干净，返回
			return
		}

		// 报错
		zap.S().Errorf("postHandleEventDeleted failed: resource.Repo.Get %s failed: %v", obj, err)
		return
	}

	// 至此，说明job的所有k8sObjs都已删除

	op := event.Job.Status.LatestOp
	if op.IsCompleteOp() {
		op.Status.ResourceDeleted = true
		operations.Handle(op)
	} else {
		stateExt := domain.JobStateExt{
			StateReason: "K8sResourcesDisappeared",
		}
		j.completeJob(event.Job, stateExt)
	}

	zap.S().Infof("postHandleEventDeleted %s resources deleted", op)
}
