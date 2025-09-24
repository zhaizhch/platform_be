package manager

import (
	"context"
	"encoding/json"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/repo"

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

// HandleTrainTaskMessage 实现TrainTaskMsgHandler接口，处理MQ消息
func (m *MsgManager) HandleTrainTaskMessage(ctx context.Context, msg []byte) error {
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
	if IsFinalState(trainTask.TrainStatus) {
		zap.S().
			Infof("Train task %s is already in final state %d, skipping update", trainID.String(), trainTask.TrainStatus)
		return nil
	}

	// 只有消息体中的状态大于数据库中的状态才进行更新
	if message.Status <= trainTask.TrainStatus {
		zap.S().Infof("Message status %d is not greater than current status %d for train task %s, skipping update",
			message.Status, trainTask.TrainStatus, trainID.String())
		return nil
	}

	// 更新训练任务状态
	trainTask.TrainStatus = message.Status
	trainTask.Version++ // 乐观锁版本增加
	trainTask.UpdatedAt = time.Now()

	// 使用乐观锁更新
	if err := repo.NewTrainServiceRepo().Update(ctx, nil, trainTask); err != nil {
		zap.S().Errorf("Failed to update train task %s: %v", trainID.String(), err)
		return err
	}

	zap.S().Infof("Successfully updated train task %s status from %d to %d",
		trainID.String(), trainTask.TrainStatus, message.Status)

	return nil
}

// IsFinalState 检查训练状态是否为终态
// 终态包括: Succeeded(7), Failed(8), Canceled(6)
func IsFinalState(status int32) bool {
	return status == int32(types.Succeed) ||
		status == int32(types.Failed) ||
		status == int32(types.Cancelled)
}
