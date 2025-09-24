package service

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/grpcdial"
	"gitlab.bjuci.io/platform-be/internal/common/interceptor/timeout"
	"gitlab.bjuci.io/platform-be/internal/common/server"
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
}

// NewQuotaManagerService  create a new quota-manager service
func NewQuotaManagerService(quotaEndpoint string, db *gorm.DB) (server.PlatformServiceWithGateway, error) {
	conn, err := grpc.NewClient(quotaEndpoint, grpcdial.GrpcDialOptions(grpcdial.SetGrpcDialOptionParams(timeout.InfinityTimeout))...)
	if err != nil {
		return nil, errors.NewRPCErrorf(codes.ConnectError,
			"quota service connect err: %v, endpoint: %v", err, quotaEndpoint)
	}
	svc := &QuotaManagerService{
		quotaManager: manager.NewQuotaManager(db),
		quotaClient:  pb.NewQuotaManagerServiceClient(conn),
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

// GetQuota returns the quota details for a given entity.
func (s *QuotaManagerService) GetQuota(ctx context.Context,
	request *pbcenter.GetQuotaRequest,
) (reply *pbcenter.QuotaDetail, err error) {
	//TODO: 鉴权操作
	return s.quotaManager.GetQuota(ctx, request)
}

// ListPhysicalMachineModel list physical machine model
func (s *QuotaManagerService) ListPhysicalMachineModel(ctx context.Context,
	request *pbcenter.ListPhysicalMachineModelRequest,
) (reply *pbcenter.ListPhysicalMachineModelResponse, err error) {
	// TODO: 鉴权操作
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
	// TODO: 鉴权操作
	reply, err = s.quotaManager.ListAcceleratorPackage(ctx, request)
	if err != nil {
		return nil, errors.NewRPCErrorf(codes.AcceleratorPackageQueryErr, "list accelerator package failed: %v", err)
	}
	return reply, nil
}

// UpdateQuota updates the quota for a given entity.
func (s *QuotaManagerService) UpdateQuota(ctx context.Context, req *pbcenter.UpdateQuotaRequest) (*pbcommon.SuccessResponse, error) { //nolint // not implemented yet
	return nil, nil
}

// UpdateComputingQuota updates the computing quota for a given entity.
func (s *QuotaManagerService) UpdateComputingQuota(ctx context.Context,
	req *pbcenter.UpdateComputingQuotaRequest,
) (*pbcommon.SuccessResponse, error) {
	// TODO: zhaizhicheng 鉴权操作，只有管理员有权限修改
	return s.quotaClient.UpdateComputingQuota(ctx, req)
}

// UpdateStorageQuota updates the storage quota for a given entity.
func (s *QuotaManagerService) UpdateStorageQuota(ctx context.Context,
	req *pbcenter.UpdateStorageQuotaRequest,
) (*pbcommon.SuccessResponse, error) {
	// TODO: zhaizhicheng 鉴权操作，只有管理员有权限修改
	return s.quotaClient.UpdateStorageQuota(ctx, req)
}

// UpdatePhysicalMachineModel updates the physical machine model for a given request.only can update the machine count
func (s *QuotaManagerService) UpdatePhysicalMachineModel(ctx context.Context,
	req *pbcenter.UpdatePhysicalMachineModelRequest,
) (*emptypb.Empty, error) {
	//TODO: 鉴权操作
	return s.quotaClient.UpdatePhysicalMachineModel(ctx, req)
}

// SaveUserStorageQuota create or update the user storage quota for a given request.
func (s *QuotaManagerService) SaveUserStorageQuota(ctx context.Context,
	req *pbcenter.UserStorageQuotaRequest,
) (*emptypb.Empty, error) {
	// TODO: 鉴权操作 各级管理员可以调整/创建用户的存储配额
	return s.quotaClient.SaveUserStorageQuota(ctx, req)
}

// ListUserStorageQuota lists the user storage quota for a given request. can list all users' storage quota or a specific user's storage quota
func (s *QuotaManagerService) ListUserStorageQuota(ctx context.Context, //nolint // ctx is not used currently
	req *pb.ListStorageQuotaRequest, //nolint // req is not used currently
) (*pb.ListStorageQuotaResponse, error) {
	return nil, nil
}

// GetAvailableQuota gets the available quota for a given entity.
func (s *QuotaManagerService) GetAvailableQuota(ctx context.Context,
	request *pbcenter.GetQuotaRequest,
) (*pbcenter.QuotaResponse, error) {
	// TODO: zhaizhicheng 鉴权 只有管理员拥有权限，在创建/修改实体前查询可用配额
	return s.quotaClient.GetAvailableQuota(ctx, request)
}

// ListQuotaTree lists the quota tree by specific entity or the whole quota tree.
func (s *QuotaManagerService) ListQuotaTree(ctx context.Context,
	req *pbcenter.GetQuotaRequest,
) (*pbcenter.ListQuotaResponse, error) {
	// TODO: zhaizhicheng 鉴权 只有管理员拥有权限
	return s.quotaClient.ListQuotaTree(ctx, req)
}
