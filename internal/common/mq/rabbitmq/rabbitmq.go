// Package rabbitmq provides a RabbitMQ implementation of the PlatformMQ interface.
package rabbitmq

import (
	"fmt"
	"sync"
	"time"

	internalConfig "gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/common/mq"
	"gitlab.bjuci.io/platform-be/internal/common/types"

	amqp "github.com/rabbitmq/amqp091-go"
	"go.uber.org/zap"
)

// RabbitMQ 实现了PlatformMQ接口
type RabbitMQ struct {
	conn       *amqp.Connection
	channel    *amqp.Channel
	uri        string
	isClosed   bool
	mu         sync.Mutex // 添加互斥锁保证并发安全
	maxRetries int
	// 存储消费者标签和对应的消息通道，用于取消订阅
	consumers map[string]chan struct{}
	// Topic Exchange名称
	exchangeName string
}

// InitRabbitMQ 中添加心跳和超时配置
func InitRabbitMQ(config *internalConfig.RabbitMQ) (*RabbitMQ, error) {
	conn, err := amqp.DialConfig(config.Uri, amqp.Config{
		Heartbeat: 10 * time.Second, // 心跳间隔
		Locale:    "en_US",
		Dial:      amqp.DefaultDial(30 * time.Second), // 连接超时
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
		conn:         conn,
		channel:      channel,
		uri:          config.Uri,
		isClosed:     false,
		maxRetries:   config.RetryTimes,
		consumers:    make(map[string]chan struct{}),
		exchangeName: mq.DefaultTopicExchangeName,
	}

	// 声明Topic Exchange
	err = rmq.channel.ExchangeDeclare(
		rmq.exchangeName, // name
		"topic",          // type
		true,             // durable
		false,            // auto-deleted
		false,            // internal
		false,            // no-wait
		nil,              // arguments
	)
	if err != nil {
		closeErr := conn.Close()
		if closeErr != nil {
			return nil, fmt.Errorf("failed to close RabbitMQ connection: %w", closeErr)
		}
		return nil, fmt.Errorf("failed to declare topic exchange: %w", err)
	}

	// 监听连接关闭事件
	go monitorConnection(conn, config.Uri)
	return rmq, nil
}

// monitorConnection
func monitorConnection(conn *amqp.Connection, uri string) {
	closeChan := make(chan *amqp.Error)
	conn.NotifyClose(closeChan)

	err := <-closeChan
	zap.S().Infof("RabbitMQ connection closed: %v", err)
	// 触发自动重连逻辑
	for {
		newConn, err := amqp.DialConfig(uri, amqp.Config{
			Heartbeat: 10 * time.Second, // 心跳间隔
			Locale:    "en_US",
			Dial:      amqp.DefaultDial(30 * time.Second), // 连接超时
		})
		if err == nil {
			zap.S().Infof("RabbitMQ connection reestablished")
			conn = newConn
			go monitorConnection(newConn, uri) // 重新开始监听新连接
			break
		}
		zap.S().Infof("Failed to reconnect: %v, retrying in 5 seconds...", err)
		time.Sleep(5 * time.Second)
	}
}

// Reconnect 重连逻辑
func (r *RabbitMQ) Reconnect() error {
	r.mu.Lock()
	defer r.mu.Unlock()

	// 如果连接存在且未关闭，先关闭旧连接
	if r.conn != nil && !r.isClosed {
		if err := r.conn.Close(); err != nil {
			zap.S().Infof("Failed to close existing connection during reconnect: %v", err)
		}
	}

	// 建立新连接
	conn, err := amqp.DialConfig(r.uri, amqp.Config{
		Heartbeat: 10 * time.Second, // 心跳间隔
		Locale:    "en_US",
		Dial:      amqp.DefaultDial(30 * time.Second), // 连接超时
	})
	if err != nil {
		return fmt.Errorf("failed to connect to RabbitMQ: %w", err)
	}

	// 创建新channel
	channel, err := conn.Channel()
	if err != nil {
		closeErr := conn.Close()
		if closeErr != nil {
			return fmt.Errorf("failed to close RabbitMQ connection: %w", closeErr)
		}
		return fmt.Errorf("failed to create channel after successful reconnect: %w", err)
	}

	// 更新连接状态
	r.conn = conn
	r.channel = channel
	r.isClosed = false

	// 启动新连接监控
	go monitorConnection(r.conn, r.uri)

	return nil
}

// Close 关闭 RabbitMQ
func (r *RabbitMQ) Close() error {
	if r.channel != nil {
		if err := r.channel.Close(); err != nil {
			return fmt.Errorf("failed to close channel: %w", err)
		}
	}
	if r.conn != nil {
		if err := r.conn.Close(); err != nil {
			return fmt.Errorf("failed to close connection: %w", err)
		}
	}
	r.isClosed = true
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
func (r *RabbitMQ) Publish(exchange, routingKey string, message []byte) error {
	var lastErr error
	for i := 0; i < r.maxRetries; i++ {
		if i > 0 {
			time.Sleep(time.Duration(i*i) * time.Second) // 指数退避
		}

		// 检查连接状态
		if r.IsClosed() {
			if err := r.Reconnect(); err != nil {
				lastErr = err
				continue
			}
		}

		err := r.PublishMessage(exchange, routingKey, message)
		if err == nil {
			return nil
		}
		lastErr = err
	}
	return fmt.Errorf("after %d retries, last error: %w", r.maxRetries, lastErr)
}

// PublishMessage 发布消息到 RabbitMQ
func (r *RabbitMQ) PublishMessage(exchange, routingKey string, message []byte) error {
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
		})
	if err != nil {
		return fmt.Errorf("failed to publish message: %w", err)
	}

	return nil
}

// ConsumeTopic 声明队列、绑定到Topic Exchange并开始消费
func (r *RabbitMQ) ConsumeTopic(queueName, routingKey string, handler func([]byte) error) error {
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
	return r.Consume(queueName, handler)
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

// 4. 定义消息处理函数
messageHandler := func(message []byte) error {
    fmt.Printf("Processing message: %s\n", string(message))

    // 模拟处理时间
    time.Sleep(1 * time.Second)

    // 模拟处理可能的错误
    if string(message) == "error" {
        return fmt.Errorf("simulated processing error")
    }

    fmt.Println("Message processed successfully")
    return nil
}

// 5. 开始消费消息
// 方式1：使用 ConsumeTopic 方法（推荐）- 自动处理声明、绑定、消费
queueName := "test-queue"
routingKey := "training.*.request" // 使用通配符匹配多种消息类型

err := mq.ConsumeTopic(queueName, routingKey, messageHandler)
if err != nil {
    log.Fatal("Failed to start topic consuming:", err)
}
fmt.Printf("Started consuming messages from queue: %s with routing key: %s\n", queueName, routingKey)

// 方式2：手动步骤（如果需要更细粒度的控制）
// err := mq.BindQueue(queueName, routingKey)  // 会自动声明队列并绑定
// if err != nil {
//     log.Fatal("Failed to bind queue:", err)
// }
// err = mq.Consume(queueName, messageHandler)
// if err != nil {
//     log.Fatal("Failed to start consuming:", err)
// }
*/
func (r *RabbitMQ) Consume(queueName string, handler func([]byte) error) error {
	if r.IsClosed() {
		return fmt.Errorf("consume failed: mq is closed")
	}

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
	r.mu.Unlock()

	// 启动 goroutine 处理消息
	go func() {
		for {
			select {
			case msg, ok := <-messages:
				if !ok {
					// 消息通道已关闭
					return
				}

				// 获取重试次数
				var retryCount int
				if msg.Headers != nil {
					if rc, ok := msg.Headers["x-retry-count"].(int32); ok {
						retryCount = int(rc)
					}
				}

				// 处理消息
				err := handler(msg.Body)
				if err == nil {
					// 处理成功，发送 ACK
					if ackErr := msg.Ack(false); ackErr != nil {
						zap.S().Errorf("Failed to acknowledge message: %v", ackErr)
					}
					continue
				}

				// 处理失败
				if retryCount < r.maxRetries {
					// 重试逻辑
					r.handleMessageRetry(&msg, retryCount)
				} else {
					// 超过最大重试次数，记录日志并发送 NACK 不重新入队
					zap.S().Errorf("Message failed after max retries: %v (message body: %s)", err, string(msg.Body))
					if nackErr := msg.Nack(false, false); nackErr != nil {
						zap.S().Errorf("Failed to nack message: %v", nackErr)
					}
				}

			case <-stopChan:
				// 收到停止信号，退出消费者循环
				zap.S().Infof("Consumer %s stopped", consumerTag)
				return
			}
		}
	}()

	return nil
}

// handleMessageRetry 处理消息重试逻辑
func (r *RabbitMQ) handleMessageRetry(msg *amqp.Delivery, retryCount int) {
	msg.Headers["x-retry-count"] = retryCount + 1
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
		// 确认原始消息
		if ackErr := msg.Ack(false); ackErr != nil {
			zap.S().Errorf("Failed to acknowledge original message: %v", ackErr)
		}
		return
	}

	// 确认原始消息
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
