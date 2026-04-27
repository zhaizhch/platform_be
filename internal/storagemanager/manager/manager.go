// Package manager implements the async directory task pipeline for the
// storage manager module.
//
// The pipeline is:
//
//  1. A caller submits a create / delete request via grpc.
//  2. The service persists a DirectoryTask row in status=pending, enqueues
//     its id into a rate-limited workqueue, and returns the id immediately.
//  3. A pool of workers drains the queue. For each item they only proceed
//     when there is no older (created_at, id) non-terminal task on the same
//     path, then flip the row to "processing" and invoke the filesystem.
//     Status persistence failures requeue the task. Retries re-use pending
//     with an incremented retry_count.
//  4. When the retry budget is exhausted the task is moved to terminal
//     status "failed".
//
// On service startup Recover() scans the DB for all tasks whose status is
// not terminal and pushes them back into the queue so that processing
// continues transparently across failover.
package manager

import (
	"context"
	"fmt"
	"sync"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/storagemanager/dbmodel"
	"gitlab.bjuci.io/platform-be/internal/storagemanager/filesystem"

	"go.uber.org/zap"
	"gorm.io/gorm"
	"k8s.io/apimachinery/pkg/util/wait"
	"k8s.io/client-go/util/workqueue"
)

// Options configures the Manager. Zero values fall back to sensible defaults.
type Options struct {
	// WorkerNum is the number of concurrent workers draining the queue.
	WorkerNum int
	// DefaultMaxRetries overrides the default retry budget used when a task
	// is created without an explicit one.
	DefaultMaxRetries int32
}

// defaults applied when the caller leaves fields zero-valued.
const (
	defaultWorkerNum = 4
)

// Manager owns the workqueue, workers and the filesystem used to perform
// directory operations.
type Manager struct {
	db       *gorm.DB
	fs       filesystem.FileSystem
	accessor dbmodel.Accessor

	queue             workqueue.TypedRateLimitingInterface[types.UUID]
	workerNum         int
	defaultMaxRetries int32

	startOnce sync.Once
	stopCh    chan struct{}
}

// NewManager constructs a Manager. Callers must invoke Start() exactly once
// before enqueueing work; Start() also performs failover recovery.
func NewManager(db *gorm.DB, fs filesystem.FileSystem, opts Options) *Manager {
	workerNum := opts.WorkerNum
	if workerNum <= 0 {
		workerNum = defaultWorkerNum
	}
	maxRetries := opts.DefaultMaxRetries
	if maxRetries <= 0 {
		maxRetries = dbmodel.DefaultMaxRetries
	}
	queue := workqueue.NewTypedRateLimitingQueue(
		workqueue.DefaultTypedControllerRateLimiter[types.UUID](),
	)
	return &Manager{
		db:                db,
		fs:                fs,
		accessor:          dbmodel.NewAccessor(),
		queue:             queue,
		workerNum:         workerNum,
		defaultMaxRetries: maxRetries,
		stopCh:            make(chan struct{}),
	}
}

// Start boots the worker pool and performs failover recovery of unfinished
// tasks that were persisted by a previous incarnation of the service.
//
// It is safe to call Start() multiple times; subsequent calls are no-ops.
func (m *Manager) Start(ctx context.Context) error {
	var startErr error
	m.startOnce.Do(func() {
		// 1. Recover any unfinished tasks from DB before accepting new work
		//    so that the workqueue is hot-primed on failover.
		if err := m.recoverPending(ctx); err != nil {
			startErr = fmt.Errorf("recover pending directory tasks: %w", err)
			return
		}
		// 2. Start workers.
		for i := 0; i < m.workerNum; i++ {
			workerID := i
			go wait.Until(func() { m.worker(workerID) }, time.Second, m.stopCh)
		}
	})
	return startErr
}

// Run implements server.Runner so the Manager can be plugged into the
// platform server lifecycle. Run blocks until ctx is cancelled and then
// shuts the queue down.
func (m *Manager) Run(ctx context.Context) error {
	if err := m.Start(ctx); err != nil {
		return err
	}
	<-ctx.Done()
	m.Stop()
	return nil
}

// Stop shuts the workqueue down and signals workers to exit.
// Outstanding items are discarded from memory; they remain in DB and will be
// recovered on the next start.
func (m *Manager) Stop() {
	select {
	case <-m.stopCh:
		// already closed
	default:
		close(m.stopCh)
	}
	m.queue.ShutDown()
}

// EnqueueCreate persists a CREATE task and schedules it for processing.
// Returns the new task id so the caller can poll the task status.
func (m *Manager) EnqueueCreate(ctx context.Context, path, requester string) (types.UUID, error) {
	return m.enqueue(ctx, path, dbmodel.OpCreate, requester)
}

// EnqueueDelete persists a DELETE task and schedules it for processing.
// Returns the new task id so the caller can poll the task status.
func (m *Manager) EnqueueDelete(ctx context.Context, path, requester string) (types.UUID, error) {
	return m.enqueue(ctx, path, dbmodel.OpDelete, requester)
}

// GetTask loads the current task row from DB.
func (m *Manager) GetTask(_ context.Context, id types.UUID) (*dbmodel.StorageTask, error) {
	return m.accessor.Get(m.db, id)
}

// CancelTask flips the task into the terminal "cancelled" status if it is
// still in a non-terminal state. Once cancelled the worker skips the item
// the next time it is popped off the queue.
func (m *Manager) CancelTask(_ context.Context, id types.UUID) error {
	task, err := m.accessor.Get(m.db, id)
	if err != nil {
		return err
	}
	if task.Status.IsTerminal() {
		return nil
	}
	now := time.Now()
	return m.accessor.UpdateStatus(m.db, id, dbmodel.StatusCancelled,
		task.RetryCount, "cancelled by caller", &now)
}

// enqueue is the shared helper for EnqueueCreate / EnqueueDelete. It writes
// the task row first (single source of truth) and only then pushes the id
// onto the workqueue; this way a crash between the two steps can be
// recovered by the failover scan.
func (m *Manager) enqueue(_ context.Context, path string, op dbmodel.Op, requester string) (types.UUID, error) {
	if path == "" {
		return types.UUID{}, fmt.Errorf("path is required")
	}
	if !op.IsValid() {
		return types.UUID{}, fmt.Errorf("invalid op: %q", op)
	}
	task := &dbmodel.StorageTask{
		Path:       path,
		Op:         op,
		Status:     dbmodel.StatusPending,
		MaxRetries: m.defaultMaxRetries,
		Requester:  requester,
	}
	if err := m.accessor.Create(m.db, task); err != nil {
		return types.UUID{}, fmt.Errorf("persist directory task: %w", err)
	}
	m.queue.Add(task.ID)
	zap.S().Infow("directory task enqueued",
		"task_id", task.ID, "op", op, "path", path, "requester", requester)
	return task.ID, nil
}
