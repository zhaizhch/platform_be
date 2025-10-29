package manager

import (
	"context"
	"encoding/json"

	"gitlab.bjuci.io/platform-be/internal/common/check"
	"gitlab.bjuci.io/platform-be/internal/common/offlinejob"
	"gitlab.bjuci.io/platform-be/internal/common/types"

	"go.uber.org/zap"
)

// MsgManager 处理MQ消息的manager
type MsgManager struct {
	batchMgr BatchJobsManagerInterface
}

// NewMsgManager 创建MsgManager实例
func NewMsgManager(batchMgr BatchJobsManagerInterface) *MsgManager {
	return &MsgManager{
		batchMgr: batchMgr,
	}
}

// HandleJobManagerMessage 实现TrainTaskMsgHandler接口，处理MQ消息
func (m *MsgManager) HandleJobManagerMessage(ctx context.Context, msg []byte) error {
	// 解析消息
	var message struct {
		WorkloadID string `json:"workload_id"`
		Status     int32  `json:"workload_status"`
	}

	if err := json.Unmarshal(msg, &message); err != nil {
		zap.S().Errorf("Failed to unmarshal MQ message: %v", err)
		return err
	}

	// 从数据库查询批处理任务
	jobID, err := types.ParseUUID(message.WorkloadID)
	if err != nil {
		zap.S().Errorf("Failed to parse workload_id as UUID: %v", err)
		return err
	}

	// 使用lite函数查询批处理任务
	batchJob, err := m.batchMgr.GetBatchJobDetailLite(ctx, jobID)
	if err != nil {
		zap.S().Errorf("Failed to get batch job with ID %s: %v", jobID.String(), err)
		return err
	}

	// 检查批处理任务状态是否已经是终态
	if check.IsFinalState(batchJob.Status) {
		zap.S().
			Infof("Batch job %s is already in final state %d, skipping update", jobID.String(), batchJob.Status)
		return nil
	}

	// 更新条件判断
	if !offlinejob.CheckStatusUpdateCondition(message.Status, batchJob.Status, jobID) {
		return nil
	}

	// 更新批处理任务状态
	batchJob.Status = message.Status
	// 通过batchMgr更新任务而不是直接调用repo
	if err := m.batchMgr.UpdateBatchJob(ctx, batchJob); err != nil {
		zap.S().Errorf("Failed to update batch job %s: %v", jobID.String(), err)
		return err
	}

	zap.S().Infof("Successfully updated batch job %s status from %d to %d",
		jobID.String(), batchJob.Status, message.Status)

	return nil
}
