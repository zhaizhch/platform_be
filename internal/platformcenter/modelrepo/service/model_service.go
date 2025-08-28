package service

import (
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/components"
	"gitlab.bjuci.io/platform-be/internal/common/server"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/modelrepo"

	"github.com/prometheus/client_golang/prometheus"
	"google.golang.org/grpc"
)

type ModelRepoService struct {
	server.PlatformServiceBase
	pb.UnimplementedModelServiceServer

	// 业务逻辑依赖将在后续实现时添加
	// modelBusiness         business.ModelBusiness
	// modelRevisionBusiness business.ModelRevisionBusiness
}

// NewModelRepoService 创建新的模型仓库服务
func NewModelRepoService(comp components.PlatformComponents) (server.PlatformService, error) {
	if comp.GetDB() == nil {
		return nil, fmt.Errorf("DB instance is nil")
	}

	// 初始化业务逻辑层依赖
	// TODO: 这里需要根据实际的Repository实现来初始化
	// modelRepo := repo.NewModelRepo(comp.GetDB())
	// revisionRepo := repo.NewModelRevisionRepo(comp.GetDB())
	// modelBusiness := business.NewModelBusiness(modelRepo, comp.GetDB())
	// modelRevisionBusiness := business.NewModelRevisionBusiness(revisionRepo, comp.GetDB())

	return &ModelRepoService{
		// modelBusiness:         modelBusiness,
		// modelRevisionBusiness: modelRevisionBusiness,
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
