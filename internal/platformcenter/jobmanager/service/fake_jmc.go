package service

import (
	"context"

	internalpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/jobmanager"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/jobmanager"

	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/emptypb"
)

type fakeJMCService struct{}

// UpdateJobForTest implements jobmanager.JobManagerServiceClient.
func (f *fakeJMCService) UpdateJobForTest(
	_ context.Context,
	_ *jobmanager.UpdateJobForTestRequest,
	_ ...grpc.CallOption,
) (*emptypb.Empty, error) {
	panic("unimplemented")
}

// GetPodLog implements jobmanager.JobManagerServiceClient.
func (f *fakeJMCService) GetPodLog(
	_ context.Context,
	_ *jobmanager.GetPodLogRequest,
	_ ...grpc.CallOption,
) (*jobmanager.GetPodLogResponse, error) {
	return nil, nil
}

// DeleteJob implements jobmanager.JobManagerServiceClient.
func (f *fakeJMCService) DeleteJob(
	_ context.Context,
	_ *internalpb.DeleteJobRequest,
	_ ...grpc.CallOption,
) (*emptypb.Empty, error) {
	return nil, nil
}

// StopJob implements jobmanager.JobManagerServiceClient.
func (f *fakeJMCService) StopJob(
	_ context.Context,
	_ *internalpb.StopJobRequest,
	_ ...grpc.CallOption,
) (*emptypb.Empty, error) {
	return nil, nil
}

// CreateJob implements jobmanager.JobManagerServiceClient.
func (f *fakeJMCService) CreateJob(
	_ context.Context,
	in *jobmanager.CreateJobRequest,
	_ ...grpc.CallOption,
) (*jobmanager.CreateJobResponse, error) {
	return &jobmanager.CreateJobResponse{
		Id: in.Metadata.Id,
	}, nil
}

// ScaleJob implements jobmanager.JobManagerServiceClient.
func (f *fakeJMCService) ScaleJob(
	_ context.Context,
	_ *jobmanager.ScaleJobRequest,
	_ ...grpc.CallOption,
) (*emptypb.Empty, error) {
	return nil, nil
}

var _ internalpb.JobManagerServiceClient = new(fakeJMCService)
