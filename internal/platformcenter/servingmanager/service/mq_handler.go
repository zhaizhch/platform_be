package service

import (
	"context"
	"encoding/json"
	"fmt"

	"go.uber.org/zap"
)

// HandleServingTaskMessage 处理ServingTask相关的MQ消息
func (s *Service) HandleServingTaskMessage(ctx context.Context, msg []byte) error {
	zap.S().Debugf("Processing MQ message: %s", string(msg))

	// 解析消息 （假设是JSON）
	// TODO: JM有可能发proto的格式
	var message struct {
		Type    string          `json:"type"`
		Payload json.RawMessage `json:"payload"`
	}

	if err := json.Unmarshal(msg, &message); err != nil {
		return fmt.Errorf("failed to unmarshal message: %w", err)
	}

	// 根据消息类型分发处理 （TODO: 待确定，不一定有这么多消息类型）
	switch message.Type {
	case "job_deleted":
		return s.handleJobDeleted(ctx, message.Payload)
	case "job_status_changed":
		return s.handleJobStatusChanged(ctx, message.Payload)
	default:
		zap.S().Warnf("Unknown message type: %s", message.Type)
		return nil
	}
}

// handleJobDeleted 处理任务删除消息
func (s *Service) handleJobDeleted(ctx context.Context, payload json.RawMessage) error {
	zap.S().Infof("Handle job delete message: %s", string(payload))
	// TODO: 实现具体的业务逻辑
	_ = ctx
	return nil
}

// handleJobStatusChanged 处理任务状态变更消息
func (s *Service) handleJobStatusChanged(ctx context.Context, payload json.RawMessage) error {
	zap.S().Infof("Handle job status changed message: %s", string(payload))
	// TODO: 实现具体的业务逻辑
	_ = ctx
	return nil
}
