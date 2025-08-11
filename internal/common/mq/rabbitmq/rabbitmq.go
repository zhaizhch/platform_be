package rabbitmq

import (
	"fmt"
	"log"
	"sync"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"

	amqp "github.com/rabbitmq/amqp091-go"
	internalConfig "gitlab.bjuci.io/platform-be/internal/common/config"
)

type RabbitMQ struct {
	conn       *amqp.Connection
	channel    *amqp.Channel
	uri        string
	isClosed   bool
	mu         sync.Mutex // 添加互斥锁保证并发安全
	maxRetries int
	// 存储消费者标签和对应的消息通道，用于取消订阅
	consumers map[string]chan struct{}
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
		conn:       conn,
		channel:    channel,
		uri:        config.Uri,
		isClosed:   false,
		maxRetries: config.RetryTimes,
		consumers:  make(map[string]chan struct{}),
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
	log.Printf("RabbitMQ connection closed: %v", err)
	// 触发自动重连逻辑
	for {
		newConn, err := amqp.DialConfig(uri, amqp.Config{
			Heartbeat: 10 * time.Second, // 心跳间隔
			Locale:    "en_US",
			Dial:      amqp.DefaultDial(30 * time.Second), // 连接超时
		})
		if err == nil {
			log.Println("RabbitMQ connection reestablished")
			conn = newConn
			go monitorConnection(newConn, uri) // 重新开始监听新连接
			break
		}
		log.Printf("Failed to reconnect: %v, retrying in 5 seconds...", err)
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
			log.Printf("Failed to close existing connection during reconnect: %v", err)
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

	// 启动新的连接监控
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
queueName := "test-queue"
consumerTag, err := mq.Consume(queueName, messageHandler)
if err != nil {
    log.Fatal("Failed to start consuming:", err)
}
fmt.Printf("Started consuming messages from queue: %s with consumer tag: %s\n", queueName, consumerTag)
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
	msgs, err := r.channel.Consume(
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
			case msg, ok := <-msgs:
				if !ok {
					// 消息通道已关闭
					return
				}
				var retryCount int
				if msg.Headers != nil {
					if rc, ok := msg.Headers["x-retry-count"].(int32); ok {
						retryCount = int(rc)
					}
				}

				err := handler(msg.Body)
				if err != nil {
					if retryCount < r.maxRetries {
						// 重试逻辑
						msg.Headers["x-retry-count"] = retryCount + 1
						err := r.channel.Publish(
							"",
							queueName,
							false,
							false,
							amqp.Publishing{
								DeliveryMode: amqp.Persistent,
								ContentType:  "application/x-protobuf",
								Body:         msg.Body,
								Headers:      msg.Headers,
							})
						if err != nil {
							log.Printf("Failed to republish message for retry: %v", err)
							goto AckMessage
						}
						// 确认原始消息
						if err := msg.Ack(false); err != nil {
							log.Printf("Failed to acknowledge original message: %v", err)
						}
						continue
					} else {
						// 超过最大重试次数，记录日志或发送到死信队列
						log.Printf("Message failed after max retries: %v (message body: %s)", err, string(msg.Body))
					}
				}

			AckMessage:
				if err != nil {
					// 处理失败
					if retryCount < r.maxRetries {
						// 还可以重试，确认原始消息并重新发布
						if err := msg.Ack(false); err != nil {
							log.Printf("Failed to acknowledge original message: %v", err)
						}
					} else {
						// 超过重试次数，发送 NACK 不重新入队
						log.Printf("Message failed after max retries: %v (message body: %s)", err, string(msg.Body))
						if err := msg.Nack(false, false); err != nil {
							log.Printf("Failed to nack message: %v", err)
						}
					}
				} else {
					// 处理成功，发送 ACK
					if err := msg.Ack(false); err != nil {
						log.Printf("Failed to acknowledge message: %v", err)
					}
				}

			case <-stopChan:
				// 收到停止信号，退出消费者循环
				log.Printf("Consumer %s stopped", consumerTag)
				return
			}
		}
	}()

	return nil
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
    log.Printf("Failed to cancel consumer: %v", err)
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
