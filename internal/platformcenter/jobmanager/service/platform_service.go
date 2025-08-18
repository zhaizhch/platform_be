package service

import (
	"context"
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/components"
	"gitlab.bjuci.io/platform-be/internal/common/grpcdial"
	"gitlab.bjuci.io/platform-be/internal/common/interceptor/timeout"
	"gitlab.bjuci.io/platform-be/internal/common/server"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/jobmanager"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/jobmanager"

	"github.com/prometheus/client_golang/prometheus"
	"google.golang.org/grpc"
)

// JobManagerPlatformService is job manager external RESTful service
type JobManagerPlatformService struct {
	server.PlatformServiceBase
	JobManagerService

	internalJMClient pb.JobManagerServiceClient
	// TODO: add token and auth related manager
}

var _ server.PlatformServiceWithGateway = new(JobManagerPlatformService)

// NewService create service.
func NewService(
	jmEndpoint string,
	components components.PlatformComponents,
) (server.PlatformServiceWithGateway, error) {
	jmConn, err := grpc.NewClient(jmEndpoint, grpcdial.GrpcDialOptions(grpcdial.SetGrpcDialOptionParams(timeout.InfinityTimeout))...)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to internal job-manager(%s): %w", jmEndpoint, err)
	}

	// todo: remove this conn
	svc := &JobManagerPlatformService{
		internalJMClient:  pb.NewJobManagerServiceClient(jmConn),
		JobManagerService: JobManagerService{db: components.GetDB()},
	}
	svc.PlatformServiceBase.AddDownwardClientConn("jobmanager", jmConn)

	return svc, nil
}

// AttachToServer bind AuthServerService with grpc server.
func (s *JobManagerPlatformService) AttachToServer(server *grpc.Server) {
	jobmanager.RegisterJobManagerServiceServer(server, s)
}

// GetServiceHandlerRegisterFn func
func (s *JobManagerPlatformService) GetServiceHandlerRegisterFn() server.ServiceHandlerRegisterFn {
	return jobmanager.RegisterJobManagerServiceHandler
}

// ShouldAuth func
func (s *JobManagerPlatformService) ShouldAuth(ctx context.Context, fullMethodName string) bool {
	return true
}

func (s *JobManagerPlatformService) ServiceName() string {
	return "ExternalJobManagerService"
}

func (s *JobManagerPlatformService) CollectMetrics() []prometheus.Collector {
	return []prometheus.Collector{}
}
