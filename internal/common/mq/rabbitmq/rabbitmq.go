package rabbitmq

import (
	"fmt"
	"log"
	"sync"
	"time"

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

	// 消费消息
	msgs, err := r.channel.Consume(
		queueName, // queue
		"",        // consumer
		false,     // auto-ack
		false,     // exclusive
		false,     // no-local
		false,     // no-wait
		nil,       // args
	)
	if err != nil {
		return fmt.Errorf("failed to register consumer: %w", err)
	}

	// 启动 goroutine 处理消息
	go func() {
		for msg := range msgs {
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
			// 确认消息（无论是否处理成功）
			if err := msg.Ack(false); err != nil {
				log.Printf("Failed to acknowledge message: %v (message body: %s)", err, string(msg.Body))
				// 可考虑将消息重新入队或记录到死信队列
			}
		}
	}()

	return nil
}
