package service

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/grpcdial"
	"gitlab.bjuci.io/platform-be/internal/common/interceptor/timeout"
	"gitlab.bjuci.io/platform-be/internal/common/server"
	pbcommon "gitlab.bjuci.io/platform-be/proto/platform/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/platform/v2/platformcenter/quotamanager"
	pbquota "gitlab.bjuci.io/platform-be/proto/platform/v2/quotamanager"

	"github.com/prometheus/client_golang/prometheus"
	"google.golang.org/grpc"
)

// QuotaManagerService struct.
type QuotaManagerService struct {
	server.PlatformServiceBase

	pb.UnimplementedQuotaManagerServiceServer

	QuotaClient pbquota.QuotaManagerServiceClient
}

// NewQuotaManagerService just empty for now.
func NewQuotaManagerService(quotaEndpoint string) (server.PlatformServiceWithGateway, error) {
	conn, err := grpc.NewClient(quotaEndpoint, grpcdial.GrpcDialOptions(grpcdial.SetGrpcDialOptionParams(timeout.InfinityTimeout))...)
	if err != nil {
		return nil, errors.NewRPCErrorf(codes.ConnectError,
			"quota service connect err: %v, endpoint: %v", err, quotaEndpoint)
	}
	svc := &QuotaManagerService{
		QuotaClient: pbquota.NewQuotaManagerServiceClient(conn),
	}
	svc.AddDownwardClientConn("quota-manager", conn)
	return svc, nil
}

// CollectMetrics just empty for now.
func (s *QuotaManagerService) CollectMetrics() []prometheus.Collector {
	return []prometheus.Collector{}
}

// AttachToServer binds AddService with a grpc server.
func (s *QuotaManagerService) AttachToServer(server *grpc.Server) {
	pb.RegisterQuotaManagerServiceServer(server, s)
}

// ServiceName returns the service name of AddService.
func (s *QuotaManagerService) ServiceName() string {
	return "QuotaManagerService"
}

// GetServiceHandlerRegisterFn returns the function of bind the service as a grpc-gateway.
func (s *QuotaManagerService) GetServiceHandlerRegisterFn() server.ServiceHandlerRegisterFn {
	return pb.RegisterQuotaManagerServiceHandler
}

// CreateQuota function.
func (s *QuotaManagerService) CreateQuota(ctx context.Context, request *pb.CreateQuotaRequest) (reply *pbcommon.SuccessResponse, err error) {
	//TODO: 鉴权操作
	return s.QuotaClient.CreateQuota(ctx, request)
}
