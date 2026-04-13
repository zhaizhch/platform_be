package service

import (
	"context"
	"fmt"
	"sync"

	"gitlab.bjuci.io/platform-be/internal/common/mq"
	"gitlab.bjuci.io/platform-be/internal/common/statemachine"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/infra/fsm"
	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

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
// 主路径为 JobEvent（来自 JM）；历史 ScaleOperationEvent 已由 pg_notify 替代，队列中残留消息直接丢弃。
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

	switch messageType {
	case mq.MessageTypeServingOperation:
		zap.S().Debug("[MQ] ignoring deprecated ScaleOperationEvent (leader notify uses PostgreSQL NOTIFY)")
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
