// Package service implements the online inference service.
package service

import (
	"context"
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/components"
	commonmq "gitlab.bjuci.io/platform-be/internal/common/mq"
	"gitlab.bjuci.io/platform-be/internal/common/runtime"
	"gitlab.bjuci.io/platform-be/internal/common/server"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/infra/adapter"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/infra/client"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/infra/mq"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/usecase"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/serving"

	"github.com/prometheus/client_golang/prometheus"
	"go.uber.org/zap"
	"google.golang.org/grpc"
)

// JobMQTopic defines the MQ topic name
const JobMQTopic string = "JM_MQ_TOPIC" // FIXME placehold，update when JMC is done

// Service is online inference service
type Service struct {
	server.PlatformServiceBase
	pb.UnimplementedOnlineInferenceServiceServer

	taskMgr usecase.ServingTaskUsecase  // 在线推理任务管理的业务层
	svcMgr  usecase.InferServiceUsecase // 已发布的推理服务管理的业务层

	client client.ExternalClient // 外部服务访问的client

	// cache cache.Cache //redis缓存

	isLeader bool
}

// NewService create service for online inference manager
func NewService(
	comp components.PlatformComponents,
	factory *runtime.FactoryWithAdapter,
	isLeader bool,
) (server.PlatformServiceWithGateway, error) {
	if comp.GetDB() == nil {
		return nil, fmt.Errorf("DB instance is nil")
	}
	if comp.GetMQ() == nil {
		zap.S().Errorf("MQ instance is nil")
		// TODO: MQ is not ready yet
		// return nil, fmt.Errorf("MQ instance is nil")
	}

	// 注册CR适配器
	if factory == nil {
		zap.S().Errorf("CR template factory instance is nil")
		return nil, fmt.Errorf("CR template factory instance is nil")
	}
	adapter.RegisterServingAdapters(factory)

	// TODO - need passing the required grpc connections to the service
	// when implementing the real client.
	client := client.NewFakeExternalClient()

	taskMgr := usecase.NewServingTaskMgr(comp.GetDB(), client, factory)
	svcMgr := usecase.NewInferServiceMgr(comp.GetDB(), client)

	err := taskMgr.InitResourceMap(context.Background())
	if err != nil {
		zap.S().Error(err)
		return nil, fmt.Errorf("failed to init resource map: %w", err)
	}

	svc := &Service{
		taskMgr: taskMgr,
		svcMgr:  svcMgr,
		client:  client,
	}

	// TODO: add leader election 和 leader切换时的failover逻辑（要考虑运行中切换）
	// 真正的选主是在进程级别，独立进程时再考虑，方案：用k8s的leader election或redis的分布式锁
	svc.isLeader = isLeader
	if err := svc.StartMQConsumer(comp.GetMQ()); err != nil {
		return nil, err
	}
	return svc, nil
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

// StopMQConsumer 停止MQ消费者
func (s *Service) StopMQConsumer() error {
	if s.isLeader {
		return mq.StopServingTaskConsumer()
	}
	return nil
}

// StartMQConsumer 启动MQ消费者
func (s *Service) StartMQConsumer(mqc commonmq.PlatformMQ) error {
	if s.isLeader {
		// 只有主节点注册MQ消费者
		err := mq.RegisterServingTaskConsumer(JobMQTopic, mqc, s)
		return err
	}
	return nil
}
