package recovery

import (
	"context"
	"fmt"
	"os"
	"runtime"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"

	"github.com/grpc-ecosystem/go-grpc-middleware/logging/zap/ctxzap"
	grpc_recovery "github.com/grpc-ecosystem/go-grpc-middleware/recovery"
	"go.uber.org/zap"
	"google.golang.org/grpc"
)

// UnaryServerInterceptor returns a new unary server interceptor for panic recovery.
func UnaryServerInterceptor(log *zap.SugaredLogger, printStackTrace bool, returnStackTrace bool) grpc.UnaryServerInterceptor {
	recoveryHandlerFunc := BuildRecoveryHandlerFunc(log, returnStackTrace)
	return func(ctx context.Context, req interface{}, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (_ interface{}, err error) {
		panicked := true // to avoid `panic(nil)` which will return nil when recover

		defer func() {
			if r := recover(); r != nil || panicked {
				err = recoveryHandlerFunc(ctx, r)
				if printStackTrace {
					stack := make([]byte, 1024)
					n := runtime.Stack(stack, true)
					fmt.Fprintf(os.Stderr, "stack trace:\n%s", stack[:n])
					log.Errorf("stack trace:\n%s", stack[:n])
				}
			}
		}()

		resp, err := handler(ctx, req)
		panicked = false
		return resp, err
	}
}

func BuildRecoveryHandlerFunc(log *zap.SugaredLogger, returnStackTrace bool) grpc_recovery.RecoveryHandlerFuncContext {
	return func(ctx context.Context, p interface{}) (err error) {
		log.With(ctxzap.Extract(ctx)).Errorf("panic recovered: %v", p)
		if returnStackTrace {
			stack := make([]byte, 1024)
			n := runtime.Stack(stack, true)
			return errors.NewRPCErrorf(codes.UnknownInternalError, "panic recovered: %v\nstack trace:\n%s", p, stack[:n])
		}
		return errors.NewRPCErrorf(codes.UnknownInternalError, "panic recovered: %v", p)
	}
}
