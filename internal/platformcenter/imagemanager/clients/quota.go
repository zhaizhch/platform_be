// Package clients 提供与配额管理服务交互的客户端实现。
package clients

import (
	"context"
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/grpcdial"
	"gitlab.bjuci.io/platform-be/internal/common/interceptor/timeout"
	qmpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/quotamanager"

	"google.golang.org/grpc"
)

var (
	grpcNewClient            = grpc.NewClient
	newQuotaManagerSvcClient = qmpb.NewQuotaManagerServiceClient
)

// QuotaClient 定义与配额管理服务交互所需的方法。
type QuotaClient interface {
	PutStorageQuotaUsage(
		ctx context.Context,
		req *qmpb.StorageQuotaUsageRequest,
		opts ...grpc.CallOption,
	) (*qmpb.StorageQuotaResponse, error)
	Close() error
}

type quotaClient struct {
	conn   *grpc.ClientConn
	client qmpb.QuotaManagerServiceClient
}

// NewQuotaClient 基于服务地址创建一个新的配额管理客户端。
func NewQuotaClient(endpoint string) (QuotaClient, error) {
	if endpoint == "" {
		return nil, fmt.Errorf("quota manager endpoint is empty")
	}

	conn, err := grpcNewClient(
		endpoint,
		grpcdial.Options(grpcdial.SetOptionParams(timeout.InfinityTimeout))...,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to connect quota manager at %s: %w", endpoint, err)
	}

	return &quotaClient{
		conn:   conn,
		client: newQuotaManagerSvcClient(conn),
	}, nil
}

func (c *quotaClient) PutStorageQuotaUsage(
	ctx context.Context,
	req *qmpb.StorageQuotaUsageRequest,
	opts ...grpc.CallOption,
) (*qmpb.StorageQuotaResponse, error) {
	return c.client.PutStorageQuotaUsage(ctx, req, opts...)
}

func (c *quotaClient) Close() error {
	if c == nil || c.conn == nil {
		return nil
	}
	return c.conn.Close()
}
