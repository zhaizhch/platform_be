// Package external client for other services
package external

import (
	"context"
	"encoding/json"
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/offlinejob/crd"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/entity"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbjob "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/jobmanager"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/trainmanager"

	"go.uber.org/zap"
	corev1 "k8s.io/api/core/v1"
)

/*************************************  jm 相关接口 **/

// CreateFineTuneJob Job Manager 提交任务
func CreateFineTuneJob(ctx context.Context,
	req *pb.CreateFinetunesTaskRequest,
	trainEntity *entity.TrainDetailEntity,
	jobManagerClient pbjob.JobManagerServiceClient,
	secret *corev1.Secret,
) (*pbjob.CreateJobResponse, error) {
	JobSpec, jobMeta := buildFinetuneJobSpecAndMeta(req, trainEntity, secret)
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
	secret *corev1.Secret,
) (*pbjob.CreateJobResponse, error) {
	JobSpec, jobMeta := buildTrainingJobSpecAndMeta(req, trainEntity, secret)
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
	trainEntity *entity.TrainDetailEntity, secret *corev1.Secret,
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
		Name:           req.GetName(),
	}

	resourceGroups, err := crd.AddAllResource(req.GetRuntimeConfig().GetResourceGroups())
	if err != nil {
		zap.S().Error("CreateTrainingJob",
			zap.Error(err),
			zap.Any("train_id", trainEntity.TrainID),
		)
		return nil, nil
	}

	k8sObjects := make([]*pbjob.WrappedK8SObject, 0, 2)

	// 添加Job CR
	jobCrObject := &pbjob.WrappedK8SObject{
		Type:      transTrainFrameworkToK8sObjectType(req.GetTrainFramework()),
		IsCrucial: true,
		K8SObject: []byte(fmt.Sprintf("%s", trainEntity.TrainResults.Yaml)),
	}
	k8sObjects = append(k8sObjects, jobCrObject)

	// 添加Secret CR
	secretJSON, _ := json.Marshal(secret)
	zap.S().Debugf("buildFinetuneJobSpecAndMeta secret: %s", secretJSON)
	secretObject := &pbjob.WrappedK8SObject{
		Type:      pbjob.JobK8SObjectType_SECRET,
		IsCrucial: false,
		K8SObject: secretJSON,
	}
	k8sObjects = append(k8sObjects, secretObject)

	// 组装参数
	jobSpec := &pbjob.JobSpec{
		JobQuotaRequestDetail: &pbcommon.JobQuotaRequestDetail{
			JobId:      trainEntity.TrainID.String(),
			QueueId:    req.GetRuntimeConfig().QueueId,
			Priority:   req.GetRuntimeConfig().GetPriority(),
			QuotaItems: resourceGroups,
		},
		K8SObjects: k8sObjects,
	}

	return jobSpec, jobMeta
}

// buildFinetuneJobSpecAndMeta
func buildFinetuneJobSpecAndMeta(req *pb.CreateFinetunesTaskRequest,
	trainEntity *entity.TrainDetailEntity, secret *corev1.Secret,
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
		WorkloadType:   pbcommon.WorkloadType_TRAINING_FT,
		WorkloadId:     trainEntity.TrainID.String(),
		Priority:       req.GetRuntimeConfig().GetPriority(),
		OwnerId:        trainEntity.UserID,
		ProjectId:      trainEntity.ProjectID.String(),
		OrganizationId: trainEntity.OrganizationID.String(),
		QueueId:        req.GetRuntimeConfig().QueueId,
		ResourceRefs:   resourceList,
		Name:           req.GetName(),
	}

	resourceGroups, err := crd.AddAllResource(req.GetRuntimeConfig().GetResourceGroups())
	if err != nil {
		zap.S().Error("CreateTrainingJob",
			zap.Error(err),
			zap.Any("train_id", trainEntity.TrainID),
		)
		return nil, nil
	}

	k8sObjects := make([]*pbjob.WrappedK8SObject, 0, 2)

	zap.S().Debugf(" yaml : %+v", trainEntity.TrainResults.Yaml)
	// 添加Job CR
	jobCrObject := &pbjob.WrappedK8SObject{
		Type:      transTrainFrameworkToK8sObjectType(trainEntity.TrainFramework),
		IsCrucial: true,
		K8SObject: []byte(fmt.Sprintf("%s", trainEntity.TrainResults.Yaml)),
	}
	k8sObjects = append(k8sObjects, jobCrObject)

	secretJSON, _ := json.Marshal(secret)
	zap.S().Debugf("buildFinetuneJobSpecAndMeta secret: %s", secretJSON)
	// 如果存在TaskKeyInfo，则创建Secret CR
	if trainEntity.TrainResults.TaskKeyInfo.ID != "" && trainEntity.TrainResults.TaskKeyInfo.TaskAPIKey != "" {
		secretObject := &pbjob.WrappedK8SObject{
			Type:      pbjob.JobK8SObjectType_SECRET,
			IsCrucial: false,
			K8SObject: secretJSON,
		}
		k8sObjects = append(k8sObjects, secretObject)
	}

	jobSpec := &pbjob.JobSpec{
		JobQuotaRequestDetail: &pbcommon.JobQuotaRequestDetail{
			JobId:      trainEntity.TrainID.String(),
			QueueId:    req.GetRuntimeConfig().QueueId,
			Priority:   req.GetRuntimeConfig().GetPriority(),
			QuotaItems: resourceGroups,
		},
		K8SObjects: k8sObjects,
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
