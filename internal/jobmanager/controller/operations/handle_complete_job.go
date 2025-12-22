package operations

import (
	"context"
	"encoding/json"
	"time"

	"gitlab.bjuci.io/platform-be/internal/jobmanager/controller"
	"gitlab.bjuci.io/platform-be/internal/jobmanager/controller/scheduler"
	"gitlab.bjuci.io/platform-be/internal/jobmanager/resource"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/domain"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/jmutil"

	"go.uber.org/zap"
)

const (
	// CompleteOpTypeSucceed 任务成功
	CompleteOpTypeSucceed completeOpType = 0
	// CompleteOpTypeFail 任务失败
	CompleteOpTypeFail completeOpType = 1
)

type (
	completeOpType int32

	completeOpHandler struct {
		controller.CommonOpHandler
		CompleteOpType completeOpType
	}
)

// Handle implements OpHandlerInterface.
func (s *completeOpHandler) Handle(op *domain.JobOperation) {
	if !op.Status.Executed {
		if !s.execute(op) {
			return
		}
	}

	// resource controller发现资源清空后设置ResourceDeleted = true，进入此过程
	if !op.Finished() {
		if op.Status.ResourceDeleted {
			s.postResourceDeletedAndFinish(op)
		}
	}
}

func (s *completeOpHandler) postResourceDeletedAndFinish(op *domain.JobOperation) {
	if err := s.HandleWithRetry(op, func() error {
		return s.doPostResourceDeletedAndFinish(op)
	}); err != nil {
		if s.IsErrObsolete(err) {
			zap.S().Infof("completeOpHandler.postScheduled %s obsolete", op)
			return
		}
		zap.S().Errorf("completeOpHandler.postScheduled %s failed: %v", op, err)
		// 落库失败，直接返回，等待db可用
		return
	}

	jmutil.NotifyJobStateAsync(s.MQ, op.Metadata.Job)

	zap.S().Infof("completeOpHandler.postScheduled %s ok", op)
}

func (s *completeOpHandler) doPostResourceDeletedAndFinish(op *domain.JobOperation) error {
	job := op.Metadata.Job
	job.Lock.Lock()
	defer job.Lock.Unlock()

	if op.Obsoleted() {
		return controller.ErrOperationObsolete
	}

	if err := scheduler.ReleaseJobQuota(op); err != nil {
		return err
	}

	var stateExt domain.JobStateExt
	if op.Spec.Type == domain.OperationTypeFail && op.Spec.Description != "" {
		if err := json.Unmarshal([]byte(op.Spec.Description), &stateExt); err != nil {
			return err
		}
	}

	now := time.Now()
	return s.UpdateStatusTx(op,
		func(job *domain.Job) {
			job.Status.State = s.JobCompleteState()
			job.Status.StateReason = stateExt.StateReason
			job.Status.StateMessage = stateExt.StateMessage
			job.Status.FinishedAt = &now
		},
		func(opStatus *domain.OperationStatus) {
			opStatus.Scheduled = true
			opStatus.ScheduledAt = &now
			opStatus.Phase = domain.OperationPhaseSucceeded
		})
}

// complete操作的执行不考虑回滚：
// 大概率是k8s不可用，等待故障恢复即可
func (s *completeOpHandler) execute(op *domain.JobOperation) (ok bool) {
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

	// 仅操作状态改变，任务状态没变，不发消息

	zap.S().Infof("stopOpHandler.doExecution %s ok", op)
	return true
}

func (s *completeOpHandler) JobCompleteState() domain.JobState {
	switch s.CompleteOpType {
	case CompleteOpTypeFail:
		return domain.JobStateFailed
	case CompleteOpTypeSucceed:
		return domain.JobStateSucceeded
	default:
		panic("completeOpHandler.CompleteOpType not supported")
	}
}

func (s *completeOpHandler) doExecution(op *domain.JobOperation) (err error) {
	job := op.Metadata.Job
	job.Lock.Lock()
	defer job.Lock.Unlock()

	if op.Obsoleted() {
		return controller.ErrOperationObsolete
	}

	// 仅当任务成功结束时删除k8s资源，任务失败时保留资源用于排查问题
	var affectedResources int
	if s.CompleteOpType == CompleteOpTypeSucceed {
		affectedResources, err = resource.Repo.DeleteJobResources(context.Background(), job.Spec.K8sObjects)
		if err != nil {
			return err
		}
	}

	// 若不需要等待k8s资源已清除的事件，直接将ResourceDeleted标志位设为true
	if s.CompleteOpType == CompleteOpTypeFail || affectedResources == 0 {
		op.Status.ResourceDeleted = true
	}

	now := time.Now()
	return s.UpdateStatusTx(op, nil, func(opStatus *domain.OperationStatus) {
		opStatus.Executed = true
		opStatus.ExecutedAt = &now
	})
}

var _ OpHandlerInterface = new(completeOpHandler)
