// Package authmanager implements the platform auth service.
package authmanager

import (
	"context"
	nativeerr "errors"
	"fmt"
	"time"

	apicommon "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/auth"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/components"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/grpcdial"
	"gitlab.bjuci.io/platform-be/internal/common/interceptor/authn"
	"gitlab.bjuci.io/platform-be/internal/common/interceptor/timeout"
	"gitlab.bjuci.io/platform-be/internal/common/server"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/dbmodel"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/internalapi"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/service"
	internalapipm "gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/internalapi"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/authmanager"

	"github.com/prometheus/client_golang/prometheus"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"gorm.io/gorm"
)

// PlatformAuthService struct.
type PlatformAuthService struct {
	server.PlatformServiceBase

	pb.UnimplementedAuthServiceServer

	authClient pb.AuthServiceClient

	iamService    service.IAMService
	apiKeyService service.APIKeyInterface
	db            *gorm.DB
	iamDB         dbmodel.IAMDB
}

// NewPlatformAuthService just empty for now.
func NewPlatformAuthService(
	authManagerEndpoint string,
	components components.PlatformComponents,
) (*PlatformAuthService, error) {
	iam := service.New(components.GetDB())

	// create grpc client connection to internal auth-manager controller
	conn, err := grpc.NewClient(
		authManagerEndpoint,
		grpcdial.Options(grpcdial.SetOptionParams(timeout.InfinityTimeout))...,
	)
	if err != nil {
		return nil, err
	}

	svc := &PlatformAuthService{
		iamService:    iam,
		authClient:    pb.NewAuthServiceClient(conn),
		apiKeyService: service.NewAPIKeyService(components.GetDB()),
		db:            components.GetDB(),
		iamDB:         dbmodel.NewIAMDB(),
	}
	// keep track of downward connection
	svc.AddDownwardClientConn("auth-manager", conn)
	return svc, nil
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
func (s *PlatformAuthService) GetAuthToken(
	ctx context.Context,
	request *pb.GetTokenRequest,
) (reply *pb.UserToken, err error) {
	_ = ctx
	respType := request.ResponseType
	if respType == "" {
		// by default, generate JWT
		respType = types.JWTToken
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
	case types.APIKey:
		keyData, err := s.apiKeyService.GenerateAPIKey(ctx,
			request.Header.User.Username, request.Header.User.Id, request)
		if err != nil {
			return nil, errors.NewRPCError(
				codes.FailedGenerateAPIKey, fmt.Sprintf("detail: %s", err.Error()))
		}
		return &pb.UserToken{
			ExpiredTime: keyData.ExpireTime,
			ApiKey:      keyData.Key,
			KeyId:       keyData.KeyID.String(),
		}, nil
	case types.JWTToken:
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

// Login login
func (s *PlatformAuthService) Login(ctx context.Context, in *pb.LoginRequest) (*pb.LoginResponse, error) {
	authInfo := types.GetAuthInfo(ctx)
	if authInfo == nil {
		return nil, errors.NewRPCError(codes.Unauthenticated, "no auth info found in context")
	}
	return &pb.LoginResponse{
		UserId:      in.GetHeader().GetUser().GetId(),
		UserName:    in.GetHeader().GetUser().GetUsername(),
		ExpiredTime: authInfo.ExpiredAt,
	}, nil
}

// RefreshToken refresh token
func (s *PlatformAuthService) RefreshToken(ctx context.Context, in *pb.LoginRequest) (*pb.UserToken, error) {
	authInfo := types.GetAuthInfo(ctx)
	if authInfo == nil {
		return nil, errors.NewRPCError(codes.Unauthenticated, "no auth info found in context")
	}
	switch authInfo.AuthType {
	case types.JWTToken:
		token, expire, err := auth.GetJWT(in.GetHeader().User.Id, in.GetHeader().User.Username, 0)
		if err != nil {
			return nil, errors.NewRPCError(codes.FailedRefreshJWT, fmt.Sprintf("detail: %s", err.Error()))
		}
		return &pb.UserToken{
			ExpiredTime: expire,
			JwtToken:    token,
		}, nil
	case types.APIKey:
		// API Key does not support refresh
		keyForUser, expiredTime, err := s.apiKeyService.RefreshAPIKey(ctx, service.KeyRefreshData{
			KeyID:    authInfo.KeyID,
			UserName: in.GetHeader().User.Username,
			UserID:   in.GetHeader().User.Id,
		})
		if err != nil {
			return nil, errors.NewRPCError(codes.FailedRefreshAPIKey, fmt.Sprintf("detail: %s", err.Error()))
		}
		return &pb.UserToken{
			ExpiredTime: expiredTime,
			KeyId:       authInfo.KeyID.String(),
			ApiKey:      keyForUser,
		}, nil
	default:
		return nil, errors.NewRPCErrorf(codes.InvalidAuthType, "invalid auth type(%v) for refresh", authInfo.AuthType)
	}
}

// DeleteAPIKey delete apikey
func (s *PlatformAuthService) DeleteAPIKey(
	ctx context.Context,
	in *pb.DeleteAPIKeyRequest,
) (*common.SuccessResponse, error) {
	log := trace.GetLogger(ctx)
	// 鉴权，平台管理员可以删除所有人的，其余成员只能删除自己的
	keyData, err := s.apiKeyService.QueryAPIKeyWithID(ctx, types.MustParseUUID(in.KeyId))
	if err != nil {
		return nil, err
	}
	if keyData.UserID != in.Header.User.Id && !internalapi.IsGlobalAdmin(s.db, in.Header.User.Id) {
		log.Errorf("user %d has no permission to delete api key %s", in.Header.User.Id, in.KeyId)
		return nil, errors.NewRPCError(codes.PermissionDenied, "user has no permission to delete api key")
	}
	err = s.apiKeyService.DeleteAPIKey(ctx, types.MustParseUUID(in.KeyId))
	if err != nil && !nativeerr.Is(err, gorm.ErrRecordNotFound) {
		log.Errorf("delete api key failed, err: %v", err)
		return nil, errors.NewRPCError(codes.FailedDeleteAPIKey, "delete api key failed")
	}
	return &common.SuccessResponse{
		Id: in.KeyId,
	}, nil
}

// ListAPIKey list apikey
func (s *PlatformAuthService) ListAPIKey(ctx context.Context,
	in *pb.ListAPIKeyRequest,
) (*pb.ListAPIKeyResponse, error) {
	total, keyDatas, err := s.apiKeyService.ListAPIKeys(ctx, in.Header.User.Id, in.Paging)
	if err != nil {
		return nil, err
	}
	apiKeyList := make([]*pb.ApiKeyInfo, 0, len(keyDatas))
	for _, key := range keyDatas {
		apiKeyList = append(apiKeyList, &pb.ApiKeyInfo{
			Id:          key.ID.String(),
			Description: key.Description,
			CreatedTime: key.CreatedAt.Unix(),
			ExpiredTime: key.ExpireTime,
			ValidPeriod: key.ValidPeriod,
			Key:         fmt.Sprintf("%s#%s", key.ID.String(), key.Key),
		})
	}
	return &pb.ListAPIKeyResponse{
		Paging: &common.PagingInfo{
			PageSize: in.Paging.PageSize,
			Page:     in.Paging.Page,
			Total:    total,
		},
		Items: apiKeyList,
	}, nil
}

// CreateTaskAPIKey create task apikey
func (s *PlatformAuthService) CreateTaskAPIKey(
	ctx context.Context,
	in *pb.CreateTaskAPIKeyRequest,
) (*pb.TaskAPIKeyResponse, error) {
	log := trace.GetLogger(ctx)
	keyData, err := s.apiKeyService.GenerateTaskAPIKey(ctx, in.Header.User.Username, in.Header.User.Id, in)
	if err != nil {
		log.Errorf("create task api key failed, err: %v", err)
		return nil, errors.NewRPCError(codes.FailedGenerateTaskAPIKey, "create task api key failed")
	}
	return &pb.TaskAPIKeyResponse{
		Id:          keyData.KeyID.String(),
		TaskApiKey:  keyData.Key,
		ExpiredTime: keyData.ExpireTime,
	}, nil
}

// DeleteTaskAPIKey delete task apikey
func (s *PlatformAuthService) DeleteTaskAPIKey(
	ctx context.Context,
	in *pb.DeleteTaskAPIKeyRequest,
) (*common.SuccessResponse, error) {
	log := trace.GetLogger(ctx)
	err := s.apiKeyService.DelTaskAPIKey(ctx, types.MustParseUUID(in.TaskId))
	if err != nil && !nativeerr.Is(err, gorm.ErrRecordNotFound) {
		log.Errorf("delete task api key failed, err: %v", err)
		return nil, errors.NewRPCError(codes.FailedDeleteTaskAPIKey, "delete task api key failed")
	}
	return &common.SuccessResponse{
		Id: in.TaskId,
	}, nil
}

// GetTaskAPIKey get task apikey
func (s *PlatformAuthService) GetTaskAPIKey(
	ctx context.Context,
	in *pb.GetTaskAPIKeyRequest,
) (*pb.TaskAPIKeyResponse, error) {
	log := trace.GetLogger(ctx)
	keyData, err := s.apiKeyService.QueryTaskAPIKey(ctx, types.MustParseUUID(in.TaskId))
	if err != nil {
		log.Errorf("get task api key failed, err: %v", err)
		return nil, errors.NewRPCError(codes.FailedGetTaskAPIKey, "get task api key failed")
	}
	return &pb.TaskAPIKeyResponse{
		Id:          keyData.KeyID.String(),
		TaskApiKey:  keyData.Key,
		ExpiredTime: keyData.ExpireTime,
	}, nil
}

// VerifyPermissions verify permissions
func (s *PlatformAuthService) VerifyPermissions(
	ctx context.Context,
	in *pb.VerifyPermissionsRequest,
) (*pb.VerifyPermissionsResponse, error) {
	_ = ctx
	_ = in
	return &pb.VerifyPermissionsResponse{}, nil
}

// GetPermissions get permissions by name
func (s *PlatformAuthService) GetPermissions(
	ctx context.Context,
	in *pb.GetPermissionsRequest,
) (*pb.PermissionInfoList, error) {
	// 只有平台管理员拥有权限
	if !internalapi.IsGlobalAdmin(s.db, in.Header.User.Id) {
		zap.S().Errorf("user %d has no permission to get permissions", in.Header.User.Id)
		return nil, errors.NewRPCError(codes.PermissionDenied, "user has no permission to get permissions")
	}
	_ = ctx
	return s.iamService.GetPermissions(in)
}

// GetRoles get roles by name and type
func (s *PlatformAuthService) GetRoles(ctx context.Context, in *pb.GetRolesRequest) (*pb.RoleInfoList, error) {
	// 相应的管理员拥有权限
	permission, err := s.auth(in.GetHeader().GetContext(), in.RoleType, in.Header.User.Id)
	if err != nil {
		return nil, err
	}
	if !permission {
		return nil, errors.NewRPCError(codes.PermissionDenied, "user has no permission to get roles")
	}
	_ = ctx
	return s.iamService.GetRoles(&api.RoleQuery{
		Paging:          types.NewPagingFromRequest(in.Page),
		RoleName:        in.RoleName,
		RoleType:        in.RoleType,
		ListPermissions: in.ListPermissions,
	})
}

// GetRolePermissions get role permissions
func (s *PlatformAuthService) GetRolePermissions(
	ctx context.Context,
	in *pb.GetRolePermissionRequest,
) (*pb.PermissionInfoList, error) {
	// 1. get role info by role id, get role type
	roles, err := s.iamService.GetRoles(&api.RoleQuery{
		RoleID: in.RoleId,
	})
	if err != nil {
		return nil, err
	}
	if len(roles.RoleInfoList) == 0 {
		zap.S().Errorf("role %d not found", in.RoleId)
		return nil, errors.NewRPCErrorf(codes.FailedQueryRoles, "role %d not found", in.RoleId)
	}
	roleType := roles.RoleInfoList[0].RoleType
	// 2. check user has view role permission
	permission, err := s.auth(in.GetHeader().GetContext(), roleType, in.Header.User.Id)
	if err != nil {
		return nil, err
	}
	if !permission {
		return nil, errors.NewRPCError(codes.PermissionDenied,
			"user has no permission to get role's permissions")
	}
	_ = ctx
	return s.iamService.GetRolePermissions(in.RoleId)
}

// CreateUser create user
func (s *PlatformAuthService) CreateUser(ctx context.Context, in *pb.CreateUserRequest) (*pb.UserBasicInfo, error) {
	userID, _, _, traceID := types.GetHeaderInfo(in.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)

	// permission check: CreateUser
	err := s.authUser(in.GetHeader(), userID, apicommon.PermissionCreateUser, "create user")
	if err != nil {
		return nil, err
	}
	// check valid parameters
	roleIDList := in.GlobalRoleIdList
	if len(roleIDList) == 0 {
		logger.Errorf("no role ids provided for updating user %v global roles", in.UserName)
		return nil, errors.NewRPCError(codes.InvalidArguments, "no role ids for updating user global roles")
	}
	// check if all roles valid, "" resresents normal user
	for _, roleID := range roleIDList {
		roleInfo := apicommon.RoleInfoMap[roleID]
		if roleInfo == nil || roleInfo.RoleType != types.PlatformLevel {
			logger.Errorf("invalid role id %d provided for creating user %v", roleID, in.UserName)
			return nil, errors.NewRPCErrorf(codes.InvalidArguments,
				"invalid role ud %d for creating user", roleID)
		}
	}
	res, err := s.authClient.CreateUser(ctx, in)
	if err != nil {
		logger.Errorf("failed to create user: %v", err)
		return nil, err
	}

	return res, nil
}

// GetUserList get user list
func (s *PlatformAuthService) GetUserList(
	ctx context.Context,
	in *pb.GetUserListRequest,
) (*pb.UserBasicInfoList, error) {
	userID, _, _, traceID := types.GetHeaderInfo(in.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)

	// permission check: ViewUser
	err := s.authUser(in.GetHeader(), userID, apicommon.PermissionViewUser, "view users")
	if err != nil {
		return nil, err
	}

	resp, err := s.iamService.GetUserList(in)
	if err != nil {
		logger.Errorf("failed to get user list: %v", err)
		return nil, err
	}
	return resp, nil
}

// GetUser get a specified user with roles
func (s *PlatformAuthService) GetUser(
	ctx context.Context,
	request *pb.GetUserRequest,
) (*pb.UserDetailInfo, error) {
	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)

	// permission check: ViewUser for viewing other user detail
	if userID != request.GetUserId() {
		err := s.authUser(request.GetHeader(), userID, apicommon.PermissionViewUser, "view other user detail")
		if err != nil {
			return nil, err
		}
	}
	userDetail, err := s.iamService.GetUserDetail(request.UserId)
	if err != nil {
		logger.Errorf("failed to get user detail: %v", err)
		return nil, err
	}

	roleNames := make([]string, len(userDetail.UserRoleIDs))
	rolesInfo := getRoleInfoFromIDs(userDetail.UserRoleIDs)
	for i, roleInfo := range rolesInfo {
		roleNames[i] = roleInfo.RoleName
	}

	return &pb.UserDetailInfo{
		UserId:       userDetail.UserBasicInfo.ID,
		UserName:     userDetail.UserBasicInfo.Username,
		DisplayName:  userDetail.UserBasicInfo.DisplayName,
		Phone:        userDetail.UserBasicInfo.Phone,
		Email:        userDetail.UserBasicInfo.Email,
		CreatedAt:    userDetail.UserBasicInfo.CreatedAt.Format(time.RFC3339),
		UpdatedAt:    userDetail.UserBasicInfo.UpdatedAt.Format(time.RFC3339),
		RoleIdList:   userDetail.UserRoleIDs,
		RoleNameList: roleNames,
	}, nil
}

// UpdateUser update user
func (s *PlatformAuthService) UpdateUser(
	ctx context.Context,
	in *pb.UpdateUserRequest,
) (*common.SuccessResponse, error) {
	userID, _, _, traceID := types.GetHeaderInfo(in.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)
	userName := in.GetHeader().GetUser().GetUsername()

	if internalapi.IsServiceUser(in.UserId, "") {
		return nil, errors.NewRPCError(codes.PermissionDenied, "build-in service user cannot be updated")
	}

	// only built-in admin user can modify its account
	if in.UserName == apicommon.AdminUsername && userName != apicommon.AdminUsername {
		logger.Errorf("only build-in admin user can modify its account")
		return nil, errors.NewRPCError(codes.PermissionDenied, "only build-in admin user can modify its account")
	}

	// check if user exists
	_, err := s.iamService.GetUserDetail(in.UserId)
	if err != nil && errors.IsError(err, codes.UserNotExist) {
		logger.Errorf("user %v does not exist: %v", in.UserId, err)
		return nil, err
	}

	// permission check: ModifyUser
	if userID != in.GetUserId() {
		err := s.authUser(in.GetHeader(), userID, apicommon.PermissionModifyUser, "modify other user")
		if err != nil {
			return nil, err
		}
	}

	_, err = s.authClient.UpdateUser(ctx, in)
	if err != nil {
		logger.Errorf("failed to update user: %v", err)
		return nil, err
	}
	return &common.SuccessResponse{}, nil
}

// UpdateUserGlobalRole update user global role
func (s *PlatformAuthService) UpdateUserGlobalRole(
	ctx context.Context,
	in *pb.UpdateUserRolesRequest,
) (*common.SuccessResponse, error) {
	userID, _, _, traceID := types.GetHeaderInfo(in.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)

	// check built-in admin user
	err := s.CheckBuildInAdmin(in.UserId)
	if err != nil {
		logger.Errorf("cannot update built-in admin user global role: %v", err)
		return nil, err
	}

	if internalapi.IsServiceUser(in.UserId, "") {
		return nil, errors.NewRPCError(codes.PermissionDenied, "build-in service user cannot be updated")
	}

	// check valid parameters
	if len(in.RoleIdList) == 0 {
		logger.Errorf("no role ids provided for updating user %v global roles", in.UserId)
		return nil, errors.NewRPCError(codes.InvalidArguments,
			"no role ids for updating user global roles")
	}
	roleIDList := in.RoleIdList
	// check if all roles valid, "" resresents normal user
	for _, roleID := range roleIDList {
		roleInfo := apicommon.RoleInfoMap[roleID]
		if roleInfo == nil || roleInfo.RoleType != types.PlatformLevel {
			logger.Errorf("invalid role id %d provided for updating user %v global roles",
				roleID, in.UserId)
			return nil, errors.NewRPCErrorf(codes.InvalidArguments,
				"invalid role id %d for updating user global roles", roleID)
		}
	}

	// permission check: ManageUserRole
	err = s.authUser(in.GetHeader(), userID, apicommon.PermissionManageUserRole, "manage user roles")
	if err != nil {
		return nil, err
	}

	_, err = s.authClient.UpdateUserGlobalRole(ctx, in)
	if err != nil {
		logger.Errorf("failed to update user global roles: %v", err)
		return nil, err
	}
	return &common.SuccessResponse{}, nil
}

// DeleteUser delete user
func (s *PlatformAuthService) DeleteUser(
	ctx context.Context,
	in *pb.DeleteUserRequest,
) (*common.SuccessResponse, error) {
	userID, _, _, traceID := types.GetHeaderInfo(in.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)

	// check built-in admin user
	err := s.CheckBuildInAdmin(in.UserId)
	if err != nil {
		logger.Errorf("build-in admin cannot be deleted.")
		return nil, errors.NewRPCError(codes.PermissionDenied, "build-in admin cannot be deleted.")
	}

	if internalapi.IsServiceUser(in.UserId, "") {
		return nil, errors.NewRPCError(codes.PermissionDenied, "build-in service user cannot be deleted")
	}

	// permission check: DeleteUser
	err = s.authUser(in.GetHeader(), userID, apicommon.PermissionDeleteUser, "delete user")
	if err != nil {
		return nil, err
	}

	var isOwner bool
	isOwner, err = internalapipm.HasOwnerOfOrgUnit(s.db, []int64{in.UserId},
		internalapipm.OrgUnit{
			Type: types.PlatformLevel,
			ID:   apicommon.GetPlatformID(),
		}, true)
	if err != nil {
		return nil, errors.NewRPCErrorf(codes.FailOnDBOperations,
			"failed to query user %d in organizations and projects", in.UserId)
	}
	if isOwner {
		return nil, errors.NewRPCErrorf(codes.InvalidParams,
			"user %d cannot be deleted as owner of at least one organization or project", in.UserId)
	}

	_, err = s.authClient.DeleteUser(ctx, in)
	if err != nil {
		logger.Errorf("failed to delete user: %v", err)
		return nil, err
	}
	return &common.SuccessResponse{}, nil
}

// BlockUser block a user in the system.
func (s *PlatformAuthService) BlockUser(
	ctx context.Context,
	in *pb.UpdateUserStatusRequest,
) (*common.SuccessResponse, error) {
	userID, _, _, traceID := types.GetHeaderInfo(in.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)

	// check built-in admin user
	err := s.CheckBuildInAdmin(in.UserId)
	if err != nil {
		logger.Errorf("cannot block built-in admin user: %v", err)
		return nil, err
	}

	if internalapi.IsServiceUser(in.UserId, "") {
		return nil, errors.NewRPCError(codes.PermissionDenied, "build-in service user cannot be blocked")
	}

	// permission check: PermissionModifyUser
	err = s.authUser(in.GetHeader(), userID, apicommon.PermissionModifyUser, "block user")
	if err != nil {
		return nil, err
	}

	_, err = s.authClient.BlockUser(ctx, in)
	if err != nil {
		logger.Errorf("failed to block user: %v", err)
		return nil, err
	}
	return &common.SuccessResponse{}, nil
}

// UnBlockUser unblock a user in the system.
func (s *PlatformAuthService) UnBlockUser(
	ctx context.Context,
	in *pb.UpdateUserStatusRequest,
) (*common.SuccessResponse, error) {
	userID, _, _, traceID := types.GetHeaderInfo(in.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)

	// check built-in admin user
	err := s.CheckBuildInAdmin(in.UserId)
	if err != nil {
		logger.Errorf("cannot unblock built-in admin user: %v", err)
		return nil, err
	}
	// permission check: PermissionModifyUser
	err = s.authUser(in.GetHeader(), userID, apicommon.PermissionModifyUser, "unblock user")
	if err != nil {
		return nil, err
	}

	_, err = s.authClient.UnBlockUser(ctx, in)
	if err != nil {
		logger.Errorf("failed to unblock user: %v", err)
		return nil, err
	}
	return &common.SuccessResponse{}, nil
}
