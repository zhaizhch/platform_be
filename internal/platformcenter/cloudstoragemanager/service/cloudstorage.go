// Package service cloud-storage relations
package service

import (
	"context"
	"encoding/base64"
	"fmt"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/components"
	"gitlab.bjuci.io/platform-be/internal/common/env"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/server"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/util"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/cloudstoragemanager/common/mapinter"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/cloudstoragemanager/common/mlock"
	util2 "gitlab.bjuci.io/platform-be/internal/platformcenter/cloudstoragemanager/common/passwd"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/cloudstoragemanager/domain"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/cloudstoragemanager/key"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/cloudstoragemanager/minio"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/cloudstoragemanager"

	"github.com/minio/minio-go/v7/pkg/credentials"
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
	db      *gorm.DB
	aeadkey []byte
	consoleURL,
	endpoint,
	minioRootUser,
	minioRootPasswd string
}

// NewService create a CloudStorageManagerService
func NewService(comp components.PlatformComponents) (server.PlatformService, error) {
	keybytes, err := base64.StdEncoding.DecodeString(env.GetEnvAipilotAEADKey())
	if err != nil {
		return nil, fmt.Errorf("invalid aes key, base64 decode key failed. error: %w", err)
	}

	minioConfig := comp.GetConfig().Minio

	endpoint := fmt.Sprintf("%s:%d", minioConfig.Hostname, minioConfig.Port)
	browserURL := fmt.Sprintf("http://%s:%d/browser", minioConfig.Hostname, minioConfig.ConsolePort)

	offline, err := minio.New(endpoint, minioConfig.UserName, minioConfig.Password).IsOffline()
	if err != nil {
		zap.S().Errorf("minio.IsOffline failed: [%s] [%v]", endpoint, err)
	} else if offline {
		zap.S().Errorf("minio Offline: [%s]", endpoint)
	}

	return &CloudStorageManagerService{
		db:              comp.GetDB(),
		aeadkey:         keybytes,
		endpoint:        endpoint,
		consoleURL:      browserURL,
		minioRootUser:   minioConfig.UserName,
		minioRootPasswd: minioConfig.Password,
	}, nil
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

// getMinioCredentialValue return minio credentials.Value
func (s *CloudStorageManagerService) getMinioCredentialValue(userRepo *domain.UserRepo) (credentials.Value, error) {
	var cre credentials.Value
	if userRepo.UserInfo.EncryptPassword == "" {
		return cre, errors.NewRPCError(codes.UnknownInternalError, "user password is empty")
	}

	if userRepo.UserInfo.PasswordNonce == "" {
		return cre, errors.NewRPCError(codes.UnknownInternalError, "user password nonce is empty")
	}

	passwd, err := util.DecryptAeadCTR(userRepo.UserInfo.EncryptPassword, userRepo.UserInfo.PasswordNonce, s.aeadkey)
	if err != nil {
		return cre, err
	}

	cre, err = minio.New(s.endpoint, userRepo.DbUser.S3username, passwd).
		GetMinioCredential(userRepo.DbUser.S3username, passwd)
	if err != nil {
		return cre, errors.NewRPCErrorf(codes.UnknownInternalError,
			"minio create credential fail: [%s][%s][%v]", userRepo.DbUser.S3username, passwd, err)
	}

	return cre, nil
}

// newGetUserResponse generate *pb.GetUserResponse by user status
func (s *CloudStorageManagerService) newGetUserResponse(userRepo *domain.UserRepo) (*pb.GetUserResponse, error) {
	res := &pb.GetUserResponse{}

	if userRepo == nil || userRepo.DbUser == nil {
		res.Status = UserStatusUnactivated
	} else {
		res.Status = userRepo.DbUser.Status
		if res.Status == UserStatusActivated {
			val, err := s.getMinioCredentialValue(userRepo)
			if err != nil {
				return nil, errors.NewRPCError(codes.PermissionDenied, err.Error())
			}
			res.Token = val.SessionToken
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
			val, err := s.getMinioCredentialValue(useRepo)
			if err != nil {
				return nil, err
			}
			res.Token = val.SessionToken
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

	if err = minio.New(s.endpoint, s.minioRootUser, s.minioRootPasswd).CreateUser(userRepo.DbUser.S3username, passwd); err != nil {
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

	creVal, err := minio.New(s.endpoint, s.minioRootUser, s.minioRootPasswd).
		GetMinioCredential(userRepo.DbUser.S3username, passwd)
	if err != nil {
		logger.Error(err.Error())
		return nil, errors.NewRPCError(codes.PermissionDenied, err.Error())
	}

	return &pb.GetTokenResponse{
		SessionToken:    creVal.SessionToken,
		AccessKeyId:     creVal.AccessKeyID,
		SecretAccessKey: creVal.SecretAccessKey,
	}, nil
}
