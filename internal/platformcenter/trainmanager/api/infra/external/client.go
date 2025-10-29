// Package external client for other services
package external

import (
	"context"
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/entity"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbjob "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/jobmanager"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/trainmanager"

	kubeflowv1 "github.com/kubeflow/training-operator/pkg/apis/kubeflow.org/v1"
	"go.uber.org/zap"
)

/*************************************  jm 相关接口 **/

// CreateFineTuneJob Job Manager 提交任务
func CreateFineTuneJob(ctx context.Context,
	req *pb.CreateFinetunesTaskRequest,
	trainEntity *entity.TrainDetailEntity,
	jobManagerClient pbjob.JobManagerServiceClient,
) (*pbjob.CreateJobResponse, error) {
	JobSpec, jobMeta := buildFinetuneJobSpecAndMeta(req, trainEntity)
	resp, err := jobManagerClient.CreateJob(
		ctx,
		&pbjob.CreateJobRequest{
			Header:   req.Header,
			Metadata: jobMeta,
			Spec:     JobSpec,
		},
	)
	if err != nil {
		zap.S().Error("CreateFineTuneJob",
			zap.Error(err),
			zap.Any("train_id", trainEntity.TrainID),
		)
		return nil, errors.NewRPCErrorf(codes.TrainExternalServiceError, "job-manager : failed to create job: %v", err)
	}
	zap.S().Infof("CreateFineTuneJob job_id: %v", resp.GetId())

	return resp, nil
}

// CreateTrainingJob JobManager 提交任务
func CreateTrainingJob(ctx context.Context,
	req *pb.CreateTrainingsTaskRequest,
	trainEntity *entity.TrainDetailEntity,
	jobManagerClient pbjob.JobManagerServiceClient,
) (*pbjob.CreateJobResponse, error) {
	JobSpec, jobMeta := buildTrainingJobSpecAndMeta(req, trainEntity)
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
			zap.Any("train_id", trainEntity.TrainID),
		)
		return nil, errors.NewRPCErrorf(codes.TrainExternalServiceError, "job-manager : failed to create job: %v", err)
	}
	zap.S().Infof("CreateTrainingJob job_id: %v", resp.GetId())

	return resp, nil
}

// buildTrainingJobSpec 构建任务
func buildTrainingJobSpecAndMeta(req *pb.CreateTrainingsTaskRequest,
	trainEntity *entity.TrainDetailEntity,
) (*pbjob.JobSpec, *pbjob.JobMeta) {
	resourceList := make([]*pbjob.VersionedResource, 0)
	for _, dataset := range req.GetTrainDatasets().GetDatasets() {
		resourceList = append(resourceList, &pbjob.VersionedResource{
			ResourceId:   dataset.GetId(),
			ResourceType: pbjob.VersionedResourceType_DATASET,
			VersionId:    dataset.GetRev(),
		})
	}

	for _, model := range req.GetModel() {
		resourceList = append(resourceList, &pbjob.VersionedResource{
			ResourceId:   model.GetId(),
			ResourceType: pbjob.VersionedResourceType_MODEL,
			VersionId:    model.GetRev(),
		})
	}

	jobMeta := &pbjob.JobMeta{
		Id:             trainEntity.TrainID.String(),
		WorkloadType:   pbcommon.WorkloadType_TRAINING,
		WorkloadId:     trainEntity.TrainID.String(),
		Priority:       req.GetRuntimeConfig().GetPriority(),
		OwnerId:        trainEntity.UserID,
		ProjectId:      trainEntity.ProjectID.String(),
		OrganizationId: trainEntity.OrganizationID.String(),
		QueueId:        req.GetRuntimeConfig().QueueId,
		ResourceRefs:   resourceList,
	}

	resourceGroups := make([]*pbcommon.ComputingQuotaItem, 0, len(req.GetRuntimeConfig().GetResourceGroups()))
	for _, item := range req.GetRuntimeConfig().GetResourceGroups() {
		resourceGroups = append(resourceGroups, item)
	}

	k8sObjects := &pbjob.WrappedK8SObject{
		Type:      transTrainFrameworkToK8sObjectType(req.GetTrainFramework()),
		IsCrucial: true,
		K8SObject: []byte(fmt.Sprintf("%s", trainEntity.TrainResults.Yaml)),
	}

	jobSpec := &pbjob.JobSpec{
		JobQuotaRequestDetail: &pbcommon.JobQuotaRequestDetail{
			JobId:      trainEntity.TrainID.String(),
			QueueId:    req.GetRuntimeConfig().QueueId,
			Priority:   req.GetRuntimeConfig().GetPriority(),
			QuotaItems: resourceGroups,
		},
		K8SObjects: []*pbjob.WrappedK8SObject{k8sObjects},
	}

	return jobSpec, jobMeta
}

// buildFinetuneJobSpecAndMeta
func buildFinetuneJobSpecAndMeta(req *pb.CreateFinetunesTaskRequest,
	trainEntity *entity.TrainDetailEntity,
) (*pbjob.JobSpec, *pbjob.JobMeta) {
	resourceList := make([]*pbjob.VersionedResource, 0)
	for _, dataset := range req.GetTrainDatasets().GetDatasets() {
		resourceList = append(resourceList, &pbjob.VersionedResource{
			ResourceId:   dataset.GetId(),
			ResourceType: pbjob.VersionedResourceType_DATASET,
			VersionId:    dataset.GetRev(),
		})
	}

	resourceList = append(resourceList, &pbjob.VersionedResource{
		ResourceId:   req.GetModel().GetId(),
		ResourceType: pbjob.VersionedResourceType_MODEL,
		VersionId:    req.GetModel().GetRev(),
	})

	jobMeta := &pbjob.JobMeta{
		Id:             trainEntity.TrainID.String(),
		WorkloadType:   pbcommon.WorkloadType_TRAINING,
		WorkloadId:     trainEntity.TrainID.String(),
		Priority:       req.GetRuntimeConfig().GetPriority(),
		OwnerId:        trainEntity.UserID,
		ProjectId:      trainEntity.ProjectID.String(),
		OrganizationId: trainEntity.OrganizationID.String(),
		QueueId:        req.GetRuntimeConfig().QueueId,
		ResourceRefs:   resourceList,
	}

	resourceGroups := make([]*pbcommon.ComputingQuotaItem, 0, 1)
	resourceGroups = append(
		resourceGroups,
		req.GetRuntimeConfig().GetResourceGroups()[string(kubeflowv1.PyTorchJobReplicaTypeWorker)],
	)

	k8sObjects := &pbjob.WrappedK8SObject{
		Type:      transTrainFrameworkToK8sObjectType(trainEntity.TrainFramework),
		IsCrucial: true,
		K8SObject: []byte(fmt.Sprintf("%s", trainEntity.TrainResults.Yaml)),
	}

	jobSpec := &pbjob.JobSpec{
		JobQuotaRequestDetail: &pbcommon.JobQuotaRequestDetail{
			JobId:      trainEntity.TrainID.String(),
			QueueId:    req.GetRuntimeConfig().QueueId,
			Priority:   req.GetRuntimeConfig().GetPriority(),
			QuotaItems: resourceGroups,
		},
		K8SObjects: []*pbjob.WrappedK8SObject{k8sObjects},
	}

	return jobSpec, jobMeta
}

// transTrainFrameworkToK8sObjectType 转化训练框架为K8sObjectType
func transTrainFrameworkToK8sObjectType(trainFramework string) pbjob.JobK8SObjectType {
	switch trainFramework {
	case api.TrainFrameworkList[0]:
		return pbjob.JobK8SObjectType_PYTORCH_JOB
	case api.TrainFrameworkList[1]:
		return pbjob.JobK8SObjectType_TF_JOB
	case api.TrainFrameworkList[2]:
		return pbjob.JobK8SObjectType_MPI_JOB
	default:
		return pbjob.JobK8SObjectType_PYTORCH_JOB
	}
}
