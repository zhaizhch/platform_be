package rabbitmq

import (
	"fmt"
	"sync"

	"gitlab.bjuci.io/platform-be/internal/common/mq"

	amqp "github.com/rabbitmq/amqp091-go"
)

const (
	// 重试时间间隔
	retryInterval = 10

	// 心跳间隔
	heartbeatInterval = 30
)

// consumerInfo 保存消费者信息，用于重连后恢复
type consumerInfo struct {
	// queueName 队列名称，用于声明和绑定队列
	queueName string
	// routingKey 路由键，用于Topic Exchange的绑定
	routingKey string
	// handler 消息处理器，重连后继续使用相同的消息处理逻辑
	handler mq.MessageHandler
	// options 消费选项，包括消费模式、并发数、重试次数等配置
	options *mq.ConsumptionOptions
}

// RabbitMQ 实现了PlatformMQ接口
type RabbitMQ struct {
	conn    *amqp.Connection
	channel *amqp.Channel
	// confirmCh 专用于 PublishConfirmed（publisher confirms），与消费/普通 Publish 的 channel 隔离
	confirmCh   *amqp.Channel
	confirmAcks chan amqp.Confirmation
	confirmMu   sync.Mutex
	uri         string
	isClosed    bool
	mu          sync.Mutex // 添加互斥锁保证并发安全
	maxRetries  int
	// 存储消费者标签和对应的消息通道，用于取消订阅
	consumers map[string]chan struct{}
	// 存储消费者信息，用于重连后恢复
	consumerInfos map[string]*consumerInfo
	// Topic Exchange名称
	exchangeName string
}

// checkConnectionHealth 检查连接和channel的健康状态
func (r *RabbitMQ) checkConnectionHealth() error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.isClosed {
		return fmt.Errorf("connection is marked as closed")
	}

	if r.conn == nil {
		return fmt.Errorf("connection is nil")
	}

	if r.channel == nil {
		return fmt.Errorf("channel is nil")
	}

	// 检查连接是否已关闭
	if r.conn.IsClosed() {
		return fmt.Errorf("connection is closed")
	}

	return nil
}
