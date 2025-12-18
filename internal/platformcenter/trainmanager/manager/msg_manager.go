package manager

import (
	"context"
	"errors"
	"time"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/check"
	"gitlab.bjuci.io/platform-be/internal/common/offlinejob"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/entity"
	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	"go.uber.org/zap"
	"google.golang.org/protobuf/proto"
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
	// 以protobuf格式解析消息
	event := &commonpb.JobEvent{}
	err := proto.Unmarshal(msg, event)
	if err != nil {
		zap.S().Errorf("Failed to unmarshal message as protobuf: %v", err)
	}
	zap.S().Infof("Received MQ message: %+v", event)
	// 从数据库查询训练任务
	trainID, err := types.ParseUUID(event.GetWorkloadId())
	if err != nil {
		zap.S().Errorf("Failed to parse workload_id as UUID: %v", err)
		return err
	}

	// 使用lite函数查询训练任务
	trainTask, err := m.taskMgr.GetTrainDetailLite(ctx, trainID)
	if err != nil {
		if errors.Is(err, api.ErrNotFound) {
			zap.S().Warnf("Train task %s not found, skipping update", trainID.String())
			return nil
		}
		zap.S().Errorf("Failed to get train task with ID %s: %v", trainID.String(), err)
		return err
	}

	// 检查训练状态是否已经是终态
	if check.IsFinalState(trainTask.TrainStatus) {
		zap.S().
			Infof("Train task %s is already in final state %d, skipping update", trainID.String(), trainTask.TrainStatus)
		return nil
	}

	jobStatus := event.GetJobState()
	// 进行删除操作判断 软删除
	if jobStatus == commonpb.JobState_DELETED {
		return m.handleDeleteTrainTask(ctx, trainTask, trainID)
	}

	// 更新条件判断
	if !offlinejob.CheckStatusUpdateCondition(int32(jobStatus), trainTask.TrainStatus, trainID) {
		return nil
	}

	// 更新训练任务状态
	return m.updateTrainTaskStatus(ctx, trainTask, jobStatus, trainID)
}

// handleDeleteTrainTask 处理训练任务删除逻辑
func (m *MsgManager) handleDeleteTrainTask(ctx context.Context,
	trainTask *entity.TrainDetailEntity,
	trainID types.UUID,
) error {
	zap.S().Infof("Received DELETED event for train task %s, marking as deleted", trainID.String())
	// 删除任务
	if err := m.taskMgr.DeleteTrainTask(ctx, trainTask); err != nil {
		if errors.Is(err, api.ErrNotFound) {
			zap.S().Warnf("Train task %s not found, skipping update", trainID.String())
			return nil
		}
		zap.S().Errorf("Failed to delete train task %s: %v", trainID.String(), err)
		return err
	}
	return nil
}

// updateTrainTaskStatus 更新训练任务状态
func (m *MsgManager) updateTrainTaskStatus(
	ctx context.Context,
	trainTask *entity.TrainDetailEntity,
	jobStatus commonpb.JobState,
	trainID types.UUID,
) error {
	originalStatus := trainTask.TrainStatus
	trainTask.TrainStatus = int32(jobStatus)
	// 通过taskMgr更新任务而不是直接调用repo
	current := time.Now()
	if trainTask.TrainStatus == int32(types.Running) {
		trainTask.BeginTime = &current
	} else if trainTask.TrainStatus == int32(types.Succeed) ||
		trainTask.TrainStatus == int32(types.Failed) ||
		trainTask.TrainStatus == int32(types.Cancelled) {
		trainTask.EndTime = &current
	}
	if err := m.taskMgr.UpdateTrainTask(ctx, trainTask); err != nil {
		if errors.Is(err, api.ErrNotFound) {
			zap.S().Warnf("Train task %s not found, skipping update", trainID.String())
			return nil
		}
		zap.S().Errorf("Failed to update train task %s: %v", trainID.String(), err)
		return err
	}

	zap.S().Infof("Successfully updated train task %s status from %d to %d",
		trainID.String(), originalStatus, jobStatus)

	return nil
}
