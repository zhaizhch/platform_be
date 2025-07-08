package service

import (
	"context"
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/grpcdial"
	"gitlab.bjuci.io/platform-be/internal/common/interceptor/timeout"
	"gitlab.bjuci.io/platform-be/internal/common/server"
	pb "gitlab.bjuci.io/platform-be/proto/platform/v1/jobmanager"
	"gitlab.bjuci.io/platform-be/proto/platform/v1/platformcenter/jobmanager"

	"github.com/prometheus/client_golang/prometheus"
	"google.golang.org/grpc"
)

// Service is job manager external RESTful service
type Service struct {
	server.PlatformServiceBase
	jobmanager.UnimplementedJobManagerServiceServer

	internalJMClient pb.JobManagerServiceClient
	// TODO: add token and auth related manager
}

// NewService create service.
func NewService(
	jmEndpoint string,
) (server.PlatformServiceWithGateway, error) {
	jmConn, err := grpc.NewClient(jmEndpoint, grpcdial.GrpcDialOptions(grpcdial.SetGrpcDialOptionParams(timeout.InfinityTimeout))...)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to internal job-manager(%s): %w", jmEndpoint, err)
	}

	svc := &Service{
		internalJMClient: pb.NewJobManagerServiceClient(jmConn),
	}
	svc.PlatformServiceBase.AddDownwardClientConn("jobmanager", jmConn)

	return svc, nil
}

// AttachToServer bind AuthServerService with grpc server.
func (s *Service) AttachToServer(server *grpc.Server) {
	jobmanager.RegisterJobManagerServiceServer(server, s)
}

// GetServiceHandlerRegisterFn func
func (s *Service) GetServiceHandlerRegisterFn() server.ServiceHandlerRegisterFn {
	return jobmanager.RegisterJobManagerServiceHandler
}

// ShouldAuth func
func (s *Service) ShouldAuth(ctx context.Context, fullMethodName string) bool {
	return true
}

func (s *Service) ServiceName() string {
	return "ExternalJobManagerService"
}

func (s *Service) CollectMetrics() []prometheus.Collector {
	return []prometheus.Collector{}
}
