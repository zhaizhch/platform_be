// Package mq 包含MQ消费者管理器的定义
package mq

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/mq"

	"go.uber.org/zap"
)

// PreprocessJobMsgHandler 预处理任务消息处理器接口
type PreprocessJobMsgHandler interface {
	HandlePreprocessJobMessage(ctx context.Context, msg []byte) error
}

// Consumer MQ消费者管理器
type Consumer struct {
	mqClient  mq.PlatformMQ
	handler   PreprocessJobMsgHandler
	queueName string
	ctx       context.Context
	cancel    context.CancelFunc
}

// NewConsumer 创建MQ消费者
func NewConsumer(mqClient mq.PlatformMQ, handler PreprocessJobMsgHandler, queueName string) *Consumer {
	ctx, cancel := context.WithCancel(context.Background())
	return &Consumer{
		mqClient:  mqClient,
		handler:   handler,
		queueName: queueName,
		ctx:       ctx,
		cancel:    cancel,
	}
}

// Start 启动MQ消费者
func (c *Consumer) Start() error {
	zap.S().Infof("Starting MQ consumer for queue: %s", c.queueName)
	return c.mqClient.Consume(c.queueName, c.messageHandler)
}

// Stop 停止MQ消费者
func (c *Consumer) Stop() error {
	zap.S().Infof("Stopping MQ consumer for queue: %s", c.queueName)
	c.cancel()
	return nil
}

// messageHandler 内部消息处理函数
func (c *Consumer) messageHandler(msg []byte, _ map[string]interface{}) error {
	// 调用注入的handler处理消息
	return c.handler.HandlePreprocessJobMessage(c.ctx, msg)
}

// RegisterPreprocessJobConsumer 注册预处理任务消费者
func RegisterPreprocessJobConsumer(
	queueName string,
	mqClient mq.PlatformMQ,
	handler PreprocessJobMsgHandler,
) (*Consumer, error) {
	consumer := NewConsumer(mqClient, handler, queueName)
	err := consumer.Start()
	if err != nil {
		return nil, err
	}

	zap.S().Infof("Successfully started MQ consumer for preprocess jobs on queue: %s", queueName)
	return consumer, nil
}
