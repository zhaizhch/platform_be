package authn

import (
	"context"
	"strings"

	"github.com/grpc-ecosystem/go-grpc-middleware/logging/logrus/ctxlogrus"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/proto/platform/v1/common"

	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

// AuthDecider decides if we should do authn
type AuthDecider interface {
	ShouldAuth(ctx context.Context, fullMethodName string) bool
}

type headerGetter interface {
	GetHeader() *common.Header
}

// AuthFunc authentication function
type AuthFunc func(checkInfo types.CheckTokenInfo) (*types.TokenUser, error)

// UnaryServerInterceptor returns a new unary server interceptor for authentication.
func UnaryServerInterceptor(log *zap.SugaredLogger, authFunc AuthFunc) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req interface{}, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (resp interface{}, err error) {
		if strings.HasPrefix(info.FullMethod, "/grpc.health.v1.Health/") {
			return handler(ctx, req)
		}

		logger := log.With(ctxlogrus.Extract(ctx).Data)

		if decider, ok := info.Server.(AuthDecider); ok {
			if shouldAuth := decider.ShouldAuth(ctx, info.FullMethod); !shouldAuth {
				logger.Infof("skip to authenticate: %+v", info.FullMethod)
				return handler(ctx, req)
			}
		}

		headerGetter, ok := req.(headerGetter)
		if !ok {
			return nil, errors.NewRPCErrorf(codes.Unauthenticated, "request message must have common header: platform.v1.common.Header")
		}

		header := headerGetter.GetHeader()
		if header == nil {
			return nil, errors.NewRPCErrorf(codes.Unauthenticated, "request.header must be initialized in request message ")
		}

		token := header.GetToken()
		if len(token) == 0 {
			return nil, errors.NewRPCErrorf(codes.Unauthenticated, "request.header.token is required")
		}
		// auth
		checkInfo := types.CheckTokenInfo{
			XForwardedFor: header.GetXForwardedFor(),
			Token:         token,
		}
		user, err := authFunc(checkInfo)
		if err != nil {
			logger.Errorf("failed to authenticate: %v", err)
			return nil, errors.NewRPCErrorf(codes.Unauthenticated, "unauthenticated: %v", err)
		}
		// set user to request.header.user
		header.User = &common.User{Id: user.ID, Alias: user.Alias}
		logger.Infof("succeeded to authenticate: %+v", user)

		resp, err = handler(ctx, req)
		{
			err := grpc.SendHeader(ctx, metadata.Pairs("token", user.NewToken))
			if err != nil {
				return nil, errors.NewRPCErrorf(codes.UnknownIntervalError, "failed to append response grpc header: %v", err)
			}
		}
		return resp, err
	}
}
