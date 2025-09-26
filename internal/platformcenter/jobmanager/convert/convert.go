// Package convert 实现job manager相关的对象转换
package convert

import (
	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/domain"
	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/jobmanager"

	"google.golang.org/protobuf/types/known/timestamppb"
	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// Job converts job
func Job(job *domain.Job) *pb.Job {
	return &pb.Job{
		Metadata: JobMeta(&job.BaseModel, &job.Metadata),
		Status:   JobStatus(&job.Status),
		Spec:     JobSpec(&job.Spec, job.ID, job.Metadata.Ownership.QueueID),
	}
}

// Pod converts pod
func Pod(pod *domain.Pod) *pb.Pod {
	return &pb.Pod{
		Id:           pod.ID.String(),
		Name:         pod.Metadata.Name,
		JobId:        pod.Metadata.JobID.String(),
		WorkloadType: commonpb.WorkloadType(commonpb.WorkloadType_value[string(pod.Metadata.WorkloadType)]),
		WorkloadId:   pod.Metadata.WorkloadID.String(),
		State:        pb.PodState(pb.PodState_value[string(pod.Status.State)]),
		StateReason:  pod.Status.StateReason,
		CreatedAt:    timestamppb.New(pod.CreatedAt),
	}
}

// VersionedResources converts VersionedResources
func VersionedResources(vrs []domain.VersionedResource) []*pb.VersionedResource {
	output := make([]*pb.VersionedResource, 0)
	for i := range vrs {
		output = append(output, &pb.VersionedResource{
			ResourceId:   vrs[i].ResourceID.String(),
			VersionId:    vrs[i].VersionID.String(),
			ResourceType: pb.VersionedResourceType(pb.VersionedResourceType_value[string(vrs[i].ResourceType)]),
		})
	}
	return output
}

// JobMeta converts JobMeta
func JobMeta(baseModel *types.BaseModel, meta *domain.JobMeta) *pb.JobMeta {
	return &pb.JobMeta{
		Id:             baseModel.ID.String(),
		WorkloadType:   commonpb.WorkloadType(commonpb.WorkloadType_value[string(meta.WorkloadType)]),
		WorkloadId:     meta.WorkloadID.String(),
		QuotaId:        meta.QuotaID.String(),
		Priority:       string(meta.Priority),
		OwnerId:        meta.Ownership.OwnerID,
		QueueId:        meta.Ownership.QueueID.String(),
		ProjectId:      meta.Ownership.ProjectID.String(),
		OrganizationId: meta.Ownership.OrganizationID.String(),
		ResourceRefs:   VersionedResources(meta.ResourceRefs),
		CreatedAt:      timestamppb.New(baseModel.CreatedAt),
	}
}

// JobQuotaRequest converts JobQuotaRequest
func JobQuotaRequest(req *domain.JobQuotaRequest, jobID, queueID types.UUID) *commonpb.JobQuotaRequestDetail {
	items := make([]*commonpb.ComputingQuotaItem, 0)
	for _, item := range req.QuotaItems {
		items = append(items, &commonpb.ComputingQuotaItem{
			Replica: item.Replica,
			ComputingResourceSpec: &commonpb.ComputingResourceSpec{
				MachineModel:     item.ComputingResourceSpec.MachineModel,
				AcceleratorCount: item.ComputingResourceSpec.AcceleratorCount,
				CpuCores:         item.ComputingResourceSpec.CPUCores,
				HostMemMib:       item.ComputingResourceSpec.HostMemMiB,
			},
		})
	}
	return &commonpb.JobQuotaRequestDetail{
		JobId:      jobID.String(),
		QueueId:    queueID.String(),
		Priority:   req.Priority,
		QuotaItems: items,
	}
}

// JobSpec converts JobSpec
func JobSpec(spec *domain.JobSpec, jobID, queueID types.UUID) *pb.JobSpec {
	k8sObjsAPI := make([]*pb.WrappedK8SObject, 0)
	for _, obj := range spec.K8sObjects {
		k8sObjsAPI = append(k8sObjsAPI, &pb.WrappedK8SObject{
			Type:      pb.JobK8SObjectType(pb.JobK8SObjectType_value[string(obj.Type)]),
			IsCrucial: obj.IsCrucial,
			K8SObject: obj.K8sObjectBytes,
		})
	}
	return &pb.JobSpec{
		K8SObjects:            k8sObjsAPI,
		JobQuotaRequestDetail: JobQuotaRequest(&spec.JobQuotaRequestDetail, jobID, queueID),
	}
}

// JobStatus converts JobStatus
func JobStatus(status *domain.JobStatus) *pb.JobStatus {
	var ongoingScaleOp *pb.JobScaleOperation
	latestOp := status.LatestOp
	if latestOp != nil && latestOp.Spec.Type == domain.OperationTypeScale && !latestOp.Finished() {
		ongoingScaleOp = &pb.JobScaleOperation{
			Phase: pb.JobOperationPhase(pb.JobOperationPhase_value[string(latestOp.Spec.Type)]),
		}
	}
	pbStatus := &pb.JobStatus{
		State:          pb.JobState(pb.JobState_value[string(status.State)]),
		DisplayState:   pb.JobState(pb.JobState_value[string(status.DisplayState)]),
		OngoingScaleOp: ongoingScaleOp,
		LatestOpId:     status.LatestOpID.String(),
		LatestOpPhase:  pb.JobOperationPhase(pb.JobOperationPhase_value[string(status.LatestOpPhase)]),
		LatestOpType:   pb.JobOperationType(pb.JobOperationType_value[string(status.LatestOpType)]),
	}
	if status.StartedAt != nil {
		pbStatus.StartedAt = timestamppb.New(*status.StartedAt)
	}
	if status.FinishedAt != nil {
		pbStatus.FinishedAt = timestamppb.New(*status.FinishedAt)
	}

	return pbStatus
}

// JobAPI converts JobAPI
func JobAPI(req *pb.CreateJobRequest) *domain.Job {
	if req.Metadata.Id == "" {
		req.Metadata.Id = types.NewUUID().String()
	}
	return &domain.Job{
		BaseModel: types.BaseModel{ID: types.MustParseUUID(req.Metadata.Id)},
		Metadata:  JobMetaAPI(req.Metadata),
		Spec:      JobSpecAPI(req.Spec),
		Status:    domain.JobStatus{State: domain.JobStatePending},
	}
}

// JobSpecAPI converts JobSpecAPI
func JobSpecAPI(specAPI *pb.JobSpec) domain.JobSpec {
	k8sObjects := domain.WrappedK8sObjects{}
	for _, k8sObjAPI := range specAPI.K8SObjects {
		obj := domain.MustNewWrappedK8sObject(
			domain.JobK8sObjectType(k8sObjAPI.Type.String()),
			k8sObjAPI.IsCrucial,
			k8sObjAPI.K8SObject,
		)
		k8sObjects = append(k8sObjects, obj)
	}
	return domain.JobSpec{
		K8sObjects:            k8sObjects,
		JobQuotaRequestDetail: JobQuotaRequestAPI(specAPI.JobQuotaRequestDetail),
	}
}

// JobMetaAPI converts JobMetaAPI
func JobMetaAPI(meta *pb.JobMeta) domain.JobMeta {
	return domain.JobMeta{
		WorkloadType: domain.WorkloadType(meta.WorkloadType.String()),
		WorkloadID:   types.MustParseUUIDContainEmptyStr(meta.WorkloadId),
		QuotaID:      types.MustParseUUIDContainEmptyStr(meta.QuotaId),
		Priority:     domain.JobPriority(meta.Priority),
		Ownership: domain.Ownership{
			OwnerID:        meta.OwnerId,
			QueueID:        types.MustParseUUIDContainEmptyStr(meta.QueueId),
			ProjectID:      types.MustParseUUIDContainEmptyStr(meta.ProjectId),
			OrganizationID: types.MustParseUUIDContainEmptyStr(meta.OrganizationId),
		},
		ResourceRefs: VersionedResourcesAPI(meta.Id, meta.ResourceRefs),
	}
}

// VersionedResourcesAPI converts VersionedResourcesAPI
func VersionedResourcesAPI(jobID string, vrs []*pb.VersionedResource) []domain.VersionedResource {
	output := make([]domain.VersionedResource, 0)
	for _, vr := range vrs {
		output = append(output, domain.VersionedResource{
			JobID:        types.MustParseUUID(jobID),
			ResourceID:   types.MustParseUUID(vr.ResourceId),
			VersionID:    types.MustParseUUID(vr.VersionId),
			ResourceType: domain.ResourceType(vr.ResourceType.String()),
		})
	}
	return output
}

// JobQuotaRequestAPI converts JobQuotaRequestAPI
func JobQuotaRequestAPI(req *commonpb.JobQuotaRequestDetail) domain.JobQuotaRequest {
	items := make([]api.ComputingQuotaItem, 0)
	for _, itemAPI := range req.QuotaItems {
		items = append(items, api.ComputingQuotaItem{
			Replica:  itemAPI.Replica,
			Priority: itemAPI.Priority,
			ComputingResourceSpec: api.ComputingResourceSpec{
				MachineModel:     itemAPI.ComputingResourceSpec.MachineModel,
				AcceleratorCount: itemAPI.ComputingResourceSpec.AcceleratorCount,
				CPUCores:         itemAPI.ComputingResourceSpec.CpuCores,
				HostMemMiB:       itemAPI.ComputingResourceSpec.HostMemMib,
			},
		})
	}
	return domain.JobQuotaRequest{
		Priority:   req.Priority,
		QuotaItems: items,
	}
}

// GetPodLogRequest converts GetPodLogRequest
func GetPodLogRequest(req *pb.GetPodLogRequest) (string, *v1.PodLogOptions) {
	// 获取pod日志的可选项
	options := v1.PodLogOptions{
		TailLines:  req.TailLines,
		LimitBytes: req.LimitBytes,
	}
	// 是否限制日志最早时间
	if req.SinceTime != nil {
		sinceTime := metav1.NewTime(req.SinceTime.AsTime())
		options.SinceTime = &sinceTime
	}
	return req.Name, &options
}
