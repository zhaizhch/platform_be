// Package mq 包含MQ消费者管理器的定义
package mq

import (
	"context"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/mq"

	"go.uber.org/zap"
)

const (
	retryInternal = 10
)

// TaskMsgHandler 定义处理消息的接口
type TaskMsgHandler interface {
	HandleJobManagerMessage(ctx context.Context, msg []byte) error
}

// Consumer MQ消费者结构体
type Consumer struct {
	mqClient  mq.PlatformMQ
	handler   TaskMsgHandler
	queueName string
	topic     string
}

// NewConsumer 创建新的消费者实例
func NewConsumer(mqClient mq.PlatformMQ, handler TaskMsgHandler, queueName, topic string) *Consumer {
	return &Consumer{
		mqClient:  mqClient,
		handler:   handler,
		queueName: queueName,
		topic:     topic,
	}
}

// RegisterTrainTaskConsumer 注册TrainTask消费者
func RegisterTrainTaskConsumer(
	queueName string,
	mqClient mq.PlatformMQ,
	handler TaskMsgHandler,
	topic string,
) (*Consumer, error) {
	consumer := NewConsumer(mqClient, handler, queueName, topic)

	// 为训练任务消费者设置适当的消费选项
	options := &mq.ConsumptionOptions{
		Mode:          mq.SerialMode,
		Concurrency:   1,
		PrefetchCount: 1,
		MaxRetries:    3,
		RetryDelay:    1000,
	}

	// 使用选项启动消费者
	err := mqClient.ConsumeTopic(queueName, topic, consumer.messageHandler, options)
	if err != nil {
		return nil, err
	}

	zap.S().Infof("Successfully started MQ consumer for train tasks on queue: %s", queueName)
	return consumer, nil
}

// Stop 停止MQ消费者
func (c *Consumer) Stop() error {
	zap.S().Infof("Stopping MQ consumer for queue: %s", c.queueName)
	return nil
}

// messageHandler 内部消息处理函数
func (c *Consumer) messageHandler(msg []byte, _ map[string]interface{}) error {
	// 创建带超时的context，避免消息处理时间过长导致RabbitMQ ACK超时
	ctx, cancel := context.WithTimeout(context.Background(), retryInternal*time.Minute) // 设置10分钟超时
	defer cancel()

	return c.handler.HandleJobManagerMessage(ctx, msg)
}
