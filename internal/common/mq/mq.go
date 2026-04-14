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
	// 在并行模式下，如果未设置会自动计算为Concurrency的2倍
	// 注意：多进程消费时建议设置为较小的值（如Concurrency或1），避免消息集中在单个进程
	PrefetchCount int
	// MaxRetries 最大重试次数
	MaxRetries int
	// RetryDelay 重试延迟时间（毫秒）
	RetryDelay int
	// MultiProcessMode 多进程模式，当有多个进程同时消费同一队列时设置为true
	// 在多进程模式下，PrefetchCount会被限制为较小值以确保消息在进程间均匀分发
	MultiProcessMode bool
}

// DefaultConsumptionOptions 返回默认的消费选项
func DefaultConsumptionOptions() *ConsumptionOptions {
	return &ConsumptionOptions{
		Mode:             SerialMode,
		Concurrency:      1,
		PrefetchCount:    1, // 默认预取1条消息，避免无限制预取
		MaxRetries:       3,
		RetryDelay:       1000,
		MultiProcessMode: false, // 默认单进程模式
	}
}

// OptimizePrefetchCount 优化预取数量，根据消费模式自动调整
func (opts *ConsumptionOptions) OptimizePrefetchCount() {
	switch opts.Mode {
	case ParallelMode:
		opts.optimizeParallelPrefetchCount()
	case SerialMode:
		opts.optimizeSerialPrefetchCount()
	default:
		opts.optimizeSerialPrefetchCount() // 默认使用串行模式
	}
}

// optimizeParallelPrefetchCount 优化并行模式的预取数量
func (opts *ConsumptionOptions) optimizeParallelPrefetchCount() {
	if opts.MultiProcessMode {
		opts.optimizeMultiProcessPrefetchCount()
	} else {
		opts.optimizeSingleProcessPrefetchCount()
	}
}

// optimizeMultiProcessPrefetchCount 优化多进程模式的预取数量
func (opts *ConsumptionOptions) optimizeMultiProcessPrefetchCount() {
	// 多进程模式下，PrefetchCount设置为Concurrency，避免消息集中在单个进程
	if opts.PrefetchCount <= 0 || opts.PrefetchCount > opts.Concurrency {
		opts.PrefetchCount = opts.Concurrency
	}
}

// optimizeSingleProcessPrefetchCount 优化单进程模式的预取数量
func (opts *ConsumptionOptions) optimizeSingleProcessPrefetchCount() {
	// 单进程并行模式下，PrefetchCount设置为Concurrency的2倍
	if opts.PrefetchCount <= 0 || opts.PrefetchCount < opts.Concurrency {
		opts.PrefetchCount = opts.Concurrency * 2
	}
}

// optimizeSerialPrefetchCount 优化串行模式的预取数量
func (opts *ConsumptionOptions) optimizeSerialPrefetchCount() {
	// 串行模式下，PrefetchCount设置为1
	if opts.PrefetchCount <= 0 {
		opts.PrefetchCount = 1
	}
}

// MessageHandler 消息处理函数类型，接收消息体和headers
type MessageHandler func(msg []byte, headers map[string]interface{}) error

// PlatformMQ 定义MQ的基本接口
type PlatformMQ interface {
	// Publish 发送消息（不等待 Broker publisher confirm；适合可丢或可依赖 Outbox 重试的场景）
	Publish(exchange, routingKey string, message []byte, headers map[string]interface{}) error
	// PublishConfirmed 发送消息并等待 RabbitMQ 对本次发布的 confirm（ack/nack）。
	// 仅在收到 ack 时返回 nil；nack、超时或连接异常返回 error。用于关键消息；实现上通常使用独立 confirm channel。
	PublishConfirmed(exchange, routingKey string, message []byte, headers map[string]interface{}) error
	// Consume 监听消息并重试
	// options 为 nil 时使用默认选项（串行消费）
	Consume(queueName string, handler MessageHandler, options ...*ConsumptionOptions) error
	// ConsumeTopic 声明队列、绑定到Topic Exchange并开始消费
	// handler 接收消息体和headers，headers可能为nil
	// options 为 nil 时使用默认选项（串行消费）
	ConsumeTopic(queueName, routingKey string, handler MessageHandler, options ...*ConsumptionOptions) error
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
