package manager

import (
	"context"
	"errors"
	"time"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/check"
	"gitlab.bjuci.io/platform-be/internal/common/offlinejob"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/batchjobsmanager/api/entity"
	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	"go.uber.org/zap"
	"google.golang.org/protobuf/proto"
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
	// 以protobuf格式解析消息
	event := &commonpb.JobEvent{}
	err := proto.Unmarshal(msg, event)
	if err != nil {
		zap.S().Errorf("Failed to unmarshal message as protobuf: %v", err)
		return err
	}

	zap.S().Infof("Received MQ message: %+v", event)
	// 从数据库查询批处理任务
	jobID, err := types.ParseUUID(event.GetWorkloadId())
	if err != nil {
		zap.S().Errorf("Failed to parse workload_id as UUID: %v", err)
		return err
	}

	// 使用lite函数查询批处理任务
	batchJob, err := m.batchMgr.GetBatchJobDetailLite(ctx, jobID)
	if err != nil {
		if errors.Is(err, api.ErrNotFound) {
			zap.S().Warnf("Job  %s not found, skipping update", jobID.String())
			return nil
		}
		zap.S().Errorf("Failed to get batch job with ID %s: %v", jobID.String(), err)
		return err
	}

	// 检查批处理任务状态是否已经是终态
	if check.IsFinalState(batchJob.Status) {
		zap.S().
			Infof("Batch job %s is already in final state %d, skipping update", jobID.String(), batchJob.Status)
		return nil
	}

	jobStatus := event.GetJobState()
	// 进行删除操作判断 软删除
	if jobStatus == commonpb.JobState_DELETED {
		return m.handleDeleteJob(ctx, batchJob, jobID)
	}

	// 更新条件判断
	if !offlinejob.CheckStatusUpdateCondition(int32(jobStatus), batchJob.Status, jobID) {
		return nil
	}

	// 更新批处理任务状态
	return m.updateBatchJobStatus(ctx, batchJob, jobStatus, jobID)
}

// handleDeleteJob 处理作业删除逻辑
func (m *MsgManager) handleDeleteJob(ctx context.Context, batchJob *entity.BatchJobsEntity, jobID types.UUID) error {
	if err := m.batchMgr.DeleteBatchJob(ctx, batchJob); err != nil {
		if errors.Is(err, api.ErrNotFound) {
			zap.S().Warnf("Train task %s not found, skipping update", jobID.String())
			return nil
		}
		zap.S().Errorf("Failed to delete batch job %s: %v", jobID.String(), err)
		return err
	}

	return nil
}

// updateBatchJobStatus 更新批处理作业状态
func (m *MsgManager) updateBatchJobStatus(ctx context.Context,
	batchJob *entity.BatchJobsEntity,
	jobStatus commonpb.JobState,
	jobID types.UUID,
) error {
	originalStatus := batchJob.Status
	batchJob.Status = int32(jobStatus)
	// 通过batchMgr更新任务而不是直接调用repo
	current := time.Now()
	if batchJob.Status == int32(types.Running) {
		batchJob.StartTime = &current
	} else if batchJob.Status == int32(types.Succeed) ||
		batchJob.Status == int32(types.Failed) ||
		batchJob.Status == int32(types.Cancelled) {
		batchJob.EndTime = &current
	}
	if err := m.batchMgr.UpdateBatchJob(ctx, batchJob); err != nil {
		if errors.Is(err, api.ErrNotFound) {
			zap.S().Warnf("Train task %s not found, skipping update", batchJob.JobID.String())
			return nil
		}
		zap.S().Errorf("Failed to update batch job %s: %v", jobID.String(), err)
		return err
	}

	zap.S().Infof("Successfully updated batch job %s status from %d to %d",
		jobID.String(), originalStatus, jobStatus)

	return nil
}
