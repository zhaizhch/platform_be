package client

import (
	"context"

	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/jobmanager"

	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/emptypb"
)

// NewFakeJMClient new fake job manager client
func NewFakeJMClient() *FakeJMClient {
	return &FakeJMClient{}
}

// FakeJMClient fake job manager client struct
type FakeJMClient struct{}

// ListJobsWithAuth implements jobmanager.JobManagerServiceClient.
func (c *FakeJMClient) ListJobsWithAuth(
	context.Context,
	*pb.ListJobsWithAuthRequest,
	...grpc.CallOption,
) (*pb.ListJobsWithAuthResponse, error) {
	panic("unimplemented")
}

// CreateJob create job
func (c *FakeJMClient) CreateJob(
	context.Context,
	*pb.CreateJobRequest,
	...grpc.CallOption,
) (*pb.CreateJobResponse, error) {
	return nil, nil
}

// ScaleJob scale job
func (c *FakeJMClient) ScaleJob(context.Context, *pb.ScaleJobRequest, ...grpc.CallOption) (*emptypb.Empty, error) {
	return nil, nil
}

// StopJobs stop jobs
func (c *FakeJMClient) StopJobs(
	context.Context,
	*pb.StopJobsRequest,
	...grpc.CallOption,
) (*common.BatchResponse, error) {
	return nil, nil
}

// DeleteJobs delete jobs
func (c *FakeJMClient) DeleteJobs(
	context.Context,
	*pb.DeleteJobsRequest,
	...grpc.CallOption,
) (*common.BatchResponse, error) {
	return nil, nil
}

// GetJob get job
func (c *FakeJMClient) GetJob(context.Context, *pb.GetJobRequest, ...grpc.CallOption) (*pb.GetJobResponse, error) {
	out := new(pb.GetJobResponse)
	return out, nil
}

// ListJobs list jobs
func (c *FakeJMClient) ListJobs(
	context.Context,
	*pb.ListJobsRequest,
	...grpc.CallOption,
) (*pb.ListJobsResponse, error) {
	out := new(pb.ListJobsResponse)
	out.PagingInfo = new(common.PagingInfo)
	return out, nil
}

// ListPods list pods
func (c *FakeJMClient) ListPods(
	context.Context,
	*pb.ListPodsRequest,
	...grpc.CallOption,
) (*pb.ListPodsResponse, error) {
	out := new(pb.ListPodsResponse)
	return out, nil
}

// GetPodLog get pod log
func (c *FakeJMClient) GetPodLog(
	context.Context,
	*pb.GetPodLogRequest,
	...grpc.CallOption,
) (*pb.GetPodLogResponse, error) {
	out := new(pb.GetPodLogResponse)
	return out, nil
}

// ListHotModels list hot models
func (c *FakeJMClient) ListHotModels(
	context.Context,
	*pb.ListHotModelsRequest,
	...grpc.CallOption,
) (*pb.ListHotModelsResponse, error) {
	out := new(pb.ListHotModelsResponse)
	return out, nil
}

// DeleteWithScope DeleteWithScope
func (c *FakeJMClient) DeleteWithScope(
	context.Context,
	*common.DeleteWithScopeRequest,
	...grpc.CallOption,
) (*emptypb.Empty, error) {
	return nil, nil
}

// UpdateJobForTest UpdateJobForTest
func (c *FakeJMClient) UpdateJobForTest(
	context.Context,
	*pb.UpdateJobForTestRequest,
	...grpc.CallOption,
) (*emptypb.Empty, error) {
	return nil, nil
}

// CountActiveJobs implements jobmanager.JobManagerServiceServer.
func (c *FakeJMClient) CountActiveJobs(
	context.Context,
	*pb.CountActiveJobsRequest,
	...grpc.CallOption,
) (*pb.CountActiveJobsResponse, error) {
	return nil, nil
}

// GetPodEvents implements [jobmanager.JobManagerServiceClient].
func (c *FakeJMClient) GetPodEvents(_ context.Context, _ *pb.GetPodEventsRequest, _ ...grpc.CallOption) (*pb.GetPodEventsResponse, error) {
	return &pb.GetPodEventsResponse{}, nil
}
