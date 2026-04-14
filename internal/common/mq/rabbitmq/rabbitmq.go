// Package rabbitmq provides a RabbitMQ implementation of the PlatformMQ interface.
package rabbitmq

import (
	"fmt"
	"time"

	internalConfig "gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/common/mq"
	"gitlab.bjuci.io/platform-be/internal/common/types"

	amqp "github.com/rabbitmq/amqp091-go"
	"go.uber.org/zap"
)

// confirmPublishTimeout 等待 RabbitMQ publisher confirm（ack）的最长时间
const confirmPublishTimeout = 30 * time.Second

// InitRabbitMQ 中添加心跳和超时配置
func InitRabbitMQ(config *internalConfig.RabbitMQ) (*RabbitMQ, error) {
	conn, err := amqp.DialConfig(config.Uri, amqp.Config{
		Heartbeat: retryInterval * time.Second, // 心跳间隔
		Locale:    "en_US",
		Dial:      amqp.DefaultDial(heartbeatInterval * time.Second), // 连接超时
	})
	if err != nil {
		return nil, fmt.Errorf("failed to connect to RabbitMQ: %w", err)
	}

	channel, err := conn.Channel()
	if err != nil {
		closeErr := conn.Close()
		if closeErr != nil {
			return nil, fmt.Errorf("failed to close RabbitMQ connection: %w", closeErr)
		}
		return nil, fmt.Errorf("failed to open RabbitMQ channel: %w", err)
	}

	rmq := &RabbitMQ{
		conn:          conn,
		channel:       channel,
		uri:           config.Uri,
		isClosed:      false,
		maxRetries:    config.RetryTimes,
		consumers:     make(map[string]chan struct{}),
		consumerInfos: make(map[string]*consumerInfo),
		exchangeName:  mq.DefaultTopicExchangeName,
	}

	// 声明Topic Exchange
	err = rmq.channel.ExchangeDeclare(
		rmq.exchangeName,   // name
		amqp.ExchangeTopic, // type
		true,               // durable
		false,              // auto-deleted
		false,              // internal
		false,              // no-wait
		nil,                // arguments
	)
	if err != nil {
		closeErr := conn.Close()
		if closeErr != nil {
			return nil, fmt.Errorf("failed to close RabbitMQ connection: %w", closeErr)
		}
		return nil, fmt.Errorf("failed to declare topic exchange: %w", err)
	}

	rmq.mu.Lock()
	cerr := rmq.replaceConfirmChannelLocked()
	rmq.mu.Unlock()
	if cerr != nil {
		_ = channel.Close()
		_ = conn.Close()
		return nil, fmt.Errorf("confirm channel: %w", cerr)
	}

	// 监听连接关闭事件
	go monitorConnection(rmq)
	return rmq, nil
}

// replaceConfirmChannelLocked 在已持有 r.mu 的前提下，重建 publisher confirm 专用 channel。
func (r *RabbitMQ) replaceConfirmChannelLocked() error {
	if r.confirmCh != nil {
		_ = r.confirmCh.Close()
		r.confirmCh = nil
		r.confirmAcks = nil
	}
	if r.conn == nil || r.conn.IsClosed() {
		return fmt.Errorf("no active connection for confirm channel")
	}
	ch, err := r.conn.Channel()
	if err != nil {
		return fmt.Errorf("open confirm channel: %w", err)
	}
	if err := ch.ExchangeDeclare(
		r.exchangeName,
		amqp.ExchangeTopic,
		true,
		false,
		false,
		false,
		nil,
	); err != nil {
		_ = ch.Close()
		return fmt.Errorf("confirm channel exchange declare: %w", err)
	}
	if err := ch.Confirm(false); err != nil {
		_ = ch.Close()
		return fmt.Errorf("confirm mode: %w", err)
	}
	acks := make(chan amqp.Confirmation, 64)
	ch.NotifyPublish(acks)
	r.confirmCh = ch
	r.confirmAcks = acks
	return nil
}

// monitorConnection 监听连接关闭事件并尝试重连
func monitorConnection(rmq *RabbitMQ) {
	healthCheckTicker := time.NewTicker(time.Minute)
	defer healthCheckTicker.Stop()

	for {
		zap.S().Info("Starting RabbitMQ connection monitoring")
		// 直接检查连接状态，不依赖 NotifyClose
		rmq.mu.Lock()
		conn := rmq.conn
		rmq.mu.Unlock()

		if conn == nil || conn.IsClosed() {
			zap.S().Warn("RabbitMQ connection is not available")
			if err := rmq.reconnectWithConsumerRecovery(); err != nil {
				zap.S().Errorf("Failed to reconnect: %v", err)
			}
			time.Sleep(time.Minute)
			continue
		}

		select {
		case <-healthCheckTicker.C:
			if err := rmq.checkConnectionHealth(); err != nil {
				zap.S().Warnf("Health check failed: %v", err)
				if err := rmq.reconnectWithConsumerRecovery(); err != nil {
					zap.S().Errorf("Failed to reconnect: %v", err)
				}
			}
		case <-time.After(time.Minute):
			// 简单的保活检查
			if conn.IsClosed() {
				zap.S().Warn("Connection closed detected by IsClosed()")
				// 触发重连
			}
		}
	}
}

// reconnectWithConsumerRecovery 重连并恢复消费者
func (r *RabbitMQ) reconnectWithConsumerRecovery() error {
	// 保存当前消费者信息
	currentConsumerInfos := make(map[string]*consumerInfo)
	for tag, info := range r.consumerInfos {
		currentConsumerInfos[tag] = info
	}

	// 重连MQ
	err := r.Reconnect()
	if err != nil {
		zap.S().Errorf("Failed to reconnect to RabbitMQ: %v", err)
		return fmt.Errorf("failed to reconnect to RabbitMQ: %w", err)
	}

	// 恢复消费者
	if err := r.recoverConsumers(currentConsumerInfos); err != nil {
		zap.S().Errorf("Failed to recover consumers after reconnect: %v", err)
		// 这里不应该返回错误，因为连接本身是成功的，只是消费者恢复失败
	} else {
		zap.S().Info("Successfully recovered consumers after reconnect")
	}

	// 重启监控
	go monitorConnection(r)

	return nil
}

// recoverConsumers 恢复消费者
func (r *RabbitMQ) recoverConsumers(consumerInfos map[string]*consumerInfo) error {
	var hasError bool
	for queueName, info := range consumerInfos {
		var err error
		if info.routingKey != "" {
			// 这是一个topic消费者
			err = r.consumeTopicWithOptions(info.queueName, info.routingKey, info.handler, info.options)
		} else {
			// 这是一个普通队列消费者
			err = r.consumeWithOptions(info.queueName, info.handler, info.options)
		}

		if err != nil {
			zap.S().Errorf("Failed to recover consumer for queue %s: %v", queueName, err)
			hasError = true
			// 继续尝试恢复其他消费者
		} else {
			zap.S().Infof("Successfully recovered consumer for queue %s", queueName)
		}
	}

	// 如果有任何恢复失败的情况，返回一个通用错误
	if hasError {
		return fmt.Errorf("some consumers failed to recover")
	}

	return nil
}

// Reconnect 重连
func (r *RabbitMQ) Reconnect() error {
	r.mu.Lock()
	defer r.mu.Unlock()

	zap.S().Infof("Attempting to reconnect to RabbitMQ...")

	// 关闭旧连接
	if r.conn != nil && !r.conn.IsClosed() {
		_ = r.conn.Close()
	}

	// 重新连接
	conn, err := amqp.DialConfig(r.uri, amqp.Config{
		Heartbeat: retryInterval * time.Second,
		Locale:    "en_US",
		Dial:      amqp.DefaultDial(heartbeatInterval * time.Second),
	})
	if err != nil {
		zap.S().Errorf("Failed to reconnect to RabbitMQ: %v", err)
		r.isClosed = true
		return fmt.Errorf("failed to reconnect to RabbitMQ: %w", err)
	}

	// 创建新channel
	channel, err := conn.Channel()
	if err != nil {
		zap.S().Errorf("Failed to create channel after reconnect: %v", err)
		_ = conn.Close()
		r.isClosed = true
		return fmt.Errorf("failed to create channel after reconnect: %w", err)
	}

	// 重新声明Topic Exchange
	err = channel.ExchangeDeclare(
		r.exchangeName,     // name
		amqp.ExchangeTopic, // type
		true,               // durable
		false,              // auto-deleted
		false,              // internal
		false,              // no-wait
		nil,                // arguments
	)
	if err != nil {
		zap.S().Errorf("Failed to declare topic exchange after reconnect: %v", err)
		_ = channel.Close()
		_ = conn.Close()
		r.isClosed = true
		return fmt.Errorf("failed to declare topic exchange after reconnect: %w", err)
	}

	// 更新连接和channel
	r.conn = conn
	r.channel = channel
	r.isClosed = false

	if err := r.replaceConfirmChannelLocked(); err != nil {
		zap.S().Errorf("Failed to init confirm channel after reconnect: %v", err)
		_ = channel.Close()
		_ = conn.Close()
		r.confirmCh = nil
		r.confirmAcks = nil
		r.isClosed = true
		return fmt.Errorf("confirm channel after reconnect: %w", err)
	}

	// 重启监控
	go monitorConnection(r)

	zap.S().Infof("Successfully reconnected to RabbitMQ")
	return nil
}

// Close 关闭 RabbitMQ
func (r *RabbitMQ) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.isClosed {
		return nil
	}

	// 取消所有消费者
	for consumerTag, stopChan := range r.consumers {
		// 通过RabbitMQ通道取消消费者
		if r.channel != nil {
			if err := r.channel.Cancel(consumerTag, false); err != nil {
				zap.S().Warnf("Failed to cancel consumer %s: %v", consumerTag, err)
			}
		}
		// 关闭stop channel以通知消费者停止
		close(stopChan)
	}
	// 清空消费者列表
	r.consumers = make(map[string]chan struct{})
	// 清空消费者信息
	r.consumerInfos = make(map[string]*consumerInfo)

	if r.confirmCh != nil {
		if err := r.confirmCh.Close(); err != nil {
			zap.S().Warnf("Failed to close confirm channel: %v", err)
		}
		r.confirmCh = nil
		r.confirmAcks = nil
	}

	// 关闭channel
	if r.channel != nil {
		if err := r.channel.Close(); err != nil {
			zap.S().Warnf("Failed to close channel: %v", err)
		}
	}

	// 关闭连接
	if r.conn != nil {
		if err := r.conn.Close(); err != nil {
			zap.S().Warnf("Failed to close connection: %v", err)
		}
	}

	r.isClosed = true
	zap.S().Info("RabbitMQ connection closed successfully")
	return nil
}

// IsClosed 检查 RabbitMQ 是否已关闭
func (r *RabbitMQ) IsClosed() bool {
	return r.isClosed
}

// Publish 带重试的发布消息实现
/*
	使用范例:

// 1. 初始化配置
cfg := &config.Configuration{
    // ... 配置项
}

// 2. 初始化平台组件
opts := &components.Options{
    EnableMQ: true,
    // 其他选项根据需要设置
}
platformComponents, err := components.NewPlatformComponents(cfg, opts)
if err != nil {
    log.Fatal("Failed to initialize platform components:", err)
}

// 3. 获取 MQ 实例
mq := platformComponents.GetMQ()

// 4. 发送消息到指定的exchange和routing key
message := []byte("Hello, RabbitMQ with Topic Exchange!")
err = mq.Publish("platform.topic", "training.start.request", message)
if err != nil {
    log.Fatal("Failed to publish message:", err)
}
fmt.Println("Message published successfully")

Routing Key 是发送消息时指定的字符串，用于匹配绑定规则，遵循 {service}.{action}.{type} 格式（如 training.start.request）
Binding Key 是消费者在绑定队列到 Exchange 时指定的模式，可以包含通配符（* 匹配一个单词，# 匹配零个或多个单词）
例如，如果发送消息时使用 Routing Key training.start.request，而某个队列绑定时使用 Binding Key training.*.request，那么这条消息就会被路由到该队列。

比如：
training.*.request - 订阅所有训练相关的请求消息
*.start.* - 订阅所有服务的启动消息
# - 订阅所有消息（不推荐，除非特殊场景）

*/
func (r *RabbitMQ) Publish(exchange, routingKey string, message []byte, headers map[string]interface{}) error {
	var lastErr error
	for i := 0; i < r.maxRetries; i++ {
		if i > 0 {
			time.Sleep(time.Duration(i*i) * time.Second) // 指数退避
		}

		// 检查连接状态
		if r.IsClosed() {
			if err := r.Reconnect(); err != nil {
				zap.S().Errorf("Failed to reconnect in Publish: %v", err)
			}
		}

		err := r.publishMessage(exchange, routingKey, message, headers)
		if err == nil {
			return nil
		}
		lastErr = err
	}
	return fmt.Errorf("after %d retries, last error: %w", r.maxRetries, lastErr)
}

// PublishConfirmed 发布并等待 Broker 对本次 basic.publish 的 confirm（ack）；nack 或超时返回 error。
func (r *RabbitMQ) PublishConfirmed(exchange, routingKey string, message []byte, headers map[string]interface{}) error {
	var lastErr error
	for i := 0; i < r.maxRetries; i++ {
		if i > 0 {
			time.Sleep(time.Duration(i*i) * time.Second)
		}
		if r.IsClosed() {
			if err := r.Reconnect(); err != nil {
				zap.S().Errorf("Failed to reconnect in PublishConfirmed: %v", err)
			}
		}
		err := r.publishWithConfirmOnce(exchange, routingKey, message, headers)
		if err == nil {
			return nil
		}
		lastErr = err
	}
	return fmt.Errorf("after %d retries, last error: %w", r.maxRetries, lastErr)
}

func (r *RabbitMQ) publishWithConfirmOnce(
	exchange, routingKey string,
	message []byte,
	headers map[string]interface{},
) error {
	r.confirmMu.Lock()
	defer r.confirmMu.Unlock()

	if r.IsClosed() {
		return fmt.Errorf("publish confirmed: mq is closed")
	}

	r.mu.Lock()
	ch := r.confirmCh
	acks := r.confirmAcks
	r.mu.Unlock()

	if ch == nil || acks == nil {
		return fmt.Errorf("publish confirmed: confirm channel not ready")
	}

	err := ch.Publish(
		exchange,
		routingKey,
		false,
		false,
		amqp.Publishing{
			DeliveryMode: amqp.Persistent,
			ContentType:  "application/x-protobuf",
			Body:         message,
			Headers:      headers,
		})
	if err != nil {
		return fmt.Errorf("failed to publish message: %w", err)
	}

	select {
	case conf, ok := <-acks:
		if !ok {
			return fmt.Errorf("confirm channel closed while waiting for ack")
		}
		if !conf.Ack {
			return fmt.Errorf("rabbitmq broker nack for publish (delivery_tag=%d)", conf.DeliveryTag)
		}
		return nil
	case <-time.After(confirmPublishTimeout):
		return fmt.Errorf("publisher confirm timeout after %v", confirmPublishTimeout)
	}
}

// publishMessage 发布消息到 RabbitMQ
func (r *RabbitMQ) publishMessage(exchange, routingKey string, message []byte, headers map[string]interface{}) error {
	if r.IsClosed() {
		return fmt.Errorf("consume failed: mq is closed")
	}

	err := r.channel.Publish(
		exchange,   // exchange
		routingKey, // routing key
		false,      // mandatory
		false,      // immediate
		amqp.Publishing{
			DeliveryMode: amqp.Persistent,
			ContentType:  "application/x-protobuf",
			Body:         message,
			Headers:      headers,
		})
	if err != nil {
		return fmt.Errorf("failed to publish message: %w", err)
	}

	return nil
}

// ConsumeTopic 声明队列、绑定到Topic Exchange并开始消费
func (r *RabbitMQ) ConsumeTopic(
	queueName, routingKey string,
	handler mq.MessageHandler,
	options ...*mq.ConsumptionOptions,
) error {
	var opts *mq.ConsumptionOptions
	if len(options) > 0 && options[0] != nil {
		opts = options[0]
	} else {
		opts = mq.DefaultConsumptionOptions()
	}
	return r.consumeTopicWithOptions(queueName, routingKey, handler, opts)
}

// consumeTopicWithOptions 使用自定义选项声明队列、绑定到Topic Exchange并开始消费（内部方法）
func (r *RabbitMQ) consumeTopicWithOptions(
	queueName, routingKey string,
	handler mq.MessageHandler,
	options *mq.ConsumptionOptions,
) error {
	if r.IsClosed() {
		return fmt.Errorf("consume topic failed: mq is closed")
	}

	// 1. 声明队列（如果不存在则创建）
	_, err := r.channel.QueueDeclare(
		queueName, // name
		true,      // durable
		false,     // delete when unused
		false,     // exclusive
		false,     // no-wait
		nil,       // arguments
	)
	if err != nil {
		return fmt.Errorf("failed to declare queue: %w", err)
	}

	// 2. 绑定队列到Topic Exchange
	err = r.channel.QueueBind(
		queueName,      // queue name
		routingKey,     // routing key
		r.exchangeName, // exchange
		false,          // no-wait
		nil,            // arguments
	)
	if err != nil {
		return fmt.Errorf("failed to bind queue: %w", err)
	}

	// 3. 开始消费消息
	return r.consumeWithOptionsInternal(queueName, routingKey, handler, options)
}

// BindQueue 将队列绑定到exchange
func (r *RabbitMQ) BindQueue(queueName, routingKey string) error {
	if r.IsClosed() {
		return fmt.Errorf("bind failed: mq is closed")
	}

	// 1. 先声明队列（如果不存在则创建）
	_, err := r.channel.QueueDeclare(
		queueName, // name
		true,      // durable
		false,     // delete when unused
		false,     // exclusive
		false,     // no-wait
		nil,       // arguments
	)
	if err != nil {
		return fmt.Errorf("failed to declare queue: %w", err)
	}

	// 2. 将队列绑定到Topic Exchange
	err = r.channel.QueueBind(
		queueName,      // queue name
		routingKey,     // routing key
		r.exchangeName, // exchange
		false,          // no-wait
		nil,            // arguments
	)
	if err != nil {
		return fmt.Errorf("failed to bind queue: %w", err)
	}

	return nil
}

// Consume 从 RabbitMQ 消费消息
func (r *RabbitMQ) Consume(queueName string, handler mq.MessageHandler, options ...*mq.ConsumptionOptions) error {
	var opts *mq.ConsumptionOptions
	if len(options) > 0 && options[0] != nil {
		opts = options[0]
	} else {
		opts = mq.DefaultConsumptionOptions()
	}
	return r.consumeWithOptions(queueName, handler, opts)
}

// ConsumeWithOptions 使用自定义选项从 RabbitMQ 消费消息
/*
	 使用范例:

// 1. 串行消费（默认模式）
serialOptions := &mq.ConsumptionOptions{
    Mode: mq.SerialMode,
}
err := mq.ConsumeWithOptions("queue", handler, serialOptions)

// 2. 并行消费（单进程模式）
parallelOptions := &mq.ConsumptionOptions{
    Mode:          mq.ParallelMode,
    Concurrency:   5,  // 5个并发worker
    PrefetchCount: 10, // 预取10条消息（自动优化为Concurrency*2）
    MaxRetries:    3,
    RetryDelay:    1000,
}
err := mq.ConsumeWithOptions("queue", handler, parallelOptions)

// 3. 高并发消费（适合CPU密集型任务）
highConcurrencyOptions := &mq.ConsumptionOptions{
    Mode:          mq.ParallelMode,
    Concurrency:   20,
    PrefetchCount: 50,
    MaxRetries:    5,
    RetryDelay:    500,
}
err := mq.ConsumeWithOptions("queue", handler, highConcurrencyOptions)

// 4. 多进程消费（多个进程同时消费同一队列）
multiProcessOptions := &mq.ConsumptionOptions{
    Mode:             mq.ParallelMode,
    Concurrency:      5,
    MultiProcessMode: true, // 启用多进程模式
    // PrefetchCount会自动优化为Concurrency（5），确保消息在进程间均匀分发
    MaxRetries:       3,
    RetryDelay:       1000,
}
err := mq.ConsumeWithOptions("queue", handler, multiProcessOptions)
*/

// consumeWithOptions 使用自定义选项从 RabbitMQ 消费消息（支持headers）
func (r *RabbitMQ) consumeWithOptions(
	queueName string,
	handler mq.MessageHandler,
	options *mq.ConsumptionOptions,
) error {
	return r.consumeWithOptionsInternal(queueName, "", handler, options)
}

// consumeWithOptionsInternal 使用自定义选项从 RabbitMQ 消费消息（内部方法，支持routingKey）
func (r *RabbitMQ) consumeWithOptionsInternal(
	queueName string,
	routingKey string, // 用于区分topic consumer和普通consumer
	handler mq.MessageHandler,
	options *mq.ConsumptionOptions,
) error {
	if r.IsClosed() {
		return fmt.Errorf("consume failed: mq is closed")
	}

	// 使用默认选项
	if options == nil {
		options = mq.DefaultConsumptionOptions()
	}

	// 优化预取数量设置
	options.OptimizePrefetchCount()

	// 声明队列（如果不存在则创建）
	_, err := r.channel.QueueDeclare(
		queueName, // name
		true,      // durable
		false,     // delete when unused
		false,     // exclusive
		false,     // no-wait
		nil,       // arguments
	)
	if err != nil {
		return fmt.Errorf("failed to declare queue: %w", err)
	}

	// 检查channel是否仍然有效，避免在重连后使用旧channel设置QoS
	r.mu.Lock()
	channel := r.channel
	r.mu.Unlock()

	// 在设置QoS前再次检查连接状态
	if channel == nil || r.IsClosed() || options.PrefetchCount <= 0 {
		// Skip QoS setup if any condition is not met
		goto skipQosSetup
	}

	// 设置预取数量
	err = channel.Qos(options.PrefetchCount, 0, false)
	if err != nil {
		// 如果设置QoS失败，记录日志并尝试重新获取channel
		zap.S().Warnf("Failed to set QoS, trying to refresh channel: %v", err)

		// 再次检查连接状态并获取最新的channel
		r.mu.Lock()
		channel = r.channel
		isClosed := r.isClosed
		r.mu.Unlock()

		// 如果连接未关闭且channel有效，再次尝试设置QoS
		if isClosed || channel == nil {
			return fmt.Errorf("connection closed or channel invalid when setting QoS: %w", err)
		}

		err = channel.Qos(options.PrefetchCount, 0, false)
		if err != nil {
			return fmt.Errorf("failed to set QoS after refresh: %w", err)
		}
	}

skipQosSetup:

	uuidTag, err := types.NewRandomUUID()
	if err != nil {
		return fmt.Errorf("failed to generate consumer tag: %w", err)
	}
	// 生成唯一的消费者标签
	consumerTag := fmt.Sprintf("consumer_%s_%s", queueName, uuidTag)

	// 消费消息
	messages, err := r.channel.Consume(
		queueName,   // queue
		consumerTag, // consumer
		false,       // auto-ack
		false,       // exclusive
		false,       // no-local
		false,       // no-wait
		nil,         // args
	)
	if err != nil {
		return fmt.Errorf("failed to register consumer: %w", err)
	}

	// 创建用于控制消费者取消的通道
	stopChan := make(chan struct{})
	r.mu.Lock()
	r.consumers[consumerTag] = stopChan
	// 保存消费者信息，用于重连后恢复
	r.consumerInfos[consumerTag] = &consumerInfo{
		queueName:  queueName,
		routingKey: routingKey,
		handler:    handler,
		options:    options,
	}
	r.mu.Unlock()

	// 根据消费模式选择处理方式
	if options.Mode == mq.SerialMode {
		r.startSerialConsumer(messages, handler, consumerTag, stopChan, options)
	} else {
		r.startParallelConsumer(messages, handler, consumerTag, stopChan, options)
	}

	return nil
}

// startSerialConsumer 启动串行消费者
func (r *RabbitMQ) startSerialConsumer(
	messages <-chan amqp.Delivery,
	handler mq.MessageHandler,
	consumerTag string,
	stopChan chan struct{},
	options *mq.ConsumptionOptions,
) {
	zap.S().Infof("startSerialConsumer: %s, %v", consumerTag, options)
	go func() {
		for {
			select {
			case msg, ok := <-messages:
				if !ok {
					// 消息通道已关闭
					return
				}
				r.processMessage(&msg, handler, options)

			case <-stopChan:
				// 收到停止信号，退出消费者循环
				zap.S().Infof("Serial consumer %s stopped", consumerTag)
				return
			}
		}
	}()
}

// startParallelConsumer 启动并行消费者
func (r *RabbitMQ) startParallelConsumer(
	messages <-chan amqp.Delivery,
	handler mq.MessageHandler,
	consumerTag string,
	stopChan chan struct{},
	options *mq.ConsumptionOptions,
) {
	// 创建工作池
	workers := options.Concurrency
	if workers <= 0 {
		workers = 1
	}

	zap.S().Infof("startParallelConsumer: %s, %v", consumerTag, options)
	// 启动多个worker goroutine
	for i := 0; i < workers; i++ {
		go func(workerID int) {
			for {
				select {
				case msg, ok := <-messages:
					if !ok {
						// 消息通道已关闭
						return
					}
					r.processMessage(&msg, handler, options)

				case <-stopChan:
					// 收到停止信号，退出worker
					zap.S().Infof("Parallel consumer worker %d-%s stopped", workerID, consumerTag)
					return
				}
			}
		}(i)
	}
}

// processMessage 处理单条消息（支持headers）
func (r *RabbitMQ) processMessage(msg *amqp.Delivery, handler mq.MessageHandler, options *mq.ConsumptionOptions) {
	// 在处理消息前检查连接状态
	if err := r.checkConnectionHealth(); err != nil {
		zap.S().Errorf("RabbitMQ connection is not healthy before processing message: %v", err)
		// 尝试快速重连
		if err := r.Reconnect(); err != nil {
			zap.S().Errorf("Failed to reconnect in ConsumeWithOptions: %v", err)
		}
	}

	// 获取重试次数
	var retryCount int
	if msg.Headers != nil {
		if rc, ok := msg.Headers["x-retry-count"].(int32); ok {
			retryCount = int(rc)
		}
	}

	// 转换headers格式
	headers := make(map[string]interface{})
	if msg.Headers != nil {
		for k, v := range msg.Headers {
			headers[k] = v
		}
	}

	// 处理消息
	err := handler(msg.Body, headers)
	if err == nil {
		// 处理成功，发送 ACK
		if ackErr := msg.Ack(false); ackErr != nil {
			zap.S().Errorf("Failed to acknowledge message: %v", ackErr)
		}
		return
	}

	// 处理失败
	maxRetries := options.MaxRetries
	if maxRetries <= 0 {
		maxRetries = r.maxRetries
	}

	if retryCount < maxRetries {
		// 重试逻辑
		r.handleMessageRetryWithDelay(msg, retryCount, options.RetryDelay)
	} else {
		// 超过最大重试次数，记录日志并发送 NACK 不重新入队
		zap.S().Errorf("Message failed after max retries: %v (message body: %s)", err, string(msg.Body))
		if nackErr := msg.Nack(false, false); nackErr != nil {
			zap.S().Errorf("Failed to nack message: %v", nackErr)
		}
	}
}

// handleMessageRetryWithDelay 处理消息重试逻辑（带延迟）
func (r *RabbitMQ) handleMessageRetryWithDelay(msg *amqp.Delivery, retryCount int, delayMs int) {
	if msg.Headers == nil {
		msg.Headers = amqp.Table{}
	}
	msg.Headers["x-retry-count"] = retryCount + 1

	// 如果需要延迟，启动goroutine处理
	if delayMs > 0 {
		go func() {
			time.Sleep(time.Duration(delayMs) * time.Millisecond)
			r.republishMessage(msg)
		}()
	} else {
		r.republishMessage(msg)
	}
}

// republishMessage 重新发布消息
func (r *RabbitMQ) republishMessage(msg *amqp.Delivery) {
	err := r.channel.Publish(
		r.exchangeName, // 使用Topic Exchange
		msg.RoutingKey, // 保持原始Routing Key
		false,
		false,
		amqp.Publishing{
			DeliveryMode: amqp.Persistent,
			ContentType:  "application/x-protobuf",
			Body:         msg.Body,
			Headers:      msg.Headers,
		})
	if err != nil {
		zap.S().Errorf("Failed to republish message for retry: %v", err)
		// 失败时不能确认原始消息
		return
	}

	// 只有重新发布成功才进行确认原始消息
	if ackErr := msg.Ack(false); ackErr != nil {
		zap.S().Errorf("Failed to acknowledge original message: %v", ackErr)
	}
}

// Cancel 取消指定的消费者
/*
	使用范例
// 节点 A 启动时订阅
consumerTag, err := mq.Consume("my-queue", messageHandler)
if err != nil {
    log.Fatal("Failed to start consuming:", err)
}

// 当节点 A 需要停止消费时（例如切换为从节点）
err = mq.Cancel(consumerTag)
if err != nil {
    zap.S().Info("Failed to cancel consumer: %v", err)
}

// 节点 B 可以在需要时开始消费
consumerTagB, err := mq.Consume("my-queue", messageHandler)
if err != nil {
    log.Fatal("Failed to start consuming:", err)
}
*/
func (r *RabbitMQ) Cancel(consumerTag string) error {
	if r.IsClosed() {
		return fmt.Errorf("cancel failed: mq is closed")
	}

	r.mu.Lock()
	stopChan, exists := r.consumers[consumerTag]
	if exists {
		delete(r.consumers, consumerTag)
		close(stopChan)
	}

	// 同时删除消费者信息
	if _, infoExists := r.consumerInfos[consumerTag]; infoExists {
		delete(r.consumerInfos, consumerTag)
	}
	r.mu.Unlock()

	if !exists {
		return fmt.Errorf("consumer %s not found", consumerTag)
	}

	err := r.channel.Cancel(consumerTag, false)
	if err != nil {
		return fmt.Errorf("failed to cancel consumer: %w", err)
	}

	return nil
}
