package operations

import (
	"context"
	"time"

	"gitlab.bjuci.io/platform-be/internal/jobmanager/cache"
	"gitlab.bjuci.io/platform-be/internal/jobmanager/controller"
	"gitlab.bjuci.io/platform-be/internal/jobmanager/controller/scheduler"
	"gitlab.bjuci.io/platform-be/internal/jobmanager/resource"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/domain"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/jmutil"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/repo"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

type (
	stopOpHandler struct {
		controller.CommonOpHandler
		andDelete bool
	}
)

// Handle implements OpHandlerInterface.
func (s *stopOpHandler) Handle(op *domain.JobOperation) {
	if !op.Status.Executed {
		if !s.execute(op) {
			return
		}
	}

	// resource controller发现资源清空后设置ResourceDeleted = true，进入此过程
	if !op.Status.Scheduled {
		if op.Status.ResourceDeleted && !op.Status.PassSched {
			s.schedule(op)
			return
		}
		if op.Status.PassSched {
			s.postScheduled(op)
		}
	}

	if op.Status.Scheduled && s.andDelete {
		s.deleteJob(op)
	}
}

func (s *stopOpHandler) schedule(op *domain.JobOperation) {
	job := op.Metadata.Job
	job.Lock.Lock()
	defer job.Lock.Unlock()

	if op.Obsoleted() {
		zap.S().Infof("stopOpHandler.schedule %s obsolete", op)
		return
	}

	if scheduler.ScheduleJobOperation(op) {
		zap.S().Infof("stopOpHandler.schedule %s ok", op)
	}
}

func (s *stopOpHandler) deleteJob(op *domain.JobOperation) {
	if err := s.HandleWithRetry(op, func() error {
		return s.doDeleteJob(op)
	}); err != nil {
		if s.IsErrObsolete(err) {
			zap.S().Infof("stopOpHandler.finishOp %s obsolete", op)
			return
		}
		zap.S().Errorf("stopOpHandler.finishOp %s failed: %v", op, err)
		// 落库失败，直接返回，等待db可用
		return
	}

	cache.UnsetJob(op.Metadata.Job)

	jmutil.NotifyJobStateAsync(s.MQ, op.Metadata.Job)

	zap.S().Infof("stopOpHandler.finishOp %s ok", op)
}

func (s *stopOpHandler) doDeleteJob(op *domain.JobOperation) error {
	job := op.Metadata.Job
	job.Lock.Lock()
	defer job.Lock.Unlock()

	if op.Obsoleted() {
		return controller.ErrOperationObsolete
	}

	var err error

	oldOpPhase := op.Status.Phase
	oldState := job.Status.State

	defer func() {
		if err != nil {
			op.Status.Phase = oldOpPhase
			job.Status.State = oldState
		}
	}()

	ctx := context.Background()
	err = repo.DB().Transaction(func(tx *gorm.DB) error {
		op.Status.Phase = domain.OperationPhaseSucceeded
		if err1 := repo.OpRepo.UpdateOperation(ctx, tx, op); err1 != nil {
			return err1
		}
		job.Status.State = domain.JobStateDeleted
		if err2 := repo.JobRepo.UpdateJob(ctx, tx, job); err2 != nil {
			return err2
		}
		return repo.JobRepo.DeleteJobs(ctx, tx, []*domain.Job{job})
	})

	return err
}

func (s *stopOpHandler) postScheduled(op *domain.JobOperation) {
	if err := s.HandleWithRetry(op, func() error {
		return s.doPostScheduled(op)
	}); err != nil {
		if s.IsErrObsolete(err) {
			zap.S().Infof("stopOpHandler.postScheduled %s obsolete", op)
			return
		}
		zap.S().Errorf("stopOpHandler.postScheduled %s failed: %v", op, err)
		// 落库失败，直接返回，等待db可用
		return
	}

	jmutil.NotifyJobStateAsync(s.MQ, op.Metadata.Job)

	zap.S().Infof("stopOpHandler.postScheduled %s ok", op)
}

func (s *stopOpHandler) doPostScheduled(op *domain.JobOperation) error {
	job := op.Metadata.Job
	job.Lock.Lock()
	defer job.Lock.Unlock()

	if op.Obsoleted() {
		return controller.ErrOperationObsolete
	}

	now := time.Now()

	var opStatusF func(opStatus *domain.OperationStatus)
	// 若op类型是StopAndDelete，此时op还没有成功
	if s.andDelete {
		opStatusF = func(opStatus *domain.OperationStatus) {
			opStatus.Scheduled = true
			opStatus.ScheduledAt = &now
		}
	} else {
		opStatusF = func(opStatus *domain.OperationStatus) {
			opStatus.Scheduled = true
			opStatus.ScheduledAt = &now
			opStatus.Phase = domain.OperationPhaseSucceeded
		}
	}
	return s.UpdateStatusTx(op,
		func(job *domain.Job) {
			job.Status.State = domain.JobStateStopped
			job.Status.FinishedAt = &now
		},
		opStatusF,
	)
}

// 删除操作的执行不考虑回滚：
// 大概率是k8s不可用，等待故障恢复即可
func (s *stopOpHandler) execute(op *domain.JobOperation) (ok bool) {
	if err := s.HandleWithRetry(op, func() error {
		return s.doExecution(op)
	}); err != nil {
		if s.IsErrObsolete(err) {
			zap.S().Infof("stopOpHandler.doExecution %s obsolete", op)
			return false
		}

		// 已失败
		zap.S().Errorf("stopOpHandler.doExecution %s failed: %v", op, err)
		return false
	}

	// todo: jxw: send mq async

	zap.S().Infof("stopOpHandler.doExecution %s ok", op)
	return true
}

func (s *stopOpHandler) doExecution(op *domain.JobOperation) error {
	job := op.Metadata.Job
	job.Lock.Lock()
	defer job.Lock.Unlock()

	if op.Obsoleted() {
		return controller.ErrOperationObsolete
	}

	if affectedResources, err := resource.Repo.DeleteJobResources(context.Background(), job.Spec.K8sObjects); err != nil {
		return err
	} else if affectedResources == 0 {
		op.Status.ResourceDeleted = true
	}

	now := time.Now()
	return s.UpdateStatusTx(op, nil, func(opStatus *domain.OperationStatus) {
		opStatus.Executed = true
		opStatus.ExecutedAt = &now
	})
}

var _ OpHandlerInterface = new(stopOpHandler)
