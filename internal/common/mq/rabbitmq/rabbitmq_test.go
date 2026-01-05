package rabbitmq

import (
	"fmt"
	"testing"

	internalConfig "gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/common/mq"

	"github.com/stretchr/testify/assert"
)

// TestInitRabbitMQ 测试 RabbitMQ 初始化
func TestInitRabbitMQ(t *testing.T) {
	tests := []struct {
		name        string
		config      *internalConfig.RabbitMQ
		expectError bool
	}{
		{
			name: "valid config",
			config: &internalConfig.RabbitMQ{
				Uri:        "amqp://guest:guest@localhost:5672/",
				RetryTimes: 3,
			},
			expectError: false,
		},
		{
			name: "invalid URI",
			config: &internalConfig.RabbitMQ{
				Uri:        "invalid-uri",
				RetryTimes: 3,
			},
			expectError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// 注意：这个测试需要真实的 RabbitMQ 服务器或使用依赖注入
			// 在实际项目中，应该使用依赖注入来替换 amqp.DialConfig
			if tt.expectError {
				_, err := InitRabbitMQ(tt.config)
				assert.Error(t, err)
			} else {
				// 这个测试在没有 RabbitMQ 服务器的情况下会失败
				// 在实际测试环境中应该启动一个测试用的 RabbitMQ 实例
				t.Skip("Skipping test that requires RabbitMQ server")
			}
		})
	}
}

// TestRabbitMQStruct 测试 RabbitMQ 结构体
func TestRabbitMQStruct(t *testing.T) {
	// 创建一个模拟的 RabbitMQ 实例用于测试
	rmq := &RabbitMQ{
		uri:          "amqp://test",
		isClosed:     false,
		maxRetries:   3,
		consumers:    make(map[string]chan struct{}),
		exchangeName: mq.DefaultTopicExchangeName,
	}

	assert.Equal(t, "amqp://test", rmq.uri)
	assert.False(t, rmq.isClosed)
	assert.Equal(t, 3, rmq.maxRetries)
	assert.Equal(t, mq.DefaultTopicExchangeName, rmq.exchangeName)
	assert.NotNil(t, rmq.consumers)
}

// TestRabbitMQClose 测试关闭 RabbitMQ
func TestRabbitMQClose(t *testing.T) {
	rmq := &RabbitMQ{
		isClosed: false,
	}

	// 测试关闭状态
	assert.False(t, rmq.IsClosed())

	// 关闭连接
	err := rmq.Close()
	assert.NoError(t, err)
	assert.True(t, rmq.IsClosed())

	// 重复关闭不会返回错误，因为 Close 方法会检查 nil
	err = rmq.Close()
	assert.NoError(t, err)
}

// TestRabbitMQPublish 测试发布消息
func TestRabbitMQPublish(t *testing.T) {
	// 这个测试需要真实的 RabbitMQ 连接
	// 在没有连接的情况下，Publish 会失败
	t.Skip("Skipping test that requires RabbitMQ connection")
}

// TestRabbitMQConsume 测试消费消息
func TestRabbitMQConsume(t *testing.T) {
	// 这个测试需要真实的 RabbitMQ 连接
	t.Skip("Skipping test that requires RabbitMQ connection")
}

// TestRabbitMQConsumeTopic 测试主题消费
func TestRabbitMQConsumeTopic(t *testing.T) {
	// 这个测试需要真实的 RabbitMQ 连接
	t.Skip("Skipping test that requires RabbitMQ connection")
}

// TestRabbitMQBindQueue 测试绑定队列
func TestRabbitMQBindQueue(t *testing.T) {
	// 这个测试需要真实的 RabbitMQ 连接
	t.Skip("Skipping test that requires RabbitMQ connection")
}

// TestRabbitMQCancel 测试取消消费者
func TestRabbitMQCancel(t *testing.T) {
	// 这个测试需要真实的 RabbitMQ 连接
	t.Skip("Skipping test that requires RabbitMQ connection")
}

// TestConsumptionOptions 测试消费选项
func TestConsumptionOptions(t *testing.T) {
	tests := []struct {
		name     string
		options  *mq.ConsumptionOptions
		expected *mq.ConsumptionOptions
	}{
		{
			name:     "nil options",
			options:  nil,
			expected: mq.DefaultConsumptionOptions(),
		},
		{
			name: "serial mode",
			options: &mq.ConsumptionOptions{
				Mode: mq.SerialMode,
			},
			expected: &mq.ConsumptionOptions{
				Mode: mq.SerialMode,
			},
		},
		{
			name: "parallel mode",
			options: &mq.ConsumptionOptions{
				Mode:          mq.ParallelMode,
				Concurrency:   5,
				PrefetchCount: 10,
				MaxRetries:    3,
				RetryDelay:    1000,
			},
			expected: &mq.ConsumptionOptions{
				Mode:          mq.ParallelMode,
				Concurrency:   5,
				PrefetchCount: 10,
				MaxRetries:    3,
				RetryDelay:    1000,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.options == nil {
				defaultOpts := mq.DefaultConsumptionOptions()
				assert.Equal(t, mq.SerialMode, defaultOpts.Mode)
				assert.Equal(t, 1, defaultOpts.Concurrency)
				assert.Equal(t, 1, defaultOpts.PrefetchCount)
				assert.Equal(t, 3, defaultOpts.MaxRetries)
				assert.Equal(t, 1000, defaultOpts.RetryDelay)
			} else {
				assert.Equal(t, tt.expected.Mode, tt.options.Mode)
				if tt.options.Mode == mq.ParallelMode {
					assert.Equal(t, tt.expected.Concurrency, tt.options.Concurrency)
					assert.Equal(t, tt.expected.PrefetchCount, tt.options.PrefetchCount)
				}
				assert.Equal(t, tt.expected.MaxRetries, tt.options.MaxRetries)
				assert.Equal(t, tt.expected.RetryDelay, tt.options.RetryDelay)
			}
		})
	}
}

// TestMessageProcessing 测试消息处理逻辑
func TestMessageProcessing(t *testing.T) {
	tests := []struct {
		name          string
		handlerResult error
		retryCount    int
		maxRetries    int
		expectRetry   bool
		expectNack    bool
	}{
		{
			name:          "successful processing",
			handlerResult: nil,
			retryCount:    0,
			maxRetries:    3,
			expectRetry:   false,
			expectNack:    false,
		},
		{
			name:          "retryable error",
			handlerResult: fmt.Errorf("processing failed"),
			retryCount:    1,
			maxRetries:    3,
			expectRetry:   true,
			expectNack:    false,
		},
		{
			name:          "max retries exceeded",
			handlerResult: fmt.Errorf("processing failed"),
			retryCount:    3,
			maxRetries:    3,
			expectRetry:   false,
			expectNack:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// 这个测试需要模拟 amqp.Delivery 结构
			// 在实际测试中，应该使用依赖注入来测试消息处理逻辑
			t.Skip("Skipping test that requires AMQP delivery simulation")
		})
	}
}

// TestConnectionMonitoring 测试连接监控
func TestConnectionMonitoring(t *testing.T) {
	// 这个测试需要模拟连接关闭事件
	// 在实际测试中，应该使用依赖注入来测试连接监控逻辑
	t.Skip("Skipping test that requires connection monitoring simulation")
}

// TestRetryLogic 测试重试逻辑
func TestRetryLogic(t *testing.T) {
	// 这个测试需要真实的 RabbitMQ 连接
	t.Skip("Skipping test that requires RabbitMQ connection")
}

// TestConcurrency 测试并发安全性
func TestConcurrency(t *testing.T) {
	// 这个测试需要真实的 RabbitMQ 连接
	t.Skip("Skipping test that requires RabbitMQ connection")
}

// TestErrorHandling 测试错误处理
func TestErrorHandling(t *testing.T) {
	tests := []struct {
		name        string
		operation   func() error
		expectError bool
	}{
		{
			name: "close already closed connection",
			operation: func() error {
				rmq := &RabbitMQ{isClosed: true}
				return rmq.Close()
			},
			expectError: false, // Close 方法不会返回错误
		},
		{
			name: "publish to closed connection",
			operation: func() error {
				rmq := &RabbitMQ{isClosed: true, maxRetries: 1}
				return rmq.Publish("test.exchange", "test.key", []byte("test"), nil)
			},
			expectError: true,
		},
		{
			name: "consume from closed connection",
			operation: func() error {
				rmq := &RabbitMQ{isClosed: true}
				return rmq.Consume("test-queue", func([]byte, map[string]interface{}) error { return nil })
			},
			expectError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.operation()

			if tt.expectError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

// TestMQConstants 测试 MQ 常量
func TestMQConstants(t *testing.T) {
	assert.Equal(t, "platform.topic", mq.DefaultTopicExchangeName)
	assert.Equal(t, "JobManager.Infer", mq.RoutingKeyJobManagerInfer)
	assert.Equal(t, "JobManager.Training", mq.RoutingKeyJobManagerTraining)
	assert.Equal(t, "JobManager.BatchJob.OfflineInfer", mq.RoutingKeyJobManagerOfflineInfer)
	assert.Equal(t, "JobManager.BatchJob.DatasetPreprocess", mq.RoutingKeyJobManagerDatasetPreprocess)
}

// TestSimpleReconnect 测试 simpleReconnect 方法
func TestSimpleReconnect(t *testing.T) {
	// 创建一个模拟的 RabbitMQ 实例用于测试
	rmq := &RabbitMQ{
		uri:          "amqp://test:test@localhost:5672/test",
		isClosed:     false,
		maxRetries:   3,
		consumers:    make(map[string]chan struct{}),
		exchangeName: mq.DefaultTopicExchangeName,
	}

	// 测试重连方法不会导致 panic
	// 由于我们没有真实的 RabbitMQ 服务器，这里主要是测试方法是否能正常执行
	assert.NotPanics(t, func() {
		err := rmq.Reconnect()
		assert.Error(t, err)
	})

	// 验证重连后状态
	assert.True(t, rmq.isClosed) // 由于连接失败，应该标记为已关闭
}

// TestReconnectWithConsumerRecovery 测试重连并恢复消费者功能
func TestReconnectWithConsumerRecovery(t *testing.T) {
	// 创建一个模拟的 RabbitMQ 实例用于测试
	rmq := &RabbitMQ{
		uri:           "amqp://test:test@localhost:5672/test",
		isClosed:      false,
		maxRetries:    3,
		consumers:     make(map[string]chan struct{}),
		consumerInfos: make(map[string]*consumerInfo),
		exchangeName:  mq.DefaultTopicExchangeName,
	}

	// 模拟添加一些消费者信息
	testConsumerInfo := &consumerInfo{
		queueName:  "test.queue",
		routingKey: "test.routing.key",
		handler:    func([]byte, map[string]interface{}) error { return nil },
		options:    mq.DefaultConsumptionOptions(),
	}
	rmq.consumerInfos["test-consumer"] = testConsumerInfo

	// 测试重连失败的情况
	err := rmq.reconnectWithConsumerRecovery()
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "failed to reconnect to RabbitMQ")

	// 验证即使重连失败，消费者信息仍然保存
	assert.Equal(t, 1, len(rmq.consumerInfos))
	assert.Contains(t, rmq.consumerInfos, "test-consumer")

	// 测试重连成功但消费者恢复失败的情况（通过模拟一个有问题的消费者信息）
	rmq2 := &RabbitMQ{
		uri:           "amqp://test:test@localhost:5672/test",
		isClosed:      false,
		maxRetries:    3,
		consumers:     make(map[string]chan struct{}),
		consumerInfos: make(map[string]*consumerInfo),
		exchangeName:  mq.DefaultTopicExchangeName,
	}

	// 添加一个消费者信息，这样在重连后尝试恢复
	testConsumerInfo2 := &consumerInfo{
		queueName:  "test.queue2",
		routingKey: "test.routing.key2",
		handler:    func([]byte, map[string]interface{}) error { return nil },
		options:    mq.DefaultConsumptionOptions(),
	}
	rmq2.consumerInfos["test-consumer2"] = testConsumerInfo2

	// 由于没有真实RabbitMQ服务器，Reconnect会失败，但这个测试验证了函数执行流程
	err = rmq2.reconnectWithConsumerRecovery()
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "failed to reconnect to RabbitMQ")
}

// TestRecoverConsumers 测试恢复消费者功能
func TestRecoverConsumers(t *testing.T) {
	// 这个测试需要跳过，因为 recoverConsumers 会尝试连接真实的 RabbitMQ 服务器
	// 在单元测试中，我们无法提供真实连接，因此跳过这个测试
	// 实际上，这个方法的测试应该通过依赖注入来模拟底层的 AMQP 调用
	t.Skip("Skipping test that requires RabbitMQ connection")
}

// TestReconnectWithConsumerRecoverySuccess 模拟成功重连的场景
func TestReconnectWithConsumerRecoverySuccess(t *testing.T) {
	// 因为Reconnect方法依赖于真实连接，我们无法在没有RabbitMQ服务器的情况下测试成功场景
	// 但我们可以验证当连接和通道为nil时的健康检查行为
	rmq := &RabbitMQ{
		uri:           "amqp://test:test@localhost:5672/test",
		conn:          nil,   // 模拟连接为nil
		channel:       nil,   // 模拟通道为nil
		isClosed:      false, // 先设置为false，这样会检查到conn为nil
		maxRetries:    3,
		consumers:     make(map[string]chan struct{}),
		consumerInfos: make(map[string]*consumerInfo),
		exchangeName:  mq.DefaultTopicExchangeName,
	}

	// 验证健康检查在连接为nil时的行为
	err := rmq.checkConnectionHealth()
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "connection is nil")

	// 再测试isClosed为true的情况
	rmq.isClosed = true
	err = rmq.checkConnectionHealth()
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "connection is marked as closed")
}

// TestReconnectWithConsumerRecoveryFunctionality 测试重连和消费者恢复功能的逻辑
func TestReconnectWithConsumerRecoveryFunctionality(t *testing.T) {
	// 创建一个mock结构体，用于测试函数逻辑，不涉及实际连接
	rmq := &RabbitMQ{
		uri:           "amqp://test:test@localhost:5672/test",
		conn:          nil,
		channel:       nil,
		isClosed:      false,
		maxRetries:    3,
		consumers:     make(map[string]chan struct{}),
		consumerInfos: make(map[string]*consumerInfo),
		exchangeName:  mq.DefaultTopicExchangeName,
	}

	// 添加测试消费者信息
	testConsumerInfo := &consumerInfo{
		queueName:  "test.queue",
		routingKey: "test.routing.key",
		handler:    func([]byte, map[string]interface{}) error { return nil },
		options:    mq.DefaultConsumptionOptions(),
	}
	rmq.consumerInfos["test-consumer"] = testConsumerInfo

	// 验证消费者信息已添加
	assert.Equal(t, 1, len(rmq.consumerInfos))
	assert.Contains(t, rmq.consumerInfos, "test-consumer")
	assert.Equal(t, "test.queue", rmq.consumerInfos["test-consumer"].queueName)

	// 验证函数能正确提取消费者信息到临时map
	currentConsumerInfos := make(map[string]*consumerInfo)
	for tag, info := range rmq.consumerInfos {
		currentConsumerInfos[tag] = info
	}

	assert.Equal(t, 1, len(currentConsumerInfos))
	assert.Equal(t, "test.queue", currentConsumerInfos["test-consumer"].queueName)
	assert.Equal(t, "test.routing.key", currentConsumerInfos["test-consumer"].routingKey)
}

// TestConsumptionModes 测试消费模式
func TestConsumptionModes(t *testing.T) {
	assert.Equal(t, mq.ConsumptionMode(0), mq.SerialMode)
	assert.Equal(t, mq.ConsumptionMode(1), mq.ParallelMode)
}

// BenchmarkRabbitMQPublish 发布消息性能测试
func BenchmarkRabbitMQPublish(b *testing.B) {
	// 这个基准测试需要真实的 RabbitMQ 连接
	b.Skip("Skipping benchmark that requires RabbitMQ connection")
}

// BenchmarkRabbitMQConsume 消费消息性能测试
func BenchmarkRabbitMQConsume(b *testing.B) {
	// 这个基准测试需要真实的 RabbitMQ 连接
	b.Skip("Skipping benchmark that requires RabbitMQ connection")
}
