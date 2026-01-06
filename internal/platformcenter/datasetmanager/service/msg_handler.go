package service

import (
	"context"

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

	// 更新预处理任务状态
	if err := s.preprocessJobManager.UpdateJobStatus(ctx, jobID, types.State(jobStatus)); err != nil {
		log.Errorf("Failed to update preprocess job %s: %v", jobID.String(), err)
		return err
	}

	log.Infof("Successfully updated preprocess job %s status to %d", jobID.String(), jobStatus)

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
