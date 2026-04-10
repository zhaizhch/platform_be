// Package service implements the online inference service.
package service

import (
	"context"
	"fmt"
	"sync"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/components"
	"gitlab.bjuci.io/platform-be/internal/common/config"
	commonmq "gitlab.bjuci.io/platform-be/internal/common/mq"
	"gitlab.bjuci.io/platform-be/internal/common/runtime"
	"gitlab.bjuci.io/platform-be/internal/common/server"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/infra/adapter"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/infra/client"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/infra/fsm"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/infra/mq"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/usecase"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/serving"

	"github.com/prometheus/client_golang/prometheus"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"gorm.io/gorm"
)

// JobMQTopic defines the MQ topic name
const JobMQTopic string = "serving_task_queue"

// Service is online inference service
type Service struct {
	server.PlatformServiceBase
	pb.UnimplementedOnlineInferenceServiceServer

	taskMgr usecase.ServingTaskUsecase  // 在线推理任务管理的业务层
	svcMgr  usecase.InferServiceUsecase // 已发布的推理服务管理的业务层

	client client.ExternalClient // 外部服务访问的client

	// cache cache.Cache //redis缓存
	mqClient commonmq.PlatformMQ

	// 是否是主节点
	isLeader bool
	// FSM状态机管理 - 直接管理状态机映射（主节点）
	staters  map[types.UUID]*fsm.ServingTaskStater
	fsmMutex sync.RWMutex
	// 健康状态轮询器
	healthPoller *HealthPoller
	// sending 卡顿补偿（仅 leader）
	stuckSendingHK *stuckSendingHousekeeping

	db *gorm.DB // infer_serving 事件 Outbox / 清理

	// Outbox 轮询与 LISTEN/NOTIFY 唤醒共用，避免并发重复 Publish 同一批行
	outboxFlushMu sync.Mutex
}

// NewService create service for online inference manager
func NewService(
	factory *runtime.FactoryWithAdapter,
	comp components.PlatformComponents,
	platformConn *grpc.ClientConn,
	qmEndpoint string,
) (server.PlatformServiceWithGateway, error) {
	if comp.GetDB() == nil {
		return nil, fmt.Errorf("DB instance is nil")
	}
	if comp.GetMQ() == nil {
		return nil, fmt.Errorf("MQ instance is nil")
	}

	// 注册CR适配器
	if factory == nil {
		zap.S().Errorf("CR template factory instance is nil")
		return nil, fmt.Errorf("CR template factory instance is nil")
	}
	adapter.RegisterServingAdapters(factory)

	// 创建external client，不再需要QM连接作为启动依赖
	client := client.NewExternalClient(platformConn, qmEndpoint, comp.GetDB())

	taskMgr := usecase.NewServingTaskMgr(comp.GetDB(), client, factory)
	svcMgr := usecase.NewInferServiceMgr(comp.GetDB(), client)

	err := taskMgr.InitResourceMap(context.Background())
	if err != nil {
		zap.S().Error(err)
		return nil, fmt.Errorf("failed to init resource map: %w", err)
	}

	svc := &Service{
		taskMgr:  taskMgr,
		svcMgr:   svcMgr,
		client:   client,
		mqClient: comp.GetMQ(),
		db:       comp.GetDB(),
		staters:  make(map[types.UUID]*fsm.ServingTaskStater),
	}

	svc.AddDownwardClientConn("platform-center", platformConn)
	return svc, nil
}

// InitHealthPoller 初始化健康状态轮询器（需要在配置加载后调用）
func (s *Service) InitHealthPoller(cfg *config.Configuration) error {
	return s.initHealthPoller(cfg)
}

// InitStuckSendingHousekeeping 初始化 sending 卡顿扫描（配置未启用时为空操作）
func (s *Service) InitStuckSendingHousekeeping(cfg *config.Configuration) error {
	if cfg == nil {
		return nil
	}
	hk := cfg.InferCenter.Housekeeping
	if !hk.Enabled {
		s.stuckSendingHK = nil
		return nil
	}
	poll := hk.PollInterval
	if poll <= 0 {
		poll = 60 * time.Second
	}
	minStuck := hk.MinStuckDuration
	if minStuck <= 0 {
		minStuck = 2 * time.Minute
	}
	batch := hk.BatchSize
	if batch <= 0 {
		batch = 50
	}
	s.stuckSendingHK = newStuckSendingHousekeeping(s, poll, minStuck, batch)
	return nil
}

// StartStuckSendingHousekeeping 启动 sending 补偿扫描（仅应在 leader 上调用）
func (s *Service) StartStuckSendingHousekeeping() error {
	if s.stuckSendingHK == nil {
		return nil
	}
	return s.stuckSendingHK.Start()
}

// StopStuckSendingHousekeeping 停止 sending 补偿扫描
func (s *Service) StopStuckSendingHousekeeping() error {
	if s.stuckSendingHK == nil {
		return nil
	}
	return s.stuckSendingHK.Stop()
}

// AttachToServer binds the RuntimeService to the given gRPC server.
func (s *Service) AttachToServer(server *grpc.Server) {
	pb.RegisterOnlineInferenceServiceServer(server, s)
}

// GetServiceHandlerRegisterFn returns the function to register the service as a grpc-gateway handler.
func (s *Service) GetServiceHandlerRegisterFn() server.ServiceHandlerRegisterFn {
	return pb.RegisterOnlineInferenceServiceHandler
}

// CollectMetrics returns the Prometheus collectors for the service (currently empty).
func (s *Service) CollectMetrics() []prometheus.Collector {
	return []prometheus.Collector{}
}

// ShouldAuth indicates whether authentication is required for the given method.
func (s *Service) ShouldAuth(ctx context.Context, fullMethodName string) bool {
	_, _ = ctx, fullMethodName
	return true
}

// ServiceName returns the name of the runtime manager service.
func (s *Service) ServiceName() string {
	return "OnlineInferenceService"
}

// SetLeaderStatus 设置服务的主备状态
func (s *Service) SetLeaderStatus(isLeader bool) {
	s.isLeader = isLeader
}

// StopMQConsumer 停止MQ消费者
func (s *Service) StopMQConsumer() error {
	if s.isLeader {
		return mq.StopServingTaskConsumer()
	}
	return nil
}

// StartMQConsumer 启动MQ消费者
func (s *Service) StartMQConsumer() error {
	if s.isLeader {
		// 检查MQ客户端是否可用
		if s.mqClient == nil {
			return fmt.Errorf("[leader] MQ client is not available")
		}
		// 只有主节点注册MQ消费者，使用配置文件中的worker数量
		err := mq.RegisterServingTaskConsumer(JobMQTopic, s.mqClient, s)
		return err
	}
	return nil
}

// StartHealthPoller 启动健康状态轮询器
func (s *Service) StartHealthPoller() error {
	if s.isLeader && s.healthPoller != nil {
		// 只有主节点启动健康状态轮询器
		return s.healthPoller.Start()
	}
	return nil
}

// StopHealthPoller 停止健康状态轮询器
func (s *Service) StopHealthPoller() error {
	if s.isLeader && s.healthPoller != nil {
		return s.healthPoller.Stop()
	}
	return nil
}
