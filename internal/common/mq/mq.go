// Package mq is the package for implementing platform message queue
package mq

// PlatformMQ 定义MQ的基本接口
type PlatformMQ interface {
	// Publish 发送消息
	Publish(exchange, routingKey string, message []byte) error
	// Consume 监听消息并重试
	Consume(queueName string, handler func([]byte) error) error
	// Close 关闭MQ连接
	Close() error
	// Reconnect 重连MQ
	Reconnect() error
	// IsClosed 判断MQ是否已关闭
	IsClosed() bool
	// Cancel 取消监听
	Cancel(consumerTag string) error
}

const (
	// JobQueueName is the name of msg queue for job manager
	JobQueueName = "job_queue"
)
