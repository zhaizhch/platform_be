package service

import (
	"context"
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/infra/fsm"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/usecase"
	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbjm "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/jobmanager"

	"go.uber.org/zap"
)

// TaskStateChangeEvent 任务状态变更事件
type TaskStateChangeEvent struct {
	ctx     context.Context
	taskMgr usecase.ServingTaskUsecase
	stater  *fsm.ServingTaskStater

	// JM发送过来的事件
	event *commonpb.JobEvent
	// JM返回的JobStatus （ExecuteTaskStateChange后会设置）
	jobStatus *pbjm.JobStatus
	// 预获取的当前状态，避免在锁内调用CurrentState()
	currentState string
}

// NewTaskStateChangeEvent 创建任务状态变更事件
func NewTaskStateChangeEvent(
	ctx context.Context,
	event *commonpb.JobEvent,
	taskMgr usecase.ServingTaskUsecase,
	stater *fsm.ServingTaskStater,
	currentState string,
) *TaskStateChangeEvent {
	return &TaskStateChangeEvent{
		ctx:          ctx,
		taskMgr:      taskMgr,
		stater:       stater,
		event:        event,
		jobStatus:    nil,
		currentState: currentState,
	}
}

// GetEventType 返回事件类型（这里事件是处理JM的状态通知）
func (e *TaskStateChangeEvent) GetEventType() commonpb.JobState {
	return e.event.GetJobState()
}

// Execute 执行状态变更逻辑
func (e *TaskStateChangeEvent) Execute() (string, error) {
	// 调用业务逻辑处理状态变更
	newState, jobStatus, err := e.taskMgr.ExecuteTaskStateChange(e.ctx, e.event, e.currentState)
	if err != nil {
		zap.S().Errorw("Failed to execute task state change", "error", err)
		return newState, err
	}
	e.jobStatus = jobStatus

	return newState, nil
}

// Post 执行后置操作
func (e *TaskStateChangeEvent) Post() error {
	// 将workloadId转换为taskID (types.UUID)
	taskID := types.MustParseUUID(e.event.WorkloadId)

	// 获取当前状态机状态作为新状态
	newStateStr := e.stater.CurrentState()

	// 解析状态字符串为State和Ongoing
	state, ongoing, err := fsm.DecodeFromStateString(newStateStr)
	if err != nil {
		zap.S().Errorw("Failed to decode state string", "stateStr", newStateStr, "error", err)
		return fmt.Errorf("failed to decode state string: %w", err)
	}

	params := &api.PostProcessTaskStateChangeParams{
		TaskID:    taskID,
		JobID:     e.event.JobId,
		State:     state,
		Ongoing:   ongoing,
		JobStatus: e.jobStatus,
	}

	return e.taskMgr.PostProcessTaskStateChange(e.ctx, params)
}

// getOrCreateServingTaskStater 获取或创建ServingTask状态机
func (s *Service) getOrCreateServingTaskStater(
	ctx context.Context,
	jobID, workloadID types.UUID,
) *fsm.ServingTaskStater {
	// 先尝试读锁获取已存在的状态机
	s.fsmMutex.RLock()
	if stater, exists := s.staters[jobID]; exists {
		s.fsmMutex.RUnlock()
		return stater
	}
	s.fsmMutex.RUnlock()

	// 需要创建新状态机，使用写锁
	s.fsmMutex.Lock()
	defer s.fsmMutex.Unlock()

	// 双重检查，避免重复创建
	if stater, exists := s.staters[jobID]; exists {
		return stater
	}

	// 创建新的ServingTaskStater
	stater := fsm.NewServingTaskStater(jobID, workloadID)

	// 从数据库获取真实状态并设置到状态机
	if err := s.initializeStateMachineFromDB(ctx, stater, workloadID); err != nil {
		zap.S().Warnw("Failed to initialize state machine from DB, using placeholder state",
			"job", jobID,
			"workload", workloadID,
			"error", err,
		)
		// TODO - 如果数据库查询失败，设置一个合理的初始状态
		// 假设这是一个新任务，设置为 "undeployed" 状态
		stater.SetState("undeployed")
	}

	s.staters[jobID] = stater

	zap.S().Debugw("Created serving task state machine",
		"job", jobID,
		"servingTask", workloadID,
		"state", stater.CurrentState(),
	)

	return stater
}

// initializeStateMachineFromDB 从数据库初始化状态机状态
func (s *Service) initializeStateMachineFromDB(
	ctx context.Context,
	stater *fsm.ServingTaskStater,
	workloadID types.UUID,
) error {
	// 从数据库查询任务状态
	arg := &api.ServingTaskRecoverQuery{IDs: []types.UUID{workloadID}}
	tasks, err := s.taskMgr.GetTasksForRecover(ctx, arg)
	if err != nil {
		zap.S().Errorw("Failed to get task from DB", "error", err, "workloadID", workloadID)
		return err
	}

	if len(tasks) == 0 {
		zap.S().Warnw("Task not found in DB", "workloadID", workloadID)
		return nil
	}

	task := tasks[0]

	// 设置真实状态到状态机
	initialState := fsm.MapTaskStateToFSMState(
		api.ServingTaskState(task.State),
		api.ServingOngoingStatus(task.OngoingStatus),
	)
	stater.SetState(initialState)

	zap.S().Debugw("Initialized state machine from database",
		"jobID", stater.GetID(),
		"workloadID", workloadID,
		"taskState", api.ServingTaskState(task.State).String(),
		"ongoingStatus", task.OngoingStatus,
		"initialState", initialState,
	)

	return nil
}

// initializeStateMachineWithTask 使用已知的Task信息初始化状态机
func (s *Service) initializeStateMachineWithTask(
	jobID, workloadID types.UUID,
	taskState api.ServingTaskState,
	ongoingStatus api.ServingOngoingStatus,
) *fsm.ServingTaskStater { //nolint:unparam // 返回值用于测试
	s.fsmMutex.Lock()
	defer s.fsmMutex.Unlock()

	// 检查是否已存在ServingTaskStater
	if stater, exists := s.staters[jobID]; exists {
		return stater
	}

	// 创建新的ServingTaskStater
	stater := fsm.NewServingTaskStater(jobID, workloadID)

	// 设置已知状态
	initialState := fsm.MapTaskStateToFSMState(taskState, ongoingStatus)
	stater.SetState(initialState)

	s.staters[jobID] = stater

	zap.S().Debugw("Created new ServingTaskStater with known state",
		"job", jobID,
		"workload", workloadID,
		"taskState", taskState.String(),
		"ongoingStatus", ongoingStatus,
		"initialState", initialState,
	)

	return stater
}

// deleteStateMachine 删除状态机（用于DELETE事件）
func (s *Service) deleteStateMachine(jobID types.UUID) {
	s.fsmMutex.Lock()
	defer s.fsmMutex.Unlock()

	if stater, exists := s.staters[jobID]; exists {
		delete(s.staters, jobID)
		zap.S().Infow("Deleted state machine for terminated task",
			"jobID", jobID,
			"finalState", stater.CurrentState(),
		)
	} else {
		zap.S().Debugw("State machine not found for deletion",
			"jobID", jobID,
		)
	}
}
