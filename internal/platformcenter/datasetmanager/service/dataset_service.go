package service

import (
	"context"
	"fmt"
	"strconv"
	"sync"
	"time"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/components"
	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/common/grpcdial"
	"gitlab.bjuci.io/platform-be/internal/common/interceptor/timeout"
	mqutil "gitlab.bjuci.io/platform-be/internal/common/mq"
	"gitlab.bjuci.io/platform-be/internal/common/redis"
	"gitlab.bjuci.io/platform-be/internal/common/server"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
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
	"google.golang.org/grpc/health/grpc_health_v1"
	"gorm.io/gorm"
)

// DatasetManagerService struct.
type DatasetManagerService struct {
	server.PlatformServiceBase

	// Components
	components components.PlatformComponents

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

	// Failover manager for handling non-terminal states after service restart
	failoverMgr           *business.FailoverManager
	preprocessFailoverMgr *business.PreprocessFailoverManager
	// quotaConn stores the quota manager connection for health check
	quotaConn *grpc.ClientConn

	// 守护协程控制
	stopCh chan struct{}
	wg     sync.WaitGroup

	pb.UnimplementedDatasetManagerServiceServer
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
		components:           comp,
		datasetManager:       business.NewDatasetManager(comp.GetDB(), versionManager, quotaClient, jobClient),
		versionManager:       versionManager,
		preprocessJobManager: preprocessJobManager,
		db:                   db,
		jobClient:            jobClient,
		quotaClient:          quotaClient,
		ticketClient:         ticketClient,
		quotaConn:            quotaConn,
		stopCh:               make(chan struct{}),

		failoverMgr: business.NewFailoverManager(
			comp,
			business.NewDatasetManager(comp.GetDB(), versionManager, quotaClient, jobClient),
			versionManager,
		),
		preprocessFailoverMgr: business.NewPreprocessFailoverManager(
			preprocessJobManager,
			versionManager,
			jobClient,
			comp,
		),
	}

	// Register quotamanager client connection for health check
	svc.AddDownwardClientConn("quotamanager", quotaConn)

	// 启动MQ消费者（如果MQ组件可用）
	svc.startMQConsumerAsync(comp)

	// 启动后台守护进程
	svc.startDaemons()

	return svc, nil
}

// startMQConsumerAsync starts the MQ consumer asynchronously
func (s *DatasetManagerService) startMQConsumerAsync(comp components.PlatformComponents) {
	if comp.GetMQ() == nil {
		return
	}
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
				s,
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

		s.mqConsumer = consumer
		zap.S().Infof(
			"Successfully started MQ consumer for preprocess jobs on queue: %s",
			constants.PreprocessJobQueueName,
		)
	}()
}

// startFailoverDaemon 周期性触发故障恢复逻辑
func (s *DatasetManagerService) startFailoverDaemon() {
	// 使用分布式锁确保多个实例中只有一个执行 failover
	// 在独立的 goroutine 中运行，使用 wg 跟踪生命周期
	if !config.GetConfig().Dataset.Failover.Enabled {
		zap.S().Info("Dataset failover is disabled, skipping daemon")
		return
	}

	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		defer func() {
			if r := recover(); r != nil {
				zap.S().Errorf("panic recovered in failover daemon: %v", r)
			}
		}()

		interval := constants.FailoverScanInterval()
		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		zap.S().Infow("Dataset failover daemon started", "interval", interval)

		// 启动时先执行一次
		ctx := context.Background()

		// 尝试获取分布式锁，启动时先执行一次
		s.runStartupFailover(ctx)

		for {
			select {
			case <-s.stopCh:
				zap.S().Info("Dataset failover daemon stopping due to stop signal")
				return
			case <-ticker.C:
				zap.S().Info("Dataset failover daemon tick triggered")

				// 再次获取分布式锁
				runFlag, err := redis.RequireFailover(
					ctx,
					s.components.GetRedis(),
					business.DatasetFailoverLockKey,
					constants.LockExpiration(),
				)
				if err != nil {
					zap.S().Errorf("Failed to require failover lock at tick: %v", err)
					continue
				}
				if !runFlag {
					continue
				}

				if s.waitForQuotaManagerReady(ctx) {
					s.runFailoverOnce(ctx)
				} else {
					zap.S().Error("Quotamanager not ready at tick, skipping failover")
				}
			}
		}
	}()
}

// runStartupFailover executes the failover logic once at startup
func (s *DatasetManagerService) runStartupFailover(ctx context.Context) {
	runFlag, err := redis.RequireFailover(
		ctx,
		s.components.GetRedis(),
		business.DatasetFailoverLockKey,
		constants.LockExpiration(),
	)
	if err != nil {
		zap.S().Errorf("Failed to require failover lock at startup: %v", err)
		return
	}
	if !runFlag {
		return
	}

	if s.waitForQuotaManagerReady(ctx) {
		// 启动时同步所有非终态任务
		if err := s.preprocessFailoverMgr.SyncStartupJobs(ctx); err != nil {
			zap.S().Errorf("Failed to run startup sync for preprocess jobs: %v", err)
		}
		s.runFailoverOnce(ctx)
	} else {
		zap.S().Error("Quotamanager not ready at startup, skipping failover")
	}
}

// runFailoverOnce 执行一次 failover 扫描和恢复
func (s *DatasetManagerService) runFailoverOnce(ctx context.Context) {
	// Create trace context for this failover run
	traceID := types.NewUUID()
	serviceUserID := api.BuildInUserIDMap[api.ServiceTokenUserName]
	ctx = trace.SetTraceInfo(ctx, traceID.String(), serviceUserID)

	// 执行 failover
	if err := s.failoverMgr.ProcessFailover(ctx); err != nil {
		zap.S().Errorf("Failed to process dataset service failover: %v", err)
	}

	//  执行预处理failover
	if err := s.preprocessFailoverMgr.SyncNonTerminalJobs(ctx); err != nil {
		zap.S().Errorf("Failed to process preprocess job failover: %v", err)
	}
}

// startDaemons 启动服务内的所有后台守护协程
func (s *DatasetManagerService) startDaemons() {
	// 启动故障转移守护进程
	s.startFailoverDaemon()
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

// waitForQuotaManagerReady 等待quotamanager服务就绪
func (s *DatasetManagerService) waitForQuotaManagerReady(ctx context.Context) bool {
	maxRetries := 30
	retryInterval := 2 * time.Second

	for i := 0; i < maxRetries; i++ {
		// 使用 gRPC health check 来真正验证服务是否可用
		if s.checkQuotaManagerHealth(ctx) {
			zap.S().Info("Quotamanager service is ready and healthy")
			return true
		}

		if i < maxRetries-1 {
			zap.S().Infof("Waiting for quotamanager to be ready... (attempt %d/%d)", i+1, maxRetries)
			select {
			case <-ctx.Done():
				zap.S().Warn("Context cancelled while waiting for quotamanager")
				return false
			case <-time.After(retryInterval):
				// Continue to next retry
			}
		}
	}

	zap.S().Warn("Quotamanager service not ready after maximum retries")
	return false
}

// checkQuotaManagerHealth 使用 gRPC health check 检查 quotamanager 服务健康状态
func (s *DatasetManagerService) checkQuotaManagerHealth(ctx context.Context) bool {
	if s.quotaConn == nil {
		return false
	}

	// 创建带超时的 context
	healthCheckCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	// 使用 gRPC health check 协议检查服务状态
	healthClient := grpc_health_v1.NewHealthClient(s.quotaConn)
	resp, err := healthClient.Check(healthCheckCtx, &grpc_health_v1.HealthCheckRequest{
		Service: "", // 空字符串表示检查整个服务器的健康状态
	})
	if err != nil {
		zap.S().Debugf("Quotamanager health check failed: %v", err)
		return false
	}

	if resp.Status != grpc_health_v1.HealthCheckResponse_SERVING {
		zap.S().Debugf("Quotamanager is not serving, status: %v", resp.Status)
		return false
	}

	return true
}
