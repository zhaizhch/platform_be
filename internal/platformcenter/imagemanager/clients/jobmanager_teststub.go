package clients

import (
	"context"

	jmpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/jobmanager"

	"google.golang.org/grpc"
)

// FakeJobManagerClient is a test stub that satisfies JobManagerClient.
type FakeJobManagerClient struct{}

// NewFakeJobManagerClient returns a test stub JobManagerClient.
func NewFakeJobManagerClient() JobManagerClient {
	return &FakeJobManagerClient{}
}

// GetJob mocks GetJob from JobManagerClient.
func (c *FakeJobManagerClient) GetJob(
	_ context.Context,
	_ *jmpb.GetJobRequest,
	_ ...grpc.CallOption,
) (*jmpb.GetJobResponse, error) {
	return &jmpb.GetJobResponse{}, nil
}

// ListPods mocks ListPods from JobManagerClient.
func (c *FakeJobManagerClient) ListPods(
	_ context.Context,
	_ *jmpb.ListPodsRequest,
	_ ...grpc.CallOption,
) (*jmpb.ListPodsResponse, error) {
	return &jmpb.ListPodsResponse{}, nil
}

// Close closes the fake client.
func (c *FakeJobManagerClient) Close() error {
	return nil
}

// CreateJob mocks CreateJob from JobManagerClient.
func (c *FakeJobManagerClient) CreateJob(
	_ context.Context,
	_ *jmpb.CreateJobRequest,
	_ ...grpc.CallOption,
) (*jmpb.CreateJobResponse, error) {
	return &jmpb.CreateJobResponse{}, nil
}
