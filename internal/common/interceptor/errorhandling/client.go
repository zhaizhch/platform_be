// Package errorhandling provides error handling interceptors for gRPC services.
package errorhandling

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	"google.golang.org/grpc"
	"google.golang.org/grpc/status"
)

// UnaryClientInterceptor 将common.ErrorResponse(proto message)转成RPCError
func UnaryClientInterceptor() grpc.UnaryClientInterceptor {
	return func(ctx context.Context, method string, req, reply interface{}, cc *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {
		err := invoker(ctx, method, req, reply, cc, opts...)
		if err == nil {
			return nil
		}
		s, ok := status.FromError(err)
		if !ok {
			return err
		}
		for _, detail := range s.Details() {
			if errResp, ok := detail.(*common.ErrorResponse); ok {
				return errors.NewRPCError(codes.NewCode(errResp.Code, errResp.Reason, s.Code()), errResp.Message)
			}
		}
		return err
	}
}
