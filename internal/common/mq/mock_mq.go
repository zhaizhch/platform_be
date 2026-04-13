package mq

import (
	"github.com/stretchr/testify/mock"
)

// TestMessage 测试消息结构
type TestMessage struct {
	Exchange   string
	RoutingKey string
	Body       []byte
	Headers    map[string]interface{}
}

// MockPlatformMQ 使用 testify/mock 的 PlatformMQ 实现
type MockPlatformMQ struct {
	mock.Mock
}

// Publish 发布消息
func (m *MockPlatformMQ) Publish(exchange, routingKey string, message []byte, headers map[string]interface{}) error {
	args := m.Called(exchange, routingKey, message, headers)
	return args.Error(0)
}

// PublishConfirmed 发布并等待确认（测试中可与 Publish 分开 mock）
func (m *MockPlatformMQ) PublishConfirmed(
	exchange, routingKey string,
	message []byte,
	headers map[string]interface{},
) error {
	args := m.Called(exchange, routingKey, message, headers)
	return args.Error(0)
}

// Consume 消费消息
func (m *MockPlatformMQ) Consume(queueName string, handler MessageHandler, options ...*ConsumptionOptions) error {
	args := m.Called(queueName, handler, options)
	return args.Error(0)
}

// ConsumeTopic 主题消费
func (m *MockPlatformMQ) ConsumeTopic(
	queueName, routingKey string,
	handler MessageHandler,
	options ...*ConsumptionOptions,
) error {
	args := m.Called(queueName, routingKey, handler, options)
	return args.Error(0)
}

// Close 关闭MQ
func (m *MockPlatformMQ) Close() error {
	args := m.Called()
	return args.Error(0)
}

// Reconnect 重连
func (m *MockPlatformMQ) Reconnect() error {
	args := m.Called()
	return args.Error(0)
}

// IsClosed 检查是否已关闭
func (m *MockPlatformMQ) IsClosed() bool {
	args := m.Called()
	return args.Bool(0)
}

// Cancel 取消消费者
func (m *MockPlatformMQ) Cancel(consumerTag string) error {
	args := m.Called(consumerTag)
	return args.Error(0)
}

// BindQueue 绑定队列
func (m *MockPlatformMQ) BindQueue(queueName, routingKey string) error {
	args := m.Called(queueName, routingKey)
	return args.Error(0)
}

// NewMockPlatformMQ 创建一个新的 MockPlatformMQ 实例
func NewMockPlatformMQ() *MockPlatformMQ {
	return &MockPlatformMQ{}
}

// 测试辅助方法

// GetPublishedMessages 获取发布的消息（用于测试验证）
func (m *MockPlatformMQ) GetPublishedMessages() []TestMessage {
	// 在mock模式下，返回空切片，因为实际的消息验证通过mock调用记录进行
	return []TestMessage{}
}

// GetConsumerCount 获取消费者数量（用于测试验证）
func (m *MockPlatformMQ) GetConsumerCount() int {
	// 在mock模式下，返回0，因为实际的消费者验证通过mock调用记录进行
	return 0
}

// GetCalls 获取调用记录（用于测试验证）
func (m *MockPlatformMQ) GetCalls(method string) []interface{} {
	// 返回mock的调用记录，每个调用作为一个整体
	var calls []interface{}
	for i := range m.Calls {
		call := &m.Calls[i]
		if call.Method == method {
			calls = append(calls, call.Arguments)
		}
	}
	return calls
}

// ResetCalls 重置调用记录（用于测试验证）
func (m *MockPlatformMQ) ResetCalls() {
	m.ExpectedCalls = nil
	m.Calls = nil
}

// 确保 MockPlatformMQ 实现了 PlatformMQ 接口
var _ PlatformMQ = (*MockPlatformMQ)(nil)
