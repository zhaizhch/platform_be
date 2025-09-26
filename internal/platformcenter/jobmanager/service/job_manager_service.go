package service

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/convert"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/domain"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/repo"
	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	internalpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/jobmanager"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/jobmanager"

	gerrors "github.com/pkg/errors"
	"go.uber.org/zap"
	"google.golang.org/protobuf/types/known/emptypb"
	"gorm.io/gorm"
)

// JobManagerService job manager service
type JobManagerService struct {
	pb.UnimplementedJobManagerServiceServer
	db               *gorm.DB
	internalJMClient internalpb.JobManagerServiceClient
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

	resp, err := s.internalJMClient.CreateJob(ctx, req)
	if err != nil {
		zap.S().Errorf("CreateJob failed: %v", err)
		return nil, err
	}
	zap.S().Infof("CreateJob<%v>", req.Metadata.Id)
	return resp, nil
}

func validateJobSpecAPI(api *pb.JobSpec) error {
	crucialObjCount := 0
	for _, k8sObjAPI := range api.K8SObjects {
		if _, err := domain.NewWrappedK8sObject(domain.JobK8sObjectType(k8sObjAPI.Type.String()), k8sObjAPI.IsCrucial, k8sObjAPI.K8SObject); err != nil {
			return gerrors.Errorf("validate WrappedK8sObject<%v> failed:%v", k8sObjAPI.Type.String(), err)
		}
		if k8sObjAPI.IsCrucial {
			crucialObjCount++
		}
	}
	if crucialObjCount > 1 {
		return gerrors.New("more than 1 crucial k8sObjects in job spec")
	}
	if crucialObjCount == 0 {
		return gerrors.New("no crucial k8s object in job spec")
	}
	return nil
}

func (s *JobManagerService) deleteJobsOfWorkload(ctx context.Context, workloadID string) error {
	jobs, _, err := repo.JobRepo.ListJobs(ctx, s.db, &pb.ListJobsRequest{Filters: &pb.JobFilters{
		WorkloadIds: []string{workloadID},
	}})
	if err != nil {
		zap.S().Errorf("DeleteJobs workload<%s> failed: %v", workloadID, err)
		return errors.NewRPCErrorf(codes.DeleteJobsFailed, "deleteJobs workload<%s> failed: %v", workloadID, err)
	}

	for _, job := range jobs {
		if _, err := s.internalJMClient.DeleteJob(ctx, &internalpb.DeleteJobRequest{Id: job.ID.String()}); err != nil {
			zap.S().Errorf("DeleteJob workload<%s> %s failed: %v", workloadID, job, err)
			return err
		}
		zap.S().Infof("DeleteJob workload<%s> %s", workloadID, job)
	}

	return nil
}

// DeleteJobs implements jobmanager.JobManagerServiceServer.
func (s *JobManagerService) DeleteJobs(
	ctx context.Context,
	req *pb.DeleteJobsRequest,
) (*commonpb.BatchResponse, error) {
	// todo: 解析Header，鉴权&traceID

	var err error

	succeededIDs := make([]string, 0)

	for _, id := range req.WorkloadIds {
		if err = s.deleteJobsOfWorkload(ctx, id); err != nil {
			break
		}
		succeededIDs = append(succeededIDs, id)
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
	jobAPI := convert.Job(job)
	zap.S().Infof("GetJob<%v>", job.ID)

	return &pb.GetJobResponse{
		Job: jobAPI,
	}, nil
}

// GetPodLog implements jobmanager.JobManagerServiceServer.
func (s *JobManagerService) GetPodLog(ctx context.Context, req *pb.GetPodLogRequest) (*pb.GetPodLogResponse, error) {
	// todo: 解析Header，校验&traceID

	resp, err := s.internalJMClient.GetPodLog(ctx, req)
	if err != nil {
		zap.S().Errorf("GetPodLog %s failed: %v", req.Name, err)
		return nil, err
	}
	zap.S().Infof("GetPodLog %s", req.Name)
	return resp, nil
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
		jobsAPI[i] = convert.Job(jobs[i])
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
func (s *JobManagerService) ListPods(ctx context.Context, req *pb.ListPodsRequest) (*pb.ListPodsResponse, error) {
	// todo: 解析Header，鉴权&traceID

	pods, total, err := repo.PodRepo.ListPods(ctx, s.db, req)
	if err != nil {
		zap.S().Errorf("ListPods failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.ListPodsFailed, "ListJobs failed: %v", err)
	}
	podsAPI := make([]*pb.Pod, len(pods))
	for i := range pods {
		podsAPI[i] = convert.Pod(pods[i])
	}
	return &pb.ListPodsResponse{
		Pods:       podsAPI,
		PagingInfo: buildPagingInfo(req.Paging, total),
	}, nil
}

// ScaleJob implements jobmanager.JobManagerServiceServer.
func (s *JobManagerService) ScaleJob(ctx context.Context, req *pb.ScaleJobRequest) (*emptypb.Empty, error) {
	// todo: 解析Header，校验&traceID

	var err error
	if err := validateJobSpecAPI(req.Spec); err != nil {
		zap.S().Errorf("ScaleJob<%s> failed: %v", req.Id, err)
		return &emptypb.Empty{}, errors.NewRPCErrorf(codes.JobSpecInvalid, "ScaleJob<%s> failed: %v", req.Id, err)
	}

	var job *domain.Job
	if job, err = repo.JobRepo.GetJob(ctx, s.db, types.MustParseUUID(req.Id)); err != nil {
		zap.S().Errorf("ScaleJob<%s> failed: %v", req.Id, err)
		if gerrors.Is(err, gorm.ErrRecordNotFound) {
			return &emptypb.Empty{}, errors.NewRPCErrorf(codes.JobNotFound, "ScaleJob<%s> failed: %v", req.Id, err)
		}
		return &emptypb.Empty{}, errors.NewRPCErrorf(codes.ScaleJobFailed, "ScaleJob<%s> failed: %v", req.Id, err)
	}

	// todo: 校验申请配额中的MachineModel

	// 任务是否支持扩缩容
	if !job.Scalable() {
		zap.S().Errorf("ScaleJob<%s> failed: not scalable for workload type<%v>", req.Id, job.Metadata.WorkloadType)
		return &emptypb.Empty{}, errors.NewRPCErrorf(
			codes.ScaleJobNotAllowed,
			"ScaleJob<%s> failed: not scalable for workload type<%v>",
			req.Id,
			job.Metadata.WorkloadType,
		)
	}

	if _, err := s.internalJMClient.ScaleJob(ctx, req); err != nil {
		zap.S().Errorf("ScaleJob<%s> failed: %v", job.ID, err)
		return &emptypb.Empty{}, err
	}

	zap.S().Infof("ScaleJob<%s>", job.ID)
	return &emptypb.Empty{}, nil
}

func (s *JobManagerService) stopJob(ctx context.Context, job *domain.Job) error {
	if _, err := s.internalJMClient.StopJob(ctx, &internalpb.StopJobRequest{Id: job.ID.String()}); err != nil {
		zap.S().Errorf("StopJob %s failed: %v", job, err)
		return err
	}

	zap.S().Infof("StopJob %s", job)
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

// StopJobs implements jobmanager.JobManagerServiceServer.
func (s *JobManagerService) StopJobs(ctx context.Context, req *pb.StopJobsRequest) (*commonpb.BatchResponse, error) {
	// todo: 解析Header，校验&traceID

	var err error

	var jobs []*domain.Job
	if jobs, _, err = repo.JobRepo.ListJobs(ctx, s.db, &pb.ListJobsRequest{Filters: &pb.JobFilters{Ids: req.Ids}}); err != nil {
		zap.S().Errorf("StopJobs.ListJobs %+v failed: %v", req.Ids, err)
		return nil, errors.NewRPCErrorf(codes.StopJobFailed, "StopJobs.ListJobs failed: %v", err)
	}

	succeededIDs := make([]string, 0)

	for _, job := range jobs {
		if err = s.stopJob(ctx, job); err != nil {
			break
		}
		succeededIDs = append(succeededIDs, job.ID.String())
	}

	return &commonpb.BatchResponse{
		SucceededIds: succeededIDs,
		Error:        rpcError2Pb(err),
	}, nil
}
