package manager

import (
	"errors"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/storagemanager/dbmodel"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// worker is the long-running loop each goroutine in the pool executes.
// It pops ids off the queue and delegates to processTask; on retryable
// failure the item is re-queued through the rate limiter.
func (m *Manager) worker(id int) {
	zap.S().Infow("storage manager worker start", "worker", id)
	for m.processNext() {
	}
	zap.S().Infow("storage manager worker stopped", "worker", id)
}

// processNext pops one id and processes it, returning false once the queue
// has been shut down so the caller loop can exit cleanly.
func (m *Manager) processNext() bool {
	taskID, shutdown := m.queue.Get()
	if shutdown {
		return false
	}
	defer m.queue.Done(taskID)

	requeue, err := m.processTask(taskID)
	switch {
	case err == nil && !requeue:
		// Success (or the task is already in a terminal state): forget so
		// that the rate limiter is reset for any future re-submission of
		// the same id.
		m.queue.Forget(taskID)
	case requeue:
		// Retryable failure: schedule a retry via the rate limiter. The
		// per-attempt delay grows exponentially up to the limiter cap.
		m.queue.AddRateLimited(taskID)
	default:
		// Non-retryable failure (already persisted as "failed" by
		// processTask). Forget so we don't accumulate limiter state.
		m.queue.Forget(taskID)
	}
	return true
}

// processTask runs a single task through the state machine and returns
// (requeue, err):
//   - requeue=true  means "retryable failure, please AddRateLimited me".
//   - requeue=false with err==nil means "done, nothing more to do".
//   - requeue=false with err!=nil means "terminal failure, already persisted".
func (m *Manager) processTask(taskID types.UUID) (bool, error) {
	task, err := m.accessor.Get(m.db, taskID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			zap.S().Warnw("directory task no longer exists, dropping",
				"task_id", taskID)
			return false, nil
		}
		zap.S().Errorw("load directory task failed, will retry",
			"task_id", taskID, "error", err)
		return true, err
	}
	// A caller may have cancelled the task while it was sitting in the
	// queue; honour that and exit without touching the filesystem.
	if task.Status.IsTerminal() {
		return false, nil
	}

	// Enforce per-path serial execution: any earlier non-terminal task on
	// the same path (by created_at, then id) must run first. Defer and
	// requeue without taking the path lock in DB (still pending).
	prior, err := m.accessor.HasPriorNonTerminalTaskOnPath(m.db, task.Path, task.ID, task.CreatedAt)
	if err != nil {
		zap.S().Errorw("check prior path task failed, will retry",
			"task_id", task.ID, "path", task.Path, "error", err)
		return true, err
	}
	if prior {
		zap.S().Debugw("directory task defers, older task on same path not finished",
			"task_id", task.ID, "path", task.Path, "op", task.Op)
		return true, nil
	}

	// Flip to processing so observers can distinguish "queued" from
	// "in flight". On failure, requeue: do not start fs until this persists.
	if err := m.accessor.UpdateStatus(m.db, task.ID, dbmodel.StatusProcessing,
		task.RetryCount, task.LastError, nil); err != nil {
		zap.S().Errorw("mark task processing failed, will retry",
			"task_id", task.ID, "error", err)
		return true, err
	}

	// Perform the filesystem operation.
	opErr := m.execute(task)
	if opErr == nil {
		now := time.Now()
		if err := m.accessor.UpdateStatus(m.db, task.ID, dbmodel.StatusSucceeded,
			task.RetryCount, "", &now); err != nil {
			// DB write failed even though the filesystem op succeeded. We
			// retry so the state eventually converges; the filesystem op
			// itself is idempotent (Mkdir / RemoveAll).
			zap.S().Errorw("persist succeeded status failed, will retry",
				"task_id", task.ID, "error", err)
			return true, err
		}
		zap.S().Infow("directory task succeeded",
			"task_id", task.ID, "op", task.Op, "path", task.Path,
			"retries", task.RetryCount)
		return false, nil
	}

	// Failure path.
	task.RetryCount++
	if task.RetryCount >= task.MaxRetries {
		now := time.Now()
		if err := m.accessor.UpdateStatus(m.db, task.ID, dbmodel.StatusFailed,
			task.RetryCount, opErr.Error(), &now); err != nil {
			zap.S().Errorw("persist terminal failed status failed, will retry",
				"task_id", task.ID, "error", err)
			return true, err
		}
		zap.S().Errorw("directory task exhausted retries",
			"task_id", task.ID, "op", task.Op, "path", task.Path,
			"retries", task.RetryCount, "error", opErr)
		return false, opErr
	}
	if err := m.accessor.UpdateStatus(m.db, task.ID, dbmodel.StatusPending,
		task.RetryCount, opErr.Error(), nil); err != nil {
		zap.S().Errorw("persist retry status failed, will retry",
			"task_id", task.ID, "error", err)
		return true, err
	}
	zap.S().Warnw("directory task failed, will retry",
		"task_id", task.ID, "op", task.Op, "path", task.Path,
		"retry_count", task.RetryCount, "error", opErr)
	return true, opErr
}

// execute invokes the underlying filesystem for the task's operation type.
func (m *Manager) execute(task *dbmodel.StorageTask) error {
	switch task.Op {
	case dbmodel.OpCreate:
		return m.fs.CreateDirectory(task.Path)
	case dbmodel.OpDelete:
		return m.fs.RemoveDirectoryAsync(task.Path)
	default:
		// Should never happen: the op is validated on enqueue and the
		// schema is constrained, but guard against bit-rot regardless.
		return errors.New("unknown directory task op: " + string(task.Op))
	}
}
