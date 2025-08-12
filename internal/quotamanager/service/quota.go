package service

import (
	"gitlab.bjuci.io/platform-be/internal/common/server"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/manager"
	pb "gitlab.bjuci.io/platform-be/proto/platform/v2/quotamanager"

	"github.com/prometheus/client_golang/prometheus"
	"google.golang.org/grpc"
	"gorm.io/gorm"
)

// QuotaManagerService struct.
type QuotaManagerService struct {
	server.PlatformServiceBase
	pb.UnimplementedQuotaManagerServiceServer

	manager *manager.QuotaManager
}

// NewQuotaManagerService  create a new quota-manager service
func NewQuotaManagerService(db *gorm.DB) (server.PlatformService, error) {
	return &QuotaManagerService{
		manager: manager.NewQuotaManager(db),
	}, nil
}

// CollectMetrics collect metrics related func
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
