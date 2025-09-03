package service

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/domain"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/repo"
	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/jobmanager"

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
		return nil, errors.NewRPCErrorf(codes.JobSpecInvalid, "CreateJob failed: %v", err)
	}

	// todo: 校验申请配额中的MachineModel

	// todo: 根据传入的queueID调用qm接口获取quotaID

	job := convertJobAPI(req)
	_ = job.InsertLatestOp(domain.OperationTypeStart, nil)

	// dryRun
	if req.DryRun {
		return &pb.CreateJobResponse{
			Id: job.ID.String(),
		}, nil
	}

	if err := s.db.Transaction(func(tx *gorm.DB) error {
		return repo.JobRepo.AddJob(ctx, s.db, job)
	}); err != nil {
		zap.S().Errorf("CreateJob failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.CreateJobFailed, "CreateJob failed: %v", err)
	}
	zap.S().Infof("CreateJob<%v>", job.ID)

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
		Spec:     convertJobSpec(&job.Spec, job.ID, job.Metadata.Ownership.QueueID),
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
		WorkloadType:   commonpb.WorkloadType(commonpb.WorkloadType_value[string(meta.WorkloadType)]),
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

func convertJobQuotaRequestAPI(req *commonpb.JobQuotaRequestDetail) domain.JobQuotaRequest {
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

func convertJobQuotaRequest(req *domain.JobQuotaRequest, jobID, queueID types.UUID) *commonpb.JobQuotaRequestDetail {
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

func convertJobSpec(spec *domain.JobSpec, jobID, queueID types.UUID) *pb.JobSpec {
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
		JobQuotaRequestDetail: convertJobQuotaRequest(&spec.JobQuotaRequestDetail, jobID, queueID),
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
		DisplayState:   pb.JobState(pb.JobState_value[string(status.DisplayState)]),
		OngoingScaleOp: ongoingScaleOp,
		LatestOpId:     status.LatestOpID.String(),
		LatestOpPhase:  pb.JobOperationPhase(pb.JobOperationPhase_value[string(status.LatestOpPhase)]),
		LatestOpType:   pb.JobOperationType(pb.JobOperationType_value[string(status.LatestOpType)]),
	}
}

func (s *JobManagerService) deleteJobsOfWorkload(ctx context.Context, workloadID string, dryRun bool) error {
	jobs, _, err := repo.JobRepo.ListJobs(ctx, s.db, &pb.ListJobsRequest{Filters: &pb.JobFilters{
		WorkloadIds: []string{workloadID},
	}})
	if err != nil {
		zap.S().Errorf("deleteJobsOfWorkload<%v> failed: %v", workloadID, err)
		return errors.NewRPCErrorf(codes.DeleteJobsFailed, "deleteJobsOfWorkload<%v> failed: %v", workloadID, err)
	}

	jobIDs := make([]string, len(jobs))
	for i, job := range jobs {
		jobIDs[i] = jobs[i].ID.String()
		// 状态迁移校验：只可删除已完成(SUCCEEDED/FAILED/STOPPED)的任务
		if err := job.InsertLatestOp(domain.OperationTypeDelete, nil); err != nil {
			zap.S().Errorf("deleteJobsOfWorkload<%v> failed for job<%v>: %v", workloadID, jobs[i].ID, err)
			return errors.NewRPCErrorf(codes.DeleteUncompletedJob, "deleteJobsOfWorkload<%v> failed for job<%v>: %v", workloadID, jobs[i].ID, err)
		}
	}

	// dryRun
	if dryRun {
		return nil
	}

	if err := s.db.Transaction(func(tx *gorm.DB) error {
		return repo.JobRepo.DeleteJobs(ctx, s.db, jobs)
	}); err != nil {
		zap.S().Errorf("deleteJobsOfWorkload<%v> failed: %v", workloadID, err)
		return errors.NewRPCErrorf(codes.DeleteJobsFailed, "deleteJobsOfWorkload<%v> failed: %v", workloadID, err)
	}
	zap.S().Infof("deleteJobsOfWorkload<WorkloadID:%v>, jobIDs: %+v", workloadID, jobIDs)
	return nil
}

// DeleteJobs implements jobmanager.JobManagerServiceServer.
func (s *JobManagerService) DeleteJobs(ctx context.Context, req *pb.DeleteJobsRequest) (*commonpb.BatchResponse, error) {
	// todo: 解析Header，鉴权&traceID

	var err error

	succeededIDs := make([]string, 0)

	for _, id := range req.WorkloadIds {
		if err = s.deleteJobsOfWorkload(ctx, id, req.DryRun); err != nil {
			break
		} else {
			succeededIDs = append(succeededIDs, id)
		}
	}

	return &commonpb.BatchResponse{
		SucceededIds: succeededIDs,
		Error:        rpcError2Pb(err),
	}, nil
}

// GetJob implements jobmanager.JobManagerServiceServer.
func (s *JobManagerService) GetJob(ctx context.Context, req *pb.GetJobRequest) (resp *pb.GetJobResponse, err error) {
	// todo: 解析Header，鉴权&traceID

	var job *domain.Job
	if job, err = repo.JobRepo.GetJob(ctx, s.db, types.MustParseUUID(req.Id)); err != nil {
		zap.S().Errorf("GetJob<%s> failed: %v", req.Id, err)
		if gerrors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.NewRPCErrorf(codes.JobNotFound, "GetJob failed: %v", err)
		}
		return nil, errors.NewRPCErrorf(codes.GetJobFailed, "GetJob failed: %v", err)
	}
	jobAPI := convertJob(job)
	zap.S().Infof("GetJob<%v>", job.ID)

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
		return nil, errors.NewRPCErrorf(codes.ListJobsFailed, "ListJobs failed: %v", err)
	}
	jobsAPI := make([]*pb.Job, len(jobs))
	for i := range jobs {
		jobsAPI[i] = convertJob(jobs[i])
	}
	return &pb.ListJobsResponse{
		Jobs:       jobsAPI,
		PagingInfo: buildPagingInfo(req.Paging, total),
	}, nil
}

func buildPagingInfo(pagingReq *commonpb.PagingRequest, total *int64) *commonpb.PagingInfo {
	pagingInfo := &commonpb.PagingInfo{}
	if pagingReq != nil {
		pagingInfo.Page = pagingReq.Page
		pagingInfo.PageSize = pagingReq.PageSize
	}
	pagingInfo.Total = *total
	return pagingInfo
}

// ListPods implements jobmanager.JobManagerServiceServer.
func (s *JobManagerService) ListPods(context.Context, *pb.ListPodsRequest) (*pb.ListPodsResponse, error) {
	panic("unimplemented")
}

// ScaleJob implements jobmanager.JobManagerServiceServer.
func (s *JobManagerService) ScaleJob(ctx context.Context, req *pb.ScaleJobRequest) (*emptypb.Empty, error) {
	// todo: 解析Header，校验&traceID

	var err error
	if err := validateJobSpecAPI(req.Spec); err != nil {
		zap.S().Errorf("ScaleJob<%s> failed: %v", req.Id, err)
		return nil, errors.NewRPCErrorf(codes.JobSpecInvalid, "ScaleJob<%s> failed: %v", req.Id, err)
	}

	var job *domain.Job
	if job, err = repo.JobRepo.GetJob(ctx, s.db, types.MustParseUUID(req.Id)); err != nil {
		zap.S().Errorf("ScaleJob<%s> failed: %v", req.Id, err)
		if gerrors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.NewRPCErrorf(codes.JobNotFound, "ScaleJob<%s> failed: %v", req.Id, err)
		}
		return nil, errors.NewRPCErrorf(codes.ScaleJobFailed, "ScaleJob<%s> failed: %v", req.Id, err)
	}

	// todo: 校验申请配额中的MachineModel

	// 任务是否支持扩缩容
	if !job.Scalable() {
		zap.S().Errorf("ScaleJob<%s> failed: not scalable for workload type<%v>", req.Id, job.Metadata.WorkloadType)
		return nil, errors.NewRPCErrorf(codes.ScaleJobNotAllowed, "ScaleJob<%s> failed: not scalable for workload type<%v>", req.Id, job.Metadata.WorkloadType)
	}

	// 扩缩容操作不会立即更新Job的spec，只有操作到达终态才会
	newSpec := convertJobSpecAPI(req.Spec)
	if err := job.InsertLatestOp(domain.OperationTypeScale, &newSpec); err != nil {
		zap.S().Errorf("ScaleJob<%s> failed: %v", req.Id, err)
		return nil, errors.NewRPCErrorf(codes.InvalidJobTransition, "ScaleJob<%s> failed: %v", req.Id, err)
	}

	// dryRun
	if req.DryRun {
		return &emptypb.Empty{}, nil
	}

	if err := s.db.Transaction(func(tx *gorm.DB) error {
		return repo.JobRepo.UpdateJob(ctx, s.db, job)
	}); err != nil {
		zap.S().Errorf("ScaleJob<%s> failed: %v", req.Id, err)
		return nil, errors.NewRPCErrorf(codes.CreateJobFailed, "ScaleJob<%s> failed: %v", req.Id, err)
	}
	zap.S().Infof("ScaleJob<%v>", job.ID)

	return &emptypb.Empty{}, nil
}

func (s *JobManagerService) stopJob(ctx context.Context, job *domain.Job, dryRun bool) error {
	// 任务状态迁移
	if err := job.InsertLatestOp(domain.OperationTypeStop, nil); err != nil {
		zap.S().Errorf("stopJob<%v> failed: %v", job.ID, err)
		return errors.NewRPCErrorf(codes.InvalidJobTransition, "stopJob<%v> failed: %v", job.ID, err)
	}

	// dryRun
	if dryRun {
		return nil
	}

	if err := s.db.Transaction(func(tx *gorm.DB) error {
		return repo.JobRepo.UpdateJob(ctx, s.db, job)
	}); err != nil {
		zap.S().Errorf("stopJob<%v> failed: %v", job.ID, err)
		return errors.NewRPCErrorf(codes.StopJobFailed, "stopJob<%v> failed: %v", job.ID, err)
	}
	zap.S().Infof("stopJob<%v>", job.ID)
	return nil
}

func rpcError2Pb(err error) *commonpb.ErrorResponse {
	rpcError := errors.AsRPCError(err)
	if rpcError == nil {
		return nil
	}
	return &commonpb.ErrorResponse{
		Code:    rpcError.Code,
		Message: rpcError.Message,
		Reason:  rpcError.Reason,
	}
}

// StopJob implements jobmanager.JobManagerServiceServer.
func (s *JobManagerService) StopJobs(ctx context.Context, req *pb.StopJobsRequest) (*commonpb.BatchResponse, error) {
	// todo: 解析Header，校验&traceID

	var err error

	var jobs []*domain.Job
	if jobs, _, err = repo.JobRepo.ListJobs(ctx, s.db, &pb.ListJobsRequest{Filters: &pb.JobFilters{Ids: req.Ids}}); err != nil {
		zap.S().Errorf("StopJobs[%+v] failed: %v", req.Ids, err)
		return nil, errors.NewRPCErrorf(codes.StopJobFailed, "StopJob failed: %v", err)
	}

	succeededIDs := make([]string, 0)

	for _, job := range jobs {
		if err = s.stopJob(ctx, job, req.DryRun); err != nil {
			break
		} else {
			succeededIDs = append(succeededIDs, job.ID.String())
		}
	}

	return &commonpb.BatchResponse{
		SucceededIds: succeededIDs,
		Error:        rpcError2Pb(err),
	}, nil
}
