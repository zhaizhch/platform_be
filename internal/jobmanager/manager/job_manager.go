// Package manager 实现了任务的CUD操作
package manager

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"gitlab.bjuci.io/platform-be/internal/common/mq"
	"gitlab.bjuci.io/platform-be/internal/jobmanager/cache"
	"gitlab.bjuci.io/platform-be/internal/jobmanager/controller/operations"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/domain"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/jmutil"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/repo"

	"gorm.io/gorm"
)

type (
	// JobManagerInterface 任务管理接口
	JobManagerInterface interface {
		// CreateJob 创建任务
		CreateJob(ctx context.Context, job *domain.Job) error
		// ScaleJob 扩缩容任务
		ScaleJob(ctx context.Context, job *domain.Job, newSpec *domain.JobSpec) error
		// StopJob 停止任务，停止指删除k8s资源
		StopJob(ctx context.Context, job *domain.Job) error
		// DeleteJob 删除任务，删除指删除db元数据
		// 强制指无论任务处于什么状态都删除
		DeleteJob(ctx context.Context, job *domain.Job, forced bool) error
		// CompleteJob 完成任务，指k8s中的pods进入complete阶段，须完成一些处理事项
		// stateExt 任务完成时的状态、状态原因及状态消息
		CompleteJob(ctx context.Context, job *domain.Job, stateExt domain.JobStateExt) error
		// UpdateJobForTest 更新任务状态(测试用)
		UpdateJobForTest(ctx context.Context, job *domain.Job, newState *domain.JobState, newReplicas *int32) error
	}
	// JobManager 任务管理器
	JobManager struct {
		MQ mq.PlatformMQ
	}
)

// DeleteJob implements JobManagerInterface.
func (j *JobManager) DeleteJob(ctx context.Context, job *domain.Job, forced bool) error {
	if !forced {
		return j.deleteJob(ctx, job)
	}
	return j.deleteJobForced(ctx, job)
}

// deleteJobForced 强制删除仅在删除用户等低频场景使用
func (j *JobManager) deleteJobForced(ctx context.Context, job *domain.Job) error {
	op := domain.NewOperation(&domain.OperationSpec{
		Type: domain.OperationTypeStopAndDelete,
		JobSpec: domain.JobSpec{
			JobQuotaRequestDetail: job.Spec.JobQuotaRequestDetail.GenerateReleaseRequest(),
		},
	}, job)
	if err := j.insertOperationFully(ctx, job, op, domain.JobStateStopping); err != nil {
		return err
	}

	jmutil.NotifyJobStateAsync(j.MQ, job)
	return nil
}

// deleteJob 删除任务
// 此操作只有当任务处于stopped/succeeded/failed状态，即stopJob/succeedJob/failJob操作已成功执行时才可合法执行
// 此操作的执行是同步的，会在job_operations表中插入一条delete op(phase为已成功)，然后同步删除db中任务相关的所有记录
func (j *JobManager) deleteJob(ctx context.Context, job *domain.Job) error {
	op := domain.NewOperation(&domain.OperationSpec{Type: domain.OperationTypeDelete}, job)
	op.Status.Phase = domain.OperationPhaseSucceeded

	job.Lock.Lock()
	defer job.Lock.Unlock()

	if !job.Transitable(op) {
		return domain.ErrInvalidJobTransition
	}

	oldOp := job.Status.LatestOp
	job.Status.LatestOp = op
	oldState := job.Status.State
	job.Status.State = domain.JobStateDeleted
	if err := repo.DB().Transaction(func(tx *gorm.DB) error {
		if err1 := repo.OpRepo.AddOperation(ctx, tx, op); err1 != nil {
			return err1
		}
		if err2 := repo.JobRepo.UpdateJob(ctx, tx, job); err2 != nil {
			return err2
		}
		return repo.JobRepo.DeleteJobs(ctx, tx, []*domain.Job{job})
	}); err != nil {
		job.Status.LatestOp = oldOp
		job.Status.State = oldState
	}

	cache.UnsetJob(job)

	jmutil.NotifyJobStateAsync(j.MQ, job)

	return nil
}

// StopJob implements JobManagerInterface.
func (j *JobManager) StopJob(ctx context.Context, job *domain.Job) error {
	op := domain.NewOperation(&domain.OperationSpec{
		Type: domain.OperationTypeStop,
		JobSpec: domain.JobSpec{
			JobQuotaRequestDetail: job.Spec.JobQuotaRequestDetail.GenerateReleaseRequest(),
		},
	}, job)

	if err := j.insertOperationFully(ctx, job, op, domain.JobStateStopping); err != nil {
		return err
	}

	jmutil.NotifyJobStateAsync(j.MQ, job)
	return nil
}

// CompleteJob implements JobManagerInterface.
func (j *JobManager) CompleteJob(ctx context.Context, job *domain.Job, stateExt domain.JobStateExt) error {
	opType := domain.OperationTypeSucceed
	var descriptionBytes []byte
	var err error

	if stateExt.State == domain.JobStateFailed {
		opType = domain.OperationTypeFail
		descriptionBytes, err = json.Marshal(stateExt)
		if err != nil {
			return err
		}
	}

	op := domain.NewOperation(&domain.OperationSpec{Type: opType, Description: string(descriptionBytes)}, job)
	return j.insertOperationSimply(ctx, job, op)
}

// ScaleJob implements JobManagerInterface.
func (j *JobManager) ScaleJob(ctx context.Context, job *domain.Job, newSpec *domain.JobSpec) error {
	op := domain.NewOperation(&domain.OperationSpec{Type: domain.OperationTypeScale, JobSpec: *newSpec}, job)
	if err := j.insertOperationSimply(ctx, job, op); err != nil {
		return err
	}
	jmutil.NotifyJobStateAsync(j.MQ, job)
	return nil
}

// CreateJob implements JobManagerInterface.
func (j *JobManager) CreateJob(ctx context.Context, job *domain.Job) error {
	op := domain.NewOperation(&domain.OperationSpec{Type: domain.OperationTypeStart, JobSpec: job.Spec}, job)
	job.Status.LatestOp = op

	if err := repo.DB().Transaction(func(tx *gorm.DB) error {
		if err := repo.OpRepo.AddOperation(ctx, tx, job.Status.LatestOp); err != nil {
			return err
		}
		return repo.JobRepo.AddJob(ctx, tx, job)
	}); err != nil {
		return err
	}
	cache.SetJob(job)
	jmutil.NotifyJobStateAsync(j.MQ, job)
	operations.Handle(job.Status.LatestOp)
	return nil
}

// IsErrDuplicateJobID 用于判断err是否重复任务ID
func IsErrDuplicateJobID(err error) bool {
	return errors.Is(err, gorm.ErrDuplicatedKey) ||
		errors.Is(err, gorm.ErrCheckConstraintViolated) ||
		strings.Contains(strings.ToLower(err.Error()), "constraint")
}

func (j *JobManager) insertOperationFully(
	ctx context.Context,
	job *domain.Job,
	op *domain.JobOperation,
	newJobState domain.JobState,
) error {
	return j.insertOperation(ctx, job, op, &newJobState)
}

func (j *JobManager) insertOperation(
	ctx context.Context,
	job *domain.Job,
	op *domain.JobOperation,
	newJobState *domain.JobState,
) error {
	job.Lock.Lock()
	defer job.Lock.Unlock()

	oldOp := job.Status.LatestOp
	oldState := job.Status.State
	if !job.Transitable(op) {
		return domain.ErrInvalidJobTransition
	}

	job.Status.LatestOp = op
	if newJobState != nil {
		job.Status.State = *newJobState
	}
	if err := repo.DB().Transaction(func(tx *gorm.DB) error {
		if err := repo.OpRepo.AddOperation(ctx, tx, op); err != nil {
			return err
		}
		if err := repo.JobRepo.UpdateJob(ctx, tx, job); err != nil {
			return err
		}
		if !oldOp.Finished() {
			if err := repo.OpRepo.ObsoleteOperation(ctx, tx, oldOp); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		job.Status.LatestOp = oldOp
		job.Status.State = oldState
		return err
	}
	if !oldOp.Finished() {
		oldOp.Status.Phase = domain.OperationPhaseObsolete
	}
	operations.Handle(op)
	return nil
}

func (j *JobManager) insertOperationSimply(ctx context.Context, job *domain.Job, op *domain.JobOperation) error {
	return j.insertOperation(ctx, job, op, nil)
}

// UpdateJobForTest implements JobManagerInterface.
func (j *JobManager) UpdateJobForTest(ctx context.Context,
	job *domain.Job,
	newState *domain.JobState,
	newReplicas *int32,
) error {
	job.Lock.Lock()
	defer job.Lock.Unlock()

	oldStatus := job.Status
	if err := repo.DB().Transaction(func(tx *gorm.DB) error {
		if newState != nil {
			job.Status.State = *newState
		}
		if newReplicas != nil {
			job.Status.ReadyReplicas = *newReplicas
		}
		if err := repo.JobRepo.UpdateJob(ctx, tx, job); err != nil {
			return err
		}
		return nil
	}); err != nil {
		job.Status = oldStatus
		return err
	}
	if newState != nil {
		jmutil.NotifyJobStateAsync(j.MQ, job)
	}
	if newReplicas != nil {
		jmutil.NotifyJobReplicasAsync(j.MQ, job)
	}
	return nil
}

var _ JobManagerInterface = new(JobManager)
