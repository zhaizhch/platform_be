package service

import (
	"context"
	"encoding/json"

	"gitlab.bjuci.io/platform-be/internal/common/types"

	"go.uber.org/zap"
)

// HandlePreprocessJobMessage 实现PreprocessJobMsgHandler接口，处理MQ消息
func (s *DatasetManagerService) HandlePreprocessJobMessage(ctx context.Context, msg []byte) error {
	// 解析消息
	var message struct {
		WorkloadID string `json:"workload_id"`
		Status     int32  `json:"workload_status"`
	}

	if err := json.Unmarshal(msg, &message); err != nil {
		zap.S().Errorf("Failed to unmarshal MQ message: %v", err)
		return err
	}

	// 从数据库查询预处理任务
	jobID, err := types.ParseUUID(message.WorkloadID)
	if err != nil {
		zap.S().Errorf("Failed to parse workload_id as UUID: %v", err)
		return err
	}

	// 使用lite函数查询预处理任务
	preprocessJob, err := s.preprocessJobManager.GetPreprocessJobLite(ctx, jobID)
	if err != nil {
		zap.S().Errorf("Failed to get preprocess job with ID %s: %v", jobID.String(), err)
		return err
	}

	// 检查预处理任务状态是否已经是终态
	if IsFinalState(preprocessJob.Status) {
		zap.S().
			Infof("Preprocess job %s is already in final state %d, skipping update", jobID.String(), preprocessJob.Status)
		return nil
	}

	// 只有消息体中的状态大于数据库中的状态才进行更新
	if types.State(message.Status) <= preprocessJob.Status {
		zap.S().Infof("Message status %d is not greater than current status %d for preprocess job %s, skipping update",
			message.Status, preprocessJob.Status, jobID.String())
		return nil
	}

	// 更新预处理任务状态
	preprocessJob.Status = types.State(message.Status)
	// 通过jobMgr更新任务而不是直接调用repo
	if err := s.preprocessJobManager.UpdatePreprocessJob(ctx, preprocessJob); err != nil {
		zap.S().Errorf("Failed to update preprocess job %s: %v", jobID.String(), err)
		return err
	}

	zap.S().Infof("Successfully updated preprocess job %s status from %d to %d",
		jobID.String(), preprocessJob.Status, message.Status)

	return nil
}

// IsFinalState 检查预处理任务状态是否为终态
// 终态包括: Succeeded(7), Failed(8), Canceled(6)
func IsFinalState(status types.State) bool {
	return status == types.Succeed ||
		status == types.Failed ||
		status == types.Cancelled
}
