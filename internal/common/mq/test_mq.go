package mq

import (
	"fmt"
	"sync"
	"time"

	"go.uber.org/zap"
)

// TestMQ 是一个轻量级的测试MQ实现，用于消费逻辑测试
type TestMQ struct {
	publishedMessages []TestMessage
	consumers         map[string]*TestConsumer
	mu                sync.RWMutex
	isClosed          bool
}

// TestConsumer 测试消费者结构
type TestConsumer struct {
	QueueName   string
	RoutingKey  string
	Handler     MessageHandler
	Options     *ConsumptionOptions
	IsRunning   bool
	StopChan    chan struct{}
	MessageChan chan []byte
}

// NewTestMQ 创建一个新的测试MQ实例
func NewTestMQ() *TestMQ {
	return &TestMQ{
		publishedMessages: make([]TestMessage, 0),
		consumers:         make(map[string]*TestConsumer),
		isClosed:          false,
	}
}

// Publish 发布消息
func (t *TestMQ) Publish(exchange, routingKey string, message []byte, headers map[string]interface{}) error {
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.isClosed {
		return fmt.Errorf("mq is closed")
	}

	t.publishedMessages = append(t.publishedMessages, TestMessage{
		Exchange:   exchange,
		RoutingKey: routingKey,
		Body:       message,
		Headers:    headers,
	})

	// 模拟消息路由到匹配的消费者
	for _, consumer := range t.consumers {
		if t.matchesRoutingKey(routingKey, consumer.RoutingKey) {
			select {
			case consumer.MessageChan <- message:
			default:
				// 如果消费者通道满了，跳过
			}
		}
	}

	return nil
}

// PublishConfirmed 测试中视为已获 Broker ack
func (t *TestMQ) PublishConfirmed(exchange, routingKey string, message []byte, headers map[string]interface{}) error {
	return t.Publish(exchange, routingKey, message, headers)
}

// Consume 消费消息
func (t *TestMQ) Consume(queueName string, handler MessageHandler, options ...*ConsumptionOptions) error {
	return t.ConsumeTopic(queueName, "", handler, options...)
}

// ConsumeTopic 主题消费
func (t *TestMQ) ConsumeTopic(
	queueName, routingKey string,
	handler MessageHandler,
	options ...*ConsumptionOptions,
) error {
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.isClosed {
		return fmt.Errorf("mq is closed")
	}

	var opts *ConsumptionOptions
	if len(options) > 0 && options[0] != nil {
		opts = options[0]
	} else {
		opts = DefaultConsumptionOptions()
	}

	consumer := &TestConsumer{
		QueueName:   queueName,
		RoutingKey:  routingKey,
		Handler:     handler,
		Options:     opts,
		IsRunning:   true,
		StopChan:    make(chan struct{}),
		MessageChan: make(chan []byte, 100),
	}

	consumerTag := fmt.Sprintf("consumer_%s_%d", queueName, time.Now().UnixNano())
	t.consumers[consumerTag] = consumer

	// 启动消费者
	go t.runConsumer(consumer, consumerTag)

	return nil
}

// BindQueue 绑定队列
func (t *TestMQ) BindQueue(_ string, _ string) error {
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.isClosed {
		return fmt.Errorf("mq is closed")
	}

	// Test实现中不需要实际绑定
	return nil
}

// Close 关闭MQ
func (t *TestMQ) Close() error {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.isClosed = true

	// 停止所有消费者
	for _, consumer := range t.consumers {
		close(consumer.StopChan)
	}

	return nil
}

// Reconnect 重连
func (t *TestMQ) Reconnect() error {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.isClosed = false
	return nil
}

// IsClosed 检查是否已关闭
func (t *TestMQ) IsClosed() bool {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.isClosed
}

// Cancel 取消消费者
func (t *TestMQ) Cancel(consumerTag string) error {
	t.mu.Lock()
	defer t.mu.Unlock()

	consumer, exists := t.consumers[consumerTag]
	if !exists {
		return fmt.Errorf("consumer %s not found", consumerTag)
	}

	close(consumer.StopChan)
	delete(t.consumers, consumerTag)

	return nil
}

// runConsumer 运行消费者
func (t *TestMQ) runConsumer(consumer *TestConsumer, consumerTag string) {
	if consumer.Options.Mode == SerialMode {
		t.runSerialConsumer(consumer, consumerTag)
	} else {
		t.runParallelConsumer(consumer, consumerTag)
	}
}

// runSerialConsumer 运行串行消费者
func (t *TestMQ) runSerialConsumer(consumer *TestConsumer, consumerTag string) {
	for {
		select {
		case msg := <-consumer.MessageChan:
			t.processMessage(msg, consumer.Handler, consumer.Options)
		case <-consumer.StopChan:
			zap.S().Infof("Serial consumer %s stopped", consumerTag)
			return
		}
	}
}

// runParallelConsumer 运行并行消费者
func (t *TestMQ) runParallelConsumer(consumer *TestConsumer, consumerTag string) {
	workers := consumer.Options.Concurrency
	if workers <= 0 {
		workers = 1
	}

	for i := 0; i < workers; i++ {
		go func(workerID int) {
			for {
				select {
				case msg := <-consumer.MessageChan:
					t.processMessage(msg, consumer.Handler, consumer.Options)
				case <-consumer.StopChan:
					zap.S().Infof("Parallel consumer worker %d-%s stopped", workerID, consumerTag)
					return
				}
			}
		}(i)
	}
}

// processMessage 处理消息
func (t *TestMQ) processMessage(msg []byte, handler MessageHandler, options *ConsumptionOptions) {
	_ = options
	// 模拟消息处理，headers 为 nil（TestMQ 主要用于测试）
	headers := make(map[string]interface{})
	err := handler(msg, headers)
	if err != nil {
		zap.S().Errorf("Message processing failed: %v", err)
	}
}

// matchesRoutingKey 匹配路由键
func (t *TestMQ) matchesRoutingKey(routingKey, pattern string) bool {
	if pattern == "" {
		return true
	}
	// 简单的通配符匹配实现
	if pattern == "*" || pattern == "#" {
		return true
	}
	// 简单的模式匹配：order.*.update 匹配 order.status.update
	if len(pattern) > 2 && pattern[0] != '*' && pattern[len(pattern)-1] != '*' {
		// 检查是否匹配通配符模式
		parts := splitRoutingKey(pattern)
		keyParts := splitRoutingKey(routingKey)
		if len(parts) == len(keyParts) {
			for i, part := range parts {
				if part != "*" && part != keyParts[i] {
					return false
				}
			}
			return true
		}
	}
	return routingKey == pattern
}

// splitRoutingKey 分割路由键
func splitRoutingKey(key string) []string {
	var parts []string
	current := ""
	for _, char := range key {
		if char == '.' {
			if current != "" {
				parts = append(parts, current)
				current = ""
			}
		} else {
			current += string(char)
		}
	}
	if current != "" {
		parts = append(parts, current)
	}
	return parts
}

// 测试辅助方法

// GetPublishedMessages 获取发布的消息
func (t *TestMQ) GetPublishedMessages() []TestMessage {
	t.mu.RLock()
	defer t.mu.RUnlock()

	result := make([]TestMessage, len(t.publishedMessages))
	copy(result, t.publishedMessages)
	return result
}

// GetConsumerCount 获取消费者数量
func (t *TestMQ) GetConsumerCount() int {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return len(t.consumers)
}

// GetCalls 获取调用记录（TestMQ不支持）
func (t *TestMQ) GetCalls(_ string) []interface{} {
	return []interface{}{}
}

// ResetCalls 重置调用记录（TestMQ不支持）
func (t *TestMQ) ResetCalls() {
	// TestMQ不支持调用记录
}

// 确保TestMQ实现了PlatformMQ接口
var _ PlatformMQ = (*TestMQ)(nil)
