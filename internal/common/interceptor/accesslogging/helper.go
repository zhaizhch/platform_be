package accesslogging

import (
	"context"
	"time"

	"go.uber.org/zap/zapcore"
)

// DurationToField returns key value pair for call duration
func DurationToField(duration time.Duration) zapcore.Field {
	return zapcore.Field{
		Key:    "grpc.duration",
		Type:   zapcore.DurationType,
		String: duration.String(),
	} // example: grpc.duration=10ms
}

// ServerPayloadLoggingDecider decides whether to log the server-side request/response payloads
func ServerPayloadLoggingDecider(ctx context.Context, fullMethodName string, servingObject interface{}) bool {
	return true
}
