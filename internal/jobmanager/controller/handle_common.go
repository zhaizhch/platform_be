package controller

import (
	"context"
	"errors"
	"sync"

	"gitlab.bjuci.io/platform-be/internal/common/mq"
	"gitlab.bjuci.io/platform-be/internal/common/retryhandler"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/domain"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/repo"

	"gorm.io/gorm"
)

type (
	// CommonOpHandler 共享操作处理器
	CommonOpHandler struct {
		// MQ 消息队列
		MQ mq.PlatformMQ
	}
)

// ErrOperationObsolete 任务操作废弃错误
var ErrOperationObsolete = errors.New("job operation obsoleted")

// ErrJobStateChanged 任务状态已改变错误
var ErrJobStateChanged = errors.New("job state changed")

// HandleWithRetry op重试方法，同步等待重试完成
// 若失败，返回最后一次失败的error
func (handler *CommonOpHandler) HandleWithRetry(op *domain.JobOperation, retryF func() error) (err error) {
	errors.Is(err, err)
	wg := sync.WaitGroup{}
	wg.Add(1)
	retryhandler.AddReq(retryhandler.Apply(func() error {
		return retryF()
	},
		retryhandler.Attempts(3),
		retryhandler.Key(op.String()),
		retryhandler.RetryIf(func(err1 error) bool {
			// 每次执行出错总会调用RetryIf，因此可以在此捕获最后一个err
			err = err1
			// 操作被废弃则不用继续重试
			return !errors.Is(err1, ErrOperationObsolete)
		}),
		retryhandler.AfterFail(func() error {
			wg.Done()
			return nil
		}),
		retryhandler.AfterSucceed(func() {
			// 成功则将error清空
			err = nil
			wg.Done()
		}),
	))
	wg.Wait()
	return err
}

// IsErrObsolete 此错误是不是操作废弃错误
func (handler *CommonOpHandler) IsErrObsolete(err error) bool {
	return errors.Is(err, ErrOperationObsolete)
}

// UpdateStatusWithJobLock 更新任务状态并加锁
func (handler *CommonOpHandler) UpdateStatusWithJobLock(
	op *domain.JobOperation,
	jobF func(job *domain.Job),
	opStatusF func(opStatus *domain.OperationStatus),
) (err error) {
	job := op.Metadata.Job
	job.Lock.Lock()
	defer job.Lock.Unlock()

	if op.Obsoleted() {
		return ErrOperationObsolete
	}

	err = handler.UpdateStatusTx(op, jobF, opStatusF)
	return err
}

// UpdateStatusTx 同时变更缓存和db中任务的状态
// 调用本方法前先对job加锁
func (handler *CommonOpHandler) UpdateStatusTx(
	op *domain.JobOperation,
	jobF func(job *domain.Job),
	opStatusF func(opStatus *domain.OperationStatus),
) (err error) {
	job := op.Metadata.Job
	oldJobStatus := job.Status
	oldJobSpec := job.Spec
	oldOpStatus := op.Status

	defer func() {
		if err != nil {
			job.Status = oldJobStatus
			job.Spec = oldJobSpec
			op.Status = oldOpStatus
		}
	}()

	ctx := context.Background()
	if err := repo.DB().Transaction(func(tx *gorm.DB) error {
		if jobF != nil {
			jobF(job)
			if err1 := repo.JobRepo.UpdateJob(ctx, tx, job); err1 != nil {
				return err1
			}
		}
		if opStatusF != nil {
			opStatusF(&op.Status)
			if err2 := repo.OpRepo.UpdateOperation(ctx, tx, op); err2 != nil {
				return err2
			}
		}
		return nil
	}); err != nil {
		return err
	}

	return nil
}
