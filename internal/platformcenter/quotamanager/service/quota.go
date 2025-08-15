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
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/quotamanager"
	pbquota "gitlab.bjuci.io/platform-be/proto/aipilot/v2/quotamanager"

	"github.com/prometheus/client_golang/prometheus"
	"google.golang.org/grpc"
	"gorm.io/gorm"
)

// QuotaManagerService struct.
type QuotaManagerService struct {
	server.PlatformServiceBase

	pb.UnimplementedQuotaManagerServiceServer

	QuotaClient  pbquota.QuotaManagerServiceClient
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
		QuotaClient:  pbquota.NewQuotaManagerServiceClient(conn),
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
	pb.RegisterQuotaManagerServiceServer(server, s)
}

// ServiceName returns the service name of AddService.
func (s *QuotaManagerService) ServiceName() string {
	return "QuotaManagerService"
}

// GetServiceHandlerRegisterFn returns the function of bind the service as a grpc-gateway.
func (s *QuotaManagerService) GetServiceHandlerRegisterFn() server.ServiceHandlerRegisterFn {
	return pb.RegisterQuotaManagerServiceHandler
}

// GetQuota returns the quota details for a given entity.
func (s *QuotaManagerService) GetQuota(ctx context.Context, request *pb.GetQuotaRequest) (reply *pb.QuotaDetail, err error) {
	//TODO: 鉴权操作
	return s.quotaManager.GetQuota(ctx, request)
}

// UpdateQuota updates the quota for a given entity.
func (s *QuotaManagerService) UpdateQuota(ctx context.Context, req *pb.UpdateQuotaRequest) (*pbcommon.SuccessResponse, error) {
	return nil, nil
}

// UpdateComputingQuota updates the computing quota for a given entity.
func (s *QuotaManagerService) UpdateComputingQuota(ctx context.Context, req *pb.UpdateComputingQuotaRequest) (*pbcommon.SuccessResponse, error) {
	return nil, nil
}

// UpdateStorageQuota updates the storage quota for a given entity.
func (s *QuotaManagerService) UpdateStorageQuota(ctx context.Context, req *pb.UpdateStorageQuotaRequest) (*pbcommon.SuccessResponse, error) {
	return nil, nil
}

// UpdatePhysicalMachineModel updates the physical machine model for a given request.only can update the machine count
func (s *QuotaManagerService) UpdatePhysicalMachineModel(ctx context.Context, req *pb.UpdatePhysicalMachineModelRequest) (*pbcommon.SuccessResponse, error) {
	return nil, nil
}

// SaveUserStorageQuota create or update the user storage quota for a given request.
func (s *QuotaManagerService) SaveUserStorageQuota(ctx context.Context, req *pb.UserStorageQuotaRequest) (*pbcommon.SuccessResponse, error) {
	return nil, nil
}

// ListUserStorageQuota lists the user storage quota for a given request. can list all users' storage quota or a specific user's storage quota
func (s *QuotaManagerService) ListUserStorageQuota(ctx context.Context, req *pb.ListStorageQuotaRequest) (*pb.ListStorageQuotaResponse, error) {
	return nil, nil
}
