// Package mq is the package for implementing platform message queue
package mq

// ConsumptionMode 消费模式
type ConsumptionMode int

const (
	// SerialMode 串行消费模式 - 一条消息处理完再处理下一条
	SerialMode ConsumptionMode = iota
	// ParallelMode 并行消费模式 - 多条消息同时处理
	ParallelMode
)

// ConsumptionOptions 消费选项配置
type ConsumptionOptions struct {
	// Mode 消费模式：串行或并行
	Mode ConsumptionMode
	// Concurrency 并发度，仅在ParallelMode下有效，默认为1
	Concurrency int
	// PrefetchCount 预取消息数量，控制RabbitMQ一次发送多少条消息给消费者
	// 0表示不限制，建议设置为Concurrency的2-3倍
	PrefetchCount int
	// MaxRetries 最大重试次数
	MaxRetries int
	// RetryDelay 重试延迟时间（毫秒）
	RetryDelay int
}

// DefaultConsumptionOptions 返回默认的消费选项
func DefaultConsumptionOptions() *ConsumptionOptions {
	return &ConsumptionOptions{
		Mode:          SerialMode,
		Concurrency:   1,
		PrefetchCount: 0,
		MaxRetries:    3,
		RetryDelay:    1000,
	}
}

// PlatformMQ 定义MQ的基本接口
type PlatformMQ interface {
	// Publish 发送消息
	Publish(exchange, routingKey string, message []byte) error
	// Consume 监听消息并重试
	// options 为 nil 时使用默认选项（串行消费）
	Consume(queueName string, handler func([]byte) error, options ...*ConsumptionOptions) error
	// ConsumeTopic 声明队列、绑定到Topic Exchange并开始消费
	// options 为 nil 时使用默认选项（串行消费）
	ConsumeTopic(queueName, routingKey string, handler func([]byte) error, options ...*ConsumptionOptions) error
	// Close 关闭MQ连接
	Close() error
	// Reconnect 重连MQ
	Reconnect() error
	// IsClosed 判断MQ是否已关闭
	IsClosed() bool
	// Cancel 取消监听
	Cancel(consumerTag string) error
	// BindQueue 绑定队列
	BindQueue(queueName, routingKey string) error
}
