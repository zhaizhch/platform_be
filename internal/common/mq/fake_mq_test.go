package mq

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestFakeMQInit 测试FakeMQ初始化
func TestFakeMQInit(t *testing.T) {
	// 测试默认初始化
	fmq := NewFakeMQ()
	assert.NotNil(t, fmq)
	assert.False(t, fmq.IsClosed())
	assert.Equal(t, DefaultTopicExchangeName, fmq.exchangeName)
	assert.Equal(t, 3, fmq.maxRetries)

	// 测试带配置的初始化
	config := &struct {
		URI        string
		RetryTimes int
	}{
		URI:        "fake://localhost",
		RetryTimes: 5,
	}

	fmq2, err := InitFakeMQ(config)
	require.NoError(t, err)
	assert.NotNil(t, fmq2)
	assert.Equal(t, 5, fmq2.maxRetries)
}

// TestFakeMQPublish 测试FakeMQ发布消息
func TestFakeMQPublish(t *testing.T) {
	fmq := NewFakeMQ()
	defer fmq.Close()

	// 测试正常发布
	err := fmq.Publish("platform.topic", "test.key", []byte("test message"), nil)
	require.NoError(t, err)

	// 测试关闭后发布
	fmq.Close()
	err = fmq.Publish("platform.topic", "test.key", []byte("test message"), nil)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "mq is closed")
}

// TestFakeMQConsumeTopic 测试FakeMQ主题消费
func TestFakeMQConsumeTopic(t *testing.T) {
	fmq := NewFakeMQ()
	defer fmq.Close()

	queueName := "test-queue"
	routingKey := "test.*.key"

	var processedMessages []string
	var mu sync.Mutex

	handler := func(msg []byte, headers map[string]interface{}) error {
		_, _ = msg, headers
		mu.Lock()
		processedMessages = append(processedMessages, string(msg))
		mu.Unlock()
		return nil
	}

	// 启动消费者
	err := fmq.ConsumeTopic(queueName, routingKey, handler)
	require.NoError(t, err)

	// 验证Exchange绑定
	bindings := fmq.GetExchangeBindings(DefaultTopicExchangeName)
	assert.Contains(t, bindings, routingKey)
	assert.Contains(t, bindings[routingKey], queueName)

	// 发送消息
	testMessages := []string{"msg1", "msg2", "msg3"}
	for _, msg := range testMessages {
		err := fmq.Publish(DefaultTopicExchangeName, "test.status.key", []byte(msg), nil)
		require.NoError(t, err)
	}

	// 等待消息处理
	time.Sleep(100 * time.Millisecond)

	// 验证消息处理
	mu.Lock()
	assert.Len(t, processedMessages, 3)
	mu.Unlock()

	// 验证消费者数量
	assert.Equal(t, 1, fmq.GetConsumerCount())
}

// TestFakeMQConsume 测试FakeMQ消费
func TestFakeMQConsume(t *testing.T) {
	fmq := NewFakeMQ()
	defer fmq.Close()

	queueName := "test-queue"

	var processedMessages []string
	var mu sync.Mutex

	handler := func(msg []byte, headers map[string]interface{}) error {
		_, _ = msg, headers
		mu.Lock()
		processedMessages = append(processedMessages, string(msg))
		mu.Unlock()
		return nil
	}

	// 启动消费者
	err := fmq.Consume(queueName, handler)
	require.NoError(t, err)

	// 发送消息
	err = fmq.Publish(DefaultTopicExchangeName, "any.key", []byte("test message"), nil)
	require.NoError(t, err)

	// 等待消息处理
	time.Sleep(100 * time.Millisecond)

	// 验证消息处理
	mu.Lock()
	assert.Len(t, processedMessages, 1)
	assert.Equal(t, "test message", processedMessages[0])
	mu.Unlock()
}

// TestFakeMQBindQueue 测试FakeMQ绑定队列
func TestFakeMQBindQueue(t *testing.T) {
	fmq := NewFakeMQ()
	defer fmq.Close()

	queueName := "test-queue"
	routingKey := "test.*.key"

	// 绑定队列
	err := fmq.BindQueue(queueName, routingKey)
	require.NoError(t, err)

	// 验证绑定
	bindings := fmq.GetExchangeBindings(DefaultTopicExchangeName)
	assert.Contains(t, bindings, routingKey)
	assert.Contains(t, bindings[routingKey], queueName)

	// 测试关闭后绑定
	fmq.Close()
	err = fmq.BindQueue("another-queue", "another.key")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "mq is closed")
}

// TestFakeMQClose 测试FakeMQ关闭
func TestFakeMQClose(t *testing.T) {
	fmq := NewFakeMQ()

	// 初始状态
	assert.False(t, fmq.IsClosed())

	// 关闭
	err := fmq.Close()
	require.NoError(t, err)
	assert.True(t, fmq.IsClosed())

	// 重复关闭
	err = fmq.Close()
	require.NoError(t, err)
	assert.True(t, fmq.IsClosed())
}

// TestFakeMQReconnect 测试FakeMQ重连
func TestFakeMQReconnect(t *testing.T) {
	fmq := NewFakeMQ()

	// 关闭
	err := fmq.Close()
	require.NoError(t, err)
	assert.True(t, fmq.IsClosed())

	// 重连
	err = fmq.Reconnect()
	require.NoError(t, err)
	assert.False(t, fmq.IsClosed())
}

// TestFakeMQCancel 测试FakeMQ取消消费者
func TestFakeMQCancel(t *testing.T) {
	fmq := NewFakeMQ()
	defer fmq.Close()

	queueName := "test-queue"
	routingKey := "test.*.key"

	handler := func(_ []byte, _ map[string]interface{}) error {
		return nil
	}

	// 启动消费者
	err := fmq.ConsumeTopic(queueName, routingKey, handler)
	require.NoError(t, err)

	// 验证消费者存在
	assert.Equal(t, 1, fmq.GetConsumerCount())

	// 取消消费者
	// 由于consumerTag是动态生成的，我们测试取消不存在的消费者
	err = fmq.Cancel("non-existent-consumer")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "not found")
}

// TestFakeMQRoutingKeyMatching 测试FakeMQ路由键匹配
func TestFakeMQRoutingKeyMatching(t *testing.T) {
	fmq := NewFakeMQ()
	defer fmq.Close()

	tests := []struct {
		routingKey string
		pattern    string
		expected   bool
	}{
		{"order.status.update", "order.*.update", true},
		{"order.status.update", "order.status.update", true},
		{"order.status.update", "*", true},
		{"order.status.update", "#", true},
		{"order.status.update", "payment.*.process", false},
		{"", "", true},
	}

	for _, tt := range tests {
		t.Run(fmt.Sprintf("%s_%s", tt.routingKey, tt.pattern), func(t *testing.T) {
			result := fmq.matchesRoutingKey(tt.routingKey, tt.pattern)
			assert.Equal(t, tt.expected, result)
		})
	}
}

// TestFakeMQMessageRetry 测试FakeMQ消息重试
func TestFakeMQMessageRetry(t *testing.T) {
	fmq := NewFakeMQ()
	defer fmq.Close()

	queueName := "test-queue"
	routingKey := "test.*.key"

	var processedCount int
	var mu sync.Mutex

	handler := func(msg []byte, headers map[string]interface{}) error {
		mu.Lock()
		processedCount++
		mu.Unlock()

		_, _ = msg, headers
		// 模拟处理失败
		return fmt.Errorf("processing failed")
	}

	// 配置重试选项
	options := &ConsumptionOptions{
		Mode:       SerialMode,
		MaxRetries: 2,
		RetryDelay: 10, // 10ms延迟
	}

	// 启动消费者
	err := fmq.ConsumeTopic(queueName, routingKey, handler, options)
	require.NoError(t, err)

	// 发送消息
	err = fmq.Publish(DefaultTopicExchangeName, "test.status.key", []byte("test message"), nil)
	require.NoError(t, err)

	// 等待重试处理
	time.Sleep(200 * time.Millisecond)

	// 验证重试次数（原始处理 + 2次重试 = 3次）
	mu.Lock()
	assert.Equal(t, 3, processedCount)
	mu.Unlock()
}

// TestFakeMQParallelConsumption 测试FakeMQ并行消费
func TestFakeMQParallelConsumption(t *testing.T) {
	fmq := NewFakeMQ()
	defer fmq.Close()

	queueName := "test-queue"
	routingKey := "test.*.key"

	var processedMessages []string
	var mu sync.Mutex

	handler := func(msg []byte, headers map[string]interface{}) error {
		_, _ = msg, headers
		mu.Lock()
		processedMessages = append(processedMessages, string(msg))
		mu.Unlock()

		// 模拟处理时间
		time.Sleep(10 * time.Millisecond)
		return nil
	}

	// 配置并行选项
	options := &ConsumptionOptions{
		Mode:          ParallelMode,
		Concurrency:   3,
		PrefetchCount: 10,
		MaxRetries:    1,
		RetryDelay:    100,
	}

	// 启动消费者
	err := fmq.ConsumeTopic(queueName, routingKey, handler, options)
	require.NoError(t, err)

	// 发送多条消息
	for i := 0; i < 10; i++ {
		msg := fmt.Sprintf("message_%d", i)
		err := fmq.Publish(DefaultTopicExchangeName, "test.status.key", []byte(msg), nil)
		require.NoError(t, err)
	}

	// 等待消息处理
	time.Sleep(200 * time.Millisecond)

	// 验证消息处理
	mu.Lock()
	assert.Len(t, processedMessages, 10)
	mu.Unlock()
}

// TestFakeMQHelperMethods 测试FakeMQ辅助方法
func TestFakeMQHelperMethods(t *testing.T) {
	fmq := NewFakeMQ()
	defer fmq.Close()

	queueName := "test-queue"
	routingKey := "test.*.key"

	// 绑定队列
	err := fmq.BindQueue(queueName, routingKey)
	require.NoError(t, err)

	// 发送消息
	err = fmq.Publish(DefaultTopicExchangeName, "test.status.key", []byte("test message"), nil)
	require.NoError(t, err)

	// 测试GetQueueMessages
	messages := fmq.GetQueueMessages(queueName)
	assert.Len(t, messages, 1)
	assert.Equal(t, "test message", string(messages[0].Body))

	// 测试ClearMessages
	fmq.ClearMessages()
	messages = fmq.GetQueueMessages(queueName)
	assert.Len(t, messages, 0)

	// 测试GetExchangeBindings
	bindings := fmq.GetExchangeBindings(DefaultTopicExchangeName)
	assert.Contains(t, bindings, routingKey)
	assert.Contains(t, bindings[routingKey], queueName)
}

// BenchmarkFakeMQPublish 发布消息性能测试
func BenchmarkFakeMQPublish(b *testing.B) {
	fmq := NewFakeMQ()
	defer fmq.Close()

	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		msg := fmt.Sprintf("message_%d", i)
		_ = fmq.Publish(DefaultTopicExchangeName, "test.key", []byte(msg), nil)
	}
}

// BenchmarkFakeMQConsume 消费消息性能测试
func BenchmarkFakeMQConsume(b *testing.B) {
	fmq := NewFakeMQ()
	defer fmq.Close()

	handler := func(msg []byte, headers map[string]interface{}) error {
		_, _ = msg, headers
		return nil
	}

	err := fmq.ConsumeTopic("bench-queue", "bench.*.test", handler)
	require.NoError(b, err)

	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		msg := fmt.Sprintf("message_%d", i)
		_ = fmq.Publish(DefaultTopicExchangeName, "bench.serial.test", []byte(msg), nil)
	}
}
