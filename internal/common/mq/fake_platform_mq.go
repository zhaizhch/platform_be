package mq

import "go.uber.org/zap"

type (
	// FakePlatformMQ is fake implement for platform mq
	FakePlatformMQ struct {
		q chan []byte
	}
)

// NewFakePlatformMQ creates a FakePlatformMQ
func NewFakePlatformMQ() PlatformMQ {
	fmq := &FakePlatformMQ{
		q: make(chan []byte, 10000),
	}
	return fmq
}

// ConsumeTopic implements PlatformMQ.
func (f *FakePlatformMQ) ConsumeTopic(_ string, _ string, handler func([]byte) error) error {
	// Fake implementation just calls Consume
	return f.Consume("", handler)
}

// BindQueue implements PlatformMQ.
func (f *FakePlatformMQ) BindQueue(_ string, _ string) error {
	// Fake implementation does nothing
	return nil
}

// Cancel implements PlatformMQ.
func (f *FakePlatformMQ) Cancel(_ string) error {
	return nil
}

// Close implements PlatformMQ.
func (f *FakePlatformMQ) Close() error {
	close(f.q)
	return nil
}

// Consume implements PlatformMQ.
func (f *FakePlatformMQ) Consume(_ string, handler func([]byte) error) error {
	for msg := range f.q {
		err := handler(msg)
		if err != nil {
			zap.S().Errorf("Consume.Handler handle msg failed: %v", err)
		}
	}
	return nil
}

// IsClosed implements PlatformMQ.
func (f *FakePlatformMQ) IsClosed() bool {
	return false
}

// Publish implements PlatformMQ.
func (f *FakePlatformMQ) Publish(_ string, _ string, message []byte) error {
	f.q <- message
	return nil
}

// Reconnect implements PlatformMQ.
func (f *FakePlatformMQ) Reconnect() error {
	return nil
}

var _ PlatformMQ = new(FakePlatformMQ)
