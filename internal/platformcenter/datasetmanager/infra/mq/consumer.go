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
	topic     string
	ctx       context.Context
	cancel    context.CancelFunc
}

// NewConsumer 创建MQ消费者
func NewConsumer(mqClient mq.PlatformMQ, handler PreprocessJobMsgHandler, queueName, topic string) *Consumer {
	ctx, cancel := context.WithCancel(context.Background())
	return &Consumer{
		mqClient:  mqClient,
		handler:   handler,
		queueName: queueName,
		topic:     topic,
		ctx:       ctx,
		cancel:    cancel,
	}
}

// Start 启动MQ消费者
func (c *Consumer) Start() error {
	zap.S().Infof("Starting MQ consumer for queue: %s with topic: %s", c.queueName, c.topic)

	// 设置消费选项，与训练服务保持一致
	options := &mq.ConsumptionOptions{
		Mode:          mq.SerialMode,
		Concurrency:   1,
		PrefetchCount: 1,
		MaxRetries:    3,
		RetryDelay:    1000,
	}

	return c.mqClient.ConsumeTopic(c.queueName, c.topic, c.messageHandler, options)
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
	topic string,
) (*Consumer, error) {
	consumer := NewConsumer(mqClient, handler, queueName, topic)
	err := consumer.Start()
	if err != nil {
		return nil, err
	}

	zap.S().Infof("Successfully started MQ consumer for preprocess jobs on queue: %s", queueName)
	return consumer, nil
}
