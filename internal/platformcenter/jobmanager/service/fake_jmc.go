package service

import (
	"context"

	internalpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/jobmanager"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/jobmanager"

	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/emptypb"
)

type fakeJMCService struct{}

// GetPodEvents implements [jobmanager.JobManagerServiceClient].
func (f *fakeJMCService) GetPodEvents(_ context.Context, _ *jobmanager.GetPodEventsRequest, _ ...grpc.CallOption) (*jobmanager.GetPodEventsResponse, error) {
	return &jobmanager.GetPodEventsResponse{}, nil
}

// UpdateJobForTest implements jobmanager.JobManagerServiceClient.
func (f *fakeJMCService) UpdateJobForTest(
	_ context.Context,
	_ *jobmanager.UpdateJobForTestRequest,
	_ ...grpc.CallOption,
) (*emptypb.Empty, error) {
	return &emptypb.Empty{}, nil
}

// GetPodLog implements jobmanager.JobManagerServiceClient.
func (f *fakeJMCService) GetPodLog(
	_ context.Context,
	_ *jobmanager.GetPodLogRequest,
	_ ...grpc.CallOption,
) (*jobmanager.GetPodLogResponse, error) {
	return &jobmanager.GetPodLogResponse{Logs: ""}, nil
}

// DeleteJob implements jobmanager.JobManagerServiceClient.
func (f *fakeJMCService) DeleteJob(
	_ context.Context,
	_ *internalpb.DeleteJobRequest,
	_ ...grpc.CallOption,
) (*emptypb.Empty, error) {
	return &emptypb.Empty{}, nil
}

// StopJob implements jobmanager.JobManagerServiceClient.
func (f *fakeJMCService) StopJob(
	_ context.Context,
	_ *internalpb.StopJobRequest,
	_ ...grpc.CallOption,
) (*emptypb.Empty, error) {
	return &emptypb.Empty{}, nil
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
	return &emptypb.Empty{}, nil
}

// LabelNodeUnavailable implements jobmanager.JobManagerServiceClient.
func (f *fakeJMCService) LabelNodeUnavailable(
	_ context.Context,
	_ *internalpb.LabelNodeUnavailableRequest,
	_ ...grpc.CallOption,
) (*emptypb.Empty, error) {
	return &emptypb.Empty{}, nil
}

// CheckNodeLabel implements jobmanager.JobManagerServiceClient.
func (f *fakeJMCService) CheckNodeLabel(
	_ context.Context,
	_ *internalpb.CheckNodeLabelRequest,
	_ ...grpc.CallOption,
) (*internalpb.CheckNodeLabelResponse, error) {
	return &internalpb.CheckNodeLabelResponse{HasLabel: false}, nil
}

// ForceDeletePod implements jobmanager.JobManagerServiceClient.
func (f *fakeJMCService) ForceDeletePod(
	_ context.Context,
	_ *internalpb.ForceDeletePodRequest,
	_ ...grpc.CallOption,
) (*emptypb.Empty, error) {
	return &emptypb.Empty{}, nil
}

// ListFaultTolerancePodsOnNode implements jobmanager.JobManagerServiceClient.
func (f *fakeJMCService) ListFaultTolerancePodsOnNode(
	_ context.Context,
	_ *internalpb.ListFaultTolerancePodsOnNodeRequest,
	_ ...grpc.CallOption,
) (*internalpb.ListFaultTolerancePodsOnNodeResponse, error) {
	return &internalpb.ListFaultTolerancePodsOnNodeResponse{}, nil
}

var _ internalpb.JobManagerServiceClient = new(fakeJMCService)

// NewFakeInternalJobManagerClient returns a client that satisfies internal JobManager gRPC without dialing JM/K8s.
func NewFakeInternalJobManagerClient() internalpb.JobManagerServiceClient {
	return &fakeJMCService{}
}
