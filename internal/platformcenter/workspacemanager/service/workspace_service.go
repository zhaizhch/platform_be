// Package service provides the implementation of the workspace service.
package service

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/components"
	"gitlab.bjuci.io/platform-be/internal/common/runtime"
	"gitlab.bjuci.io/platform-be/internal/common/server"
	traininternalapi "gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/internalapi"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/workspacemanager/handler"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/workspacemanager/manager"
	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/workspacemanager"

	"github.com/prometheus/client_golang/prometheus"
	"go.uber.org/zap"
	"google.golang.org/grpc"
)

// 服务名称常量
const serviceName = "WorkspaceService"

// WorkspaceService 开发环境服务
type WorkspaceService struct {
	server.PlatformServiceBase
	pb.UnimplementedWorkspaceServiceServer

	workspaceMgr     manager.WorkspaceManagerInterface
	workspaceHandler *handler.WorkspaceHandler
}

// NewWorkspaceService 创建 WorkspaceService 实例
func NewWorkspaceService(comp components.PlatformComponents,
	grpcClients *traininternalapi.GRPCClients,
	factory *runtime.FactoryWithAdapter,
) (server.PlatformService, error) {
	// 从components中获取gorm.DB实例并初始化manager
	db := comp.GetDB()
	workspaceMgr := manager.NewWorkspaceManager(db)

	// 初始化workspaceHandler
	workspaceHandler, err := handler.NewWorkspaceHandler(workspaceMgr, db, grpcClients, factory)
	if err != nil {
		return nil, err
	}

	service := &WorkspaceService{
		workspaceMgr:     workspaceMgr,
		workspaceHandler: workspaceHandler,
	}

	// log点
	zap.S().Info("WorkspaceService initialization completed")

	return service, nil
}

// CreateWorkspace 创建开发环境
//
// @Summary		创建开发环境
// @Description	创建一个新的开发环境（Jupyter、SSH、VSCode等）
// @Tags		开发环境管理
// @Accept		json
// @Produce		proto
//
// @Param		request	body		pb.CreateWorkspaceRequest	true	"创建开发环境请求参数"
//
// @Success		200		{object}	commonpb.SuccessResponse "成功创建开发环境"
// @Failure		400		{object}	commonpb.ErrorResponse	 "请求参数错误"
// @Failure		401		{object}	commonpb.ErrorResponse	 "未授权访问"
// @Failure		403		{object}	commonpb.ErrorResponse	 "权限不足"
// @Failure		500		{object}	commonpb.ErrorResponse	 "内部服务器错误"
//
// @Router			/api/v2/workspaces [post]
func (s *WorkspaceService) CreateWorkspace(
	ctx context.Context,
	req *pb.CreateWorkspaceRequest,
) (*commonpb.SuccessResponse, error) {
	return s.workspaceHandler.CreateWorkspace(ctx, req)
}

// AttachToServer binds the WorkspaceService to the given gRPC server.
func (s *WorkspaceService) AttachToServer(server *grpc.Server) {
	pb.RegisterWorkspaceServiceServer(server, s)
}

// GetServiceHandlerRegisterFn returns the function to register the service as a grpc-gateway handler.
func (s *WorkspaceService) GetServiceHandlerRegisterFn() server.ServiceHandlerRegisterFn {
	return pb.RegisterWorkspaceServiceHandler
}

// CollectMetrics returns the Prometheus collectors for the service (currently empty).
func (s *WorkspaceService) CollectMetrics() []prometheus.Collector {
	return []prometheus.Collector{}
}

// ServiceName returns the name of the workspace service.
func (s *WorkspaceService) ServiceName() string {
	return serviceName
}
