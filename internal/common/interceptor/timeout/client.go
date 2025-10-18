// Package timeout provides timeout interceptors for gRPC services.
package timeout

import (
	"context"
	"time"

	"google.golang.org/grpc"
)

const (
	// DefaultTimeout = 30 * time.Second
	DefaultTimeout = 30 * time.Second

	// DefaultTimeoutKey key
	DefaultTimeoutKey = "timeout"

	// InfinityTimeout = 0 * time.Second
	InfinityTimeout = 0 * time.Second
)

// UnaryClientTimeoutInterceptor returns a UnaryClientInterceptor that sets a timeout on the context
func UnaryClientTimeoutInterceptor(timeout time.Duration) grpc.UnaryClientInterceptor {
	return func(ctx context.Context, method string, req, reply interface{}, cc *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {
		if ctx.Value(DefaultTimeoutKey) != nil {
			timeout = ctx.Value(DefaultTimeoutKey).(time.Duration)
		}
		ctx, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()

		// 进行实际的 gRPC 调用
		return invoker(ctx, method, req, reply, cc, opts...)
	}
}
