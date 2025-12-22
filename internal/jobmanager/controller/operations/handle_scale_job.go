package operations

import (
	"context"
	"time"

	"gitlab.bjuci.io/platform-be/internal/jobmanager/controller"
	"gitlab.bjuci.io/platform-be/internal/jobmanager/controller/scheduler"
	"gitlab.bjuci.io/platform-be/internal/jobmanager/resource"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/domain"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/jmutil"

	"go.uber.org/zap"
)

type (
	scaleOpHandler struct {
		controller.CommonOpHandler
	}
)

// Handle implements OpHandlerInterface.
func (s *scaleOpHandler) Handle(op *domain.JobOperation) {
	if !op.Status.Scheduled {
		if !op.Status.PassSched {
			// 初始状态
			s.schedule(op)
			return
		}
		// scheduler调度完成后，将op入列，进入这里
		if !s.postScheduled(op) {
			return
		}
		// 成功后继续执行execute
	}

	// 故障恢复，可能进入此状态
	if !op.Status.Executed {
		s.executeAndFinish(op)
	}
}

func (s *scaleOpHandler) schedule(op *domain.JobOperation) {
	job := op.Metadata.Job
	job.Lock.Lock()
	defer job.Lock.Unlock()

	if op.Obsoleted() {
		zap.S().Infof("scaleOpHandler.schedule %s obsolete", op)
		return
	}

	if scheduler.ScheduleJobOperation(op) {
		zap.S().Infof("scaleOpHandler.schedule %s ok", op)
	}
}

func (s *scaleOpHandler) postScheduled(op *domain.JobOperation) (ok bool) {
	if err := s.HandleWithRetry(op, func() error {
		now := time.Now()
		return s.UpdateStatusWithJobLock(op,
			func(job *domain.Job) {
				job.Spec.JobQuotaRequestDetail = op.Spec.JobSpec.JobQuotaRequestDetail
			},
			func(opStatus *domain.OperationStatus) {
				opStatus.Scheduled = true
				opStatus.ScheduledAt = &now
			})
	}); err != nil {
		if s.IsErrObsolete(err) {
			zap.S().Infof("scaleOpHandler.postScheduled %s obsolete", op)
			return false
		}
		zap.S().Errorf("scaleOpHandler.postScheduled %s failed: %v", op, err)
		// 落库失败，直接返回，等待db可用
		return false
	}

	jmutil.NotifyJobStateAsync(s.MQ, op.Metadata.Job)

	zap.S().Infof("scaleOpHandler.postScheduled %s ok", op)
	return true
}

// 扩缩容操作的执行不考虑回滚：
// 大概率是k8s不可用，等待故障恢复即可
func (s *scaleOpHandler) executeAndFinish(op *domain.JobOperation) {
	if err := s.HandleWithRetry(op, func() error {
		return s.doExecutionAndFinish(op)
	}); err != nil {
		if s.IsErrObsolete(err) {
			zap.S().Infof("scaleOpHandler.doExecution %s obsolete", op)
			return
		}

		// 已失败
		zap.S().Errorf("scaleOpHandler.doExecution %s failed: %v", op, err)
		return
	}

	jmutil.NotifyJobStateAsync(s.MQ, op.Metadata.Job)

	zap.S().Infof("scaleOpHandler.doExecution %s ok", op)
}

func (s *scaleOpHandler) doExecutionAndFinish(op *domain.JobOperation) error {
	job := op.Metadata.Job
	job.Lock.Lock()
	defer job.Lock.Unlock()

	if op.Obsoleted() {
		return controller.ErrOperationObsolete
	}

	if err := resource.Repo.UpdateJobResources(context.Background(), job, job.Spec.K8sObjects, op.Spec.K8sObjects); err != nil {
		return err
	}

	now := time.Now()
	return s.UpdateStatusTx(op, func(job *domain.Job) {
		job.Spec.K8sObjects = op.Spec.JobSpec.K8sObjects
	}, func(opStatus *domain.OperationStatus) {
		opStatus.Executed = true
		opStatus.ExecutedAt = &now
		opStatus.Phase = domain.OperationPhaseSucceeded
	})
}

var _ OpHandlerInterface = new(scaleOpHandler)
