package manager

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/storagemanager/dbmodel"

	"go.uber.org/zap"
)

// recoverPending is the failover entry point: it scans the storage_task
// table for every row that has NOT reached a terminal status and re-enqueues
// each id so the worker pool continues processing from where the previous
// incarnation left off.
//
// Both CREATE and DELETE tasks are re-enqueued using their original
// operation type. A CREATE that was interrupted mid-flight will be retried
// (os.Mkdir is effectively idempotent when we treat an existing directory
// as success at a higher layer), and a DELETE that was interrupted mid-
// flight will be retried - which matches the requirement that unfinished
// records be re-attempted on failover.
func (m *Manager) recoverPending(_ context.Context) error {
	recoverable := []dbmodel.Status{
		dbmodel.StatusPending,
		dbmodel.StatusProcessing,
	}
	tasks, err := m.accessor.ListByStatuses(m.db, recoverable)
	if err != nil {
		return err
	}
	if len(tasks) == 0 {
		zap.S().Infow("no unfinished directory tasks to recover")
		return nil
	}

	var createCount, deleteCount int
	for _, task := range tasks {
		// Re-enqueue through the rate-limited queue: if a worker crashed
		// in a tight loop previously, the limiter still prevents us from
		// thundering after recovery.
		m.queue.AddRateLimited(task.ID)
		switch task.Op {
		case dbmodel.OpCreate:
			createCount++
		case dbmodel.OpDelete:
			deleteCount++
		}
	}
	zap.S().Infow("recovered unfinished directory tasks on failover",
		"total", len(tasks),
		"create", createCount,
		"delete", deleteCount)
	return nil
}
