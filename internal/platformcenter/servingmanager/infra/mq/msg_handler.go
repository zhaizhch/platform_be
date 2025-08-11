package mq

import (
	"context"
	"sync"

	"gitlab.bjuci.io/platform-be/internal/common/mq"

	"go.uber.org/zap"
)

// ServingTaskMsgHandler 消息处理器接口
type ServingTaskMsgHandler interface {
	HandleServingTaskMessage(ctx context.Context, msg []byte) error
}

// MQConsumer MQ消费者管理器
type MQConsumer struct {
	mqClient  mq.PlatformMQ
	handler   ServingTaskMsgHandler
	queueName string
	isRunning bool
	mu        sync.RWMutex
	ctx       context.Context
	cancel    context.CancelFunc
}

// NewMQConsumer 创建MQ消费者
func NewMQConsumer(mqClient mq.PlatformMQ, handler ServingTaskMsgHandler, queueName string) *MQConsumer {
	ctx, cancel := context.WithCancel(context.Background())
	return &MQConsumer{
		mqClient:  mqClient,
		handler:   handler,
		queueName: queueName,
		ctx:       ctx,
		cancel:    cancel,
	}
}

// Start 启动MQ消费者
func (c *MQConsumer) Start() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.isRunning {
		return nil
	}

	err := c.mqClient.Consume(c.queueName, c.messageHandler)
	if err != nil {
		return err
	}

	c.isRunning = true
	zap.S().Infof("MQ consumer started for queue: %s", c.queueName)
	return nil
}

// Stop 停止MQ消费者
func (c *MQConsumer) Stop() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if !c.isRunning {
		return nil
	}

	c.cancel()
	c.isRunning = false
	zap.S().Infof("MQ consumer stopped for queue: %s", c.queueName)
	return nil
}

// IsRunning 检查消费者是否正在运行
func (c *MQConsumer) IsRunning() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.isRunning
}

// messageHandler 内部消息处理函数
func (c *MQConsumer) messageHandler(msg []byte) error {
	select {
	case <-c.ctx.Done():
		return c.ctx.Err()
	default:
		// 调用注入的handler处理消息
		return c.handler.HandleServingTaskMessage(c.ctx, msg)
	}
}

// 全局消费者实例，用于管理
var (
	globalConsumer *MQConsumer
	consumerMu     sync.RWMutex
)

// RegisterServingTaskConsumer 注册ServingTask消费者
func RegisterServingTaskConsumer(queueName string, mqClient mq.PlatformMQ, handler ServingTaskMsgHandler) error {
	consumerMu.Lock()
	defer consumerMu.Unlock()

	// 如果已有消费者在运行，先停止
	if globalConsumer != nil && globalConsumer.IsRunning() {
		_ = globalConsumer.Stop()
	}

	globalConsumer = NewMQConsumer(mqClient, handler, queueName)
	return globalConsumer.Start()
}

// StopServingTaskConsumer 停止ServingTask消费者
func StopServingTaskConsumer() error {
	consumerMu.Lock()
	defer consumerMu.Unlock()

	if globalConsumer != nil {
		return globalConsumer.Stop()
	}
	return nil
}

// IsServingTaskConsumerRunning 检查消费者是否正在运行
func IsServingTaskConsumerRunning() bool {
	consumerMu.RLock()
	defer consumerMu.RUnlock()

	if globalConsumer != nil {
		return globalConsumer.IsRunning()
	}
	return false
}
