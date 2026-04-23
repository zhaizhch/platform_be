// Package clients 提供与其他服务交互的客户端实现。
package clients

import (
	"context"
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/grpcdial"
	"gitlab.bjuci.io/platform-be/internal/common/interceptor/timeout"
	jmpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/jobmanager"

	"google.golang.org/grpc"
)

var (
	grpcNewJobClient       = grpc.NewClient
	newJobManagerSvcClient = jmpb.NewJobManagerServiceClient
)

// JobManagerClient 定义与任务管理服务交互所需的方法。
type JobManagerClient interface {
	GetJob(
		ctx context.Context,
		req *jmpb.GetJobRequest,
		opts ...grpc.CallOption,
	) (*jmpb.GetJobResponse, error)
	CreateJob(
		ctx context.Context,
		req *jmpb.CreateJobRequest,
		opts ...grpc.CallOption,
	) (*jmpb.CreateJobResponse, error)
	ListPods(
		ctx context.Context,
		req *jmpb.ListPodsRequest,
		opts ...grpc.CallOption,
	) (*jmpb.ListPodsResponse, error)
	Close() error
}

type jobManagerClient struct {
	conn   *grpc.ClientConn
	client jmpb.JobManagerServiceClient
}

// NewJobManagerClient 基于服务地址创建一个新的任务管理客户端。
func NewJobManagerClient(endpoint string) (JobManagerClient, error) {
	if endpoint == "" {
		return nil, fmt.Errorf("job manager endpoint is empty")
	}

	conn, err := grpcNewJobClient(
		endpoint,
		grpcdial.Options(grpcdial.SetOptionParams(timeout.DefaultTimeout))...,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to connect job manager at %s: %w", endpoint, err)
	}

	return &jobManagerClient{
		conn:   conn,
		client: newJobManagerSvcClient(conn),
	}, nil
}

func (c *jobManagerClient) GetJob(
	ctx context.Context,
	req *jmpb.GetJobRequest,
	opts ...grpc.CallOption,
) (*jmpb.GetJobResponse, error) {
	return c.client.GetJob(ctx, req, opts...)
}

func (c *jobManagerClient) CreateJob(
	ctx context.Context,
	req *jmpb.CreateJobRequest,
	opts ...grpc.CallOption,
) (*jmpb.CreateJobResponse, error) {
	return c.client.CreateJob(ctx, req, opts...)
}

func (c *jobManagerClient) ListPods(
	ctx context.Context,
	req *jmpb.ListPodsRequest,
	opts ...grpc.CallOption,
) (*jmpb.ListPodsResponse, error) {
	return c.client.ListPods(ctx, req, opts...)
}

func (c *jobManagerClient) Close() error {
	if c == nil || c.conn == nil {
		return nil
	}
	return c.conn.Close()
}
