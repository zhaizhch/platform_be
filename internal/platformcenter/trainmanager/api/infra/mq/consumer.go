// Package mq 包含MQ消费者管理器的定义
package mq

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/mq"

	"go.uber.org/zap"
)

// TrainTaskMsgHandler 消息处理器接口
type TrainTaskMsgHandler interface {
	HandleTrainTaskMessage(ctx context.Context, msg []byte) error
}

// Consumer MQ消费者管理器
type Consumer struct {
	mqClient  mq.PlatformMQ
	handler   TrainTaskMsgHandler
	queueName string
	ctx       context.Context
	cancel    context.CancelFunc
	topic     string
}

// NewConsumer 创建MQ消费者
func NewConsumer(mqClient mq.PlatformMQ, handler TrainTaskMsgHandler, queueName string) *Consumer {
	ctx, cancel := context.WithCancel(context.Background())
	return &Consumer{
		mqClient:  mqClient,
		handler:   handler,
		queueName: queueName,
		ctx:       ctx,
		cancel:    cancel,
		topic:     mq.RoutingKeyJobManagerTraining,
	}
}

// Start 启动MQ消费者
func (c *Consumer) Start() error {
	zap.S().Infof("Starting MQ consumer for queue: %s", c.queueName)
	return c.mqClient.ConsumeTopic(c.queueName, c.topic, c.messageHandler)
}

// Stop 停止MQ消费者
func (c *Consumer) Stop() error {
	zap.S().Infof("Stopping MQ consumer for queue: %s", c.queueName)
	c.cancel()
	return nil
}

// messageHandler 内部消息处理函数
func (c *Consumer) messageHandler(msg []byte) error {
	// 调用注入的handler处理消息
	return c.handler.HandleTrainTaskMessage(c.ctx, msg)
}

// RegisterTrainTaskConsumer 注册TrainTask消费者
func RegisterTrainTaskConsumer(
	queueName string,
	mqClient mq.PlatformMQ,
	handler TrainTaskMsgHandler,
) (*Consumer, error) {
	consumer := NewConsumer(mqClient, handler, queueName)
	err := consumer.Start()
	if err != nil {
		return nil, err
	}

	zap.S().Infof("Successfully started MQ consumer for train tasks on queue: %s", queueName)
	return consumer, nil
}
