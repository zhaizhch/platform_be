package authmanager

import (
	"context"
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/auth"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/interceptor/authn"
	"gitlab.bjuci.io/platform-be/internal/common/server"
	pb "gitlab.bjuci.io/platform-be/proto/platform/v1/platformcenter/authmanager"

	"github.com/prometheus/client_golang/prometheus"
	"google.golang.org/grpc"
)

// PlatformAuthService struct.
type PlatformAuthService struct {
	server.PlatformServiceBase

	pb.UnimplementedAuthServiceServer
}

// NewPlatformAuthService just empty for now.
func NewPlatformAuthService() (*PlatformAuthService, error) {
	return &PlatformAuthService{}, nil
}

// CollectMetrics just empty for now.
func (s *PlatformAuthService) CollectMetrics() []prometheus.Collector {
	return []prometheus.Collector{}
}

// AttachToServer binds AddService with a grpc server.
func (s *PlatformAuthService) AttachToServer(server *grpc.Server) {
	pb.RegisterAuthServiceServer(server, s)
}

// ServiceName returns the service name of AddService.
func (s *PlatformAuthService) ServiceName() string {
	return "PlatformAuthService"
}

// GetServiceHandlerRegisterFn returns the function of bind the service as a grpc-gateway.
func (s *PlatformAuthService) GetServiceHandlerRegisterFn() server.ServiceHandlerRegisterFn {
	return pb.RegisterAuthServiceHandler
}

// GetAuthToken function.
// get the JWT or APIKey based on request
// only JWT is supported now
func (s *PlatformAuthService) GetAuthToken(ctx context.Context, request *pb.GetTokenRequest) (reply *pb.GetTokenResponse, err error) {

	respType := request.ResponseType
	if respType == "" {
		//by default, generate JWT
		respType = authn.JWT_TOKEN
	}

	//get the valid seconds from specified string
	//when validSeconds=0, will use default value
	validSeconds := 0
	if request.ValidPeriod != "" {
		//GetValidSeconds will return formatted rpc error
		seconds, err := authn.GetValidSeconds(request.ValidPeriod)
		if err != nil {
			return nil, errors.NewRPCError(codes.BadValidPeriod, fmt.Sprintf("detail: %s", err.Error()))
		}
		validSeconds = seconds
	}

	switch respType {
	case authn.API_KEY:
		//TODO - lxj add APIKey part
	case authn.JWT_TOKEN:
		token, expire, err := auth.GetJWT(request.Header.User.Id, request.Header.User.Username, validSeconds)
		if err != nil {
			return nil, errors.NewRPCError(codes.FailGenerateJWT, fmt.Sprintf("detail: %s", err.Error()))
		}
		return &pb.GetTokenResponse{
			ExpireTime: expire,
			JwtToken:   token,
		}, nil
	}

	return &pb.GetTokenResponse{}, nil
}
