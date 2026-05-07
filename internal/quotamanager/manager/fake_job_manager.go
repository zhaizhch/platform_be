package manager

import (
	"context"

	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbjob "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/jobmanager"

	"github.com/stretchr/testify/mock"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/emptypb"
)

var _ pbjob.JobManagerServiceClient = (*FakeJobManager)(nil)

// FakeJobManager fakes JobManagerServiceClient
type FakeJobManager struct {
	*mock.Mock
}

// GetPodEvents implements [jobmanager.JobManagerServiceClient].
func (f *FakeJobManager) GetPodEvents(_ context.Context, _ *pbjob.GetPodEventsRequest, _ ...grpc.CallOption) (*pbjob.GetPodEventsResponse, error) {
	panic("unimplemented")
}

// ListJobsWithAuth implements jobmanager.JobManagerServiceClient.
func (f *FakeJobManager) ListJobsWithAuth(_ context.Context,
	_ *pbjob.ListJobsWithAuthRequest,
	_ ...grpc.CallOption,
) (*pbjob.ListJobsWithAuthResponse, error) {
	return nil, nil
}

// UpdateJobForTest implements jobmanager.JobManagerServiceClient.
func (f *FakeJobManager) UpdateJobForTest(_ context.Context,
	_ *pbjob.UpdateJobForTestRequest,
	_ ...grpc.CallOption,
) (*emptypb.Empty, error) {
	return nil, nil
}

// DeleteWithScope implements jobmanager.JobManagerServiceClient.
func (f *FakeJobManager) DeleteWithScope(ctx context.Context, //nolint // fake func
	in *common.DeleteWithScopeRequest, //nolint // fake func
	opts ...grpc.CallOption, //nolint // fake func
) (*emptypb.Empty, error) {
	return nil, nil
}

// NewFakeJobManager returns FakeJobManager
func NewFakeJobManager() *FakeJobManager {
	return &FakeJobManager{Mock: &mock.Mock{}}
}

// CreateJob func
func (f FakeJobManager) CreateJob(ctx context.Context, //nolint // fake func
	in *pbjob.CreateJobRequest, //nolint // fake func
	opts ...grpc.CallOption, //nolint // fake func
) (*pbjob.CreateJobResponse, error) {
	return nil, nil
}

// ScaleJob func
func (f FakeJobManager) ScaleJob(ctx context.Context, //nolint // fake func
	in *pbjob.ScaleJobRequest, //nolint // fake func
	opts ...grpc.CallOption, //nolint // fake func
) (*emptypb.Empty, error) {
	return nil, nil
}

// StopJobs func
func (f FakeJobManager) StopJobs(ctx context.Context, //nolint // fake func
	in *pbjob.StopJobsRequest, //nolint // fake func
	opts ...grpc.CallOption, //nolint // fake func
) (*common.BatchResponse, error) {
	return nil, nil
}

// DeleteJobs func
func (f FakeJobManager) DeleteJobs(ctx context.Context, //nolint // fake func
	in *pbjob.DeleteJobsRequest, //nolint // fake func
	opts ...grpc.CallOption, //nolint // fake func
) (*common.BatchResponse, error) {
	return nil, nil
}

// GetJob func
func (f FakeJobManager) GetJob(ctx context.Context, //nolint // fake func
	in *pbjob.GetJobRequest, //nolint // fake func
	opts ...grpc.CallOption, //nolint // fake func
) (*pbjob.GetJobResponse, error) {
	return nil, nil
}

// ListJobs func
func (f FakeJobManager) ListJobs(ctx context.Context,
	in *pbjob.ListJobsRequest,
	opts ...grpc.CallOption, //nolint // fake func
) (*pbjob.ListJobsResponse, error) {
	args := f.Called(ctx, in)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*pbjob.ListJobsResponse), args.Error(1)
}

// ListPods func
func (f FakeJobManager) ListPods(ctx context.Context, //nolint // fake func
	in *pbjob.ListPodsRequest, //nolint // fake func
	opts ...grpc.CallOption, //nolint // fake func
) (*pbjob.ListPodsResponse, error) {
	return nil, nil
}

// GetPodLog func
func (f FakeJobManager) GetPodLog(ctx context.Context, //nolint // fake func
	in *pbjob.GetPodLogRequest, //nolint // fake func
	opts ...grpc.CallOption, //nolint // fake func
) (*pbjob.GetPodLogResponse, error) {
	return nil, nil
}

// ListHotModels func
func (f FakeJobManager) ListHotModels(ctx context.Context, //nolint // fake func
	in *pbjob.ListHotModelsRequest, //nolint // fake func
	opts ...grpc.CallOption, //nolint // fake func
) (*pbjob.ListHotModelsResponse, error) {
	return nil, nil
}

// CountActiveJobs implements jobmanager.JobManagerServiceServer.
func (f FakeJobManager) CountActiveJobs(
	context.Context,
	*pbjob.CountActiveJobsRequest,
	...grpc.CallOption,
) (*pbjob.CountActiveJobsResponse, error) {
	return nil, nil
}
