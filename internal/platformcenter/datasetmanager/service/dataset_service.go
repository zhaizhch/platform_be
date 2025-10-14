package service

import (
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/components"
	"gitlab.bjuci.io/platform-be/internal/common/server"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/business"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/infra/mq"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/datasetmanager"

	"github.com/prometheus/client_golang/prometheus"
	"go.uber.org/zap"
	"google.golang.org/grpc"
)

// DatasetManagerService struct.
type DatasetManagerService struct {
	server.PlatformServiceBase

	// 业务层实例
	datasetManager       business.DatasetManager
	versionManager       business.DatasetVersionManager
	preprocessJobManager business.PreprocessJobManager
	// msgManager           *manager.MsgManager
	mqConsumer *mq.Consumer

	pb.UnimplementedDatasetManagerServiceServer
}

// // HandlePreprocessJobMessage 实现PreprocessJobMsgHandler接口，处理MQ消息
// func (s *DatasetManagerService) HandlePreprocessJobMessage(ctx context.Context, msg []byte) error {
// 	// 委托给msgManager处理具体逻辑
// 	return s.msgManager.HandlePreprocessJobMessage(ctx, msg)
// }

// Stop 停止服务，包括停止MQ消费者
func (s *DatasetManagerService) Stop() error {
	if s.mqConsumer != nil {
		return s.mqConsumer.Stop()
	}
	return nil
}

// NewDatasetManagerService  create a new dataset-manager service
func NewDatasetManagerService(comp components.PlatformComponents) (server.PlatformService, error) {
	if comp.GetDB() == nil {
		return nil, fmt.Errorf("DB instance is nil")
	}

	versionManager := business.NewVersionManager(comp.GetDB())
	preprocessJobManager := business.NewPreprocessJobManager(comp.GetDB())
	// msgManager := manager.NewMsgManager(preprocessJobManager)

	svc := &DatasetManagerService{
		datasetManager:       business.NewDatasetManager(comp.GetDB(), versionManager),
		versionManager:       versionManager,
		preprocessJobManager: preprocessJobManager,
		// msgManager:           msgManager,
	}

	// 启动MQ消费者（如果MQ组件可用）
	if comp.GetMQ() != nil {
		// 启动一个goroutine来异步启动MQ消费者
		go func() {
			// 使用预处理任务队列名
			consumer, err := mq.RegisterPreprocessJobConsumer("preprocess_job_queue", comp.GetMQ(), svc)
			if err != nil {
				zap.S().Errorf("Failed to start MQ consumer for preprocess jobs: %v", err)
			} else {
				svc.mqConsumer = consumer
				zap.S().Infof("Successfully started MQ consumer for preprocess jobs")
			}
		}()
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
