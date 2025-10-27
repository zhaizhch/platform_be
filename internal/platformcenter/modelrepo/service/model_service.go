package service

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/components"
	pkgerrors "gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/server"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/business"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/infra/clients"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/mapper"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/repo"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/modelrepo"

	"github.com/prometheus/client_golang/prometheus"
	"go.uber.org/zap"
	"google.golang.org/grpc"
)

// ModelRepoService provides gRPC service implementation for model repository operations.
type ModelRepoService struct {
	server.PlatformServiceBase
	pb.UnimplementedModelServiceServer

	// 业务逻辑依赖
	modelBusiness    business.ModelBusiness
	revisionBusiness business.ModelRevisionBusiness

	// 外部客户端
	authClient           clients.AuthClient
	projectManagerClient clients.ProjectManagerClient
}

// NewModelRepoService 创建新的模型仓库服务
func NewModelRepoService(
	comp components.PlatformComponents,
	quotaManagerConn *grpc.ClientConn,
) (server.PlatformService, error) {
	return NewModelRepoServiceWithQuotaClient(comp, quotaManagerConn)
}

// NewModelRepoServiceWithQuotaClient 创建新的模型仓库服务，支持传入配额管理客户端
func NewModelRepoServiceWithQuotaClient(
	comp components.PlatformComponents,
	quotaManagerConn *grpc.ClientConn,
) (server.PlatformService, error) {
	if comp.GetDB() == nil {
		return nil, pkgerrors.NewRPCErrorf(codes.InvalidArguments, "DB instance is nil")
	}

	db := comp.GetDB()

	// 创建共享的依赖实例
	modelRepo := repo.NewModelRepo(db)
	modelRevisionRepo := repo.NewModelRevisionRepo(db)
	jobRepo := repo.NewModelRevisionJobRepo(db)
	modelMapper := mapper.NewModelMapper()
	revisionMapper := mapper.NewRevisionMapper()

	// 创建客户端
	workerClient := clients.NewWorkerClient()
	externalClient := clients.NewExternalClient(db)

	// 创建配额管理客户端
	var quotaClient clients.QuotaManagerClient
	if quotaManagerConn != nil {
		quotaClient = clients.NewQuotaManagerClient(quotaManagerConn)
		zap.S().Info("QuotaManager client initialized successfully")
	} else {
		zap.S().Warn("QuotaManager client not initialized - quota management will be disabled")
	}

	// 先创建 revisionBusiness，因为 modelBusiness 需要依赖它
	modelRevisionBusiness := business.NewModelRevisionBusiness(
		modelRevisionRepo,
		modelRepo,
		revisionMapper,
		modelMapper,
		db,
		workerClient,
		externalClient,
		quotaClient, // 独立的配额管理客户端
	)

	// 使用依赖注入创建业务逻辑层实例
	modelBusiness := business.NewModelBusiness(
		modelRepo,
		modelRevisionRepo,
		jobRepo,
		modelMapper,
		revisionMapper,
		db,
		workerClient,
		externalClient,        // 将 externalClient 作为 authClient 传递
		externalClient,        // 将 externalClient 作为 projectClient 传递
		quotaClient,           // 独立的配额管理客户端
		modelRevisionBusiness, // 版本业务逻辑依赖
	)

	return &ModelRepoService{
		modelBusiness:        modelBusiness,
		revisionBusiness:     modelRevisionBusiness,
		authClient:           externalClient,
		projectManagerClient: externalClient,
	}, nil
}

// ServiceName 返回服务名称
func (s *ModelRepoService) ServiceName() string {
	return "ModelRepoService"
}

// CollectMetrics 收集指标
func (s *ModelRepoService) CollectMetrics() []prometheus.Collector {
	return []prometheus.Collector{}
}

// GetServiceHandlerRegisterFn 返回 gRPC-Gateway 注册函数
func (s *ModelRepoService) GetServiceHandlerRegisterFn() server.ServiceHandlerRegisterFn {
	return pb.RegisterModelServiceHandler
}

// AttachToServer 绑定服务到 gRPC 服务器
func (s *ModelRepoService) AttachToServer(server *grpc.Server) {
	pb.RegisterModelServiceServer(server, s)
}

// ShouldAuth 决定是否对给定的方法进行鉴权
// 明确要求对本服务所有对外方法进行鉴权，确保拦截器会注入用户信息
func (s *ModelRepoService) ShouldAuth(_ context.Context, _ string) bool {
	return true
}
