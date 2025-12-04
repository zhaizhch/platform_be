package mq

import (
	"context"
	"errors"
	"testing"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/common/mq"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

// MockServingTaskMsgHandler 模拟消息处理器
type MockServingTaskMsgHandler struct {
	mock.Mock
}

func (m *MockServingTaskMsgHandler) HandleServingTaskMessage(ctx context.Context,
	msg []byte,
	headers map[string]interface{},
) error {
	args := m.Called(ctx, msg, headers)
	return args.Error(0)
}

// setupTestConfig 设置测试配置
func setupTestConfig(workerNum, prefetchCount, messageTimeout int) {
	cfg := config.GetConfig()
	if cfg.InferCenter.MQConsumer.WorkerNum == 0 {
		cfg.InferCenter.MQConsumer.WorkerNum = workerNum
	}
	if cfg.InferCenter.MQConsumer.PrefetchCount == 0 {
		cfg.InferCenter.MQConsumer.PrefetchCount = prefetchCount
	}
	if cfg.InferCenter.MQConsumer.MessageTimeout == 0 {
		cfg.InferCenter.MQConsumer.MessageTimeout = messageTimeout
	}
}

func TestNewConsumer(t *testing.T) {
	mockMQClient := mq.NewMockPlatformMQ()
	mockHandler := new(MockServingTaskMsgHandler)
	queueName := "test-queue"
	workerNum := 3
	prefetchCount := 6

	consumer := NewConsumer(mockMQClient, mockHandler, queueName, workerNum, prefetchCount)

	assert.NotNil(t, consumer)
	assert.Equal(t, mockMQClient, consumer.mqClient)
	assert.Equal(t, mockHandler, consumer.handler)
	assert.Equal(t, queueName, consumer.queueName)
	assert.Equal(t, workerNum, consumer.workerNum)
	assert.Equal(t, prefetchCount, consumer.prefetchCount)
	assert.False(t, consumer.isRunning)
	assert.NotNil(t, consumer.ctx)
	assert.NotNil(t, consumer.cancel)
}

func TestConsumer_Start(t *testing.T) {
	mockMQClient := mq.NewMockPlatformMQ()
	mockHandler := new(MockServingTaskMsgHandler)
	queueName := "test-queue"
	workerNum := 3
	prefetchCount := 6

	consumer := NewConsumer(mockMQClient, mockHandler, queueName, workerNum, prefetchCount)

	mockMQClient.On("ConsumeTopic", queueName, mq.RoutingKeyJobManagerInfer, mock.AnythingOfType("mq.MessageHandler"),
		mock.AnythingOfType("[]*mq.ConsumptionOptions")).Return(nil)
	mockMQClient.On("BindQueue", queueName, mq.RoutingKeyServingManagerScaleOperation).Return(nil)

	err := consumer.Start()

	assert.NoError(t, err)
	assert.True(t, consumer.IsRunning())
	mockMQClient.AssertExpectations(t)
}

func TestConsumer_Start_AlreadyRunning(t *testing.T) {
	mockMQClient := mq.NewMockPlatformMQ()
	mockHandler := new(MockServingTaskMsgHandler)
	queueName := "test-queue"
	workerNum := 3
	prefetchCount := 6

	consumer := NewConsumer(mockMQClient, mockHandler, queueName, workerNum, prefetchCount)

	mockMQClient.On("ConsumeTopic", queueName, mq.RoutingKeyJobManagerInfer,
		mock.AnythingOfType("mq.MessageHandler"),
		mock.AnythingOfType("[]*mq.ConsumptionOptions")).Return(nil)
	mockMQClient.On("BindQueue", queueName, mq.RoutingKeyServingManagerScaleOperation).Return(nil)

	// 第一次启动
	err1 := consumer.Start()
	assert.NoError(t, err1)
	assert.True(t, consumer.IsRunning())

	// 第二次启动（应该直接返回，不会再次调用ConsumeTopic）
	err2 := consumer.Start()
	assert.NoError(t, err2)
	assert.True(t, consumer.IsRunning())

	mockMQClient.AssertExpectations(t)
}

func TestConsumer_Start_Error(t *testing.T) {
	mockMQClient := mq.NewMockPlatformMQ()
	mockHandler := new(MockServingTaskMsgHandler)
	queueName := "test-queue"
	workerNum := 3
	prefetchCount := 6

	consumer := NewConsumer(mockMQClient, mockHandler, queueName, workerNum, prefetchCount)

	expectedError := errors.New("consume failed")
	mockMQClient.On("ConsumeTopic", queueName, mq.RoutingKeyJobManagerInfer, mock.AnythingOfType("mq.MessageHandler"),
		mock.AnythingOfType("[]*mq.ConsumptionOptions")).Return(expectedError)

	err := consumer.Start()

	assert.Error(t, err)
	assert.Equal(t, expectedError, err)
	assert.False(t, consumer.IsRunning())
	mockMQClient.AssertExpectations(t)
}

func TestConsumer_Stop(t *testing.T) {
	mockMQClient := mq.NewMockPlatformMQ()
	mockHandler := new(MockServingTaskMsgHandler)
	queueName := "test-queue"
	workerNum := 3
	prefetchCount := 6

	consumer := NewConsumer(mockMQClient, mockHandler, queueName, workerNum, prefetchCount)

	mockMQClient.On("ConsumeTopic", queueName, mq.RoutingKeyJobManagerInfer, mock.AnythingOfType("mq.MessageHandler"),
		mock.AnythingOfType("[]*mq.ConsumptionOptions")).Return(nil)
	mockMQClient.On("BindQueue", queueName, mq.RoutingKeyServingManagerScaleOperation).Return(nil)

	// 先启动
	err := consumer.Start()
	assert.NoError(t, err)
	assert.True(t, consumer.IsRunning())

	// 停止
	err = consumer.Stop()
	assert.NoError(t, err)
	assert.False(t, consumer.IsRunning())

	// 验证context已被取消
	assert.Equal(t, consumer.ctx.Err(), context.Canceled)
}

func TestConsumer_Stop_NotRunning(t *testing.T) {
	mockMQClient := mq.NewMockPlatformMQ()
	mockHandler := new(MockServingTaskMsgHandler)
	queueName := "test-queue"
	workerNum := 3
	prefetchCount := 6

	consumer := NewConsumer(mockMQClient, mockHandler, queueName, workerNum, prefetchCount)

	// 直接停止（未启动）
	err := consumer.Stop()
	assert.NoError(t, err)
	assert.False(t, consumer.IsRunning())
}

func TestConsumer_IsRunning(t *testing.T) {
	mockMQClient := mq.NewMockPlatformMQ()
	mockHandler := new(MockServingTaskMsgHandler)
	queueName := "test-queue"
	workerNum := 3
	prefetchCount := 6

	consumer := NewConsumer(mockMQClient, mockHandler, queueName, workerNum, prefetchCount)

	// 初始状态
	assert.False(t, consumer.IsRunning())

	mockMQClient.On("ConsumeTopic", queueName, mq.RoutingKeyJobManagerInfer, mock.AnythingOfType("mq.MessageHandler"),
		mock.AnythingOfType("[]*mq.ConsumptionOptions")).Return(nil)
	mockMQClient.On("BindQueue", queueName, mq.RoutingKeyServingManagerScaleOperation).Return(nil)

	// 启动后
	err := consumer.Start()
	assert.NoError(t, err)
	assert.True(t, consumer.IsRunning())

	// 停止后
	err = consumer.Stop()
	assert.NoError(t, err)
	assert.False(t, consumer.IsRunning())
}

func TestConsumer_MessageHandler_Success(t *testing.T) {
	setupTestConfig(3, 6, 30)

	mockMQClient := mq.NewMockPlatformMQ()
	mockHandler := new(MockServingTaskMsgHandler)
	queueName := "test-queue"
	workerNum := 3
	prefetchCount := 6

	consumer := NewConsumer(mockMQClient, mockHandler, queueName, workerNum, prefetchCount)

	testMsg := []byte("test message")
	mockHandler.On("HandleServingTaskMessage",
		mock.AnythingOfType("*context.timerCtx"), testMsg, mock.Anything).Return(nil)

	err := consumer.messageHandler(testMsg, nil)

	assert.NoError(t, err)
	mockHandler.AssertExpectations(t)
}

func TestConsumer_MessageHandler_Error(t *testing.T) {
	setupTestConfig(3, 3, 30)

	mockMQClient := mq.NewMockPlatformMQ()
	mockHandler := new(MockServingTaskMsgHandler)
	queueName := "test-queue"
	workerNum := 3
	prefetchCount := 3

	consumer := NewConsumer(mockMQClient, mockHandler, queueName, workerNum, prefetchCount)

	testMsg := []byte("test message")
	expectedError := errors.New("handle message failed")
	mockHandler.On("HandleServingTaskMessage",
		mock.AnythingOfType("*context.timerCtx"), testMsg, mock.Anything).Return(expectedError)

	err := consumer.messageHandler(testMsg, nil)

	assert.Error(t, err)
	assert.Equal(t, expectedError, err)
	mockHandler.AssertExpectations(t)
}

func TestConsumer_MessageHandler_Timeout(t *testing.T) {
	// 直接设置配置，确保超时时间为1秒
	cfg := config.GetConfig()
	oldTimeout := cfg.InferCenter.MQConsumer.MessageTimeout
	cfg.InferCenter.MQConsumer.MessageTimeout = 1
	defer func() {
		cfg.InferCenter.MQConsumer.MessageTimeout = oldTimeout
	}()

	mockMQClient := mq.NewMockPlatformMQ()
	mockHandler := new(MockServingTaskMsgHandler)
	queueName := "test-queue"
	workerNum := 3
	prefetchCount := 6

	consumer := NewConsumer(mockMQClient, mockHandler, queueName, workerNum, prefetchCount)

	testMsg := []byte("test message")
	// 模拟处理时间超过超时时间
	mockHandler.On("HandleServingTaskMessage",
		mock.AnythingOfType("*context.timerCtx"), testMsg, mock.Anything).Run(func(_ mock.Arguments) {
		time.Sleep(2 * time.Second) // 等待超过1秒超时时间
	}).Return(nil)

	err := consumer.messageHandler(testMsg, nil)

	// 注意：超时情况下，handler可能已经被调用（在goroutine中），但超时已经发生
	// 所以不验证mockHandler的expectations，因为goroutine可能还在运行
	assert.Error(t, err)
	if err != nil {
		assert.Contains(t, err.Error(), "message processing timeout")
	}
}

func TestConsumer_MessageHandler_Panic(t *testing.T) {
	setupTestConfig(2, 6, 60)

	mockMQClient := mq.NewMockPlatformMQ()
	mockHandler := new(MockServingTaskMsgHandler)
	queueName := "test-queue"
	workerNum := 2
	prefetchCount := 6

	consumer := NewConsumer(mockMQClient, mockHandler, queueName, workerNum, prefetchCount)

	testMsg := []byte("test message")
	// 模拟panic
	mockHandler.On("HandleServingTaskMessage",
		mock.AnythingOfType("*context.timerCtx"), testMsg, mock.Anything).Panic("panic in handler")

	err := consumer.messageHandler(testMsg, nil)

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "message handler panic")
	mockHandler.AssertExpectations(t)
}

func TestConsumer_MessageHandler_ContextCancelled(t *testing.T) {
	setupTestConfig(3, 6, 30)

	mockMQClient := mq.NewMockPlatformMQ()
	mockHandler := new(MockServingTaskMsgHandler)
	queueName := "test-queue"
	workerNum := 3
	prefetchCount := 6

	consumer := NewConsumer(mockMQClient, mockHandler, queueName, workerNum, prefetchCount)

	// 先取消context
	consumer.cancel()

	testMsg := []byte("test message")
	err := consumer.messageHandler(testMsg, nil)

	assert.Error(t, err)
	assert.Equal(t, context.Canceled, err)
}

func TestRegisterServingTaskConsumer(t *testing.T) {
	// 清理全局状态
	consumerMu.Lock()
	globalConsumer = nil
	consumerMu.Unlock()

	setupTestConfig(3, 6, 30)

	mockMQClient := mq.NewMockPlatformMQ()
	mockHandler := new(MockServingTaskMsgHandler)
	queueName := "test-queue"

	mockMQClient.On("ConsumeTopic", queueName, mq.RoutingKeyJobManagerInfer,
		mock.AnythingOfType("mq.MessageHandler"),
		mock.AnythingOfType("[]*mq.ConsumptionOptions")).Return(nil)
	mockMQClient.On("BindQueue", queueName, mq.RoutingKeyServingManagerScaleOperation).Return(nil)

	err := RegisterServingTaskConsumer(queueName, mockMQClient, mockHandler)
	assert.NoError(t, err)
	assert.True(t, IsServingTaskConsumerRunning())
	mockMQClient.AssertExpectations(t)
}

func TestRegisterServingTaskConsumer_Error(t *testing.T) {
	// 清理全局状态
	consumerMu.Lock()
	globalConsumer = nil
	consumerMu.Unlock()

	setupTestConfig(3, 6, 30)

	mockMQClient := mq.NewMockPlatformMQ()
	mockHandler := new(MockServingTaskMsgHandler)
	queueName := "test-queue"

	expectedError := errors.New("consume failed")
	mockMQClient.On("ConsumeTopic", queueName, mq.RoutingKeyJobManagerInfer,
		mock.AnythingOfType("mq.MessageHandler"),
		mock.AnythingOfType("[]*mq.ConsumptionOptions")).Return(expectedError)

	err := RegisterServingTaskConsumer(queueName, mockMQClient, mockHandler)

	assert.Error(t, err)
	assert.Equal(t, expectedError, err)
	assert.False(t, IsServingTaskConsumerRunning())
	mockMQClient.AssertExpectations(t)
}

func TestRegisterServingTaskConsumer_ReplaceExisting(t *testing.T) {
	// 清理全局状态
	consumerMu.Lock()
	globalConsumer = nil
	consumerMu.Unlock()

	setupTestConfig(3, 6, 30)

	mockMQClient1 := mq.NewMockPlatformMQ()
	mockMQClient2 := mq.NewMockPlatformMQ()
	mockHandler1 := new(MockServingTaskMsgHandler)
	mockHandler2 := new(MockServingTaskMsgHandler)
	queueName := "test-queue"

	// 注册第一个消费者
	mockMQClient1.On("ConsumeTopic", queueName, mq.RoutingKeyJobManagerInfer,
		mock.AnythingOfType("mq.MessageHandler"),
		mock.AnythingOfType("[]*mq.ConsumptionOptions")).Return(nil)
	mockMQClient1.On("BindQueue", queueName, mq.RoutingKeyServingManagerScaleOperation).Return(nil)
	err := RegisterServingTaskConsumer(queueName, mockMQClient1, mockHandler1)
	assert.NoError(t, err)
	assert.True(t, IsServingTaskConsumerRunning())

	// 注册第二个消费者（应该先停止第一个）
	mockMQClient2.On("ConsumeTopic", queueName, mq.RoutingKeyJobManagerInfer,
		mock.AnythingOfType("mq.MessageHandler"),
		mock.AnythingOfType("[]*mq.ConsumptionOptions")).Return(nil)
	mockMQClient2.On("BindQueue", queueName, mq.RoutingKeyServingManagerScaleOperation).Return(nil)
	err = RegisterServingTaskConsumer(queueName, mockMQClient2, mockHandler2)
	assert.NoError(t, err)
	assert.True(t, IsServingTaskConsumerRunning())

	mockMQClient1.AssertExpectations(t)
	mockMQClient2.AssertExpectations(t)
}

func TestRegisterServingTaskConsumer_DefaultWorkerNum(t *testing.T) {
	// 清理全局状态
	consumerMu.Lock()
	globalConsumer = nil
	consumerMu.Unlock()

	// 设置workerNum为0，测试默认值
	cfg := config.GetConfig()
	cfg.InferCenter.MQConsumer.WorkerNum = 0
	cfg.InferCenter.MQConsumer.PrefetchCount = 0
	cfg.InferCenter.MQConsumer.MessageTimeout = 30

	mockMQClient := mq.NewMockPlatformMQ()
	mockHandler := new(MockServingTaskMsgHandler)
	queueName := "test-queue"

	mockMQClient.On("ConsumeTopic", queueName, mq.RoutingKeyJobManagerInfer,
		mock.AnythingOfType("mq.MessageHandler"),
		mock.AnythingOfType("[]*mq.ConsumptionOptions")).Return(nil)
	mockMQClient.On("BindQueue", queueName, mq.RoutingKeyServingManagerScaleOperation).Return(nil)

	err := RegisterServingTaskConsumer(queueName, mockMQClient, mockHandler)

	assert.NoError(t, err)
	assert.True(t, IsServingTaskConsumerRunning())
	mockMQClient.AssertExpectations(t)
}

func TestStopServingTaskConsumer(t *testing.T) {
	// 清理全局状态
	consumerMu.Lock()
	globalConsumer = nil
	consumerMu.Unlock()

	setupTestConfig(3, 6, 30)

	mockMQClient := mq.NewMockPlatformMQ()
	mockHandler := new(MockServingTaskMsgHandler)
	queueName := "test-queue"

	// 先注册并启动
	mockMQClient.On("ConsumeTopic", queueName, mq.RoutingKeyJobManagerInfer,
		mock.AnythingOfType("mq.MessageHandler"),
		mock.AnythingOfType("[]*mq.ConsumptionOptions")).Return(nil)
	mockMQClient.On("BindQueue", queueName, mq.RoutingKeyServingManagerScaleOperation).Return(nil)
	err := RegisterServingTaskConsumer(queueName, mockMQClient, mockHandler)
	assert.NoError(t, err)
	assert.True(t, IsServingTaskConsumerRunning())

	// 停止
	err = StopServingTaskConsumer()
	assert.NoError(t, err)
	assert.False(t, IsServingTaskConsumerRunning())
}

func TestStopServingTaskConsumer_NotRunning(t *testing.T) {
	// 清理全局状态
	consumerMu.Lock()
	globalConsumer = nil
	consumerMu.Unlock()

	// 直接停止（没有消费者）
	err := StopServingTaskConsumer()
	assert.NoError(t, err)
	assert.False(t, IsServingTaskConsumerRunning())
}

func TestIsServingTaskConsumerRunning(t *testing.T) {
	// 清理全局状态
	consumerMu.Lock()
	globalConsumer = nil
	consumerMu.Unlock()

	setupTestConfig(3, 6, 30)

	mockMQClient := mq.NewMockPlatformMQ()
	mockHandler := new(MockServingTaskMsgHandler)
	queueName := "test-queue"

	// 初始状态
	assert.False(t, IsServingTaskConsumerRunning())

	// 注册并启动
	mockMQClient.On("ConsumeTopic", queueName, mq.RoutingKeyJobManagerInfer,
		mock.AnythingOfType("mq.MessageHandler"),
		mock.AnythingOfType("[]*mq.ConsumptionOptions")).Return(nil)
	mockMQClient.On("BindQueue", queueName, mq.RoutingKeyServingManagerScaleOperation).Return(nil)
	err := RegisterServingTaskConsumer(queueName, mockMQClient, mockHandler)
	assert.NoError(t, err)
	assert.True(t, IsServingTaskConsumerRunning())

	// 停止后
	err = StopServingTaskConsumer()
	assert.NoError(t, err)
	assert.False(t, IsServingTaskConsumerRunning())
}

func TestIsServingTaskConsumerRunning_NilConsumer(t *testing.T) {
	// 清理全局状态
	consumerMu.Lock()
	globalConsumer = nil
	consumerMu.Unlock()

	// 没有消费者
	assert.False(t, IsServingTaskConsumerRunning())
}
