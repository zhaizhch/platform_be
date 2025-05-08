package recovery

import (
	"context"
	"fmt"
	"os"
	"runtime"

	"compass/internal/common/codes"
	"compass/internal/common/errors"

	"github.com/grpc-ecosystem/go-grpc-middleware/logging/logrus/ctxlogrus"
	grpc_recovery "github.com/grpc-ecosystem/go-grpc-middleware/recovery"
	"github.com/sirupsen/logrus"
	"google.golang.org/grpc"
)

// UnaryServerInterceptor returns a new unary server interceptor for panic recovery.
func UnaryServerInterceptor(entry *logrus.Entry, printStackTrace bool) grpc.UnaryServerInterceptor {
	recoveryHandlerFunc := BuildRecoveryHandlerFunc(entry)
	return func(ctx context.Context, req interface{}, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (_ interface{}, err error) {
		panicked := true // to avoid `panic(nil)` which will return nil when recover

		defer func() {
			if r := recover(); r != nil || panicked {
				err = recoveryHandlerFunc(ctx, r)
				if printStackTrace {
					stack := make([]byte, 1024)
					n := runtime.Stack(stack, true)
					fmt.Fprintf(os.Stderr, "stack trace:\n%s", stack[:n])
					entry.Errorf("stack trace:\n%s", stack[:n])
				}
			}
		}()

		resp, err := handler(ctx, req)
		panicked = false
		return resp, err
	}
}

// BuildRecoveryHandlerFunc build RecoveryHandlerFuncContext
func BuildRecoveryHandlerFunc(entry *logrus.Entry) grpc_recovery.RecoveryHandlerFuncContext {
	return func(ctx context.Context, p interface{}) (err error) {
		logEntry := entry.WithFields(ctxlogrus.Extract(ctx).Data)
		logEntry.Errorf("panic recovered: %v", p)
		return errors.NewRPCErrorf(codes.UnknownIntervalError, "panic recovered: %v", p)
	}
}
