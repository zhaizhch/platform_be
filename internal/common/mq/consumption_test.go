package mq

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// TestSerialConsumption 测试串行消费
func TestSerialConsumption(t *testing.T) {
	mq := NewTestMQ()
	defer mq.Close()

	queueName := "serial-queue"
	routingKey := "order.*.update"

	var processedMessages []string
	var mu sync.Mutex

	handler := func(msg []byte, headers map[string]interface{}) error {
		mu.Lock()
		processedMessages = append(processedMessages, string(msg))
		mu.Unlock()

		// 模拟处理时间
		time.Sleep(10 * time.Millisecond)
		_ = headers
		if string(msg) == "error" {
			return fmt.Errorf("processing failed")
		}

		return nil
	}

	// 启动串行消费者
	err := mq.ConsumeTopic(queueName, routingKey, handler)
	require.NoError(t, err)

	// 发送测试消息
	testMessages := []string{"msg1", "msg2", "error", "msg3"}
	for _, msg := range testMessages {
		err := mq.Publish("platform.topic", "order.status.update", []byte(msg), nil)
		require.NoError(t, err)
	}

	// 等待消息处理
	time.Sleep(100 * time.Millisecond)

	// 验证消息处理结果
	mu.Lock()
	assert.Len(t, processedMessages, 4)
	assert.Equal(t, "msg1", processedMessages[0])
	assert.Equal(t, "msg2", processedMessages[1])
	assert.Equal(t, "error", processedMessages[2])
	assert.Equal(t, "msg3", processedMessages[3])
	mu.Unlock()

	// 验证发布的消息
	publishedMessages := mq.GetPublishedMessages()
	assert.Len(t, publishedMessages, 4)
	for i, msg := range publishedMessages {
		assert.Equal(t, "platform.topic", msg.Exchange)
		assert.Equal(t, "order.status.update", msg.RoutingKey)
		assert.Equal(t, testMessages[i], string(msg.Body))
	}
}

// TestParallelConsumption 测试并行消费
func TestParallelConsumption(t *testing.T) {
	mq := NewTestMQ()
	defer mq.Close()

	queueName := "parallel-queue"
	routingKey := "notification.*.send"

	var processedMessages []string
	var mu sync.Mutex

	handler := func(msg []byte, headers map[string]interface{}) error {
		mu.Lock()
		processedMessages = append(processedMessages, string(msg))
		mu.Unlock()

		// 模拟处理时间
		time.Sleep(50 * time.Millisecond)
		_ = headers
		return nil
	}

	// 配置并行消费选项
	options := &ConsumptionOptions{
		Mode:          ParallelMode,
		Concurrency:   3,
		PrefetchCount: 6,
		MaxRetries:    3,
		RetryDelay:    1000,
	}

	// 启动并行消费者
	err := mq.ConsumeTopic(queueName, routingKey, handler, options)
	require.NoError(t, err)

	// 发送测试消息
	testMessages := []string{"msg1", "msg2", "msg3", "msg4", "msg5"}
	for _, msg := range testMessages {
		err := mq.Publish("platform.topic", "notification.email.send", []byte(msg), nil)
		require.NoError(t, err)
	}

	// 等待消息处理
	time.Sleep(200 * time.Millisecond)

	// 验证消息处理结果
	mu.Lock()
	assert.Len(t, processedMessages, 5)
	mu.Unlock()

	// 验证发布的消息
	publishedMessages := mq.GetPublishedMessages()
	assert.Len(t, publishedMessages, 5)
}

// TestHighConcurrencyConsumption 测试高并发消费
func TestHighConcurrencyConsumption(t *testing.T) {
	mq := NewTestMQ()
	defer mq.Close()

	queueName := "high-concurrency-queue"
	routingKey := "image.*.process"

	var processedCount int32
	var mu sync.Mutex

	handler := func(msg []byte, headers map[string]interface{}) error {
		mu.Lock()
		processedCount++
		mu.Unlock()

		_ = msg
		// 模拟CPU密集型处理
		time.Sleep(10 * time.Millisecond)
		_ = headers
		return nil
	}

	// 配置高并发选项
	options := &ConsumptionOptions{
		Mode:          ParallelMode,
		Concurrency:   10,
		PrefetchCount: 20,
		MaxRetries:    5,
		RetryDelay:    2000,
	}

	// 启动高并发消费者
	err := mq.ConsumeTopic(queueName, routingKey, handler, options)
	require.NoError(t, err)

	// 发送大量测试消息
	for i := 0; i < 50; i++ {
		msg := fmt.Sprintf("image_%d", i)
		err := mq.Publish("platform.topic", "image.resize.process", []byte(msg), nil)
		require.NoError(t, err)
	}

	// 等待消息处理
	time.Sleep(500 * time.Millisecond)

	// 验证消息处理结果
	mu.Lock()
	assert.Equal(t, int32(50), processedCount)
	mu.Unlock()
}

// TestMixedConsumptionPatterns 测试混合消费模式
func TestMixedConsumptionPatterns(t *testing.T) {
	mq := NewTestMQ()
	defer mq.Close()

	var criticalMessages []string
	var backgroundMessages []string
	var mu sync.Mutex

	// 关键业务逻辑处理器
	criticalHandler := func(msg []byte, headers map[string]interface{}) error {
		mu.Lock()
		criticalMessages = append(criticalMessages, string(msg))
		mu.Unlock()

		_, _ = msg, headers
		return nil
	}

	// 后台任务处理器
	backgroundHandler := func(msg []byte, headers map[string]interface{}) error {
		mu.Lock()
		backgroundMessages = append(backgroundMessages, string(msg))
		mu.Unlock()

		_, _ = msg, headers
		return nil
	}

	// 启动关键业务消费者（串行）
	criticalOptions := &ConsumptionOptions{
		Mode:       SerialMode,
		MaxRetries: 5,
		RetryDelay: 500,
	}

	err := mq.ConsumeTopic("critical-queue", "payment.*.process", criticalHandler, criticalOptions)
	require.NoError(t, err)

	// 启动后台任务消费者（并行）
	backgroundOptions := &ConsumptionOptions{
		Mode:          ParallelMode,
		Concurrency:   3,
		PrefetchCount: 6,
		MaxRetries:    2,
		RetryDelay:    1000,
	}

	err = mq.ConsumeTopic("background-queue", "log.*.process", backgroundHandler, backgroundOptions)
	require.NoError(t, err)

	// 发送关键业务消息
	criticalTestMessages := []string{"payment1", "payment2", "payment3"}
	for _, msg := range criticalTestMessages {
		err := mq.Publish("platform.topic", "payment.credit.process", []byte(msg), nil)
		require.NoError(t, err)
	}

	// 发送后台任务消息
	backgroundTestMessages := []string{"log1", "log2", "log3", "log4"}
	for _, msg := range backgroundTestMessages {
		err := mq.Publish("platform.topic", "log.error.process", []byte(msg), nil)
		require.NoError(t, err)
	}

	// 等待消息处理
	time.Sleep(200 * time.Millisecond)

	// 验证消息处理结果
	mu.Lock()
	assert.Len(t, criticalMessages, 3)
	assert.Len(t, backgroundMessages, 4)
	mu.Unlock()

	// 验证消费者数量
	assert.Equal(t, 2, mq.GetConsumerCount())
}

// TestConsumerWithContext 测试带上下文的消费者
func TestConsumerWithContext(t *testing.T) {
	mq := NewTestMQ()
	defer mq.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	queueName := "context-queue"
	routingKey := "task.*.execute"

	var processedMessages []string
	var mu sync.Mutex

	handler := func(msg []byte, headers map[string]interface{}) error {
		_, _ = msg, headers
		// 检查上下文是否已取消
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		mu.Lock()
		processedMessages = append(processedMessages, string(msg))
		mu.Unlock()

		// 模拟处理时间
		time.Sleep(10 * time.Millisecond)
		return nil
	}

	options := &ConsumptionOptions{
		Mode:          ParallelMode,
		Concurrency:   2,
		PrefetchCount: 4,
		MaxRetries:    3,
		RetryDelay:    1000,
	}

	// 启动消费者
	err := mq.ConsumeTopic(queueName, routingKey, handler, options)
	require.NoError(t, err)

	// 发送测试消息
	testMessages := []string{"task1", "task2", "task3"}
	for _, msg := range testMessages {
		err := mq.Publish("platform.topic", "task.background.execute", []byte(msg), nil)
		require.NoError(t, err)
	}

	// 等待消息处理
	time.Sleep(100 * time.Millisecond)

	// 验证消息处理结果
	mu.Lock()
	assert.Len(t, processedMessages, 3)
	mu.Unlock()

	// 模拟停止消费者
	cancel()
	time.Sleep(50 * time.Millisecond)
}

// TestConsumptionOptions 测试消费选项
func TestConsumptionOptions(t *testing.T) {
	tests := []struct {
		name     string
		options  *ConsumptionOptions
		expected *ConsumptionOptions
	}{
		{
			name:     "nil options",
			options:  nil,
			expected: DefaultConsumptionOptions(),
		},
		{
			name: "custom options",
			options: &ConsumptionOptions{
				Mode:          ParallelMode,
				Concurrency:   5,
				PrefetchCount: 10,
				MaxRetries:    2,
				RetryDelay:    500,
			},
			expected: &ConsumptionOptions{
				Mode:          ParallelMode,
				Concurrency:   5,
				PrefetchCount: 10,
				MaxRetries:    2,
				RetryDelay:    500,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mq := NewTestMQ()
			defer mq.Close()

			handler := func(msg []byte, headers map[string]interface{}) error {
				_, _ = msg, headers
				return nil
			}

			err := mq.ConsumeTopic("test-queue", "test.*.key", handler, tt.options)
			require.NoError(t, err)

			// 验证消费者已创建
			assert.Equal(t, 1, mq.GetConsumerCount())
		})
	}
}

// TestMQConnection 测试MQ连接状态
func TestMQConnection(t *testing.T) {
	mq := NewTestMQ()

	// 初始状态应该是未关闭的
	assert.False(t, mq.IsClosed())

	headers := make(map[string]interface{})
	headers["test"] = "test"
	// 测试发布消息
	err := mq.Publish("test.exchange", "test.key", []byte("test message"), headers)
	require.NoError(t, err)

	// 关闭连接
	err = mq.Close()
	require.NoError(t, err)

	// 验证连接已关闭
	assert.True(t, mq.IsClosed())

	// 关闭后发布消息应该失败
	err = mq.Publish("test.exchange", "test.key", []byte("test message"), headers)
	assert.Error(t, err)

	// 重连
	err = mq.Reconnect()
	require.NoError(t, err)

	// 验证连接已恢复
	assert.False(t, mq.IsClosed())

	// 重连后发布消息应该成功
	err = mq.Publish("test.exchange", "test.key", []byte("test message"), headers)
	require.NoError(t, err)
}

// TestRoutingKeyMatching 测试路由键匹配
func TestRoutingKeyMatching(t *testing.T) {
	mq := NewTestMQ()
	defer mq.Close()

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
			result := mq.matchesRoutingKey(tt.routingKey, tt.pattern)
			assert.Equal(t, tt.expected, result)
		})
	}
}

// TestMockMode 测试Mock模式
func TestMockMode(t *testing.T) {
	mq := NewMockPlatformMQ()

	handler := func(msg []byte, headers map[string]interface{}) error {
		_, _ = msg, headers
		return nil
	}

	// 设置mock期望
	mq.On("Publish", "test.exchange", "test.key", []byte("test message"), mock.Anything).Return(nil)
	mq.On("ConsumeTopic", "test-queue", "test.*.key", mock.AnythingOfType("mq.MessageHandler"), mock.AnythingOfType("[]*mq.ConsumptionOptions")).Return(nil)
	mq.On("BindQueue", "test-queue", "test.*.key").Return(nil)
	mq.On("Close").Return(nil)
	mq.On("Reconnect").Return(nil)

	// 在Mock模式下，所有操作都应该成功
	err := mq.Publish("test.exchange", "test.key", []byte("test message"), nil)
	require.NoError(t, err)

	err = mq.ConsumeTopic("test-queue", "test.*.key", handler)
	require.NoError(t, err)

	err = mq.BindQueue("test-queue", "test.*.key")
	require.NoError(t, err)

	err = mq.Close()
	require.NoError(t, err)

	err = mq.Reconnect()
	require.NoError(t, err)

	// 验证调用记录
	calls := mq.GetCalls("Publish")
	assert.Len(t, calls, 1)

	calls = mq.GetCalls("ConsumeTopic")
	assert.Len(t, calls, 1)

	// 重置调用记录
	mq.ResetCalls()
	calls = mq.GetCalls("Publish")
	assert.Len(t, calls, 0)

	// 验证所有期望都被调用
	mq.AssertExpectations(t)
}

// BenchmarkSerialConsumption 串行消费性能测试
func BenchmarkSerialConsumption(b *testing.B) {
	mq := NewTestMQ()
	defer mq.Close()

	handler := func(msg []byte, headers map[string]interface{}) error {
		// 模拟轻量级处理
		_, _ = msg, headers
		return nil
	}

	err := mq.ConsumeTopic("bench-queue", "bench.*.test", handler)
	require.NoError(b, err)

	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		msg := fmt.Sprintf("message_%d", i)
		err := mq.Publish("platform.topic", "bench.serial.test", []byte(msg), nil)
		require.NoError(b, err)
	}
}

// BenchmarkParallelConsumption 并行消费性能测试
func BenchmarkParallelConsumption(b *testing.B) {
	mq := NewTestMQ()
	defer mq.Close()

	handler := func(msg []byte, headers map[string]interface{}) error {
		// 模拟轻量级处理
		_, _ = msg, headers
		return nil
	}

	options := &ConsumptionOptions{
		Mode:          ParallelMode,
		Concurrency:   10,
		PrefetchCount: 20,
	}

	err := mq.ConsumeTopic("bench-queue", "bench.*.test", handler, options)
	require.NoError(b, err)

	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		msg := fmt.Sprintf("message_%d", i)
		err := mq.Publish("platform.topic", "bench.parallel.test", []byte(msg), nil)
		require.NoError(b, err)
	}
}
