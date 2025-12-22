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
	startOpHandler struct {
		controller.CommonOpHandler
	}
)

// Handle implements OpHandlerInterface.
func (s *startOpHandler) Handle(op *domain.JobOperation) {
	if !op.Status.Scheduled {
		if !op.Status.PassSched {
			// 初始状态
			s.schedule(op)
			return
		}
		// scheduler调度完成后，将op入列，进入这里
		if s.postScheduled(op) {
			// 成功后继续
			s.execute(op)
		}
		return
	}

	// 故障恢复，可能进入此状态
	if !op.Status.Executed {
		s.execute(op)
		return
	}

	// resource controller将op入列，进入这里
	if !op.Finished() {
		if op.Status.Started {
			s.postStartedAndFinish(op)
			return
		}
	}
	// 故障恢复，可能直接到这里
}

func (s *startOpHandler) schedule(op *domain.JobOperation) {
	job := op.Metadata.Job
	job.Lock.Lock()
	defer job.Lock.Unlock()

	if op.Obsoleted() {
		zap.S().Infof("startOpHandler.schedule %s obsolete", op)
		return
	}

	if scheduler.ScheduleJobOperation(op) {
		zap.S().Infof("startOpHandler.schedule %s ok", op)
	}
}

func (s *startOpHandler) postScheduled(op *domain.JobOperation) (ok bool) {
	if err := s.HandleWithRetry(op, func() error {
		now := time.Now()
		return s.UpdateStatusWithJobLock(op,
			func(job *domain.Job) {
				job.Status.State = domain.JobStateScheduled
				job.Status.StateReason = "" // 清空state reason
				job.Status.StartedAt = &now
			},
			func(opStatus *domain.OperationStatus) {
				opStatus.Scheduled = true
				opStatus.ScheduledAt = &now
			})
	}); err != nil {
		if s.IsErrObsolete(err) {
			zap.S().Infof("startOpHandler.postScheduled %s obsolete", op)
			return false
		}
		zap.S().Errorf("startOpHandler.postScheduled %s failed: %v", op, err)
		// 落库失败，直接返回，等待db可用
		return false
	}

	jmutil.NotifyJobStateAsync(s.MQ, op.Metadata.Job)

	zap.S().Infof("startOpHandler.postScheduled %s ok", op)
	return true
}

func (s *startOpHandler) rollBackOp(op *domain.JobOperation, err error) {
	if err := s.HandleWithRetry(op, func() error {
		return s.doRollBackOp(op, err)
	}); err != nil {
		if s.IsErrObsolete(err) {
			zap.S().Infof("startOpHandler.rollBackOp %s obsolete", op)
			return
		}
		zap.S().Errorf("startOpHandler.rollBackOp %s failed: %v", op, err)
		return
	}

	jmutil.NotifyJobStateAsync(s.MQ, op.Metadata.Job)

	zap.S().Infof("startOpHandler.rollBackOp %s ok", op)
}

func (s *startOpHandler) doRollBackOp(op *domain.JobOperation, err error) error {
	job := op.Metadata.Job
	job.Lock.Lock()
	defer job.Lock.Unlock()

	if op.Obsoleted() {
		return controller.ErrOperationObsolete
	}

	if _, err := resource.Repo.DeleteJobResources(context.Background(), op.Spec.K8sObjects); err != nil {
		return err
	}

	if err := scheduler.ReleaseJobQuota(op); err != nil {
		return err
	}

	now := time.Now()
	return s.UpdateStatusTx(op, func(job *domain.Job) {
		job.Status.State = domain.JobStateFailed
		job.Status.StateReason = "StartJobFailed"
		job.Status.StateMessage = err.Error()
		job.Status.FinishedAt = &now
	}, func(opStatus *domain.OperationStatus) {
		opStatus.Phase = domain.OperationPhaseFailed
		opStatus.PhaseReason = "StartJobFailed"
		opStatus.PhaseMessage = err.Error()
	})
}

func (s *startOpHandler) execute(op *domain.JobOperation) {
	if err := s.HandleWithRetry(op, func() error {
		return s.doExecution(op)
	}); err != nil {
		if s.IsErrObsolete(err) {
			zap.S().Infof("startOpHandler.doExecution %s obsolete", op)
			return
		}

		// 已失败
		zap.S().Errorf("startOpHandler.doExecution %s failed: %v", op, err)
		// 回滚操作
		s.rollBackOp(op, err)
		return
	}

	jmutil.NotifyJobStateAsync(s.MQ, op.Metadata.Job)

	zap.S().Infof("startOpHandler.doExecution %s ok", op)
}

func (s *startOpHandler) doExecution(op *domain.JobOperation) error {
	job := op.Metadata.Job
	job.Lock.Lock()
	defer job.Lock.Unlock()

	if op.Obsoleted() {
		return controller.ErrOperationObsolete
	}

	if err := resource.Repo.CreateJobResources(context.Background(), job, op.Spec.K8sObjects); err != nil {
		return err
	}

	now := time.Now()
	return s.UpdateStatusTx(op, func(job *domain.Job) {
		job.Status.State = domain.JobStateStarting
	}, func(opStatus *domain.OperationStatus) {
		opStatus.Executed = true
		opStatus.ExecutedAt = &now
	})
}

// 1. 设置job状态为running
// 2. 设置op状态为finished
// 3. send mq async
func (s *startOpHandler) postStartedAndFinish(op *domain.JobOperation) {
	if err := s.HandleWithRetry(op, func() error {
		return s.UpdateStatusWithJobLock(op,
			func(job *domain.Job) {
				job.Status.State = domain.JobStateRunning
			},
			func(opStatus *domain.OperationStatus) {
				opStatus.Phase = domain.OperationPhaseSucceeded
			})
	}); err != nil {
		if s.IsErrObsolete(err) {
			zap.S().Infof("startOpHandler.postStarted %s obsolete", op)
			return
		}
		zap.S().Errorf("startOpHandler.postStarted %s failed: %v", op, err)
		// 落库失败，直接返回，等待db可用
		return
	}

	jmutil.NotifyJobStateAsync(s.MQ, op.Metadata.Job)

	zap.S().Infof("startOpHandler.postStarted %s ok", op)
}

var _ OpHandlerInterface = new(startOpHandler)
