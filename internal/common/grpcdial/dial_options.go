// Package grpcdial provides gRPC dial options and configuration.
package grpcdial

import (
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/interceptor/errorhandling"
	"gitlab.bjuci.io/platform-be/internal/common/interceptor/timeout"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// OptionParams grpc dial option config
type OptionParams struct {
	EnableTimeout bool
	Duration      time.Duration
}

// SetOptionParams set grpc dial option
func SetOptionParams(duration time.Duration) OptionParams {
	param := OptionParams{}
	if duration > 0 {
		param.EnableTimeout = true
		param.Duration = duration
	}
	return param
}

// Options grpc dial option
func Options(params OptionParams) []grpc.DialOption {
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
