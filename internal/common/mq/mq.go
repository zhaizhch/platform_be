package mq

// MyMQ 定义MQ的基本接口
type MyMQ interface {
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
}
