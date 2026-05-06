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
func Job(job *domain.Job, includeMetadata, includeSpec, includeStatus bool) *pb.Job {
	jobAPI := &pb.Job{Metadata: &pb.JobMeta{Id: job.ID.String()}}
	if includeMetadata {
		jobAPI.Metadata = JobMeta(&job.BaseModel, &job.Metadata)
	}
	if includeSpec {
		jobAPI.Spec = JobSpec(&job.Spec)
	}
	if includeStatus {
		jobAPI.Status = JobStatus(&job.Status)
	}
	return jobAPI
}

// Pod converts pod
func Pod(pod *domain.Pod) *pb.Pod {
	return &pb.Pod{
		Id:                pod.ID.String(),
		Name:              pod.Metadata.Name,
		JobId:             pod.Metadata.JobID.String(),
		WorkloadType:      commonpb.WorkloadType(commonpb.WorkloadType_value[string(pod.Metadata.WorkloadType)]),
		WorkloadId:        pod.Metadata.WorkloadID.String(),
		State:             pb.PodState(pb.PodState_value[string(pod.Status.State)]),
		StateReason:       pod.Status.StateReason,
		CreatedAt:         timestamppb.New(pod.CreatedAt),
		ContainerStatuses: ContainerStatuses(pod.Status.Containers),
	}
}

// ContainerStatuses converts ContainerStatuses
func ContainerStatuses(statuses domain.ContainerStatuses) (output []*pb.ContainerStatus) {
	for _, status := range statuses {
		output = append(output, &pb.ContainerStatus{
			Id:   status.ID,
			Name: status.Name,
		})
	}
	return output
}

// VersionedResources converts VersionedResources
func VersionedResources(vrs []domain.VersionedResource) []*pb.VersionedResource {
	output := make([]*pb.VersionedResource, 0)
	for i := range vrs {
		output = append(output, &pb.VersionedResource{
			ResourceId:   vrs[i].ResourceID.String(),
			VersionId:    vrs[i].VersionID.String(),
			ResourceType: pb.VersionedResourceType(pb.VersionedResourceType_value[string(vrs[i].ResourceType)]),
			ModelType:    vrs[i].ModelType,
			OwnerType:    vrs[i].OwnerType,
		})
	}
	return output
}

// JobMeta converts JobMeta
func JobMeta(baseModel *types.BaseModel, meta *domain.JobMeta) *pb.JobMeta {
	return &pb.JobMeta{
		Id:           baseModel.ID.String(),
		Name:         meta.Name,
		QueueName:    meta.QueueName,
		WorkloadType: commonpb.WorkloadType(commonpb.WorkloadType_value[string(meta.WorkloadType)]),
		WorkloadId:   meta.WorkloadID.String(),
		// QuotaId:        meta.QuotaID.String(),
		Priority:       string(meta.Priority),
		OwnerId:        meta.Ownership.OwnerID,
		QueueId:        meta.Ownership.QueueID.String(),
		ProjectId:      meta.Ownership.ProjectID.String(),
		OrganizationId: meta.Ownership.OrganizationID.String(),
		ClusterId:      meta.Ownership.ClusterID.String(),
		ResourceRefs:   VersionedResources(meta.ResourceRefs),
		CreatedAt:      timestamppb.New(baseModel.CreatedAt),
	}
}

// JobQuotaRequest converts JobQuotaRequest
func JobQuotaRequest(req *domain.JobQuotaRequest) *commonpb.JobQuotaRequestDetail {
	items := make([]*commonpb.ComputingQuotaItem, 0)
	for _, item := range req.QuotaItems {
		items = append(items, &commonpb.ComputingQuotaItem{
			Priority: item.Priority,
			Replica:  item.Replica,
			ComputingResourceSpec: &commonpb.ComputingResourceSpec{
				MachineModel:     item.ComputingResourceSpec.MachineModel,
				AcceleratorCount: item.ComputingResourceSpec.AcceleratorCount,
				CpuCores:         item.ComputingResourceSpec.CpuCores,
				HostMemMib:       item.ComputingResourceSpec.HostMemMiB,
			},
		})
	}
	var storageQuotaUsages *commonpb.StorageQuotaUsage
	if req.StorageQuotaUsages != nil {
		storageQuotaUsages = &commonpb.StorageQuotaUsage{
			EntityOrUserInfo: &commonpb.StorageQuotaUsage_UserInfo{
				UserInfo: &commonpb.UserStorageInfo{
					UserId:    req.StorageQuotaUsages.UserID,
					ProjectId: req.StorageQuotaUsages.ProjectID,
				},
			},
			AssetType:  req.StorageQuotaUsages.AssetType,
			AssetId:    req.StorageQuotaUsages.AssetID,
			UsageBytes: req.StorageQuotaUsages.UsageBytes,
			Enforce:    req.StorageQuotaUsages.Enforce,
		}
	}

	return &commonpb.JobQuotaRequestDetail{
		JobId:              req.JobID,
		QueueId:            req.QueueID,
		Priority:           req.Priority,
		QuotaItems:         items,
		StorageQuotaUsages: storageQuotaUsages,
	}
}

// JobSpec converts JobSpec
func JobSpec(spec *domain.JobSpec) *pb.JobSpec {
	return &pb.JobSpec{
		JobQuotaRequestDetail: JobQuotaRequest(&spec.JobQuotaRequestDetail),
	}
}

// JobStatus converts JobStatus
func JobStatus(status *domain.JobStatus) *pb.JobStatus {
	var ongoingScaleOp *pb.JobScaleOperation
	latestOp := status.LatestOp
	if latestOp != nil && latestOp.Spec.Type == domain.OperationTypeScale && !latestOp.Finished() {
		ongoingScaleOp = &pb.JobScaleOperation{
			Phase:     pb.JobOperationPhase(pb.JobOperationPhase_value[string(latestOp.Status.Phase)]),
			Scheduled: latestOp.Status.Scheduled,
		}
	}
	pbStatus := &pb.JobStatus{
		State:          commonpb.JobState(commonpb.JobState_value[string(status.State)]),
		StateReason:    status.StateReason,
		StateMessage:   status.StateMessage,
		ReadyReplicas:  status.ReadyReplicas,
		ReplicaStatus:  ReplicaStatus(status.ReplicaStatus),
		OngoingScaleOp: ongoingScaleOp,
	}
	if status.StartedAt != nil {
		pbStatus.StartedAt = timestamppb.New(*status.StartedAt)
	}
	if status.FinishedAt != nil {
		pbStatus.FinishedAt = timestamppb.New(*status.FinishedAt)
	}

	return pbStatus
}

// ReplicaStatus converts ReplicaStatus
func ReplicaStatus(status types.ReplicaStatus) *commonpb.JobReplicaStatus {
	if len(status.RoleStatuses) == 0 {
		return nil
	}
	output := &commonpb.JobReplicaStatus{
		RoleStatuses: make([]*commonpb.RoleStatus, len(status.RoleStatuses)),
	}
	for i := range len(status.RoleStatuses) {
		output.RoleStatuses[i] = &commonpb.RoleStatus{
			Name:          status.RoleStatuses[i].Name,
			ReadyReplicas: status.RoleStatuses[i].ReadyReplicas,
		}
	}
	return output
}

// JobAPI converts JobAPI
func JobAPI(req *pb.CreateJobRequest) *domain.Job {
	return &domain.Job{
		BaseModel: types.BaseModel{ID: types.MustParseUUID(req.Metadata.Id)},
		Metadata:  JobMetaAPI(req.Metadata),
		Spec:      JobSpecAPI(req.Spec),
		Status:    domain.JobStatus{State: domain.JobStatePending},
	}
}

// JobSpecAPI converts JobSpecAPI
func JobSpecAPI(specAPI *pb.JobSpec) domain.JobSpec {
	k8sObjects := types.WrappedK8sObjects{}
	for _, k8sObjAPI := range specAPI.K8SObjects {
		obj := types.MustNewWrappedK8sObject(
			types.JobK8sObjectType(k8sObjAPI.Type.String()),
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
		Name:         meta.Name,
		QueueName:    meta.QueueName,
		WorkloadType: domain.WorkloadType(meta.WorkloadType.String()),
		WorkloadID:   types.MustParseUUIDContainEmptyStr(meta.WorkloadId),
		// QuotaID:      types.MustParseUUIDContainEmptyStr(meta.QuotaId),
		Priority: domain.JobPriority(meta.Priority),
		Ownership: domain.Ownership{
			OwnerID:        meta.OwnerId,
			QueueID:        types.MustParseUUIDContainEmptyStr(meta.QueueId),
			ProjectID:      types.MustParseUUIDContainEmptyStr(meta.ProjectId),
			OrganizationID: types.MustParseUUIDContainEmptyStr(meta.OrganizationId),
			ClusterID:      types.MustParseUUIDContainEmptyStr(meta.ClusterId),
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
			ModelType:    vr.ModelType,
			OwnerType:    vr.OwnerType,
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
				CpuCores:         itemAPI.ComputingResourceSpec.CpuCores,
				HostMemMiB:       itemAPI.ComputingResourceSpec.HostMemMib,
			},
		})
	}
	var storageQuotaUsages *domain.StorageQuotaUsage
	if req.StorageQuotaUsages != nil {
		storageQuotaUsages = &domain.StorageQuotaUsage{
			UserID:     req.StorageQuotaUsages.GetUserInfo().GetUserId(),
			ProjectID:  req.StorageQuotaUsages.GetUserInfo().GetProjectId(),
			AssetType:  req.StorageQuotaUsages.AssetType,
			AssetID:    req.StorageQuotaUsages.AssetId,
			UsageBytes: req.StorageQuotaUsages.UsageBytes,
			Enforce:    req.StorageQuotaUsages.Enforce,
		}
	}

	return domain.JobQuotaRequest{
		JobID:              req.JobId,
		QueueID:            req.QueueId,
		Priority:           req.Priority,
		QuotaItems:         items,
		StorageQuotaUsages: storageQuotaUsages,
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
