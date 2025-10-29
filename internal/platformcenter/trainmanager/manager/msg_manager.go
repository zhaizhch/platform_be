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
	taskMgr TrainTaskManagerInterface
}

// NewMsgManager 创建MsgManager实例
func NewMsgManager(taskMgr TrainTaskManagerInterface) *MsgManager {
	return &MsgManager{
		taskMgr: taskMgr,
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

	// 从数据库查询训练任务
	trainID, err := types.ParseUUID(message.WorkloadID)
	if err != nil {
		zap.S().Errorf("Failed to parse workload_id as UUID: %v", err)
		return err
	}

	// 使用lite函数查询训练任务
	trainTask, err := m.taskMgr.GetTrainDetailLite(ctx, trainID)
	if err != nil {
		zap.S().Errorf("Failed to get train task with ID %s: %v", trainID.String(), err)
		return err
	}

	// 检查训练状态是否已经是终态
	if check.IsFinalState(trainTask.TrainStatus) {
		zap.S().
			Infof("Train task %s is already in final state %d, skipping update", trainID.String(), trainTask.TrainStatus)
		return nil
	}

	// 更新条件判断
	if !offlinejob.CheckStatusUpdateCondition(message.Status, trainTask.TrainStatus, trainID) {
		return nil
	}

	// 更新训练任务状态
	trainTask.TrainStatus = message.Status
	// 通过taskMgr更新任务而不是直接调用repo
	if err := m.taskMgr.UpdateTrainTask(ctx, trainTask); err != nil {
		zap.S().Errorf("Failed to update train task %s: %v", trainID.String(), err)
		return err
	}

	zap.S().Infof("Successfully updated train task %s status from %d to %d",
		trainID.String(), trainTask.TrainStatus, message.Status)

	return nil
}
