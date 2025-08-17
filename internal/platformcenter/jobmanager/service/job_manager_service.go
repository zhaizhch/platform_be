package service

import (
	"context"

	"go.uber.org/zap"
	"google.golang.org/protobuf/types/known/emptypb"
	"gorm.io/gorm"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/domain"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/repo"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/jobmanager"
)

type JobManagerService struct {
	pb.UnimplementedJobManagerServiceServer
	db *gorm.DB
}

var _ pb.JobManagerServiceServer = new(JobManagerService)

// CreateJob implements jobmanager.JobManagerServiceServer.
func (s *JobManagerService) CreateJob(ctx context.Context, req *pb.CreateJobRequest) (*pb.CreateJobResponse, error) {
	// todo: 解析Header，校验&traceID
	job := convertJobAPI(req)
	if err := repo.JobRepo.AddJob(ctx, s.db, job); err != nil {
		zap.S().Errorf("CreateJob failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.CreateJobFailed, "create job failed: %v", err)
	}
	zap.S().Infof("Create job<%v>", job.ID)

	return &pb.CreateJobResponse{
		Id: job.ID.String(),
	}, nil
}

func convertJobAPI(req *pb.CreateJobRequest) *domain.Job {
	return &domain.Job{
		Metadata: convertJobMetaAPI(req.Metadata),
	}
}

func convertJobMetaAPI(meta *pb.JobMeta) domain.JobMeta {
	return domain.JobMeta{
		WorkloadType: domain.WorkloadType(meta.WorkloadType.String()),
		WorkloadID:   types.MustParseUUIDContainEmptyStr(meta.WorkloadId),
		QuotaID:      types.MustParseUUIDContainEmptyStr(meta.QuotaId),
		Priority:     domain.JobPriority(meta.Priority),
		Ownership: domain.Ownership{
			OwnerID:       meta.OwnerId,
			QueueID:       types.MustParseUUIDContainEmptyStr(meta.QueueId),
			ProjectID:     types.MustParseUUIDContainEmptyStr(meta.ProjectId),
			OrgnizationID: types.MustParseUUIDContainEmptyStr(meta.OrganizationId),
		},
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
func (s *JobManagerService) GetJob(context.Context, *pb.GetJobRequest) (*pb.GetJobResponse, error) {
	panic("unimplemented")
}

// GetPodLog implements jobmanager.JobManagerServiceServer.
func (s *JobManagerService) GetPodLog(context.Context, *pb.GetPodLogRequest) (*pb.GetPodLogResponse, error) {
	panic("unimplemented")
}

// ListJobs implements jobmanager.JobManagerServiceServer.
func (s *JobManagerService) ListJobs(context.Context, *pb.ListJobsRequest) (*pb.ListJobsResponse, error) {
	panic("unimplemented")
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
