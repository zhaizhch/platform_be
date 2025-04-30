package clusterhandling

import (
	"context"
	"strings"

	"bjuci/internal/common/types"
	"bjuci/proto/demo/common"
	"google.golang.org/grpc"
)

// UnaryServerInterceptor interceptor to get cluster info
func UnaryServerInterceptor(GetFunc func(id types.UUID) error) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req interface{}, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (resp interface{}, err error) {
		if strings.HasPrefix(info.FullMethod, "/grpc.health.v1.Health/") {
			return handler(ctx, req)
		}
		headerGetter, ok := req.(interface {
			GetHeader() *common.Header
		})
		if !ok {
			return handler(ctx, req)
		}

		header := headerGetter.GetHeader()
		if header == nil {
			return handler(ctx, req)
		}

		c := header.GetContext()
		if c == nil {
			return handler(ctx, req)
		}

		return handler(ctx, req)
	}
}
