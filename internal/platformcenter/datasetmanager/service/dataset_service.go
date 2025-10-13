package service

import (
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/components"
	"gitlab.bjuci.io/platform-be/internal/common/server"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/business"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/datasetmanager"

	"github.com/prometheus/client_golang/prometheus"
	"google.golang.org/grpc"
)

// DatasetManagerService struct.
type DatasetManagerService struct {
	server.PlatformServiceBase

	// 业务层实例
	datasetManager       business.DatasetManager
	versionManager       business.DatasetVersionManager
	preprocessJobManager business.PreprocessJobManager

	pb.UnimplementedDatasetManagerServiceServer
}

// NewDatasetManagerService  create a new dataset-manager service
func NewDatasetManagerService(comp components.PlatformComponents) (server.PlatformService, error) {
	if comp.GetDB() == nil {
		return nil, fmt.Errorf("DB instance is nil")
	}

	versionManager := business.NewVersionManager(comp.GetDB())
	svc := &DatasetManagerService{
		datasetManager:       business.NewDatasetManager(comp.GetDB(), versionManager),
		versionManager:       versionManager,
		preprocessJobManager: business.NewPreprocessJobManager(comp.GetDB()),
	}
	return svc, nil
}

// CollectMetrics collect metrics related func
func (s *DatasetManagerService) CollectMetrics() []prometheus.Collector {
	return []prometheus.Collector{}
}

// AttachToServer binds AddService with a grpc server.
func (s *DatasetManagerService) AttachToServer(server *grpc.Server) {
	pb.RegisterDatasetManagerServiceServer(server, s)
}

// ServiceName returns the service name of AddService.
func (s *DatasetManagerService) ServiceName() string {
	return "DatasetManagerService"
}

// GetServiceHandlerRegisterFn returns the function of bind the service as a grpc-gateway.
func (s *DatasetManagerService) GetServiceHandlerRegisterFn() server.ServiceHandlerRegisterFn {
	return pb.RegisterDatasetManagerServiceHandler
}
