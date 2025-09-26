package service

import (
	"gitlab.bjuci.io/platform-be/internal/common/server"
	"gitlab.bjuci.io/platform-be/internal/jobmanager/manager"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/jobmanager"

	"github.com/prometheus/client_golang/prometheus"
	"google.golang.org/grpc"
)

var _ server.PlatformService = &Service{}

// Service is job manager internal gRPC service
type Service struct {
	server.PlatformServiceBase
	jobManagerService
}

// CollectMetrics collect daemon metrics
func (s *Service) CollectMetrics() []prometheus.Collector {
	return []prometheus.Collector{}
}

// ServiceName service name
func (s *Service) ServiceName() string {
	return "InternalJobManagerService"
}

// NewService create jm internal grpc service.
func NewService(platformClient *grpc.ClientConn, qmClient *grpc.ClientConn) server.PlatformService {
	svc := &Service{
		jobManagerService: jobManagerService{
			manager: &manager.JobManager{},
		},
	}
	if platformClient != nil {
		svc.PlatformServiceBase.AddDownwardClientConn("platformcenter", platformClient)
	}
	if qmClient != nil {
		svc.PlatformServiceBase.AddDownwardClientConn("quotamanager", qmClient)
	}
	return svc
}

// AttachToServer func
func (s *Service) AttachToServer(server *grpc.Server) {
	pb.RegisterJobManagerServiceServer(server, s)
}
