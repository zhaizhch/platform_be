package mq

import (
	"context"
	"errors"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/mq"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

// MockPlatformMQ 是PlatformMQ接口的mock实现
type MockPlatformMQ struct {
	mock.Mock
}

func (m *MockPlatformMQ) Publish(exchange, routingKey string, message []byte, headers map[string]interface{}) error {
	args := m.Called(exchange, routingKey, message, headers)
	return args.Error(0)
}

func (m *MockPlatformMQ) PublishConfirmed(exchange, routingKey string, message []byte, headers map[string]interface{}) error {
	args := m.Called(exchange, routingKey, message, headers)
	return args.Error(0)
}

func (m *MockPlatformMQ) Consume(queueName string, handler mq.MessageHandler, options ...*mq.ConsumptionOptions) error {
	args := m.Called(queueName, handler, options)
	return args.Error(0)
}

func (m *MockPlatformMQ) ConsumeTopic(queueName, routingKey string,
	handler mq.MessageHandler, options ...*mq.ConsumptionOptions,
) error {
	args := m.Called(queueName, routingKey, handler, options)
	return args.Error(0)
}

func (m *MockPlatformMQ) Close() error {
	args := m.Called()
	return args.Error(0)
}

func (m *MockPlatformMQ) Reconnect() error {
	args := m.Called()
	return args.Error(0)
}

func (m *MockPlatformMQ) IsClosed() bool {
	args := m.Called()
	return args.Bool(0)
}

func (m *MockPlatformMQ) Cancel(consumerTag string) error {
	args := m.Called(consumerTag)
	return args.Error(0)
}

func (m *MockPlatformMQ) BindQueue(queueName, routingKey string) error {
	args := m.Called(queueName, routingKey)
	return args.Error(0)
}

// MockTaskMsgHandler 是TaskMsgHandler接口的mock实现
type MockTaskMsgHandler struct {
	mock.Mock
}

func (m *MockTaskMsgHandler) HandleJobManagerMessage(ctx context.Context, msg []byte) error {
	args := m.Called(ctx, msg)
	return args.Error(0)
}

func TestNewConsumer(t *testing.T) {
	mockMQ := new(MockPlatformMQ)
	mockHandler := new(MockTaskMsgHandler)
	queueName := "test_queue"
	topic := "test_topic"

	consumer := NewConsumer(mockMQ, mockHandler, queueName, topic)

	assert.NotNil(t, consumer)
	assert.Equal(t, mockMQ, consumer.mqClient)
	assert.Equal(t, mockHandler, consumer.handler)
	assert.Equal(t, queueName, consumer.queueName)
	assert.Equal(t, topic, consumer.topic)
}

func TestRegisterTrainTaskConsumer_Success(t *testing.T) {
	mockMQ := new(MockPlatformMQ)
	mockHandler := new(MockTaskMsgHandler)
	queueName := "test_queue"
	topic := "test_topic"

	// 设置mock期望
	mockMQ.On("ConsumeTopic", queueName, topic, mock.AnythingOfType("mq.MessageHandler"), mock.Anything).Return(nil)

	consumer, err := RegisterTrainTaskConsumer(queueName, mockMQ, mockHandler, topic)

	assert.NoError(t, err)
	assert.NotNil(t, consumer)
	mockMQ.AssertExpectations(t)
}

func TestRegisterTrainTaskConsumer_Error(t *testing.T) {
	mockMQ := new(MockPlatformMQ)
	mockHandler := new(MockTaskMsgHandler)
	queueName := "test_queue"
	topic := "test_topic"
	expectedErr := errors.New("consume error")

	// 设置mock期望
	mockMQ.On("ConsumeTopic", queueName, topic,
		mock.AnythingOfType("mq.MessageHandler"), mock.Anything).Return(expectedErr)

	consumer, err := RegisterTrainTaskConsumer(queueName, mockMQ, mockHandler, topic)

	assert.Error(t, err)
	assert.Nil(t, consumer)
	assert.Equal(t, expectedErr, err)
	mockMQ.AssertExpectations(t)
}

func TestConsumer_Stop(t *testing.T) {
	mockMQ := new(MockPlatformMQ)
	mockHandler := new(MockTaskMsgHandler)
	queueName := "test_queue"
	topic := "test_topic"

	consumer := NewConsumer(mockMQ, mockHandler, queueName, topic)

	err := consumer.Stop()

	assert.NoError(t, err)
}

func TestConsumer_messageHandler(t *testing.T) {
	mockMQ := new(MockPlatformMQ)
	mockHandler := new(MockTaskMsgHandler)
	queueName := "test_queue"
	topic := "test_topic"
	testMsg := []byte("test message")

	// 设置mock期望，使用mock.Anything代替具体类型
	mockHandler.On("HandleJobManagerMessage", mock.Anything, testMsg).Return(nil)

	consumer := NewConsumer(mockMQ, mockHandler, queueName, topic)
	err := consumer.messageHandler(testMsg, make(map[string]interface{}))

	assert.NoError(t, err)
	mockHandler.AssertExpectations(t)
}

func TestConsumer_messageHandler_Error(t *testing.T) {
	mockMQ := new(MockPlatformMQ)
	mockHandler := new(MockTaskMsgHandler)
	queueName := "test_queue"
	topic := "test_topic"
	testMsg := []byte("test message")
	expectedErr := errors.New("handle error")

	// 设置mock期望，使用mock.Anything代替具体类型
	mockHandler.On("HandleJobManagerMessage", mock.Anything, testMsg).Return(expectedErr)

	consumer := NewConsumer(mockMQ, mockHandler, queueName, topic)
	err := consumer.messageHandler(testMsg, make(map[string]interface{}))

	assert.Error(t, err)
	assert.Equal(t, expectedErr, err)
	mockHandler.AssertExpectations(t)
}
