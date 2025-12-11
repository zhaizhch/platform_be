package service

import (
	"fmt"
	"strconv"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/components"
	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/common/grpcdial"
	"gitlab.bjuci.io/platform-be/internal/common/interceptor/timeout"
	mqutil "gitlab.bjuci.io/platform-be/internal/common/mq"
	"gitlab.bjuci.io/platform-be/internal/common/server"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/business"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/constants"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/infra/client/workerclient"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/infra/mq"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/datasetmanager"
	pbjm "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/jobmanager"
	pbtm "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/ticketmanager"
	pbqm "gitlab.bjuci.io/platform-be/proto/aipilot/v2/quotamanager"

	"github.com/prometheus/client_golang/prometheus"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"gorm.io/gorm"
)

// DatasetManagerService struct.
type DatasetManagerService struct {
	server.PlatformServiceBase

	// 业务层实例
	datasetManager       business.DatasetManager
	versionManager       business.DatasetVersionManager
	preprocessJobManager business.PreprocessJobManager
	// msgManager           *manager.MsgManager
	mqConsumer   *mq.Consumer
	db           *gorm.DB
	jobClient    pbjm.JobManagerServiceClient
	quotaClient  pbqm.QuotaManagerServiceClient
	ticketClient pbtm.TicketManagerServiceClient
	config       config.CommonConfig

	pb.UnimplementedDatasetManagerServiceServer
}

// Stop 停止服务，包括停止MQ消费者
func (s *DatasetManagerService) Stop() error {
	if s.mqConsumer != nil {
		return s.mqConsumer.Stop()
	}
	return nil
}

// NewDatasetManagerService  create a new dataset-manager service
func NewDatasetManagerService(
	comp components.PlatformComponents,
	port int,
	quotaManagerEndpoint string,
	fakeWorkerClient bool,
	workerEndpoint string,
) (server.PlatformService, error) {
	if comp.GetDB() == nil {
		return nil, fmt.Errorf("DB instance is nil")
	}
	db := comp.GetDB()

	// Create job manager client
	commonEndpoint := "localhost:" + strconv.Itoa(port)
	commonConn, err := grpc.NewClient(
		commonEndpoint,
		grpcdial.Options(grpcdial.SetOptionParams(timeout.InfinityTimeout))...)
	if err != nil {
		return nil, fmt.Errorf("failed to create gRPC client connection: %w", err)
	}
	jobClient := pbjm.NewJobManagerServiceClient(commonConn)

	// Create quota manager client
	quotaConn, err := grpc.NewClient(
		quotaManagerEndpoint,
		grpcdial.Options(grpcdial.SetOptionParams(timeout.InfinityTimeout))...)
	if err != nil {
		return nil, fmt.Errorf("failed to create quota manager gRPC client connection: %w", err)
	}
	quotaClient := pbqm.NewQuotaManagerServiceClient(quotaConn)

	// Create ticket manager client
	ticketClient := pbtm.NewTicketManagerServiceClient(commonConn)

	// Initialize worker client provider based on the fake worker client flag and endpoint
	zap.S().Infof(
		"Initializing worker client provider: fakeWorkerClient=%t, workerEndpoint=%s",
		fakeWorkerClient,
		workerEndpoint,
	)
	workerclient.InitializeProvider(fakeWorkerClient, workerEndpoint)

	versionManager := business.NewVersionManager(comp.GetDB(), quotaClient, ticketClient, jobClient)
	preprocessJobManager := business.NewPreprocessJobManager(comp.GetDB(), jobClient, versionManager)

	svc := &DatasetManagerService{
		datasetManager:       business.NewDatasetManager(comp.GetDB(), versionManager, quotaClient, jobClient),
		versionManager:       versionManager,
		preprocessJobManager: preprocessJobManager,
		db:                   db,
		jobClient:            jobClient,
		quotaClient:          quotaClient,
		ticketClient:         ticketClient,
		config:               comp.GetConfig().Common,
	}

	// 启动MQ消费者（如果MQ组件可用）
	if comp.GetMQ() != nil {
		mqConf := config.GetConfig().RabbitMQ
		// 启动一个goroutine来异步启动MQ消费者
		go func() {
			// 持续重试直到连接成功
			var consumer *mq.Consumer
			var err error
			retryInterval := time.Duration(mqConf.RetryTimes) * time.Second

			for {
				// 使用预处理任务队列名
				consumer, err = mq.RegisterPreprocessJobConsumer(
					constants.PreprocessJobQueueName,
					comp.GetMQ(),
					svc,
					mqutil.RoutingKeyJobManagerDatasetPreprocess,
				)
				if err == nil {
					break
				}
				zap.S().Errorf(
					"Failed to start MQ consumer for preprocess jobs: %v. Retrying in %v...",
					err,
					retryInterval,
				)
				time.Sleep(retryInterval)
			}

			svc.mqConsumer = consumer
			zap.S().Infof(
				"Successfully started MQ consumer for preprocess jobs on queue: %s",
				constants.PreprocessJobQueueName,
			)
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
