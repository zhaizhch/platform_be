// Package service  quota service related
package service

import (
	"context"

	commonapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/client"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/server"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/i18n"
	"gitlab.bjuci.io/platform-be/internal/i18n/quota"
	"gitlab.bjuci.io/platform-be/internal/quotamanager/manager"
	"gitlab.bjuci.io/platform-be/internal/storagemanager/filesystem"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbjob "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/jobmanager"
	pbcenter "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/quotamanager"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/quotamanager"

	"github.com/prometheus/client_golang/prometheus"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/emptypb"
	"gorm.io/gorm"
)

// QuotaManagerService struct.
type QuotaManagerService struct {
	server.PlatformServiceBase
	pb.UnimplementedQuotaManagerServiceServer

	manager *manager.InternalQuotaManager
}

// NewQuotaManagerService  create a new quota-manager service
func NewQuotaManagerService(db *gorm.DB,
	fileSystem filesystem.FileSystem,
	resourceClient client.ResourceClientOperation,
	jmClient pbjob.JobManagerServiceClient,
	fakeK8sClient, mockFileSystem bool,
) (server.PlatformService, error) {
	quotaManager := manager.NewInternalQuotaManager(db, fileSystem, resourceClient, jmClient)
	quotaManager.InitializeOrDie(fakeK8sClient, mockFileSystem)

	return &QuotaManagerService{
		manager: manager.NewInternalQuotaManager(db, fileSystem, resourceClient, jmClient),
	}, nil
}

// CollectMetrics collect metrics related func
func (s *QuotaManagerService) CollectMetrics() []prometheus.Collector {
	return []prometheus.Collector{}
}

// AttachToServer binds AddService with a grpc server.
func (s *QuotaManagerService) AttachToServer(server *grpc.Server) {
	pb.RegisterQuotaManagerServiceServer(server, s)
}

// ServiceName returns the service name of AddService.
func (s *QuotaManagerService) ServiceName() string {
	return "QuotaManagerService"
}

func validateRequest(entityType, entityID string) error {
	if entityType == "" || (entityID == "" && entityType != types.PlatformLevel) {
		return errors.NewRPCErrorf(codes.InvalidArguments, "entity_type and entity_id cannot be empty")
	}
	return nil
}

// CreateQuota creates a new quota
func (s *QuotaManagerService) CreateQuota(
	ctx context.Context,
	request *pbcenter.CreateQuotaRequest,
) (reply *pbcommon.SuccessResponse, err error) {
	quotaIDStr, err := s.manager.CreateQuota(ctx, request)
	if err != nil {
		return nil, err
	}
	return &pbcommon.SuccessResponse{
		Id: quotaIDStr,
	}, nil
}

// UpdateQuota updates the quota for a given entity.
func (s *QuotaManagerService) UpdateQuota(
	ctx context.Context,
	req *pbcenter.UpdateQuotaRequest,
) (*pbcommon.SuccessResponse, error) {
	_ = ctx
	_ = req
	// TODO 权限校验 && 参数检查
	// 1. 是否一个卡型只出现一次
	// 2. 是否保障型资源大于等于高优资源
	return nil, nil
}

// UpdateComputingQuota updates the computing quota for a given entity.
func (s *QuotaManagerService) UpdateComputingQuota(
	ctx context.Context,
	req *pbcenter.UpdateComputingQuotaRequest,
) (*pbcommon.SuccessResponse, error) {
	if err := validateRequest(req.EntityType, req.EntityId); err != nil {
		return nil, err
	}
	err := s.manager.UpdateComputingQuota(ctx, req)
	if err != nil {
		return nil, errors.NewRPCErrorf(codes.QuotaUpdateErr, "update computing quota failed: %v", err)
	}
	return &pbcommon.SuccessResponse{Id: req.EntityId}, nil
}

// UpdateStorageQuota updates the storage quota for a given entity.
func (s *QuotaManagerService) UpdateStorageQuota(
	ctx context.Context,
	req *pbcenter.UpdateStorageQuotaRequest,
) (*pbcommon.SuccessResponse, error) {
	if err := validateRequest(req.EntityType, req.EntityId); err != nil {
		return nil, err
	}
	err := s.manager.UpdateStorageQuota(ctx, req)
	if err != nil {
		return nil, errors.NewRPCErrorf(codes.StorageQuotaUpdateErr, "update storage quota failed: %v", err)
	}
	return &pbcommon.SuccessResponse{
		Id: req.EntityId,
	}, nil
}

// PreCheckJobQuota pre-checks the job quota for a given request.
func (s *QuotaManagerService) PreCheckJobQuota(ctx context.Context,
	req *pb.PreCheckQuotaRequest,
) (*pb.PrecheckResponse, error) {
	err := s.manager.PreCheckJobQuota(ctx, req)
	if err == nil {
		return &pb.PrecheckResponse{Pass: true}, nil
	}
	if errors.IsError(err, codes.QuotaPreCheckFailed) {
		return &pb.PrecheckResponse{Pass: false, Message: err.Error()}, nil
	}
	return nil, errors.NewRPCErrorf(codes.QuotaPreCheckErr, "pre-check job quota failed: %v", err)
}

// PutJobQuota Checks if quota is enough and deducts the job quota for a given request.
func (s *QuotaManagerService) PutJobQuota(ctx context.Context, req *pb.JobQuotaRequest) (*pb.JobQuotaResponse, error) {
	return s.manager.PutJobQuota(ctx, req)
}

// SaveUserStorageQuota saves the user storage quota for a given request.
func (s *QuotaManagerService) SaveUserStorageQuota(ctx context.Context, //nolint // context is not used currently
	req *pbcenter.UserStorageQuotaRequest,
) (*emptypb.Empty, error) {
	err := s.manager.SaveUserStorageQuota(req.UserStorageQuota)
	if err != nil {
		return nil, errors.NewRPCErrorf(codes.QuotaUpdateErr, "save user storage quota failed: %v", err)
	}
	return &emptypb.Empty{}, nil
}

// UpdatePhysicalMachineModel updates the physical machine model for a given request.only can update the machine count
func (s *QuotaManagerService) UpdatePhysicalMachineModel(
	ctx context.Context,
	req *pbcenter.UpdatePhysicalMachineModelRequest,
) (*emptypb.Empty, error) {
	err := s.manager.UpdatePhysicalMachine(ctx, req)
	if err != nil {
		return nil, errors.NewRPCErrorf(codes.PhysicalMachineUpdateErr, "update physical machine model failed: %v", err)
	}
	return &emptypb.Empty{}, nil
}

// PutStorageQuotaUsage updates the storage quota usage for a given request. This function is responsible for recording the storage usage details for a specific entity.
func (s *QuotaManagerService) PutStorageQuotaUsage(ctx context.Context,
	req *pb.StorageQuotaUsageRequest,
) (*pb.StorageQuotaResponse, error) {
	return s.manager.PutStorageQuotaUsage(ctx, req)
}

// GetAvailableQuota gets the available quota for a given entity.
func (s *QuotaManagerService) GetAvailableQuota(ctx context.Context,
	request *pbcenter.GetQuotaRequest,
) (*pbcenter.QuotaResponse, error) {
	if err := validateRequest(request.EntityType, request.EntityId); err != nil {
		return nil, err
	}
	if request.EntityType == types.QueueLevel {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "cannot get queue's available quota")
	}
	return s.manager.GetAvailableQuota(ctx, request)
}

// ListUserStorageQuota lists the user storage quota for a given request.
func (s *QuotaManagerService) ListUserStorageQuota(ctx context.Context,
	req *pb.ListStorageQuotaRequest,
) (*pb.ListStorageQuotaResponse, error) {
	return s.manager.ListStorageQuotas(ctx, req)
}

// DeleteQuota deletes the quota for a given entity.
func (s *QuotaManagerService) DeleteQuota(ctx context.Context,
	req *pb.DeleteQuotaRequest,
) (*emptypb.Empty, error) {
	// 收到请求就把它加入到retry里面，然后一直重试
	if req.EntityType == types.ProjectLevel &&
		req.OrganizationId == "" {
		return nil, errors.NewRPCError(codes.InvalidArguments,
			"organization_id is required when entity_type is project or queue")
	}
	err := s.manager.DeleteQuota(ctx, req)
	if err != nil {
		return nil, errors.NewRPCErrorf(codes.DeleteQuotaErr, "delete quota failed: %v", err)
	}
	return &emptypb.Empty{}, nil
}

// ListQuotaTree lists the quota tree
// 返回各级管理员有权限的节点和子节点的配额信息。
// 返回有权限节点的父节点的名字和状态，但不返回配额信息。
func (s *QuotaManagerService) ListQuotaTree(ctx context.Context,
	req *pbcenter.GetQuotaRequest,
) (*pbcenter.ListQuotaResponse, error) {
	// validate query params
	if req.EntityType != "" &&
		req.EntityType != types.PlatformLevel &&
		req.EntityType != types.OrganizationLevel {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "invalid entity_type: %v", req.EntityType)
	}
	if (req.EntityType != types.PlatformLevel && req.EntityType != "") && req.EntityId == "" {
		return nil, errors.NewRPCError(codes.InvalidArguments,
			"entity_id is required when entity_type is not platform")
	}
	if req.EntityType == types.PlatformLevel {
		req.EntityId = commonapi.GetPlatformID().String()
	}
	response, err := s.manager.ListQuotaTree(ctx, req)
	if response == nil {
		return nil, errors.NewRPCError(codes.PermissionDenied, i18n.T(req.Header.Language,
			quota.ListQuotaPermission.ID))
	}
	return response, err
}

// ListComputingQuota lists the quota for given entity ids.
func (s *QuotaManagerService) ListComputingQuota(ctx context.Context,
	request *pb.ListComputingQuotaRequest,
) (*pb.ListComputingQuotaResponse, error) {
	return s.manager.ListComputingQuota(ctx, request)
}

// ListQueueComputingQuota 查询项目下队列的计算配额列表
func (s *QuotaManagerService) ListQueueComputingQuota(ctx context.Context,
	request *pbcenter.ListQueueComputingQuotaRequest,
) (*pbcenter.ListQueueComputingQuotaResponse, error) {
	return s.manager.ListQueueComputingQuota(ctx, request.ProjectId)
}

// GetUserStorageUsage gets the user storage usage for a given request.
func (s *QuotaManagerService) GetUserStorageUsage(ctx context.Context,
	req *pbcenter.GetUserStorageQuotaRequest,
) (*pbcenter.GetUserStorageQuotaResponse, error) {
	return s.manager.GetUserStorageQuota(ctx, req)
}
