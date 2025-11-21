package service

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/common/env"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/grpcdial"
	"gitlab.bjuci.io/platform-be/internal/common/interceptor/timeout"
	"gitlab.bjuci.io/platform-be/internal/common/server"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/manager"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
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

	pbcenter.UnimplementedQuotaManagerServiceServer

	quotaClient  pb.QuotaManagerServiceClient
	quotaManager *manager.QuotaManager
	db           *gorm.DB
}

// NewQuotaManagerService  create a new quota-manager service
func NewQuotaManagerService(quotaEndpoint string, db *gorm.DB) (server.PlatformServiceWithGateway, error) {
	conn, err := grpc.NewClient(
		quotaEndpoint,
		grpcdial.Options(grpcdial.SetOptionParams(timeout.InfinityTimeout))...)
	if err != nil {
		return nil, errors.NewRPCErrorf(codes.ConnectError,
			"quota service connect err: %v, endpoint: %v", err, quotaEndpoint)
	}
	svc := &QuotaManagerService{
		quotaManager: manager.NewQuotaManager(db),
		quotaClient:  pb.NewQuotaManagerServiceClient(conn),
		db:           db,
	}
	svc.AddDownwardClientConn("quota-manager", conn)
	return svc, nil
}

// CollectMetrics collect metrics related func
func (s *QuotaManagerService) CollectMetrics() []prometheus.Collector {
	return []prometheus.Collector{}
}

// AttachToServer binds AddService with a grpc server.
func (s *QuotaManagerService) AttachToServer(server *grpc.Server) {
	pbcenter.RegisterQuotaManagerServiceServer(server, s)
}

// ServiceName returns the service name of AddService.
func (s *QuotaManagerService) ServiceName() string {
	return "QuotaManagerService"
}

// GetServiceHandlerRegisterFn returns the function of bind the service as a grpc-gateway.
func (s *QuotaManagerService) GetServiceHandlerRegisterFn() server.ServiceHandlerRegisterFn {
	return pbcenter.RegisterQuotaManagerServiceHandler
}

func validateRequest(entityType, entityID string) error {
	if entityType == "" || (entityID == "" && entityType != types.PlatformLevel) {
		return errors.NewRPCErrorf(codes.InvalidArguments, "entity_type and entity_id cannot be empty")
	}
	return nil
}

// GetQuota returns the quota details for a given entity.
func (s *QuotaManagerService) GetQuota(ctx context.Context,
	request *pbcenter.GetQuotaRequest,
) (reply *pbcenter.QuotaDetail, err error) {
	if err := validateRequest(request.EntityType, request.EntityId); err != nil {
		return nil, err
	}
	// 鉴权操作，只有管理员拥有权限
	if !s.auth(request.GetHeader(), types.MustParseUUIDContainEmptyStr(request.EntityId),
		request.EntityType, ViewAction) {
		return nil, errors.NewRPCErrorf(codes.PermissionDenied,
			"user has no permission to view %s", request.EntityType)
	}
	return s.quotaManager.GetQuota(ctx, request)
}

// ListPhysicalMachineModel list physical machine model
func (s *QuotaManagerService) ListPhysicalMachineModel(ctx context.Context,
	request *pbcenter.ListPhysicalMachineModelRequest,
) (reply *pbcenter.ListPhysicalMachineModelResponse, err error) {
	reply, err = s.quotaManager.ListPhysicalMachineModel(ctx, request)
	if err != nil {
		return nil, errors.NewRPCErrorf(codes.PhysicalMachineQueryErr, "list physical machine model failed: %v", err)
	}
	return reply, nil
}

// ListAcceleratorPackage lists accelerator packages based on the request parameters.
func (s *QuotaManagerService) ListAcceleratorPackage(ctx context.Context,
	request *pbcenter.ListAcceleratorPackageRequest,
) (reply *pbcenter.ListAcceleratorPackageResponse, err error) {
	// 平台成员拥有权限，只要authn过的都是平台成员，无需鉴权
	reply, err = s.quotaManager.ListAcceleratorPackage(ctx, request)
	if err != nil {
		return nil, errors.NewRPCErrorf(codes.AcceleratorPackageQueryErr, "list accelerator package failed: %v", err)
	}
	return reply, nil
}

// UpdateQuota updates the quota for a given entity.
func (s *QuotaManagerService) UpdateQuota(
	ctx context.Context,
	req *pbcenter.UpdateQuotaRequest,
) (*pbcommon.SuccessResponse, error) {
	_ = ctx
	_ = req
	return nil, nil
}

// UpdateComputingQuota updates the computing quota for a given entity.
func (s *QuotaManagerService) UpdateComputingQuota(ctx context.Context,
	req *pbcenter.UpdateComputingQuotaRequest,
) (*pbcommon.SuccessResponse, error) {
	if err := validateRequest(req.EntityType, req.EntityId); err != nil {
		return nil, err
	}
	// 鉴权操作，只有相应的管理员拥有权限
	if !s.auth(req.GetHeader(), types.MustParseUUIDContainEmptyStr(req.EntityId), req.EntityType, EditAction) {
		return nil, errors.NewRPCErrorf(codes.PermissionDenied,
			"user has no permission to edit %s's computing quota", req.EntityType)
	}
	req.Header.Token = env.GetServiceTokenWithPrefix()
	return s.quotaClient.UpdateComputingQuota(ctx, req)
}

// UpdateStorageQuota updates the storage quota for a given entity.
func (s *QuotaManagerService) UpdateStorageQuota(ctx context.Context,
	req *pbcenter.UpdateStorageQuotaRequest,
) (*pbcommon.SuccessResponse, error) {
	// 鉴权操作，只有相应的管理员拥有权限
	if err := validateRequest(req.EntityType, req.EntityId); err != nil {
		return nil, err
	}
	if !s.auth(req.GetHeader(), types.MustParseUUIDContainEmptyStr(req.EntityId), req.EntityType, EditAction) {
		return nil, errors.NewRPCErrorf(codes.PermissionDenied,
			"user has no permission to edit %s's storage quota", req.EntityType)
	}
	req.Header.Token = env.GetServiceTokenWithPrefix()
	return s.quotaClient.UpdateStorageQuota(ctx, req)
}

// UpdatePhysicalMachineModel updates the physical machine model for a given request.only can update the machine count
func (s *QuotaManagerService) UpdatePhysicalMachineModel(ctx context.Context,
	req *pbcenter.UpdatePhysicalMachineModelRequest,
) (*emptypb.Empty, error) {
	// 鉴权操作， 只有平台管理员拥有这个权限
	if !s.auth(req.GetHeader(), types.UUID{}, types.PlatformLevel, ViewAction) {
		return nil, errors.NewRPCErrorf(codes.PermissionDenied,
			"user has no permission to list physicalMachineModel")
	}
	req.Header.Token = env.GetServiceTokenWithPrefix()
	return s.quotaClient.UpdatePhysicalMachineModel(ctx, req)
}

// SaveUserStorageQuota create or update the user storage quota for a given request.
func (s *QuotaManagerService) SaveUserStorageQuota(ctx context.Context,
	req *pbcenter.UserStorageQuotaRequest,
) (*emptypb.Empty, error) {
	if !s.auth(req.GetHeader(), types.MustParseUUID(req.UserStorageQuota.ProjectId), types.UserLevel, EditAction) {
		return nil, errors.NewRPCErrorf(codes.PermissionDenied,
			"user has no permission to edit user's storage quota")
	}
	req.Header.Token = env.GetServiceTokenWithPrefix()
	return s.quotaClient.SaveUserStorageQuota(ctx, req)
}

// GetAvailableQuota gets the available quota for a given entity.
func (s *QuotaManagerService) GetAvailableQuota(ctx context.Context,
	request *pbcenter.GetQuotaRequest,
) (*pbcenter.QuotaResponse, error) {
	if err := validateRequest(request.EntityType, request.EntityId); err != nil {
		return nil, err
	}
	if !s.auth(request.GetHeader(), types.MustParseUUIDContainEmptyStr(request.EntityId),
		request.EntityType, ViewAction) {
		return nil, errors.NewRPCErrorf(codes.PermissionDenied,
			"user has no permission to view %s", request.EntityType)
	}
	request.Header.Token = env.GetServiceTokenWithPrefix()
	return s.quotaClient.GetAvailableQuota(ctx, request)
}

// ListQuotaTree lists the quota tree by specific entity or the whole quota tree.
func (s *QuotaManagerService) ListQuotaTree(ctx context.Context,
	req *pbcenter.GetQuotaRequest,
) (*pbcenter.ListQuotaResponse, error) {
	req.Header.Token = env.GetServiceTokenWithPrefix()
	return s.quotaClient.ListQuotaTree(ctx, req)
}

// ListQueueComputingQuota 查询项目下队列的计算配额
func (s *QuotaManagerService) ListQueueComputingQuota(ctx context.Context,
	request *pbcenter.ListQueueComputingQuotaRequest,
) (*pbcenter.ListQueueComputingQuotaResponse, error) {
	// 鉴权操作，只有管理员拥有权限
	if !s.auth(request.GetHeader(), types.MustParseUUID(request.ProjectId),
		types.ProjectLevel, ViewMetaAction) {
		return nil, errors.NewRPCErrorf(codes.PermissionDenied,
			"user has no permission to view queue's quota under project(%s)", request.ProjectId)
	}
	request.Header.Token = env.GetServiceTokenWithPrefix()
	return s.quotaClient.ListQueueComputingQuota(ctx, request)
}

// GetPhysicalStorageSize get the total physical storage size of the platform
func (s *QuotaManagerService) GetPhysicalStorageSize(ctx context.Context,
	request *pbcenter.GetPhysicalStorageSizeRequest,
) (*pbcenter.GetPhysicalStorageSizeResponse, error) {
	// 鉴权操作，只有平台管理员拥有权限
	_ = ctx
	if !s.auth(request.GetHeader(), types.UUID{}, types.PlatformLevel, ViewAction) {
		return nil, errors.NewRPCErrorf(codes.PermissionDenied,
			"user has no permission to list physicalMachineModel")
	}
	return &pbcenter.GetPhysicalStorageSizeResponse{
		PhysicalStorageSizeGib: int64(config.GetConfig().Common.SharefsTotalSize),
	}, nil
}

// GetUserStorageUsage get the user storage usage for a given request.
func (s *QuotaManagerService) GetUserStorageUsage(ctx context.Context,
	request *pbcenter.GetUserStorageQuotaRequest,
) (*pbcenter.GetUserStorageQuotaResponse, error) {
	// 鉴权，只能查询自己的storage quota
	if request.UserId != request.GetHeader().User.Id {
		return nil, errors.NewRPCErrorf(codes.PermissionDenied,
			"user has no permission to view other user's storage quota")
	}
	request.Header.Token = env.GetServiceTokenWithPrefix()
	return s.quotaClient.GetUserStorageUsage(ctx, request)
}
