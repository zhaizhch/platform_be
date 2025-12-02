package service

import (
	"context"
	"fmt"
	"strconv"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/components"
	pkgerrors "gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/grpcdial"
	"gitlab.bjuci.io/platform-be/internal/common/interceptor/timeout"
	"gitlab.bjuci.io/platform-be/internal/common/server"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/business"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/infra/clients"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/mapper"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/repo"
	pbjob "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/jobmanager"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/modelrepo"

	"github.com/prometheus/client_golang/prometheus"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"gorm.io/gorm"
)

// ModelRepoServiceConfig 服务配置结构
type ModelRepoServiceConfig struct {
	DB                    *gorm.DB
	QuotaManagerEndpoint  string
	ServicePort           int
	QuotaManagerConn      *grpc.ClientConn // 如果提供则直接使用，否则根据 QuotaManagerEndpoint 创建
	TicketManagerConn     *grpc.ClientConn // 如果提供则直接使用，否则根据 ServicePort 创建
	FakeModelWorkerClient bool             // 是否使用 fake worker client
}

// Validate 验证配置
func (c *ModelRepoServiceConfig) Validate() error {
	if c.DB == nil {
		return pkgerrors.NewRPCErrorf(codes.InvalidArguments, "database connection is required")
	}
	// 连接可以通过 Conn 直接提供，或者通过 Endpoint/ServicePort 创建
	// 所以这里不强制要求 Conn 非 nil
	return nil
}

// buildConnections 根据配置创建连接
func (c *ModelRepoServiceConfig) buildConnections() error {
	// 创建 QuotaManager 连接
	if c.QuotaManagerConn == nil {
		if c.QuotaManagerEndpoint == "" {
			return pkgerrors.NewRPCErrorf(codes.InvalidArguments, "quota manager connection or endpoint is required")
		}
		conn, err := grpc.NewClient(
			c.QuotaManagerEndpoint,
			grpcdial.Options(grpcdial.SetOptionParams(timeout.InfinityTimeout))...)
		if err != nil {
			return pkgerrors.NewRPCErrorf(codes.ConnectError, "failed to create quota manager connection: %v", err)
		}
		c.QuotaManagerConn = conn
	}

	// 创建 TicketManager 连接（连接到本地 platformcenter）
	if c.TicketManagerConn == nil {
		if c.ServicePort == 0 {
			return pkgerrors.NewRPCErrorf(
				codes.InvalidArguments,
				"ticket manager connection or service port is required",
			)
		}
		commonEndpoint := "localhost:" + strconv.Itoa(c.ServicePort)
		conn, err := grpc.NewClient(
			commonEndpoint,
			grpcdial.Options(grpcdial.SetOptionParams(timeout.InfinityTimeout))...)
		if err != nil {
			return pkgerrors.NewRPCErrorf(codes.ConnectError, "failed to create ticket manager connection: %v", err)
		}
		c.TicketManagerConn = conn
	}

	return nil
}

// Repositories 仓库依赖集合
type Repositories struct {
	ModelRepo         repo.ModelRepo
	ModelRevisionRepo repo.ModelRevisionRepo
}

// Mappers 映射器依赖集合
type Mappers struct {
	ModelMapper    *mapper.ModelMapper
	RevisionMapper *mapper.RevisionMapper
}

// Clients 客户端依赖集合
type Clients struct {
	WorkerClient   clients.WorkerClient
	ExternalClient clients.ExternalClient
	QuotaClient    clients.QuotaManagerClient
	TicketClient   clients.TicketManagerClient
	JobClient      clients.JobClient
}

// Businesses 业务逻辑依赖集合
type Businesses struct {
	ModelBusiness    business.ModelBusiness
	RevisionBusiness business.ModelRevisionBusiness
}

// DependencyFactory 依赖工厂
type DependencyFactory struct {
	config *ModelRepoServiceConfig
}

// NewDependencyFactory 创建依赖工厂
func NewDependencyFactory(config *ModelRepoServiceConfig) *DependencyFactory {
	return &DependencyFactory{config: config}
}

// CreateRepositories 创建仓库依赖
func (f *DependencyFactory) CreateRepositories() (*Repositories, error) {
	return &Repositories{
		ModelRepo:         repo.NewModelRepo(f.config.DB),
		ModelRevisionRepo: repo.NewModelRevisionRepo(f.config.DB),
	}, nil
}

// CreateMappers 创建映射器依赖
func (f *DependencyFactory) CreateMappers() *Mappers {
	return &Mappers{
		ModelMapper:    mapper.NewModelMapper(),
		RevisionMapper: mapper.NewRevisionMapper(),
	}
}

// CreateClients 创建客户端依赖
func (f *DependencyFactory) CreateClients() (*Clients, error) {
	// 验证数据库连接不为nil（双重保险，Validate()已经检查过，但这里再次检查以确保安全）
	if f.config.DB == nil {
		return nil, pkgerrors.NewRPCErrorf(codes.ConnectError, "database connection is nil")
	}

	// 创建必需的外部客户端
	// 根据配置决定使用 fake worker 还是真实 worker（参考 dataset 的实现）
	var workerClient clients.WorkerClient
	if f.config.FakeModelWorkerClient {
		zap.S().Info("Using fake model worker client for testing")
		workerClient = clients.NewFakeWorkerClient()
	} else {
		// 使用真实 worker client，从环境变量 WORKER_SERVICE_URL 读取，默认值为 http://localhost:8081
		workerClient = clients.NewWorkerClient()
	}
	externalClient := clients.NewExternalClient(f.config.DB)

	// 创建必需的配额管理客户端
	if f.config.QuotaManagerConn == nil {
		return nil, pkgerrors.NewRPCErrorf(codes.ConnectError, "quota manager connection is nil")
	}
	quotaClient := clients.NewQuotaManagerClient(f.config.QuotaManagerConn)
	if quotaClient == nil {
		return nil, pkgerrors.NewRPCErrorf(codes.ConnectError, "failed to create quota manager client")
	}
	zap.S().Info("QuotaManager client initialized successfully")

	// 创建必需的工单管理客户端
	if f.config.TicketManagerConn == nil {
		return nil, pkgerrors.NewRPCErrorf(codes.ConnectError, "ticket manager connection is nil")
	}
	ticketClient := clients.NewTicketManagerClient(f.config.TicketManagerConn)
	if ticketClient == nil {
		return nil, pkgerrors.NewRPCErrorf(codes.ConnectError, "failed to create ticket manager client")
	}
	zap.S().Info("TicketManager client initialized successfully")

	// 创建必需的 JobManager 客户端（复用 TicketManagerConn，因为它们都连接到本地 platformcenter）
	jobManagerClient := pbjob.NewJobManagerServiceClient(f.config.TicketManagerConn)
	jobClient := clients.NewJobClient(jobManagerClient)
	zap.S().Info("JobManager client initialized successfully")

	return &Clients{
		WorkerClient:   workerClient,
		ExternalClient: externalClient,
		QuotaClient:    quotaClient,
		TicketClient:   ticketClient,
		JobClient:      jobClient,
	}, nil
}

// CreateBusinesses 创建业务逻辑依赖
func (f *DependencyFactory) CreateBusinesses(
	repos *Repositories,
	mappers *Mappers,
	clients *Clients,
) (*Businesses, error) {
	// 先创建 revisionBusiness
	revisionBusiness := business.NewModelRevisionBusiness(
		repos.ModelRevisionRepo,
		repos.ModelRepo,
		mappers.RevisionMapper,
		mappers.ModelMapper,
		f.config.DB,
		clients.WorkerClient,
		clients.ExternalClient,
		clients.QuotaClient,
		clients.TicketClient,
		clients.JobClient,
	)

	// 再创建 modelBusiness
	modelBusiness := business.NewModelBusiness(
		repos.ModelRepo,
		repos.ModelRevisionRepo,
		mappers.ModelMapper,
		mappers.RevisionMapper,
		f.config.DB,
		clients.WorkerClient,
		clients.ExternalClient, // 将 externalClient 作为 authClient 传递
		clients.ExternalClient, // 将 externalClient 作为 projectClient 传递
		clients.QuotaClient,    // 独立的配额管理客户端
		clients.JobClient,      // Job客户端，用于检查模型是否正在被任务使用
		revisionBusiness,       // 版本业务逻辑依赖
	)

	return &Businesses{
		ModelBusiness:    modelBusiness,
		RevisionBusiness: revisionBusiness,
	}, nil
}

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
//
// 参数：
// - comp: 平台组件，包含 DB、MQ 等
// - quotaManagerEndpoint: 配额管理服务的端点地址
// - servicePort: 服务端口，用于创建到本地 platformcenter 的连接（ticket manager 的 conn）
func NewModelRepoService(
	comp components.PlatformComponents,
	quotaManagerEndpoint string,
	servicePort int,
	fakeModelWorkerClient bool,
) (server.PlatformService, error) {
	// 1. 获取数据库连接并立即检查
	db := comp.GetDB()
	if db == nil {
		return nil, fmt.Errorf(
			"database connection is required: PlatformComponents.GetDB() returned nil. " +
				"Please ensure that EnableDB option is set to true when creating PlatformComponents",
		)
	}

	// 2. 构建配置
	config := &ModelRepoServiceConfig{
		DB:                    db,
		QuotaManagerEndpoint:  quotaManagerEndpoint,
		ServicePort:           servicePort,
		QuotaManagerConn:      nil, // 内部创建
		TicketManagerConn:     nil, // 内部创建
		FakeModelWorkerClient: fakeModelWorkerClient,
	}

	// 3. 验证配置
	if err := config.Validate(); err != nil {
		return nil, err
	}

	// 4. 创建连接（如果需要）
	if err := config.buildConnections(); err != nil {
		return nil, err
	}

	// 5. 创建依赖工厂
	factory := NewDependencyFactory(config)

	// 6. 按顺序创建依赖
	repos, err := factory.CreateRepositories()
	if err != nil {
		return nil, fmt.Errorf("failed to create repositories: %w", err)
	}

	mappers := factory.CreateMappers()

	clientsInst, err := factory.CreateClients()
	if err != nil {
		return nil, fmt.Errorf("failed to create clients: %w", err)
	}

	businesses, err := factory.CreateBusinesses(repos, mappers, clientsInst)
	if err != nil {
		return nil, fmt.Errorf("failed to create businesses: %w", err)
	}

	// 6. 创建服务实例
	return &ModelRepoService{
		modelBusiness:        businesses.ModelBusiness,
		revisionBusiness:     businesses.RevisionBusiness,
		authClient:           clientsInst.ExternalClient,
		projectManagerClient: clientsInst.ExternalClient,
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
