package service

import (
	"context"
	"fmt"
	"sync"

	"gitlab.bjuci.io/platform-be/internal/common/mq"
	"gitlab.bjuci.io/platform-be/internal/common/statemachine"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/infra/fsm"
	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/serving"

	"go.uber.org/zap"
	"google.golang.org/protobuf/proto"
)

// jobEventPool 用于复用 JobEvent 对象，减少 GC 压力
var jobEventPool = sync.Pool{
	New: func() interface{} {
		return &commonpb.JobEvent{}
	},
}

// HandleServingTaskMessage 处理ServingTask相关的MQ消息（proto格式）
// 支持两种消息类型：JobEvent（来自JM）和ScaleOperationEvent（来自非leader节点）
// 根据MQ消息的headers决定反序列化到哪个proto类型
func (s *Service) HandleServingTaskMessage(ctx context.Context, msg []byte, headers map[string]interface{}) error {
	// 从headers中读取消息类型
	var messageType string
	if headers != nil {
		if mt, ok := headers[mq.HeaderKeyMessageType]; ok {
			switch v := mt.(type) {
			case string:
				messageType = v
			case []byte:
				messageType = string(v)
			}
		}
	}

	// 根据消息类型决定反序列化到哪个proto
	switch messageType {
	case mq.MessageTypeServingOperation:
		// 解析为ScaleOperationEvent（内部消息）
		scaleEvent := &pb.ScaleOperationEvent{}
		if err := proto.Unmarshal(msg, scaleEvent); err != nil {
			zap.S().Warnw("[MQ] Failed to unmarshal message as ScaleOperationEvent, ignore the message",
				"msgSize", len(msg),
				"error", err,
			)
			return nil
		}
		// 检查是否是有效的ScaleOperationEvent（至少要有task_id和operation_type）
		if scaleEvent.TaskId != "" &&
			scaleEvent.OperationType != pb.ScaleOperationType_SCALE_OPERATION_TYPE_UNSPECIFIED {
			return s.handleScaleOperationEvent(ctx, scaleEvent)
		}
		zap.S().Warnw("[MQ] Invalid ScaleOperationEvent, ignore the message",
			"taskId", scaleEvent.TaskId,
			"operationType", scaleEvent.OperationType,
		)
		return nil

	default:
		// 解析为JobEvent（来自JM的消息）
		// 在高频消息处理场景下，这可以显著减少内存分配和GC停顿
		event := jobEventPool.Get().(*commonpb.JobEvent)
		defer jobEventPool.Put(event)

		// 重置对象状态，确保复用安全
		// 这是关键步骤，防止对象复用时的数据污染
		event.Reset()

		// 期望消息为 commonpb.JobEvent 的protobuf序列化
		if err := proto.Unmarshal(msg, event); err != nil {
			zap.S().Warnw("[MQ] Failed to unmarshal message as JobEvent, ignore the message",
				"msgSize", len(msg),
				"error", err,
			)
			return nil
		}

		// 根据事件类型分发处理
		switch event.Type {
		case commonpb.JobEventType_STATE:
			return s.handleJobStateChanged(ctx, event)
		case commonpb.JobEventType_REPLICAS:
			return s.handleJobReplicasChanged(ctx, event)
		default:
			zap.S().Warnw("[MQ] Unknown JobEvent type, ignore the message",
				"type", event.Type,
			)
			return nil
		}
	}
}

// handleJobStateChanged 处理任务状态变更事件
func (s *Service) handleJobStateChanged(ctx context.Context, event *commonpb.JobEvent) error {
	zap.S().Debugw(
		"[MQ] Handling serving task state changed",
		"job", event.JobId,
		"servingTask", event.WorkloadId,
		"state", event.GetJobState().String(),
		"publishedAt", event.GetPublishedAt(),
	)
	// 解析事件ID
	jobID, workloadID, err := s.parseEventIDs(event)
	if err != nil {
		return nil // 错误已在parseEventIDs中记录
	}
	// 创建或获取ServingTask状态机
	stater := s.getOrCreateServingTaskStater(ctx, jobID, workloadID)

	// 在Transition前获取当前状态，避免在锁内调用CurrentState()
	currentState := stater.CurrentState()

	// 创建状态变更事件（使用管理器中的业务处理器）
	taskStateChange := NewTaskStateChangeEvent(ctx, event, s.taskMgr, stater, currentState)

	// 使用FSM处理状态变化
	zap.S().Debugw("[MQ] Starting state transition",
		"job", event.JobId,
		"servingTask", event.WorkloadId,
		"currentState", currentState,
		"targetJobState", event.GetJobState().String(),
	)

	// 检查状态机是否存在（终止态的任务没有状态机）
	stateMachine := stater.GetStateMachine()
	if stateMachine == nil {
		zap.S().Debugw("[MQ] State machine is nil (terminal state), ignoring state transition",
			"job", event.JobId,
			"servingTask", event.WorkloadId,
			"currentState", currentState,
			"targetJobState", event.GetJobState().String(),
		)
		return nil
	}

	if err := stateMachine.Transition(taskStateChange); err != nil {
		// 检查是否为状态变迁不允许的错误
		if statemachine.IsTransitionError(err) {
			zap.S().Warnw("[MQ] State transition not allowed, ignore the message",
				"job", event.JobId,
				"servingTask", event.WorkloadId,
				"jobState", event.GetJobState(),
				"error", err,
			)
			// 状态变迁不允许的错误通常不需要NACK，直接忽略
			return nil
		}

		// 其他类型的错误需要记录并返回错误，这样MQ会重试
		zap.S().Errorw("[MQ] Failed to transition serving task state",
			"job", event.JobId,
			"servingTask", event.WorkloadId,
			"jobState", event.GetJobState(),
			"error", err,
		)
		return fmt.Errorf("failed to transition serving task state: %w", err)
	}

	newState := stater.CurrentState()
	zap.S().Debugw("[MQ] State transition completed successfully",
		"job", event.JobId,
		"servingTask", event.WorkloadId,
		"newState", newState,
	)

	// 检查新状态是否为终止态，如果是则从内存中删除
	state, _, err := fsm.DecodeFromStateString(newState)
	if err == nil && fsm.IsTerminalState(state) {
		zap.S().Infow("[MQ] Task reached terminal state, removing from memory",
			"job", event.JobId,
			"servingTask", event.WorkloadId,
			"terminalState", newState,
		)
		s.deleteStateMachine(jobID)
		return nil
	}

	// 如果是DELETE事件，需要删除状态机（DELETED事件会转换到undeployed，上面已经处理）
	// 这里保留作为兜底逻辑
	if event.GetJobState() == commonpb.JobState_DELETED {
		s.deleteStateMachine(jobID)
	}

	return nil
}

// parseEventIDs 解析事件中的JobID和WorkloadID
func (s *Service) parseEventIDs(event *commonpb.JobEvent) (types.UUID, types.UUID, error) {
	jobID, err := types.ParseUUID(event.JobId)
	if err != nil {
		zap.S().Warnw("[MQ] Failed to parse jobID, ignore the message",
			"job", event.JobId,
			"error", err,
		)
		return types.UUID{}, types.UUID{}, err
	}

	workloadID, err := types.ParseUUID(event.WorkloadId)
	if err != nil {
		zap.S().Warnw("[MQ] Failed to parse workloadID, ignore the message",
			"job", event.JobId,
			"workload", event.WorkloadId,
			"error", err,
		)
		return types.UUID{}, types.UUID{}, err
	}

	return jobID, workloadID, nil
}

// handleJobReplicasChanged 处理任务副本数变更事件
func (s *Service) handleJobReplicasChanged(ctx context.Context, event *commonpb.JobEvent) error {
	zap.S().Debugw(
		"[MQ] Handling serving task replicas changed",
		"job", event.JobId,
		"servingTask", event.WorkloadId,
		"readyReplicas", event.GetReadyReplicas(),
		"publishedAt", event.GetPublishedAt(),
	)
	// 解析事件ID
	_, _, err := s.parseEventIDs(event)
	if err != nil {
		return nil // 错误已在parseEventIDs中记录
	}
	// TODO - P/D分离的replica通知，等JM实现
	if event.ReadyReplicas == nil {
		zap.S().Warnw("[MQ] Failed to get ready replicas, ignore the message",
			"job", event.JobId,
			"workload", event.WorkloadId,
		)
		return nil
	}

	// 调用usecase层处理副本数变更
	return s.taskMgr.HandleJobReplicasChanged(ctx, event)
}

// handleScaleOperationEvent 处理扩缩容操作事件（来自非leader节点）
//
//nolint:funlen,gocyclo // Function handles multiple operation types with detailed validation
func (s *Service) handleScaleOperationEvent(ctx context.Context, event *pb.ScaleOperationEvent) error {
	// 只有leader节点才处理扩缩容操作事件
	if !s.isLeader {
		zap.S().Warnw("[MQ] Received scale operation event but not leader, ignoring",
			"operation_type", event.OperationType.String(),
			"task_id", event.TaskId,
		)
		// 需要返回失败，消息被新的主节点重新处理
		return fmt.Errorf("received scale operation event but not leader, ignoring")
	}

	zap.S().Infow("[MQ] Handling scale operation event",
		"operation_type", event.OperationType.String(),
		"task_id", event.TaskId,
		"published_at", event.GetPublishedAt(),
	)

	// 解析任务ID
	taskID := types.MustParseUUID(event.TaskId)

	// 设置context中的header信息（用于权限验证和追踪）
	ctx = types.WithHeader(ctx, event.Header)
	userID, _, _, traceID := types.GetHeaderInfo(event.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)

	logger := trace.GetLogger(ctx)

	// 获取任务对象
	_task, err := s.taskMgr.GetServingTaskPO(ctx, taskID)
	if err != nil {
		logger.Errorw("failed to get serving task for scale operation",
			"error", err,
			"task_id", taskID,
		)
		return fmt.Errorf("failed to get serving task: %w", err)
	}

	// 根据操作类型执行相应的操作
	switch event.OperationType {
	case pb.ScaleOperationType_SCALE:
		// 验证状态：状态应该是Scaling且ongoing_status应该是Sending（已在handler层更新）
		if api.ServingTaskState(_task.State) != api.ServingTaskStateScaling ||
			api.ServingOngoingStatus(_task.OngoingStatus) != api.ServingOngoingStatusSending {
			logger.Warnw("[MQ] Serving task is not in scaling state, cannot scale",
				"task_id", taskID,
				"current_state", api.ServingTaskState(_task.State).String(),
				"ongoing_status", api.ServingOngoingStatus(_task.OngoingStatus),
			)
			return nil // 状态不匹配，忽略消息
		}

		// 构建扩缩容参数
		if event.Demand == nil {
			logger.Warnw("[MQ] Scale operation event missing demand, ignoring",
				"task_id", taskID,
			)
			return nil
		}

		scaleReq := &pb.ScaleServingTaskRequest{
			Demand: event.Demand,
		}
		err = buildServingTaskScaleParams(scaleReq, _task, false)
		if err != nil {
			logger.Errorw("failed to build scale parameters from MQ event",
				"error", err,
				"task_id", taskID,
			)
			return fmt.Errorf("failed to build scale parameters: %w", err)
		}

		// 更新内存中的状态机到 scaling+sending（主节点收到MQ消息后需要更新状态机）
		if !_task.JobID.IsEmpty() {
			stater := s.getOrCreateServingTaskStater(ctx, _task.JobID, taskID)
			newStateStr := fsm.MapTaskStateToFSMState(
				api.ServingTaskStateScaling,
				api.ServingOngoingStatusSending,
			)
			stater.SetState(newStateStr)
			logger.Infow("[MQ] updated state machine to scaling+sending",
				"task_id", taskID,
				"job_id", _task.JobID,
				"new_state", newStateStr,
			)
		}

		// 执行扩缩容
		logger.Infow("executing scale operation from MQ event",
			"task_id", taskID,
		)
		if err := s.taskMgr.ScaleServingTask(ctx, _task); err != nil {
			logger.Errorw("failed to execute scale operation from MQ event",
				"error", err,
				"task_id", taskID,
			)
			return fmt.Errorf("failed to execute scale operation: %w", err)
		}

	case pb.ScaleOperationType_CANCEL_SCALE:
		// 验证状态：状态应该是Scaling且ongoing_status应该是Sending（已在handler层更新）
		if api.ServingTaskState(_task.State) != api.ServingTaskStateScaling ||
			api.ServingOngoingStatus(_task.OngoingStatus) != api.ServingOngoingStatusSending {
			logger.Warnw("[MQ] Serving task is not in scaling state, cannot cancel scale",
				"task_id", taskID,
				"current_state", api.ServingTaskState(_task.State).String(),
				"ongoing_status", api.ServingOngoingStatus(_task.OngoingStatus),
			)
			return nil // 状态不匹配，忽略消息
		}

		// 检查LastReplicas是否存在
		if _task.LastReplicas == nil {
			logger.Warnw("[MQ] Last replicas is not set, cannot cancel scaling",
				"task_id", taskID,
			)
			return nil
		}

		// 构建扩缩容参数（使用LastReplicas）
		lastReplicas := &pb.ServingScaleInfo{
			Replicas:  _task.LastReplicas.Replicas,
			PReplicas: _task.LastReplicas.PReplicas,
			DReplicas: _task.LastReplicas.DReplicas,
		}
		scaleReq := &pb.ScaleServingTaskRequest{
			Demand: lastReplicas,
		}
		err = buildServingTaskScaleParams(scaleReq, _task, true)
		if err != nil {
			logger.Errorw("failed to build scale parameters for cancel operation from MQ event",
				"error", err,
				"task_id", taskID,
			)
			return fmt.Errorf("failed to build scale parameters: %w", err)
		}

		// 更新内存中的状态机到 scaling+sending（主节点收到MQ消息后需要更新状态机）
		if !_task.JobID.IsEmpty() {
			stater := s.getOrCreateServingTaskStater(ctx, _task.JobID, taskID)
			newStateStr := fsm.MapTaskStateToFSMState(
				api.ServingTaskStateScaling,
				api.ServingOngoingStatusSending,
			)
			stater.SetState(newStateStr)
			logger.Infow("[MQ] updated state machine to scaling+sending",
				"task_id", taskID,
				"job_id", _task.JobID,
				"new_state", newStateStr,
			)
		}

		// 执行取消扩缩容
		logger.Infow("executing cancel scale operation from MQ event",
			"task_id", taskID,
		)
		if err := s.taskMgr.CancelScaleServingTask(ctx, _task); err != nil {
			logger.Errorw("failed to execute cancel scale operation from MQ event",
				"error", err,
				"task_id", taskID,
			)
			return fmt.Errorf("failed to execute cancel scale operation: %w", err)
		}

	default:
		zap.S().Warnw("[MQ] Unknown scale operation type, ignore the message",
			"operation_type", event.OperationType.String(),
			"task_id", event.TaskId,
		)
		return nil
	}

	logger.Infow("successfully processed scale operation event from MQ",
		"operation_type", event.OperationType.String(),
		"task_id", taskID,
	)
	return nil
}
