package grpcdial

import (
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/interceptor/errorhandling"
	"gitlab.bjuci.io/platform-be/internal/common/interceptor/timeout"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// GrpcDialOptionParams grpc dial option config
type GrpcDialOptionParams struct {
	EnableTimeout bool
	Duration      time.Duration
}

// SetGrpcDialOptionParams set grpc dial option
func SetGrpcDialOptionParams(duration time.Duration) GrpcDialOptionParams {
	param := GrpcDialOptionParams{}
	if duration > 0 {
		param.EnableTimeout = true
		param.Duration = duration
	}
	return param
}

// GrpcDialOptions grpc dial option
func GrpcDialOptions(params GrpcDialOptionParams) []grpc.DialOption {
	var unaryClientInterceptor []grpc.UnaryClientInterceptor
	dialOptionList := []grpc.DialOption{
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithIdleTimeout(timeout.InfinityTimeout),
	}
	// set grpc timeout. default is 10s
	if params.EnableTimeout {
		var duration time.Duration
		if params.Duration > timeout.InfinityTimeout {
			duration = params.Duration
		} else {
			duration = timeout.DefaultTimeout
		}
		unaryClientInterceptor = append(unaryClientInterceptor, timeout.UnaryClientTimeoutInterceptor(duration))
	}
	unaryClientInterceptor = append(unaryClientInterceptor, errorhandling.UnaryClientInterceptor())
	dialOptionList = append(dialOptionList, grpc.WithChainUnaryInterceptor(unaryClientInterceptor...))
	return dialOptionList
}
