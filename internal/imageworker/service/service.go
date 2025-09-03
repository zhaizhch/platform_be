// Package service 包包含 gRPC 服务的处理器实现，将 service 层暴露为 RPC。
package service

import (
	"sync"

	"gitlab.bjuci.io/platform-be/internal/common/mq"
	"gitlab.bjuci.io/platform-be/internal/common/server"
	"gitlab.bjuci.io/platform-be/internal/imageworker/internalservice"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/repositories"
	proto "gitlab.bjuci.io/platform-be/proto/aipilot/v2/imageworker"

	"github.com/prometheus/client_golang/prometheus"
	amqp "github.com/rabbitmq/amqp091-go"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"gorm.io/gorm"
)

// Service 是 ImageWorkerService 的 gRPC 处理器。
type Service struct {
	server.PlatformServiceBase
	proto.UnimplementedImageWorkerServiceServer

	// 内部服务
	internalService *internalservice.InternalService

	// 用于管理daemon的退出
	wg     sync.WaitGroup
	stopCh chan struct{}
}

// NewService 创建 Service 实例。
func NewService(
	db *gorm.DB,
	_ mq.PlatformMQ,
) *Service {
	// TODO: 初始化配额管理客户端
	// TODO: 初始化消息队列中间件
	// TODO: 加载Registry配置
	// TODO: 创建Registry实例

	imageRepo, err := repositories.NewImageRepository(db)
	if err != nil {
		zap.S().Errorf("Failed to create image repository: %v", err)
		return nil
	}
	opRepo, err := repositories.NewOperationRepository(db)
	if err != nil {
		zap.S().Errorf("Failed to create operation repository: %v", err)
		return nil
	}

	// TODO: 初始化内部服务

	s := &Service{
		internalService: internalservice.NewInternalService(nil, imageRepo, opRepo, nil),
		stopCh:          make(chan struct{}),
	}

	// 启动daemon监听消息队列
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		s.startMessageQueueDaemon()
	}()

	return s
}

// startMessageQueueDaemon 监听RabbitMQ消息队列并处理异步操作请求
func (s *Service) startMessageQueueDaemon() {
	// TODO: 声明交换器和队列
	// TODO: 绑定队列并开始消费消息
	messages := make(chan *amqp.Delivery) // TODO: 替换为实际的消息通道

	for {
		select {
		case <-s.stopCh:
			return
		case msg, ok := <-messages:
			if !ok {
				return
			}
			go s.processMessage(msg)
		}
	}
}

// processMessage 处理从消息队列接收到的消息
func (s *Service) processMessage(_ *amqp.Delivery) {
	// TODO: 解析消息并根据操作类型调用内部服务处理
	// 操作类型包括: import, save, delete, cleanup等
}

// Close 清理资源
func (s *Service) Close() error {
	close(s.stopCh)
	s.wg.Wait()

	// TODO: 关闭gRPC客户端连接
	// TODO: 关闭消息队列连接

	return nil
}

// AttachToServer 将 ImageWorkerService 注册到给定的 gRPC 服务器上。
func (s *Service) AttachToServer(server *grpc.Server) {
	proto.RegisterImageWorkerServiceServer(server, s)
}

// CollectMetrics 返回该服务需要收集的 prometheus 指标集合。
func (s *Service) CollectMetrics() []prometheus.Collector {
	// TODO: 添加服务特定的指标收集器
	return []prometheus.Collector{}
}

// ServiceName 返回服务名，用于服务注册与识别。
func (s *Service) ServiceName() string {
	return "ImageWorkerService"
}
