package mq

import (
	"fmt"
	"sync"
	"time"

	"go.uber.org/zap"
)

// FakeMQ 是一个用于集成测试的MQ实现，模拟RabbitMQ的行为
// 适用于不需要真实RabbitMQ服务器的集成测试场景
type FakeMQ struct {
	// 消息存储
	messages  map[string][]FakeMessage // queueName -> messages
	exchanges map[string]*FakeExchange // exchangeName -> exchange
	consumers map[string]*FakeConsumer // consumerTag -> consumer
	mu        sync.RWMutex
	isClosed  bool
	closeMu   sync.Mutex

	// 配置
	maxRetries   int
	exchangeName string
}

// FakeMessage 模拟消息
type FakeMessage struct {
	Exchange   string
	RoutingKey string
	Body       []byte
	Headers    map[string]interface{}
	Timestamp  time.Time
}

// FakeExchange 模拟Exchange
type FakeExchange struct {
	Name     string
	Type     string
	Bindings map[string][]string // routingKey -> queueNames
}

// FakeConsumer 模拟消费者
type FakeConsumer struct {
	QueueName   string
	RoutingKey  string
	Handler     MessageHandler
	Options     *ConsumptionOptions
	IsRunning   bool
	StopChan    chan struct{}
	MessageChan chan FakeMessage
}

// NewFakeMQ 创建一个新的FakeMQ实例
func NewFakeMQ() *FakeMQ {
	fmq := &FakeMQ{
		messages:     make(map[string][]FakeMessage),
		exchanges:    make(map[string]*FakeExchange),
		consumers:    make(map[string]*FakeConsumer),
		isClosed:     false,
		maxRetries:   3,
		exchangeName: DefaultTopicExchangeName,
	}

	// 创建默认的Topic Exchange
	fmq.exchanges[fmq.exchangeName] = &FakeExchange{
		Name:     fmq.exchangeName,
		Type:     "topic",
		Bindings: make(map[string][]string),
	}

	return fmq
}

// InitFakeMQ 初始化FakeMQ，模拟InitRabbitMQ的行为
func InitFakeMQ(config *struct {
	URI        string
	RetryTimes int
},
) (*FakeMQ, error) {
	fmq := NewFakeMQ()
	if config != nil {
		fmq.maxRetries = config.RetryTimes
	}

	// 创建默认的Topic Exchange
	fmq.exchanges[fmq.exchangeName] = &FakeExchange{
		Name:     fmq.exchangeName,
		Type:     "topic",
		Bindings: make(map[string][]string),
	}

	return fmq, nil
}

// Publish 发布消息
func (f *FakeMQ) Publish(exchange, routingKey string, message []byte, headers map[string]interface{}) error {
	f.closeMu.Lock()
	if f.isClosed {
		f.closeMu.Unlock()
		return fmt.Errorf("mq is closed")
	}
	f.closeMu.Unlock()

	f.mu.Lock()
	defer f.mu.Unlock()

	// 创建消息
	fakeMsg := FakeMessage{
		Exchange:   exchange,
		RoutingKey: routingKey,
		Body:       message,
		Headers:    headers,
		Timestamp:  time.Now(),
	}

	// 查找匹配的队列
	matchedQueues := f.findMatchingQueues(exchange, routingKey)
	zap.S().
		Debugf("FakeMQ: Found %d matching queues for exchange %s, routing key %s", len(matchedQueues), exchange, routingKey)

	// 将消息发送到匹配的队列
	for _, queueName := range matchedQueues {
		if f.messages[queueName] == nil {
			f.messages[queueName] = make([]FakeMessage, 0)
		}
		f.messages[queueName] = append(f.messages[queueName], fakeMsg)

		// 通知消费者
		f.notifyConsumers(queueName, &fakeMsg)
		zap.S().Debugf("FakeMQ: Sent message to queue %s", queueName)
	}

	zap.S().Debugf("FakeMQ: Published message to exchange %s with routing key %s", exchange, routingKey)
	return nil
}

// PublishConfirmed 与 Publish 行为一致（模拟 Broker 已 ack）
func (f *FakeMQ) PublishConfirmed(exchange, routingKey string, message []byte, headers map[string]interface{}) error {
	return f.Publish(exchange, routingKey, message, headers)
}

// ConsumeTopic 主题消费
func (f *FakeMQ) ConsumeTopic(
	queueName, routingKey string,
	handler MessageHandler,
	options ...*ConsumptionOptions,
) error {
	f.mu.Lock()
	if f.isClosed {
		f.mu.Unlock()
		return fmt.Errorf("mq is closed")
	}

	// 声明队列
	if f.messages[queueName] == nil {
		f.messages[queueName] = make([]FakeMessage, 0)
	}

	// 绑定队列到Exchange
	if f.exchanges[f.exchangeName] != nil {
		if f.exchanges[f.exchangeName].Bindings[routingKey] == nil {
			f.exchanges[f.exchangeName].Bindings[routingKey] = make([]string, 0)
		}
		// 检查是否已经绑定
		alreadyBound := false
		for _, boundQueue := range f.exchanges[f.exchangeName].Bindings[routingKey] {
			if boundQueue == queueName {
				alreadyBound = true
				break
			}
		}
		if !alreadyBound {
			f.exchanges[f.exchangeName].Bindings[routingKey] = append(
				f.exchanges[f.exchangeName].Bindings[routingKey], queueName)
		}
	}

	// 创建消费者
	var opts *ConsumptionOptions
	if len(options) > 0 && options[0] != nil {
		opts = options[0]
	} else {
		opts = DefaultConsumptionOptions()
	}

	consumerTag := fmt.Sprintf("fake-consumer-%s-%d", queueName, time.Now().UnixNano())
	consumer := &FakeConsumer{
		QueueName:   queueName,
		RoutingKey:  routingKey,
		Handler:     handler,
		Options:     opts,
		IsRunning:   true,
		StopChan:    make(chan struct{}),
		MessageChan: make(chan FakeMessage, 100),
	}

	f.consumers[consumerTag] = consumer
	f.mu.Unlock()

	// 启动消费者
	go f.runConsumer(consumer, consumerTag)

	zap.S().Infof("FakeMQ: Started consumer %s for queue %s with routing key %s", consumerTag, queueName, routingKey)
	return nil
}

// Consume 消费消息
func (f *FakeMQ) Consume(queueName string, handler MessageHandler, options ...*ConsumptionOptions) error {
	return f.ConsumeTopic(queueName, "*", handler, options...)
}

// BindQueue 绑定队列
func (f *FakeMQ) BindQueue(queueName, routingKey string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.isClosed {
		return fmt.Errorf("mq is closed")
	}

	// 声明队列
	if f.messages[queueName] == nil {
		f.messages[queueName] = make([]FakeMessage, 0)
	}

	// 绑定队列到Exchange
	if f.exchanges[f.exchangeName] != nil {
		if f.exchanges[f.exchangeName].Bindings[routingKey] == nil {
			f.exchanges[f.exchangeName].Bindings[routingKey] = make([]string, 0)
		}
		f.exchanges[f.exchangeName].Bindings[routingKey] = append(
			f.exchanges[f.exchangeName].Bindings[routingKey], queueName)
	}

	return nil
}

// Close 关闭MQ
func (f *FakeMQ) Close() error {
	f.closeMu.Lock()
	defer f.closeMu.Unlock()

	if f.isClosed {
		return nil
	}

	f.isClosed = true

	// 停止所有消费者
	f.mu.Lock()
	for _, consumer := range f.consumers {
		close(consumer.StopChan)
	}
	f.mu.Unlock()

	zap.S().Info("FakeMQ: Closed")
	return nil
}

// Reconnect 重连
func (f *FakeMQ) Reconnect() error {
	f.closeMu.Lock()
	defer f.closeMu.Unlock()

	f.isClosed = false
	zap.S().Info("FakeMQ: Reconnected")
	return nil
}

// IsClosed 检查是否已关闭
func (f *FakeMQ) IsClosed() bool {
	f.closeMu.Lock()
	defer f.closeMu.Unlock()
	return f.isClosed
}

// Cancel 取消消费者
func (f *FakeMQ) Cancel(consumerTag string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	consumer, exists := f.consumers[consumerTag]
	if !exists {
		return fmt.Errorf("consumer %s not found", consumerTag)
	}

	close(consumer.StopChan)
	delete(f.consumers, consumerTag)

	zap.S().Infof("FakeMQ: Cancelled consumer %s", consumerTag)
	return nil
}

// findMatchingQueues 查找匹配的队列
func (f *FakeMQ) findMatchingQueues(exchange, routingKey string) []string {
	var matchedQueues []string

	if exchange == f.exchangeName && f.exchanges[exchange] != nil {
		for pattern, queueNames := range f.exchanges[exchange].Bindings {
			if f.matchesRoutingKey(routingKey, pattern) {
				matchedQueues = append(matchedQueues, queueNames...)
			}
		}
	}

	return matchedQueues
}

// notifyConsumers 通知消费者
func (f *FakeMQ) notifyConsumers(queueName string, message *FakeMessage) {
	for _, consumer := range f.consumers {
		if consumer.QueueName == queueName {
			select {
			case consumer.MessageChan <- *message:
			default:
				// 如果消费者通道满了，跳过
			}
		}
	}
}

// runConsumer 运行消费者
func (f *FakeMQ) runConsumer(consumer *FakeConsumer, consumerTag string) {
	if consumer.Options.Mode == SerialMode {
		f.runSerialConsumer(consumer, consumerTag)
	} else {
		f.runParallelConsumer(consumer, consumerTag)
	}
}

// runSerialConsumer 运行串行消费者
func (f *FakeMQ) runSerialConsumer(consumer *FakeConsumer, consumerTag string) {
	for {
		select {
		case msg, ok := <-consumer.MessageChan:
			if !ok {
				return
			}
			f.processMessage(&msg, consumer.Handler, consumer.Options)

		case <-consumer.StopChan:
			zap.S().Infof("FakeMQ: Serial consumer %s stopped", consumerTag)
			return
		}
	}
}

// runParallelConsumer 运行并行消费者
func (f *FakeMQ) runParallelConsumer(consumer *FakeConsumer, consumerTag string) {
	workers := consumer.Options.Concurrency
	if workers <= 0 {
		workers = 1
	}

	for i := 0; i < workers; i++ {
		go func(workerID int) {
			for {
				select {
				case msg, ok := <-consumer.MessageChan:
					if !ok {
						return
					}
					f.processMessage(&msg, consumer.Handler, consumer.Options)

				case <-consumer.StopChan:
					zap.S().Infof("FakeMQ: Parallel consumer worker %d-%s stopped", workerID, consumerTag)
					return
				}
			}
		}(i)
	}
}

// processMessage 处理消息
func (f *FakeMQ) processMessage(msg *FakeMessage, handler MessageHandler, options *ConsumptionOptions) {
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
		zap.S().Debugf("FakeMQ: Message processed successfully: %s", string(msg.Body))
		return
	}

	// 处理失败，模拟重试逻辑
	zap.S().Errorf("FakeMQ: Message processing failed: %v", err)

	// 获取重试次数
	retryCount := 0
	if msg.Headers != nil {
		if rc, ok := msg.Headers["x-retry-count"].(int); ok {
			retryCount = rc
		}
	}

	maxRetries := options.MaxRetries
	if maxRetries <= 0 {
		maxRetries = f.maxRetries
	}

	if retryCount < maxRetries {
		// 重试逻辑
		go func() {
			time.Sleep(time.Duration(options.RetryDelay) * time.Millisecond)

			// 更新重试次数
			if msg.Headers == nil {
				msg.Headers = make(map[string]interface{})
			}
			msg.Headers["x-retry-count"] = retryCount + 1

			// 直接重新处理消息，而不是重新发布
			f.processMessage(msg, handler, options)
		}()
	} else {
		zap.S().Errorf("FakeMQ: Message failed after max retries: %v (message body: %s)", err, string(msg.Body))
	}
}

// matchesRoutingKey 匹配路由键
func (f *FakeMQ) matchesRoutingKey(routingKey, pattern string) bool {
	if pattern == "" {
		return true
	}

	// 简单的通配符匹配实现
	if pattern == "*" || pattern == "#" {
		return true
	}

	// 简单的模式匹配：order.*.update 匹配 order.status.update
	if len(pattern) > 2 && pattern[0] != '*' && pattern[len(pattern)-1] != '*' {
		parts := f.splitRoutingKey(pattern)
		keyParts := f.splitRoutingKey(routingKey)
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
func (f *FakeMQ) splitRoutingKey(key string) []string {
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

// GetQueueMessages 获取队列中的消息
func (f *FakeMQ) GetQueueMessages(queueName string) []FakeMessage {
	f.mu.RLock()
	defer f.mu.RUnlock()

	if messages, exists := f.messages[queueName]; exists {
		result := make([]FakeMessage, len(messages))
		copy(result, messages)
		return result
	}
	return nil
}

// GetConsumerCount 获取消费者数量
func (f *FakeMQ) GetConsumerCount() int {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return len(f.consumers)
}

// GetExchangeBindings 获取Exchange绑定
func (f *FakeMQ) GetExchangeBindings(exchangeName string) map[string][]string {
	f.mu.RLock()
	defer f.mu.RUnlock()

	if exchange, exists := f.exchanges[exchangeName]; exists {
		result := make(map[string][]string)
		for key, queues := range exchange.Bindings {
			result[key] = make([]string, len(queues))
			copy(result[key], queues)
		}
		return result
	}
	return make(map[string][]string)
}

// ClearMessages 清空所有消息
func (f *FakeMQ) ClearMessages() {
	f.mu.Lock()
	defer f.mu.Unlock()

	for queueName := range f.messages {
		f.messages[queueName] = make([]FakeMessage, 0)
	}
}

// 确保FakeMQ实现了PlatformMQ接口
var _ PlatformMQ = (*FakeMQ)(nil)
