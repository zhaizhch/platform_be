package authmanager

import (
	"context"
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/auth"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/components"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/interceptor/authn"
	"gitlab.bjuci.io/platform-be/internal/common/server"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/service"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/authmanager"

	"github.com/prometheus/client_golang/prometheus"
	"google.golang.org/grpc"
)

// PlatformAuthService struct.
type PlatformAuthService struct {
	server.PlatformServiceBase

	pb.UnimplementedAuthServiceServer

	iamService service.IAMService
}

// NewPlatformAuthService just empty for now.
func NewPlatformAuthService(components components.PlatformComponents) (*PlatformAuthService, error) {
	return &PlatformAuthService{
		iamService: service.New(components.GetDB()),
	}, nil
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
func (s *PlatformAuthService) GetAuthToken(
	ctx context.Context,
	request *pb.GetTokenRequest,
) (reply *pb.UserToken, err error) {
	_ = ctx
	respType := request.ResponseType
	if respType == "" {
		// by default, generate JWT
		respType = authn.JWTToken
	}

	// get the valid seconds from specified string
	// when validSeconds=0, will use default value
	validSeconds := 0
	if request.ValidPeriod != "" {
		// GetValidSeconds will return formatted rpc error
		seconds, err := authn.GetValidSeconds(request.ValidPeriod)
		if err != nil {
			return nil, errors.NewRPCError(codes.BadValidPeriod, fmt.Sprintf("detail: %s", err.Error()))
		}
		validSeconds = seconds
	}

	switch respType {
	case authn.APIKey:
		// TODO - lxj add APIKey part
	case authn.JWTToken:
		token, expire, err := auth.GetJWT(request.Header.User.Id, request.Header.User.Username, validSeconds)
		if err != nil {
			return nil, errors.NewRPCError(codes.FailGenerateJWT, fmt.Sprintf("detail: %s", err.Error()))
		}
		return &pb.UserToken{
			ExpiredTime: expire,
			JwtToken:    token,
		}, nil
	}

	return &pb.UserToken{}, nil
}

// Login
func (s *PlatformAuthService) Login(ctx context.Context, in *common.Header) (*pb.LoginResponse, error) {
	return &pb.LoginResponse{}, nil
}

// RefreshToken
func (s *PlatformAuthService) RefreshToken(ctx context.Context, in *common.Header) (*pb.UserToken, error) {
	return &pb.UserToken{}, nil
}

// DeleteAPIKey
func (s *PlatformAuthService) DeleteAPIKey(
	ctx context.Context,
	in *pb.DeleteAPIKeyRequest,
) (*common.SuccessResponse, error) {
	_ = ctx
	_ = in
	return &common.SuccessResponse{}, nil
}

// CreateTaskAPIKey
func (s *PlatformAuthService) CreateTaskAPIKey(
	ctx context.Context,
	in *pb.CreateTaskAPIKeyRequest,
) (*pb.TaskAPIKeyResponse, error) {
	_ = ctx
	_ = in
	return &pb.TaskAPIKeyResponse{}, nil
}

// DeleteTaskAPIKey
func (s *PlatformAuthService) DeleteTaskAPIKey(
	ctx context.Context,
	in *pb.DeleteTaskAPIKeyRequest,
) (*common.SuccessResponse, error) {
	_ = ctx
	_ = in
	return &common.SuccessResponse{}, nil
}

// GetTaskAPIKey
func (s *PlatformAuthService) GetTaskAPIKey(
	ctx context.Context,
	in *pb.GetTaskAPIKeyRequest,
) (*pb.TaskAPIKeyResponse, error) {
	_ = ctx
	_ = in
	return &pb.TaskAPIKeyResponse{}, nil
}

// VerifyPermissions
func (s *PlatformAuthService) VerifyPermissions(
	ctx context.Context,
	in *pb.VerifyPermissionsRequest,
) (*pb.VerifyPermissionsResponse, error) {
	_ = ctx
	_ = in
	return &pb.VerifyPermissionsResponse{}, nil
}

// GetPermissions
func (s *PlatformAuthService) GetPermissions(
	ctx context.Context,
	in *pb.GetPermissionsRequest,
) (*pb.PermissionInfoList, error) {
	_ = ctx
	_ = in
	return &pb.PermissionInfoList{}, nil
}

// GetRoles
func (s *PlatformAuthService) GetRoles(ctx context.Context, in *pb.GetRolesRequest) (*pb.RoleInfoList, error) {
	return &pb.RoleInfoList{}, nil
}

// GetRolePermissions
func (s *PlatformAuthService) GetRolePermissions(
	ctx context.Context,
	in *pb.GetRolePermissionRequest,
) (*pb.PermissionInfoList, error) {
	_ = ctx
	_ = in
	return &pb.PermissionInfoList{}, nil
}

// CreateUser
func (s *PlatformAuthService) CreateUser(ctx context.Context, in *pb.CreateUserRequest) (*pb.UserBasicInfo, error) {
	return &pb.UserBasicInfo{}, nil
}

// GetUserList
func (s *PlatformAuthService) GetUserList(
	ctx context.Context,
	in *pb.GetUserListRequest,
) (*pb.UserBasicInfoList, error) {
	_ = ctx
	_ = in
	return &pb.UserBasicInfoList{}, nil
}

// GetUser
func (s *PlatformAuthService) GetUser(ctx context.Context, in *pb.GetUserRequest) (*pb.UserDetailInfo, error) {
	return &pb.UserDetailInfo{}, nil
}

// UpdateUser
func (s *PlatformAuthService) UpdateUser(
	ctx context.Context,
	in *pb.UpdateUserRequest,
) (*common.SuccessResponse, error) {
	_ = ctx
	_ = in
	return &common.SuccessResponse{}, nil
}

// UpdateUserGlobalRole
func (s *PlatformAuthService) UpdateUserGlobalRole(
	ctx context.Context,
	in *pb.UpdateUserRolesRequest,
) (*common.SuccessResponse, error) {
	_ = ctx
	_ = in
	return &common.SuccessResponse{}, nil
}

// DeleteUser
func (s *PlatformAuthService) DeleteUser(
	ctx context.Context,
	in *pb.DeleteUserRequest,
) (*common.SuccessResponse, error) {
	_ = ctx
	_ = in
	return &common.SuccessResponse{}, nil
}
