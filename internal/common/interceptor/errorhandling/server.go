package errorhandling

import (
	"context"

	"bjuci/internal/common/errors"
	"bjuci/proto/demo/common"

	"google.golang.org/grpc"
	"google.golang.org/grpc/status"
)

// UnaryServerInterceptor 将RPCError转成common.ErrorResponse(proto message)
//
//	在服务端创建grpc server时使用：
//	grpc.NewServer(grpc.UnaryInterceptor(UnaryServerInterceptor()))
func UnaryServerInterceptor() grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req interface{}, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (resp interface{}, err error) {
		resp, err = handler(ctx, req)
		if err == nil { // no error
			return resp, nil
		}
		if rpcError, ok := err.(errors.RPCError); ok { // RPCError
			s := status.New(rpcError.RPCCode, rpcError.Error())
			if s, serr := s.WithDetails(&common.ErrorResponse{
				Code:    rpcError.Code,
				Reason:  rpcError.Reason,
				Message: rpcError.Message,
			}); serr == nil {
				return resp, s.Err()
			}
		}
		return resp, err
	}
}
