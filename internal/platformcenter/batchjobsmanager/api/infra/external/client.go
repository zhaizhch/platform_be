// Package external client for other services
package external

import (
	"context"
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/offlinejob/crd"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/batchjobsmanager/api/entity"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/batchmanager"
	pbjob "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/jobmanager"

	"go.uber.org/zap"
)

/*************************************  jm 相关接口 **/

// CreateTrainingJob JobManager 提交任务
func CreateTrainingJob(ctx context.Context,
	req *pb.CreateBatchJobRequest,
	batchJobEntity *entity.BatchJobsEntity,
	jobManagerClient pbjob.JobManagerServiceClient,
	workLoadType pbcommon.WorkloadType,
) (*pbjob.CreateJobResponse, error) {
	JobSpec, jobMeta := buildTrainingJobSpecAndMeta(req, batchJobEntity, workLoadType)
	resp, err := jobManagerClient.CreateJob(
		ctx,
		&pbjob.CreateJobRequest{
			Header:   req.Header,
			Metadata: jobMeta,
			Spec:     JobSpec,
		},
	)
	if err != nil {
		zap.S().Error("CreateTrainingJob",
			zap.Error(err),
			zap.Any("train_id", batchJobEntity.JobID),
		)
		return nil, errors.NewRPCErrorf(codes.TrainExternalServiceError, "job-manager : failed to create job: %v", err)
	}
	zap.S().Infof("CreateTrainingJob job_id: %v", resp.GetId())

	return resp, nil
}

// buildTrainingJobSpec 构建任务
func buildTrainingJobSpecAndMeta(req *pb.CreateBatchJobRequest,
	trainEntity *entity.BatchJobsEntity,
	workloadType pbcommon.WorkloadType,
) (*pbjob.JobSpec, *pbjob.JobMeta) {
	resourceList := make([]*pbjob.VersionedResource, 0)
	for _, dataset := range req.GetDatasetsConfig() {
		resourceList = append(resourceList, &pbjob.VersionedResource{
			ResourceId:   dataset.GetId(),
			ResourceType: pbjob.VersionedResourceType_DATASET,
			VersionId:    dataset.GetRev(),
		})
	}

	for _, model := range req.GetModelConfig() {
		resourceList = append(resourceList, &pbjob.VersionedResource{
			ResourceId:   model.GetId(),
			ResourceType: pbjob.VersionedResourceType_MODEL,
			VersionId:    model.GetRev(),
		})
	}

	jobMeta := &pbjob.JobMeta{
		Id:             trainEntity.JobID.String(),
		WorkloadType:   workloadType,
		WorkloadId:     trainEntity.JobID.String(),
		Priority:       req.GetRuntimeConfig().GetPriority(),
		OwnerId:        trainEntity.UserID,
		ProjectId:      trainEntity.ProjectID.String(),
		OrganizationId: trainEntity.OrganizationID.String(),
		QueueId:        req.GetRuntimeConfig().QueueId,
		ResourceRefs:   resourceList,
		Name:           trainEntity.JobName,
	}

	resourceGroups, err := crd.AddAllResource(req.GetResourceConfig())
	if err != nil {
		zap.S().Error("CreateTrainingJob",
			zap.Error(err),
			zap.Any("train_id", trainEntity.JobID),
		)
		return nil, nil
	}

	k8sObjects := &pbjob.WrappedK8SObject{
		Type:      pbjob.JobK8SObjectType_PYTORCH_JOB,
		IsCrucial: true,
		K8SObject: []byte(fmt.Sprintf("%s", trainEntity.RunResult.Yaml)),
	}

	jobSpec := &pbjob.JobSpec{
		JobQuotaRequestDetail: &pbcommon.JobQuotaRequestDetail{
			JobId:      trainEntity.JobID.String(),
			QueueId:    req.GetRuntimeConfig().QueueId,
			Priority:   req.GetRuntimeConfig().GetPriority(),
			QuotaItems: resourceGroups,
		},
		K8SObjects: []*pbjob.WrappedK8SObject{k8sObjects},
	}

	return jobSpec, jobMeta
}
