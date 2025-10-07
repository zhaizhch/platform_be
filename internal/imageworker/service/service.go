// Package service 包包含 gRPC 服务的处理器实现，将 service 层暴露为 RPC。
package service

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/mq"
	"gitlab.bjuci.io/platform-be/internal/common/server"
	"gitlab.bjuci.io/platform-be/internal/imageworker/internalservice"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/repositories"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/utils"
	proto "gitlab.bjuci.io/platform-be/proto/aipilot/v2/imageworker"

	"github.com/prometheus/client_golang/prometheus"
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

	// 消息队列客户端
	mqClient mq.PlatformMQ

	// 用于管理daemon的退出
	wg     sync.WaitGroup
	stopCh chan struct{}
}

// NewService 创建 Service 实例。
func NewService(
	db *gorm.DB,
	mqClient mq.PlatformMQ, // 添加消息队列客户端
) *Service {
	// TODO: QuotaService 客户端初始化

	if db == nil {
		zap.S().Error("nil gorm.DB passed to NewService")
		return nil
	}

	if mqClient == nil {
		zap.S().Warn("mq client is nil")
		return nil
	}

	// 创建 repository
	imageRepo, err := repositories.NewImageRepository(db)
	if err != nil {
		zap.S().Errorf("failed to create image repository: %v", err)
		return nil
	}

	opRepo, err := repositories.NewOperationRepository(db)
	if err != nil {
		zap.S().Errorf("failed to create operation repository: %v", err)
		return nil
	}

	s := &Service{
		internalService: internalservice.NewInternalService(nil, imageRepo, opRepo),
		mqClient:        mqClient,
		stopCh:          make(chan struct{}),
	}

	// 启动 daemon 监听消息队列
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		s.startMessageQueueDaemon()
	}()

	return s
}

// startMessageQueueDaemon 监听RabbitMQ消息队列并处理异步操作请求
func (s *Service) startMessageQueueDaemon() {
	// 守护 goroutine 的顶层 panic 保护，避免整个进程因未捕获的 panic 退出
	defer func() {
		if r := recover(); r != nil {
			zap.S().Errorf("panic recovered in message queue daemon: %v", r)
		}
	}()

	for {
		// 优先响应停止信号
		select {
		case <-s.stopCh:
			zap.S().Info("Message queue daemon stopping due to stop signal")
			return
		default:
		}

		// 将 processMessage 包装一层，捕获 panic 并记录错误，确保 handler 不会导致消费者 goroutine 退出
		handler := func(msg []byte) error {
			defer func() {
				if r := recover(); r != nil {
					zap.S().Errorf("panic recovered in message handler: %v", r)
				}
			}()
			return s.processMessage(msg)
		}

		// 尝试启动消费
		err := s.mqClient.Consume(utils.QueueName, handler)
		if err != nil {
			zap.S().Errorf("failed to start message queue consumer: %v", err)

			// 等待一段时间再重试，期间仍然响应停止信号
			select {
			case <-s.stopCh:
				zap.S().Info("Message queue daemon stopping due to stop signal")
				return
			case <-time.After(5 * time.Second):
				continue
			}
		}
	}
}

// processMessage 处理从消息队列接收到的消息
func (s *Service) processMessage(msg []byte) error {
	// 解析消息为 ImageImportMessage 结构体（当前只处理 import 操作）
	var message utils.ImageImportMessage

	if err := json.Unmarshal(msg, &message); err != nil {
		zap.S().Errorf("Failed to parse message: %v", err)
		return err
	}

	// 根据操作类型调用相应的处理函数
	payload := map[string]interface{}{
		"image_id":      message.ImageID,
		"operation_id":  message.OperationID,
		"internal_fqin": message.InternalFQIN,
		"external_fqin": message.ExternalFQIN,
		"trace_id":      message.TraceID,
	}
	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		zap.S().Errorf("Failed to marshal payload: %v", err)
		return err
	}
	ctx := context.Background()
	switch message.OperationType {
	case "import":
		err = s.internalService.HandleOperation(ctx, internalservice.OperationImport, payloadBytes)
		if err != nil {
			zap.S().Errorf("Failed to handle import operation: %v", err)
			return err
		}
	case "delete":
		err = s.internalService.HandleOperation(ctx, internalservice.OperationDelete, payloadBytes)
		if err != nil {
			zap.S().Errorf("Failed to handle delete operation: %v", err)
			return err
		}
	default:
		zap.S().Warnf("Unknown operation type: %s", message.OperationType)
	}

	return nil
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
