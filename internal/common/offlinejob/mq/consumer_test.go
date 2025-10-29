// Package mq 实现离线任务消息队列消费者
package mq

import (
	"context"
	"errors"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/mq"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

// 使用common/mq包中的MockPlatformMQ

// MockTrainTaskMsgHandler 模拟消息处理器
type MockTrainTaskMsgHandler struct {
	mock.Mock
}

func (m *MockTrainTaskMsgHandler) HandleJobManagerMessage(ctx context.Context, msg []byte) error {
	args := m.Called(ctx, msg)
	return args.Error(0)
}

func TestNewConsumer(t *testing.T) {
	mockMQClient := mq.NewMockPlatformMQ()
	mockHandler := new(MockTrainTaskMsgHandler)
	queueName := "test-queue"
	topic := mq.RoutingKeyJobManagerTraining

	consumer := NewConsumer(mockMQClient, mockHandler, queueName, topic)

	assert.NotNil(t, consumer)
	assert.Equal(t, mockMQClient, consumer.mqClient)
	assert.Equal(t, mockHandler, consumer.handler)
	assert.Equal(t, queueName, consumer.queueName)
	assert.NotNil(t, consumer.ctx)
	assert.NotNil(t, consumer.cancel)
}

func TestConsumer_Start(t *testing.T) {
	mockMQClient := mq.NewMockPlatformMQ()
	mockHandler := new(MockTrainTaskMsgHandler)
	queueName := "test-queue"

	consumer := NewConsumer(mockMQClient, mockHandler, queueName, mq.RoutingKeyJobManagerTraining)

	mockMQClient.On("ConsumeTopic", queueName, mq.RoutingKeyJobManagerTraining, mock.AnythingOfType("func([]uint8) error"), mock.AnythingOfType("[]*mq.ConsumptionOptions")).Return(nil)

	err := consumer.Start()

	assert.NoError(t, err)
	mockMQClient.AssertExpectations(t)
}

func TestConsumer_Start_Error(t *testing.T) {
	mockMQClient := mq.NewMockPlatformMQ()
	mockHandler := new(MockTrainTaskMsgHandler)
	queueName := "test-queue"

	consumer := NewConsumer(mockMQClient, mockHandler, queueName, mq.RoutingKeyJobManagerTraining)

	expectedError := errors.New("consume failed")
	mockMQClient.On("ConsumeTopic", queueName, mq.RoutingKeyJobManagerTraining, mock.AnythingOfType("func([]uint8) error"), mock.AnythingOfType("[]*mq.ConsumptionOptions")).Return(expectedError)

	err := consumer.Start()

	assert.Error(t, err)
	assert.Equal(t, expectedError, err)
	mockMQClient.AssertExpectations(t)
}

func TestConsumer_Stop(t *testing.T) {
	mockMQClient := mq.NewMockPlatformMQ()
	mockHandler := new(MockTrainTaskMsgHandler)
	queueName := "test-queue"

	consumer := NewConsumer(mockMQClient, mockHandler, queueName, mq.RoutingKeyJobManagerTraining)

	err := consumer.Stop()

	assert.NoError(t, err)
	// 验证context已被取消
	assert.Equal(t, consumer.ctx.Err(), context.Canceled)
}

func TestConsumer_MessageHandler(t *testing.T) {
	mockMQClient := mq.NewMockPlatformMQ()
	mockHandler := new(MockTrainTaskMsgHandler)
	queueName := "test-queue"

	consumer := NewConsumer(mockMQClient, mockHandler, queueName, mq.RoutingKeyJobManagerTraining)

	testMsg := []byte("test message")
	mockHandler.On("HandleJobManagerMessage", consumer.ctx, testMsg).Return(nil)

	err := consumer.messageHandler(testMsg)

	assert.NoError(t, err)
	mockHandler.AssertExpectations(t)
}

func TestConsumer_MessageHandler_Error(t *testing.T) {
	mockMQClient := mq.NewMockPlatformMQ()
	mockHandler := new(MockTrainTaskMsgHandler)
	queueName := "test-queue"

	consumer := NewConsumer(mockMQClient, mockHandler, queueName, mq.RoutingKeyJobManagerTraining)

	testMsg := []byte("test message")
	expectedError := errors.New("handle message failed")
	mockHandler.On("HandleJobManagerMessage", consumer.ctx, testMsg).Return(expectedError)

	err := consumer.messageHandler(testMsg)

	assert.Error(t, err)
	assert.Equal(t, expectedError, err)
	mockHandler.AssertExpectations(t)
}

func TestRegisterTrainTaskConsumer(t *testing.T) {
	mockMQClient := mq.NewMockPlatformMQ()
	mockHandler := new(MockTrainTaskMsgHandler)
	queueName := "test-queue"

	mockMQClient.On("ConsumeTopic", queueName, mq.RoutingKeyJobManagerTraining, mock.AnythingOfType("func([]uint8) error"), mock.AnythingOfType("[]*mq.ConsumptionOptions")).Return(nil)

	consumer, err := RegisterTrainTaskConsumer(queueName, mockMQClient, mockHandler, mq.RoutingKeyJobManagerTraining)

	assert.NoError(t, err)
	assert.NotNil(t, consumer)
	mockMQClient.AssertExpectations(t)
}

func TestRegisterTrainTaskConsumer_Error(t *testing.T) {
	mockMQClient := mq.NewMockPlatformMQ()
	mockHandler := new(MockTrainTaskMsgHandler)
	queueName := "test-queue"

	expectedError := errors.New("consume failed")
	mockMQClient.On("ConsumeTopic", queueName, mq.RoutingKeyJobManagerTraining, mock.AnythingOfType("func([]uint8) error"), mock.AnythingOfType("[]*mq.ConsumptionOptions")).Return(expectedError)

	consumer, err := RegisterTrainTaskConsumer(queueName, mockMQClient, mockHandler, mq.RoutingKeyJobManagerTraining)

	assert.Error(t, err)
	assert.Nil(t, consumer)
	assert.Equal(t, expectedError, err)
	mockMQClient.AssertExpectations(t)
}
