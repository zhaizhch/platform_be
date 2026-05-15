// Package runner hosts background runners for the fault tolerance module.
package runner

import (
	"context"
	"sync"
	"time"

	ftmanager "gitlab.bjuci.io/platform-be/internal/platformcenter/faulttolerance/manager"

	"go.uber.org/zap"
	"k8s.io/apimachinery/pkg/util/wait"
	"k8s.io/client-go/util/workqueue"
)

const (
	defaultEnginePollInterval = 15 * time.Second
	defaultEngineWorkerNum    = 4
	defaultEngineBatchSize    = 200
)

// Engine is an async fault-tolerance remediation worker driven by a rate-limited workqueue.
type Engine struct {
	mgr *ftmanager.Manager

	pollInterval time.Duration
	workerNum    int
	batchSize    int

	queue workqueue.TypedRateLimitingInterface[string]

	mu       sync.Mutex
	inFlight map[string]struct{}
}

// NewEngine constructs an Engine with defaults.
func NewEngine(mgr *ftmanager.Manager) *Engine {
	return &Engine{
		mgr:          mgr,
		pollInterval: defaultEnginePollInterval,
		workerNum:    defaultEngineWorkerNum,
		batchSize:    defaultEngineBatchSize,
		queue: workqueue.NewTypedRateLimitingQueue[string](
			workqueue.DefaultTypedControllerRateLimiter[string](),
		),
		inFlight: make(map[string]struct{}),
	}
}

// Run implements server.Runner.
func (e *Engine) Run(ctx context.Context) error {
	zap.S().
		Infof("faulttolerance engine started: poll=%v workers=%d batch=%d", e.pollInterval, e.workerNum, e.batchSize)
	defer zap.S().Info("faulttolerance engine stopped")

	e.pollAndEnqueue(ctx)

	stopCh := ctx.Done()
	for i := 0; i < e.workerNum; i++ {
		go wait.Until(func() { e.worker(ctx) }, time.Second, stopCh)
	}

	ticker := time.NewTicker(e.pollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			e.queue.ShutDown()
			return nil
		case <-ticker.C:
			e.pollAndEnqueue(ctx)
		}
	}
}

func (e *Engine) pollAndEnqueue(ctx context.Context) {
	limit := e.batchSize
	if limit <= 0 {
		limit = 200
	}
	records, err := e.mgr.ClaimFaultRecordsForEngine(ctx, limit)
	if err != nil {
		zap.S().Warnf("faulttolerance engine: list unfinished records failed: %v", err)
		return
	}
	for i := range records {
		e.enqueue(records[i].ID.String())
	}
}

func (e *Engine) enqueue(recordID string) {
	if recordID == "" {
		return
	}
	e.mu.Lock()
	if _, ok := e.inFlight[recordID]; ok {
		e.mu.Unlock()
		return
	}
	e.inFlight[recordID] = struct{}{}
	e.mu.Unlock()

	e.queue.Add(recordID)
}

func (e *Engine) done(recordID string) {
	e.mu.Lock()
	delete(e.inFlight, recordID)
	e.mu.Unlock()
}

func (e *Engine) worker(ctx context.Context) {
	for e.processNext(ctx) {
	}
}

func (e *Engine) processNext(ctx context.Context) bool {
	item, shutdown := e.queue.Get()
	if shutdown {
		return false
	}
	defer e.queue.Done(item)
	defer e.done(item)

	if err := e.handle(ctx, item); err != nil {
		if ftmanager.ProcessingShouldRetry(err) {
			zap.S().Warnf("faulttolerance engine: handle record=%s failed (retryable): %v", item, err)
			e.queue.AddRateLimited(item)
		} else {
			zap.S().Errorf("faulttolerance engine: handle record=%s failed (terminal): %v", item, err)
			if mErr := e.mgr.MarkFaultRecordTerminalFailure(ctx, item, err.Error()); mErr != nil {
				zap.S().Warnf("faulttolerance engine: mark terminal failure record=%s: %v", item, mErr)
			}
			e.queue.Forget(item)
		}
		return true
	}

	e.queue.Forget(item)
	return true
}

func (e *Engine) handle(ctx context.Context, recordID string) error {
	return e.mgr.ProcessFaultRecord(ctx, recordID)
}
