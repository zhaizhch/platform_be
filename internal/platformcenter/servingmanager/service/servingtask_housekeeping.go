package service

import (
	"context"
	"sync"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/infra/fsm"

	"go.uber.org/zap"
)

const stuckSendingScanTimeout = 8 * time.Minute

// stuckSendingHousekeeping leader 定时扫描 deploying+sending / scaling+sending 并重试 JM（与 usecase 注释中的 housekeeping 一致）
type stuckSendingHousekeeping struct {
	svc          *Service
	pollInterval time.Duration
	minStuck     time.Duration
	batchSize    int

	mu        sync.Mutex
	isRunning bool
	ctx       context.Context
	cancel    context.CancelFunc
	wg        sync.WaitGroup
}

func newStuckSendingHousekeeping(
	svc *Service,
	pollInterval, minStuck time.Duration,
	batchSize int,
) *stuckSendingHousekeeping {
	return &stuckSendingHousekeeping{
		svc:          svc,
		pollInterval: pollInterval,
		minStuck:     minStuck,
		batchSize:    batchSize,
	}
}

func (h *stuckSendingHousekeeping) Start() error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.isRunning {
		return nil
	}
	h.ctx, h.cancel = context.WithCancel(context.Background())
	h.isRunning = true
	h.wg.Add(1)
	go h.run()
	zap.S().Infow("stuck-sending housekeeping started",
		"pollInterval", h.pollInterval,
		"minStuckDuration", h.minStuck,
		"batchSize", h.batchSize,
	)
	return nil
}

func (h *stuckSendingHousekeeping) Stop() error {
	h.mu.Lock()
	if !h.isRunning {
		h.mu.Unlock()
		return nil
	}
	h.isRunning = false
	cancel := h.cancel
	h.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	h.wg.Wait()
	zap.S().Info("stuck-sending housekeeping stopped")
	return nil
}

func (h *stuckSendingHousekeeping) run() {
	defer h.wg.Done()

	ticker := time.NewTicker(h.pollInterval)
	defer ticker.Stop()

	h.scanOnce()
	for {
		select {
		case <-h.ctx.Done():
			return
		case <-ticker.C:
			h.scanOnce()
		}
	}
}

func (h *stuckSendingHousekeeping) scanOnce() {
	if !h.svc.isLeader {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), stuckSendingScanTimeout)
	defer cancel()

	tasks, err := h.svc.taskMgr.FindTasksStuckInSending(ctx, h.minStuck, h.batchSize)
	if err != nil {
		zap.S().Warnw("housekeeping: list stuck sending tasks failed", "error", err)
		return
	}
	if len(tasks) == 0 {
		return
	}
	zap.S().Infow("housekeeping: scanning stuck sending tasks", "count", len(tasks))
	for _, t := range tasks {
		if !h.svc.isLeader {
			return
		}
		h.processOneTask(t.ID)
	}
}

func (h *stuckSendingHousekeeping) processOneTask(taskID types.UUID) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	task, err := h.svc.taskMgr.GetServingTaskPO(ctx, taskID)
	if err != nil {
		zap.S().Warnw("housekeeping: reload task failed", "task_id", taskID, "error", err)
		return
	}
	if task.OngoingStatus != int32(api.ServingOngoingStatusSending) {
		return
	}

	header := types.NewHeader(task.OrganizationID.String(), task.ProjectID.String(), task.CreatorID)
	opCtx := types.WithHeader(ctx, header)
	if header.Trace != nil {
		opCtx = trace.SetTraceInfo(opCtx, header.Trace.Id, task.CreatorID)
	}

	switch api.ServingTaskState(task.State) {
	case api.ServingTaskStateDeploying:
		if task.JobID.IsEmpty() {
			zap.S().Warnw("housekeeping: deploying+sending but job_id empty, skip", "task_id", task.ID)
			return
		}
		if err := h.svc.taskMgr.RetryDeploySubmitForStuckSending(opCtx, task); err != nil {
			zap.S().Warnw("housekeeping: retry deploy submit failed",
				"task_id", task.ID, "error", err)
		}
	case api.ServingTaskStateScaling:
		if task.JobID.IsEmpty() {
			zap.S().Warnw("housekeeping: scaling+sending but job_id empty, skip", "task_id", task.ID)
			return
		}
		stater := h.svc.getOrCreateServingTaskStater(opCtx, task.JobID, task.ID)
		stater.SetState(fsm.MapTaskStateToFSMState(
			api.ServingTaskStateScaling,
			api.ServingOngoingStatusSending,
		))
		if err := h.svc.taskMgr.ScaleServingTask(opCtx, task); err != nil {
			zap.S().Warnw("housekeeping: retry scale to JM failed",
				"task_id", task.ID, "error", err)
		}
	default:
	}
}
