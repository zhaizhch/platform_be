package errorhandling

import (
	"context"

	"bjuci/internal/common/codes"
	"bjuci/internal/common/errors"
	"bjuci/proto/demo/common"

	"google.golang.org/grpc"
	"google.golang.org/grpc/status"
)

// UnaryClientInterceptor 将common.ErrorResponse(proto message)转成RPCError
//
//	在客户端创建grpc连接时使用：
//	grpc.Dial(":10240", grpc.WithUnaryInterceptor(UnaryClientInterceptor()))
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
