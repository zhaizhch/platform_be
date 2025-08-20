package service

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/domain"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/repo"
	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/jobmanager"
	quotapb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/quotamanager"

	gerrors "github.com/pkg/errors"
	"go.uber.org/zap"
	"google.golang.org/protobuf/types/known/emptypb"
	"gorm.io/gorm"
)

type JobManagerService struct {
	pb.UnimplementedJobManagerServiceServer
	db *gorm.DB
}

var _ pb.JobManagerServiceServer = new(JobManagerService)

// CreateJob implements jobmanager.JobManagerServiceServer.
func (s *JobManagerService) CreateJob(ctx context.Context, req *pb.CreateJobRequest) (*pb.CreateJobResponse, error) {
	// todo: 解析Header，校验&traceID
	if err := validateJobSpecAPI(req.Spec); err != nil {
		zap.S().Errorf("CreateJob failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.JobSpecInvalid, "create job failed: %v", err)
	}

	// todo: 校验申请配额中的MachineModel

	job := convertJobAPI(req)
	op := &domain.JobOperation{
		Metadata: domain.OperationMeta{JobID: job.ID},
		Spec:     domain.OperationSpec{Type: domain.OperationTypeStart, JobSpec: job.Spec},
		Status:   domain.OperationStatus{Phase: domain.OperationPhaseReceived},
	}
	job.Status.LatestOp = op
	if err := s.db.Transaction(func(tx *gorm.DB) error {
		return repo.JobRepo.AddJob(ctx, s.db, job)
	}); err != nil {
		zap.S().Errorf("CreateJob failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.CreateJobFailed, "create job failed: %v", err)
	}
	zap.S().Infof("Create job<%v>", job.ID)

	return &pb.CreateJobResponse{
		Id: job.ID.String(),
	}, nil
}

func validateJobSpecAPI(api *pb.JobSpec) error {
	for _, k8sObjAPI := range api.K8SObjects {
		if _, err := domain.NewWrappedK8sObject(domain.JobK8sObjectType(k8sObjAPI.Type.String()), k8sObjAPI.IsCrucial, k8sObjAPI.K8SObject); err != nil {
			return gerrors.Errorf("validate WrappedK8sObject<%v> failed:%v", k8sObjAPI.Type.String(), err)
		}
	}
	return nil
}

func convertJobAPI(req *pb.CreateJobRequest) *domain.Job {
	if len(req.Metadata.Id) == 0 {
		req.Metadata.Id = types.NewUUID().String()
	}
	return &domain.Job{
		BaseModel: types.BaseModel{ID: types.MustParseUUID(req.Metadata.Id)},
		Metadata:  convertJobMetaAPI(req.Metadata),
		Spec:      convertJobSpecAPI(req.Spec),
		Status:    domain.JobStatus{State: domain.JobStateCreated},
	}
}

func convertJob(job *domain.Job) *pb.Job {
	return &pb.Job{
		Metadata: convertJobMeta(job.ID.String(), &job.Metadata),
		Status:   convertJobStatus(&job.Status),
		Spec:     convertJobSpec(&job.Spec),
	}
}

func convertJobSpecAPI(specAPI *pb.JobSpec) domain.JobSpec {
	k8sObjects := domain.WrappedK8sObjects{}
	for _, k8sObjAPI := range specAPI.K8SObjects {
		obj := domain.MustNewWrappedK8sObject(domain.JobK8sObjectType(k8sObjAPI.Type.String()), k8sObjAPI.IsCrucial, k8sObjAPI.K8SObject)
		k8sObjects = append(k8sObjects, obj)
	}
	return domain.JobSpec{
		K8sObjects:            k8sObjects,
		JobQuotaRequestDetail: convertJobQuotaRequestAPI(specAPI.JobQuotaRequestDetail),
	}
}

func convertJobMetaAPI(meta *pb.JobMeta) domain.JobMeta {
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
		ResourceRefs: convertVersionedResourcesAPI(meta.Id, meta.ResourceRefs),
	}
}

func convertVersionedResourcesAPI(jobID string, vrs []*pb.VersionedResource) []domain.VersionedResource {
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

func convertVersionedResources(vrs []domain.VersionedResource) []*pb.VersionedResource {
	output := make([]*pb.VersionedResource, 0)
	for _, vr := range vrs {
		output = append(output, &pb.VersionedResource{
			ResourceId:   vr.ResourceID.String(),
			VersionId:    vr.VersionID.String(),
			ResourceType: pb.VersionedResourceType(pb.VersionedResourceType_value[string(vr.ResourceType)]),
		})
	}
	return output
}

func convertJobMeta(id string, meta *domain.JobMeta) *pb.JobMeta {
	return &pb.JobMeta{
		Id:             id,
		WorkloadType:   pb.WorkloadType(pb.WorkloadType_value[string(meta.WorkloadType)]),
		WorkloadId:     meta.WorkloadID.String(),
		QuotaId:        meta.QuotaID.String(),
		Priority:       string(meta.Priority),
		OwnerId:        meta.Ownership.OwnerID,
		QueueId:        meta.Ownership.QueueID.String(),
		ProjectId:      meta.Ownership.ProjectID.String(),
		OrganizationId: meta.Ownership.OrganizationID.String(),
		ResourceRefs:   convertVersionedResources(meta.ResourceRefs),
	}
}

func convertJobQuotaRequestAPI(api *quotapb.JobQuotaRequestDetail) domain.JobQuotaRequest {
	items := make([]domain.ComputingQuotaItem, 0)
	for _, itemAPI := range api.QuotaItems {
		items = append(items, domain.ComputingQuotaItem{
			Replica: itemAPI.Replica,
			ComputingResourceSpec: domain.ComputingResourceSpec{
				MachineModel:     itemAPI.ComputingResourceSpec.MachineModel,
				AcceleratorCount: itemAPI.ComputingResourceSpec.AcceleratorCount,
				CpuCores:         itemAPI.ComputingResourceSpec.CpuCores,
				HostMemMib:       itemAPI.ComputingResourceSpec.HostMemMib,
			},
		})
	}
	return domain.JobQuotaRequest{
		SubJobCount: api.SubJobCount,
		QuotaItems:  items,
	}
}

func convertJobQuotaRequest(req *domain.JobQuotaRequest) *quotapb.JobQuotaRequestDetail {
	items := make([]*commonpb.ComputingQuotaItem, 0)
	for _, item := range req.QuotaItems {
		items = append(items, &commonpb.ComputingQuotaItem{
			Replica: item.Replica,
			ComputingResourceSpec: &commonpb.ComputingResourceSpec{
				MachineModel:     item.ComputingResourceSpec.MachineModel,
				AcceleratorCount: item.ComputingResourceSpec.AcceleratorCount,
				CpuCores:         item.ComputingResourceSpec.CpuCores,
				HostMemMib:       item.ComputingResourceSpec.HostMemMib,
			},
		})
	}
	return &quotapb.JobQuotaRequestDetail{
		SubJobCount: req.SubJobCount,
		QuotaItems:  items,
	}
}

func convertJobSpec(spec *domain.JobSpec) *pb.JobSpec {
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
		JobQuotaRequestDetail: convertJobQuotaRequest(&spec.JobQuotaRequestDetail),
	}
}

func convertJobStatus(status *domain.JobStatus) *pb.JobStatus {
	var ongoingScaleOp *pb.JobScaleOperation
	latestOp := status.LatestOp
	if latestOp != nil && latestOp.Spec.Type == domain.OperationTypeScale && latestOp.Status.Phase != domain.OperationPhaseExecuted {
		ongoingScaleOp = &pb.JobScaleOperation{
			Phase: pb.JobOperationPhase(pb.JobOperationPhase_value[string(latestOp.Spec.Type)]),
		}
	}
	return &pb.JobStatus{
		State:          pb.JobState(pb.JobState_value[string(status.State)]),
		OngoingScaleOp: ongoingScaleOp,
		LatestOpId:     status.LatestOpID.String(),
		LatestOpPhase:  pb.JobOperationPhase(pb.JobOperationPhase_value[string(status.LatestOpPhase)]),
		LatestOpType:   pb.JobOperationType(pb.JobOperationType_value[string(status.LatestOpType)]),
	}
}

// CreateQueue implements jobmanager.JobManagerServiceServer.
func (s *JobManagerService) CreateQueue(context.Context, *pb.CreateQueueRequest) (*pb.CreateQueueResponse, error) {
	panic("unimplemented")
}

// DeleteJobs implements jobmanager.JobManagerServiceServer.
func (s *JobManagerService) DeleteJobs(context.Context, *pb.DeleteJobsRequest) (*emptypb.Empty, error) {
	panic("unimplemented")
}

// GetJob implements jobmanager.JobManagerServiceServer.
func (s *JobManagerService) GetJob(ctx context.Context, req *pb.GetJobRequest) (resp *pb.GetJobResponse, err error) {
	// todo: 解析Header，鉴权&traceID

	var job *domain.Job
	if job, err = repo.JobRepo.GetJob(ctx, s.db, req.Id); err != nil {
		zap.S().Errorf("GetJob<%s> failed: %v", req.Id, err)
		if gerrors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.NewRPCErrorf(codes.JobNotFound, "get job failed: %v", err)
		}
		return nil, errors.NewRPCErrorf(codes.GetJobFailed, "get job failed: %v", err)
	}
	jobAPI := convertJob(job)
	zap.S().Infof("Get job<%v>", job.ID)

	return &pb.GetJobResponse{
		Job: jobAPI,
	}, nil
}

// GetPodLog implements jobmanager.JobManagerServiceServer.
func (s *JobManagerService) GetPodLog(context.Context, *pb.GetPodLogRequest) (*pb.GetPodLogResponse, error) {
	panic("unimplemented")
}

// ListJobs implements jobmanager.JobManagerServiceServer.
func (s *JobManagerService) ListJobs(ctx context.Context, req *pb.ListJobsRequest) (*pb.ListJobsResponse, error) {
	// todo: 解析Header，鉴权&traceID

	jobs, total, err := repo.JobRepo.ListJobs(ctx, s.db, req)
	if err != nil {
		zap.S().Errorf("ListJobs failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.GetJobFailed, "list jobs failed: %v", err)
	}
	jobsAPI := make([]*pb.Job, len(jobs))
	for i := range jobs {
		jobsAPI[i] = convertJob(jobs[i])
	}
	return &pb.ListJobsResponse{
		Jobs:  jobsAPI,
		Total: total,
	}, nil
}

// ListPods implements jobmanager.JobManagerServiceServer.
func (s *JobManagerService) ListPods(context.Context, *pb.ListPodsRequest) (*pb.ListPodsResponse, error) {
	panic("unimplemented")
}

// ScaleJob implements jobmanager.JobManagerServiceServer.
func (s *JobManagerService) ScaleJob(context.Context, *pb.ScaleJobRequest) (*emptypb.Empty, error) {
	panic("unimplemented")
}

// StopJob implements jobmanager.JobManagerServiceServer.
func (s *JobManagerService) StopJob(context.Context, *pb.StopJobRequest) (*emptypb.Empty, error) {
	panic("unimplemented")
}
