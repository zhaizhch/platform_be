// Package authn provides authentication interceptors for gRPC services.
package authn

import (
	"context"
	"strings"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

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
func UnaryServerInterceptor(authFunc AuthFunc) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req interface{}, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (resp interface{}, err error) {
		if strings.HasPrefix(info.FullMethod, "/grpc.health.v1.Health/") {
			return handler(ctx, req)
		}

		if decider, ok := info.Server.(AuthDecider); ok {
			if shouldAuth := decider.ShouldAuth(ctx, info.FullMethod); !shouldAuth {
				zap.S().Infof("skip to authenticate: %+v", info.FullMethod)
				return handler(ctx, req)
			}
		}

		headerGetter, ok := req.(headerGetter)
		if !ok {
			return nil, errors.NewRPCErrorf(
				codes.Unauthenticated,
				"request message must have common header: platform.v1.common.Header",
			)
		}

		header := headerGetter.GetHeader()
		if header == nil {
			return nil, errors.NewRPCErrorf(
				codes.Unauthenticated,
				"request.header must be initialized in request message ",
			)
		}
		userID, _, _, traceID := types.GetHeaderInfo(header)
		ctx = trace.SetTraceInfo(ctx, traceID, userID)
		logger := trace.GetLogger(ctx)

		token := header.GetToken()
		if token == "" {
			logger.Error("request.header.token is empty")
			return nil, errors.NewRPCErrorf(codes.Unauthenticated, "request.header.token is required")
		}
		// auth
		checkInfo := types.CheckTokenInfo{
			XForwardedFor: header.GetXForwardedFor(),
			Token:         token,
		}
		user, rpcErr := authFunc(checkInfo)
		if rpcErr != nil {
			logger.Errorf("failed to authenticate: %v", rpcErr)
			return nil, rpcErr
		}
		// set auth type to context
		ctx = types.SetAuthInfo(ctx, user.AuthInfo)
		// set user to request.header.user
		header.User = &common.User{Id: user.ID, Username: user.Username}
		if user.Username == api.ServiceTokenUserName {
			header.User.IsServiceUser = true
		}
		resp, err = handler(ctx, req)
		{
			err := grpc.SendHeader(ctx, metadata.Pairs("token", user.NewToken))
			if err != nil {
				logger.Errorf("failed to send response grpc header: %v", err)
				return nil, errors.NewRPCErrorf(
					codes.UnknownInternalError,
					"failed to append response grpc header: %v",
					err,
				)
			}
		}
		return resp, err
	}
}
