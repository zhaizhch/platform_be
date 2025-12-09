package service

import (
	"context"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/check"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/api"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	"google.golang.org/protobuf/proto"
)

// HandlePreprocessJobMessage 实现PreprocessJobMsgHandler接口，处理MQ消息
func (s *DatasetManagerService) HandlePreprocessJobMessage(ctx context.Context, msg []byte) error {
	log := trace.GetLogger(ctx)
	// 解析消息
	event := &pbcommon.JobEvent{}

	if err := proto.Unmarshal(msg, event); err != nil {
		log.Errorf("Failed to unmarshal MQ message: %v", err)
		return err
	}

	log.Infof("Received preprocess MQ message: %+v", event)
	jobStatus := event.GetJobState()

	// 从数据库查询预处理任务
	jobID, err := types.ParseUUID(event.GetWorkloadId())
	if err != nil {
		log.Errorf("Failed to parse workload_id as UUID: %v", err)
		return err
	}

	// 使用lite函数查询预处理任务
	preprocessJob, err := s.preprocessJobManager.GetPreprocessJobLite(ctx, jobID)
	if err != nil {
		log.Errorf("Failed to get preprocess job with ID %s: %v", jobID.String(), err)
		return err
	}

	// 检查预处理任务状态是否已经是终态
	if check.IsFinalState(int32(preprocessJob.Status)) {
		log.Infof(
			"Preprocess job %s is already in final state %d, skipping update",
			jobID.String(),
			preprocessJob.Status,
		)
		return nil
	}

	// 只有消息体中的状态大于数据库中的状态才进行更新
	if types.State(jobStatus) <= preprocessJob.Status {
		log.Infof("Message status %d is not greater than current status %d for preprocess job %s, skipping update",
			jobStatus, preprocessJob.Status, jobID.String())
		return nil
	}

	// 更新预处理任务状态
	preprocessJob.Status = types.State(jobStatus)
	preprocessJob.JobStatus = types.State(jobStatus)

	// Update timestamps
	current := time.Now()
	if preprocessJob.Status == types.Running {
		preprocessJob.StartedAt = &current
	} else if check.IsFinalState(int32(preprocessJob.Status)) {
		preprocessJob.CompletedAt = &current
	}

	// 通过jobMgr更新任务而不是直接调用repo
	if err := s.preprocessJobManager.UpdatePreprocessJob(ctx, preprocessJob); err != nil {
		log.Errorf("Failed to update preprocess job %s: %v", jobID.String(), err)
		return err
	}

	// Handle preprocessing job status update for the associated version
	if check.IsFinalState(int32(preprocessJob.Status)) {
		// Get the associated version
		// TODO: wy 添加系统token，给worker发送请求鉴权用
		header := &pbcommon.Header{
			User: &pbcommon.User{
				Id: preprocessJob.CreatorID,
			},
			Context: &pbcommon.Context{
				ProjectId: preprocessJob.ProjectID.String(),
			},
		}

		// Inject trace info into context for permission checks
		ctx = trace.SetTraceInfo(ctx, jobID.String(), preprocessJob.CreatorID)

		version, err := s.versionManager.GetVersion(ctx, header, preprocessJob.DatasetID, preprocessJob.TargetVersionID)
		if err != nil {
			log.Errorf("Failed to get version %s for preprocess job %s: %v",
				preprocessJob.TargetVersionID.String(), jobID.String(), err)
			// We don't return an error here as the job status update was successful
		} else {
			// Handle version status update based on job status
			// We need to create a fake header for the version manager call
			// TODO: wy 添加系统token，给worker发送请求鉴权用
			header := &pbcommon.Header{
				User: &pbcommon.User{
					Id: preprocessJob.CreatorID,
				},
				Context: &pbcommon.Context{
					ProjectId: preprocessJob.ProjectID.String(),
				},
			}
			if err := s.versionManager.HandlePreprocessJobStatusUpdate(ctx, header, version, preprocessJob.Status); err != nil {
				log.Errorf("Failed to handle preprocess job status update for version %s: %v",
					version.ID.String(), err)
				return err
			}
		}
	}

	log.Infof("Successfully updated preprocess job %s status from %d to %d",
		jobID.String(), preprocessJob.Status, jobStatus)

	return nil
}

// IsVersionInFinalOrDeletingState checks if a version is in final state or deleting state
func IsVersionInFinalOrDeletingState(version *api.DatasetVersion) bool {
	return version.Status == types.DatasetVersionStateAvailable ||
		version.Status == types.DatasetVersionStateCompleteFailed ||
		version.Status == types.DatasetVersionStateDeleting ||
		version.Status == types.DatasetVersionStatePreprocessComplete ||
		version.Status == types.DatasetVersionStatePreprocessFailed
}
