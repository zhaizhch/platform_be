// Package service cloud-storage relations
package service

import (
	"context"
	"encoding/base64"
	"fmt"
	"strings"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/components"
	"gitlab.bjuci.io/platform-be/internal/common/env"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/server"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/common/util"
	authz "gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/internalapi"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/cloudstoragemanager/common/mapinter"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/cloudstoragemanager/common/mlock"
	util2 "gitlab.bjuci.io/platform-be/internal/platformcenter/cloudstoragemanager/common/passwd"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/cloudstoragemanager/domain"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/cloudstoragemanager/key"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/cloudstoragemanager/minio"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/cloudstoragemanager"

	"github.com/prometheus/client_golang/prometheus"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"gorm.io/gorm"
)

const (
	// UserStatusUnactivated 未激活
	UserStatusUnactivated = "unactivated"
	// UserStatusActivated 已激活
	UserStatusActivated = "activated"
	// UserStatusActivating 激活中
	UserStatusActivating = "activating"
	// UserStatusActivateFail 激活失败
	UserStatusActivateFail = "activate_fail"
)

// CloudStorageManagerService 网盘管理服务
type CloudStorageManagerService struct {
	server.PlatformServiceBase
	pb.UnimplementedCloudStorageServiceServer
	db          *gorm.DB
	aeadkey     []byte
	consoleURL, // minio console浏览器链接，http://host:port/browser
	consoleEndpoint, // minio console接口地址，host:port
	endpoint, // minio api接口地址，host:port
	minioRootUser,
	minioRootPasswd string
}

// NewService create a CloudStorageManagerService
func NewService(comp components.PlatformComponents) (server.PlatformService, error) {
	keybytes, err := base64.StdEncoding.DecodeString(env.GetEnvAipilotAEADKey())
	if err != nil {
		zap.S().Errorf("invalid aes key, base64 decode key failed. error: %v", err)
	}

	minioConfig := comp.GetConfig().Minio
	service := &CloudStorageManagerService{
		db:              comp.GetDB(),
		aeadkey:         keybytes,
		consoleURL:      minioConfig.ConsoleURL,
		minioRootUser:   minioConfig.UserName,
		minioRootPasswd: minioConfig.Password,
		consoleEndpoint: fmt.Sprintf("%s:%d", minioConfig.Hostname, minioConfig.ConsolePort),
	}
	zap.S().Infof("mini config", mapinter.MapStrInter{}.Set("minio config", minioConfig).String())

	// localfvt没有前端的同源地址，用默认的地址
	if service.consoleURL == "" || strings.EqualFold(service.consoleURL, "none") {
		zap.S().Errorw("Empty consoleURL, causing cross domain issues on the front-end page！")
		service.consoleURL = minioConfig.DefaultConsoleURL
	}

	if minioConfig.Port != 0 {
		service.endpoint = fmt.Sprintf("%s:%d", minioConfig.Hostname, minioConfig.Port)
	} else {
		service.endpoint = minioConfig.Hostname
	}

	offline, err := service.getMinioService(service.minioRootUser, service.minioRootPasswd).IsOffline()
	if err != nil {
		zap.S().Errorf("minio.IsOffline failed: [%v]", err)
	} else if offline {
		zap.S().Errorf("minio Offline: [%s]", service.endpoint)
	}

	return service, nil
}

// ServiceName returns the service name of AddService.
func (s *CloudStorageManagerService) ServiceName() string {
	return "CloudStorageManager"
}

// AttachToServer return RegisterCloudStorageServiceServer.
func (s *CloudStorageManagerService) AttachToServer(server *grpc.Server) {
	pb.RegisterCloudStorageServiceServer(server, s)
}

// CollectMetrics collect metrics related func
func (s *CloudStorageManagerService) CollectMetrics() []prometheus.Collector {
	return []prometheus.Collector{}
}

// GetServiceHandlerRegisterFn return grpc RegisterCloudStorageServiceHandler
func (s *CloudStorageManagerService) GetServiceHandlerRegisterFn() server.ServiceHandlerRegisterFn {
	return pb.RegisterCloudStorageServiceHandler
}

// GetUser return user status and console url
func (s *CloudStorageManagerService) GetUser(_ context.Context, req *pb.GetUserRequest) (*pb.GetUserResponse, error) {
	userRepo, err := domain.NewUserRepo().GetUserByUID(s.db, req.Header.User.Id)
	if err != nil { // get user from sql
		return nil, errors.NewRPCError(codes.FailOnDBOperations, err.Error())
	}

	if userRepo == nil {
		userRepo = domain.NewUserRepo().SetStatus(UserStatusUnactivated)
	}

	return s.newGetUserResponse(userRepo)
}

// getMinioConsoleCookie return minio credentials.Value
func (s *CloudStorageManagerService) getMinioConsoleCookie(userRepo *domain.UserRepo) (string, error) {
	username := userRepo.DbUser.S3username
	if userRepo.UserInfo.EncryptPassword == "" {
		return "", errors.NewRPCError(codes.UnknownInternalError, "user password is empty")
	}

	if userRepo.UserInfo.PasswordNonce == "" {
		return "", errors.NewRPCError(codes.UnknownInternalError, "user password nonce is empty")
	}

	passwd, err := util.DecryptAeadCTR(userRepo.UserInfo.EncryptPassword, userRepo.UserInfo.PasswordNonce, s.aeadkey)
	if err != nil {
		errmsg := fmt.Sprintf("decrypt user[%s] password failed. error: %v", username, err)
		return "", errors.NewRPCError(codes.UnknownInternalError, errmsg)
	}

	cookie, err := s.getMinioService(username, passwd).GetLoginCookie(username, passwd)
	if err != nil {
		errmsg := fmt.Sprintf("minio.GetLoginCookie failed: [%s] %v", username, err)
		return "", errors.NewRPCError(codes.UnknownInternalError, errmsg)
	}

	return cookie, nil
}

// newGetUserResponse generate *pb.GetUserResponse by user status
func (s *CloudStorageManagerService) newGetUserResponse(userRepo *domain.UserRepo) (*pb.GetUserResponse, error) {
	res := &pb.GetUserResponse{}

	if userRepo == nil || userRepo.DbUser == nil {
		res.Status = UserStatusUnactivated
	} else {
		res.Status = userRepo.DbUser.Status
		if res.Status == UserStatusActivated {
			cookie, err := s.getMinioConsoleCookie(userRepo)
			if err != nil {
				return nil, err
			}

			res.Cookie = cookie
			res.RedirectUrl = s.consoleURL
		}
	}

	return res, nil
}

// newCreateUserResponse generate *pb.CreateUserResponse by user status
func (s *CloudStorageManagerService) newCreateUserResponse(useRepo *domain.UserRepo) (*pb.CreateUserResponse, error) {
	res := &pb.CreateUserResponse{}

	if useRepo == nil || useRepo.DbUser == nil {
		res.Status = UserStatusUnactivated
	} else {
		res.Status = useRepo.DbUser.Status
		if res.Status == UserStatusActivated {
			cookie, err := s.getMinioConsoleCookie(useRepo)
			if err != nil {
				return nil, err
			}

			res.Cookie = cookie
			res.RedirectUrl = s.consoleURL
		}
	}

	return res, nil
}

// CreateUser create minio policy/bucket/user and db record
func (s *CloudStorageManagerService) CreateUser(
	_ context.Context,
	req *pb.CreateUserRequest,
) (*pb.CreateUserResponse, error) {
	userRepo, err := s.CreateUserDbRecord(req.Header.User.Id)
	if err != nil {
		zap.S().Errorf("CreateUserDbRecord failed: userid[%d] %v", req.Header.User.Id, err)
		return nil, err
	} else if userRepo.DbUser.Status == UserStatusActivated { // 已激活，用户直接跳转
		return s.newCreateUserResponse(userRepo)
	}

	ulock, locked := mlock.NewLock(userRepo.DbUser.S3username, 20*time.Second).Lock()
	if !locked {
		zap.S().Errorf("lock user failed: userid[%d]", req.Header.User.Id)
		return s.newCreateUserResponse(userRepo.SetStatus(UserStatusActivating))
	}
	defer ulock.Unlock()

	values := mapinter.MapStrInter{key.Status: UserStatusActivating}
	if userRepo.UserInfo.EncryptPassword == "" {
		userRepo.UserInfo.EncryptPassword, userRepo.UserInfo.PasswordNonce, err = util2.GenerateAndEncryptPassword(
			s.aeadkey,
		)
		if err != nil {
			return nil, errors.NewRPCError(codes.UnknownInternalError, err.Error())
		}

		values.Set(key.UserInfo, userRepo.MarshalUserInfo().DbUser.UserInfo).
			Set(key.BucketInfo, userRepo.SetBucketQuota(minio.DefaultQuota).MarshalBucketInfo().DbUser.BucketInfo)
	} else if userRepo.UserInfo.PasswordNonce == "" {
		return nil, errors.NewRPCError(codes.UnknownInternalError, "user password nonce is empty")
	}

	if err = userRepo.UpdateWithOptimisticLock(s.db, values); err != nil {
		zap.S().Errorf("UpdateWithOptimisticLock failed: user[%s] %v, %#v", req.Header.User.Username, err, values)
		return nil, errors.NewRPCErrorf(codes.FailOnDBOperations, "create ing, update fail [%v]", err)
	}

	passwd, err := util.DecryptAeadCTR(userRepo.UserInfo.EncryptPassword, userRepo.UserInfo.PasswordNonce, s.aeadkey)
	if err != nil {
		zap.S().Errorf("DecryptAeadCTR failed: user[%s] %v", req.Header.User.Username, err)
		return nil, errors.NewRPCError(codes.UnknownInternalError, err.Error())
	}

	if err = s.getMinioService(s.minioRootUser, s.minioRootPasswd).CreateUser(userRepo.DbUser.S3username, passwd); err != nil {
		zap.S().Errorf("CreateUser failed: user[%s] %v", req.Header.User.Username, err)
		_ = userRepo.UpdateWithOptimisticLock(s.db, mapinter.MapStrInter{key.Status: UserStatusActivateFail})
		return nil, errors.NewRPCError(codes.UnknownInternalError, err.Error())
	}

	if err = userRepo.UpdateWithOptimisticLock(s.db, mapinter.MapStrInter{key.Status: UserStatusActivated}); err != nil {
		zap.S().Errorf("UpdateWithOptimisticLock failed: user[%s] %v", req.Header.User.Username, err)
		return nil, errors.NewRPCErrorf(codes.FailOnDBOperations, "create ok, update fail [%v]", err)
	}

	return s.newCreateUserResponse(userRepo.SetStatus(UserStatusActivated))
}

// CreateUserDbRecord create user db record
func (s *CloudStorageManagerService) CreateUserDbRecord(platformUID int64) (userRepo *domain.UserRepo, err error) {
	userRepo, err = domain.NewUserRepo().GetUserByUID(s.db, platformUID)
	if err != nil {
		return nil, errors.NewRPCError(codes.FailOnDBOperations, err.Error())
	}

	if userRepo != nil {
		return userRepo, nil
	}

	commonName := fmt.Sprintf("user-%d", platformUID)
	userRepo, err = domain.
		NewUserRepo().
		SetUID(platformUID).
		SetBucketname(commonName).
		SetS3username(commonName).
		SetStatus(UserStatusUnactivated).Create(s.db)
	if err != nil {
		return nil, errors.NewRPCError(codes.FailOnDBOperations, err.Error())
	}
	return userRepo, nil
}

// GetToken return minio service credential.value
func (s *CloudStorageManagerService) GetToken(
	ctx context.Context,
	req *pb.GetTokenRequest,
) (*pb.GetTokenResponse, error) {
	// Get logger from context
	logger := trace.GetLogger(ctx)
	userRepo, err := domain.NewUserRepo().GetUserByUID(s.db, req.Header.User.Id)
	if err != nil {
		logger.Error(err.Error())
		return nil, errors.NewRPCError(codes.FailOnDBOperations, err.Error())
	}

	if userRepo == nil {
		return nil, errors.NewRPCErrorf(codes.PermissionDenied, "user not found [%v]", req.Header.User.Id)
	} else if userRepo.DbUser.Status != UserStatusActivated {
		return nil, errors.NewRPCErrorf(codes.PermissionDenied, "user not activated [%s]", userRepo.DbUser.Status)
	}

	if userRepo.UserInfo.EncryptPassword == "" {
		return nil, errors.NewRPCError(codes.UnknownInternalError, "user password is empty")
	}

	if userRepo.UserInfo.PasswordNonce == "" {
		return nil, errors.NewRPCError(codes.UnknownInternalError, "user password nonce is empty")
	}

	passwd, err := util.DecryptAeadCTR(userRepo.UserInfo.EncryptPassword, userRepo.UserInfo.PasswordNonce, s.aeadkey)
	if err != nil {
		logger.Error(err.Error())
		return nil, errors.NewRPCError(codes.UnknownInternalError, err.Error())
	}

	username := userRepo.DbUser.S3username
	creVal, err := s.getMinioService(s.minioRootUser, s.minioRootPasswd).CreateAccessKey(username, passwd)
	if err != nil {
		logger.Error(err.Error())
		return nil, errors.NewRPCError(codes.PermissionDenied, err.Error())
	}

	return &pb.GetTokenResponse{
		SessionToken:    creVal.SessionToken,
		AccessKeyId:     creVal.AccessKey,
		SecretAccessKey: creVal.SecretKey,
		Expiration:      creVal.Expiration.Format("2006-01-02 15:04:05"),
	}, nil
}

func (s *CloudStorageManagerService) getMinioService(user, passwd string) *minio.Service {
	return minio.New(s.endpoint, s.consoleEndpoint, user, passwd)
}

// UserList 用户列表
func (s *CloudStorageManagerService) UserList(
	ctx context.Context,
	req *pb.UserListRequest,
) (*pb.UserListResponse, error) {
	if !req.Header.GetContext().InManagementMode {
		return nil, errors.NewRPCError(codes.PermissionDenied, "Not authorized")
	}

	logger := trace.GetLogger(ctx)
	// 1. 数据库中网盘账号处于开通成功的用户列表
	userNames, params, err := buildUserListQueryParams(ctx, s.db, req)
	if err != nil {
		logger.Error(err.Error())
		return nil, errors.NewRPCError(codes.UnknownInternalError, err.Error())
	}

	list, total, err := domain.NewUserRepo().List(ctx, s.db, params)
	if err != nil {
		logger.Errorf(err.Error(), params.String())
		return nil, errors.NewRPCError(codes.FailOnDBOperations, err.Error())
	}
	logger.Infof("UserList", "params", params, "total", total, "list", list)

	// 2. minio服务批量获取所有数据桶的使用情况
	minioClient := minio.New(s.endpoint, s.consoleEndpoint, s.minioRootUser, s.minioRootPasswd)
	usageInfo, err := minioClient.GetBucketUsageInfo(ctx)
	if err != nil {
		logger.Error(err.Error())
		return nil, errors.NewRPCError(codes.UnknownInternalError, err.Error())
	}

	// 3. 如果minio scanner未开始或未完成桶扫描，逐个桶计算数据
	if usageInfo.LastUpdate.IsZero() {
		if usageInfo, err = minioClient.GetBucketUsageInfoByUserList(ctx, list); err != nil {
			logger.Error(err.Error())
			return nil, errors.NewRPCError(codes.UnknownInternalError, err.Error())
		}
	}

	// 4. IAM方法查询用户名称
	if req.UserName == "" || userNames == nil {
		if userNames, err = fetchUserNames(ctx, s.db, list); err != nil {
			return nil, errors.NewRPCError(codes.UnknownInternalError, err.Error())
		}
	}

	// 5. 组装数据，用户ID/用户名/总配额/已用配额/桶内对象数/bucket name
	data := make([]*pb.UserInfo, len(list))
	for i, userRepo := range list {
		bucket := userRepo.DbUser.Bucketname
		userid := userRepo.DbUser.UID
		data[i] = &pb.UserInfo{
			UserId:     userid,
			BucketName: bucket,
			UserName:   userNames[userid],
			Quota:      minio.DefaultQuota,
		}

		if usageInfo.BucketsUsage != nil {
			data[i].QuotaUsed = usageInfo.BucketsUsage[bucket].Size
			data[i].ObjectsCount = usageInfo.BucketsUsage[bucket].ObjectsCount
		}
	}

	return &pb.UserListResponse{
		List: data,
		Paging: &common.PagingInfo{
			Total:    total,
			Page:     params.Paging.Page,
			PageSize: params.Paging.PageSize,
		},
	}, nil
}

// fetchUserNames 批量获取用户名称
func fetchUserNames(ctx context.Context, db *gorm.DB, userRepos []*domain.UserRepo) (map[int64]string, error) {
	if len(userRepos) == 0 {
		return make(map[int64]string), nil
	}

	userIDList := make([]int64, 0, len(userRepos))
	for _, userRepo := range userRepos {
		userIDList = append(userIDList, userRepo.DbUser.UID)
	}

	userNames, err := authz.GetNamesByUserIDs(db, userIDList)
	if err != nil {
		trace.GetLogger(ctx).Errorw("failed to get user names", "error", err)
		return nil, err
	}

	return userNames, nil
}

// fetchUserNamesWithFuzzyName 用户名模糊匹配获取用户id和用户名
func fetchUserNamesWithFuzzyName(ctx context.Context, db *gorm.DB, userName string) ([]int64, map[int64]string, error) {
	id2UserInfo, err := authz.GetUsersSimplifiedInfoWithFuzzyName(db, userName)
	if err != nil {
		trace.GetLogger(ctx).Errorw("failed to GetUsersSimplifiedInfoWithFuzzyName", "error", err)
		return nil, nil, err
	}

	ids := make([]int64, 0, len(id2UserInfo))
	id2Names := make(map[int64]string, len(id2UserInfo))
	for id, info := range id2UserInfo {
		id2Names[id] = info.Username
		ids = append(ids, id)
	}

	return ids, id2Names, nil
}

// buildUserListQueryParams build query parameters for user list
func buildUserListQueryParams(
	ctx context.Context,
	db *gorm.DB,
	req *pb.UserListRequest,
) (map[int64]string, *domain.UserQueryParams, error) {
	params := &domain.UserQueryParams{
		Status: UserStatusActivated,
		Paging: types.NewPagingFromRequest(req.Paging),
	}

	var err error
	var ids []int64
	var userNames map[int64]string
	if req.UserName != "" {
		ids, userNames, err = fetchUserNamesWithFuzzyName(ctx, db, req.UserName)
		if err != nil {
			return nil, nil, errors.NewRPCError(codes.UnknownInternalError, err.Error())
		}
		params.IDs = ids
	}

	return userNames, params, nil
}
