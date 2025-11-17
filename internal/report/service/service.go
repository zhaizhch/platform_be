package service

import (
	"gitlab.bjuci.io/platform-be/internal/common/server"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/report"

	"github.com/prometheus/client_golang/prometheus"
	"google.golang.org/grpc"
)

// ReportService service.
type ReportService struct {
	server.PlatformServiceBase
	pb.UnimplementedReportServiceServer
}

// ServiceName implementation.
func (svc *ReportService) ServiceName() string {
	return "ReportService"
}

// AttachToServer implementation.
func (svc *ReportService) AttachToServer(server *grpc.Server) {
	pb.RegisterReportServiceServer(server, svc)
}

// GetServiceHandlerRegisterFn implementation.
func (svc *ReportService) GetServiceHandlerRegisterFn() server.ServiceHandlerRegisterFn {
	return pb.RegisterReportServiceHandler
}

// CollectMetrics implementation.
func (svc *ReportService) CollectMetrics() []prometheus.Collector {
	return []prometheus.Collector{}
}
