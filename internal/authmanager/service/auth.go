// Package service implements gRPC services for user management.
package service

import (
	"context"
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/authmanager/manager"
	"gitlab.bjuci.io/platform-be/internal/common/server"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/service"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/authmanager"
	pbpmc "gitlab.bjuci.io/platform-be/proto/aipilot/v2/projectmanager"

	"github.com/prometheus/client_golang/prometheus"
	"google.golang.org/grpc"
	"gorm.io/gorm"
)

// AuthManagerService implements the gRPC service for user management.
type AuthManagerService struct {
	server.PlatformServiceBase
	pb.UnimplementedAuthServiceServer

	authManager *manager.AuthManager
}

// CollectMetrics collect metrics related func
func (s *AuthManagerService) CollectMetrics() []prometheus.Collector {
	return []prometheus.Collector{}
}

// AttachToServer binds AddService with a grpc server.
func (s *AuthManagerService) AttachToServer(server *grpc.Server) {
	pb.RegisterAuthServiceServer(server, s)
}

// ServiceName returns the service name of AddService.
func (s *AuthManagerService) ServiceName() string {
	return "AuthManagerService"
}

// NewAuthManagerService  create a new auth-manager service
func NewAuthManagerService(db *gorm.DB, pmcClient pbpmc.PMCServiceClient) (server.PlatformService, error) {
	authManager := manager.NewAuthManager(db, pmcClient)
	if authManager == nil {
		panic(fmt.Errorf("failed to create AuthManager instance"))
	}

	iamAPISrv := service.New(db)
	if err := iamAPISrv.LoadBuildInRolePermissions(); err != nil {
		panic(fmt.Errorf("failed to load build-in roles and permissions"))
	}

	return &AuthManagerService{
		authManager: authManager,
	}, nil
}

// CreateUser creates a new user.
func (s *AuthManagerService) CreateUser(
	ctx context.Context,
	req *pb.CreateUserRequest,
) (*pb.UserBasicInfo, error) {
	userID, _, _, traceID := types.GetHeaderInfo(req.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)
	resp, err := s.authManager.CreateUser(req)
	if err != nil {
		logger.Errorf("failed to create user: %v", err)
		return nil, err
	}

	return resp, nil
}

// UpdateUser updates an existing user's information.
func (s *AuthManagerService) UpdateUser(
	ctx context.Context,
	req *pb.UpdateUserRequest,
) (*common.SuccessResponse, error) {
	userID, _, _, traceID := types.GetHeaderInfo(req.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)

	err := s.authManager.UpdateUser(req)
	if err != nil {
		logger.Errorf("failed to update user: %v", err)
		return nil, err
	}
	return &common.SuccessResponse{}, nil
}

// UpdateUserGlobalRole updates the global role assigned to a user.
func (s *AuthManagerService) UpdateUserGlobalRole(
	ctx context.Context,
	req *pb.UpdateUserRolesRequest,
) (*common.SuccessResponse, error) {
	userID, _, _, traceID := types.GetHeaderInfo(req.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)

	err := s.authManager.UpdateUserGlobalRole(req)
	if err != nil {
		logger.Errorf("failed to update user global roles: %v", err)
		return nil, err
	}
	return &common.SuccessResponse{}, nil
}

// DeleteUser removes a user from the system.
func (s *AuthManagerService) DeleteUser(
	ctx context.Context,
	req *pb.DeleteUserRequest,
) (*common.SuccessResponse, error) {
	userID, _, _, traceID := types.GetHeaderInfo(req.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)

	err := s.authManager.DeleteUser(ctx, req)
	if err != nil {
		logger.Errorf("failed to delete user: %v", err)
		return nil, err
	}
	return &common.SuccessResponse{}, nil
}

// BlockUser block a user in the system.
func (s *AuthManagerService) BlockUser(
	ctx context.Context,
	req *pb.UpdateUserStatusRequest,
) (*common.SuccessResponse, error) {
	userID, _, _, traceID := types.GetHeaderInfo(req.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)

	err := s.authManager.BlockUser(req)
	if err != nil {
		logger.Errorf("failed to bolck user: %v", err)
		return nil, err
	}
	return &common.SuccessResponse{}, nil
}

// UnBlockUser unblock a user in the system.
func (s *AuthManagerService) UnBlockUser(
	ctx context.Context,
	req *pb.UpdateUserStatusRequest,
) (*common.SuccessResponse, error) {
	userID, _, _, traceID := types.GetHeaderInfo(req.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)

	err := s.authManager.UnBlockUser(req)
	if err != nil {
		logger.Errorf("failed to unblock user: %v", err)
		return nil, err
	}
	return &common.SuccessResponse{}, nil
}
