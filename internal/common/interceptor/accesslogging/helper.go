package accesslogging

import (
	"context"
	"time"
)

// DurationToField returns key value pair for call duration
func DurationToField(duration time.Duration) (key string, value interface{}) {
	return "grpc.duration", duration.String() // example: grpc.duration=10ms
}

// ServerPayloadLoggingDecider decides whether to log the server-side request/response payloads
func ServerPayloadLoggingDecider(ctx context.Context, fullMethodName string, servingObject interface{}) bool {
	return true
}
