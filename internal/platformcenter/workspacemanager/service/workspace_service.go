// Package service provides the implementation of the workspace service.
package service

import (
	"context"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/components"
	"gitlab.bjuci.io/platform-be/internal/common/config"
	mqutil "gitlab.bjuci.io/platform-be/internal/common/mq"
	"gitlab.bjuci.io/platform-be/internal/common/offlinejob/mq"
	"gitlab.bjuci.io/platform-be/internal/common/runtime"
	"gitlab.bjuci.io/platform-be/internal/common/server"
	"gitlab.bjuci.io/platform-be/internal/common/types"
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
	msgManager       *manager.MsgManager
	mqConsumer       *mq.Consumer
	serviceName      string
}

// NewWorkspaceService 创建 WorkspaceService 实例
func NewWorkspaceService(comp components.PlatformComponents,
	grpcClients *traininternalapi.GRPCClients,
	factory *runtime.FactoryWithAdapter,
) (server.PlatformService, error) {
	// 从components中获取gorm.DB实例并初始化manager
	db := comp.GetDB()
	workspaceMgr := manager.NewWorkspaceManager(db)
	msgManager := manager.NewMsgManager(workspaceMgr)

	// 初始化workspaceHandler
	workspaceHandler, err := handler.NewWorkspaceHandler(workspaceMgr, db, grpcClients, factory)
	if err != nil {
		return nil, err
	}

	service := &WorkspaceService{
		workspaceMgr:     workspaceMgr,
		workspaceHandler: workspaceHandler,
		msgManager:       msgManager,
		serviceName:      serviceName,
	}

	// 启动MQ消费者（如果MQ组件可用）
	if comp.GetMQ() != nil {
		mqConf := config.GetConfig().RabbitMQ
		// 启动一个goroutine来异步启动MQ消费者
		go func() {
			// 持续重试直到连接成功
			var consumer *mq.Consumer
			var err error
			retryInterval := time.Duration(mqConf.RetryTimes) * time.Second

			for {
				consumer, err = mq.RegisterTrainTaskConsumer(types.WorkspaceQueueName,
					comp.GetMQ(), service, mqutil.RoutingKeyServingManagerStateEventWorkspace)
				if err == nil {
					break
				}
				zap.S().Errorf("Failed to start MQ consumer for workspace tasks: "+
					"%v. Retrying in %v...", err, retryInterval)
				time.Sleep(retryInterval)
			}

			service.mqConsumer = consumer
			zap.S().Infof("Successfully started MQ consumer for workspace tasks on queue: %s", types.WorkspaceQueueName)
		}()
	}

	// log点
	zap.S().Info("WorkspaceService initialization completed")

	return service, nil
}

// HandleJobManagerMessage 实现TaskMsgHandler接口，处理MQ消息
func (s *WorkspaceService) HandleJobManagerMessage(ctx context.Context, msg []byte) error {
	// 委托给msgManager处理具体逻辑
	return s.msgManager.HandleJobManagerMessage(ctx, msg)
}

// Stop 停止服务，包括停止MQ消费者
func (s *WorkspaceService) Stop() error {
	if s.mqConsumer != nil {
		return s.mqConsumer.Stop()
	}
	return nil
}

// CreateWorkspace 创建开发环境
//
// @Summary		创建开发环境
// @Description	创建一个新的开发环境(Jupyter、SSH、VSCode等)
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

// StartWorkspace 启动开发环境
//
// @Summary		启动开发环境
// @Description	启动一个已创建的开叧环境
// @Tags		开发环境管理
// @Accept		json
// @Produce		proto
//
// @Param		workspace_id	path	string	true	"开发环境ID"
//
// @Success		200		{object}	commonpb.SuccessResponse "成功启动开发环境"
// @Failure		400		{object}	commonpb.ErrorResponse	 "请求参数错误"
// @Failure		401		{object}	commonpb.ErrorResponse	 "未授权访问"
// @Failure		403		{object}	commonpb.ErrorResponse	 "权限不足"
// @Failure		404		{object}	commonpb.ErrorResponse	 "开发环境不存在"
// @Failure		409		{object}	commonpb.ErrorResponse	 "状态冲突"
// @Failure		500		{object}	commonpb.ErrorResponse	 "内部服务器错误"
//
// @Router			/api/v2/workspaces/{workspace_id}/start [post]
func (s *WorkspaceService) StartWorkspace(
	ctx context.Context,
	req *pb.QueryWorkspaceRequest,
) (*commonpb.SuccessResponse, error) {
	return s.workspaceHandler.StartWorkspace(ctx, req)
}

// StopWorkspace 停止开发环境
//
// @Summary		停止开发环境
// @Description	停止一个正在运行的开发环境
// @Tags		开发环境管理
// @Accept		json
// @Produce		proto
//
// @Param		workspace_id	path	string	true	"开发环境ID"
//
// @Success		200		{object}	commonpb.SuccessResponse "成功停止开发环境"
// @Failure		400		{object}	commonpb.ErrorResponse	 "请求参数错误"
// @Failure		401		{object}	commonpb.ErrorResponse	 "未授权访问"
// @Failure		403		{object}	commonpb.ErrorResponse	 "权限不足"
// @Failure		404		{object}	commonpb.ErrorResponse	 "开发环境不存在"
// @Failure		409		{object}	commonpb.ErrorResponse	 "状态冲突"
// @Failure		500		{object}	commonpb.ErrorResponse	 "内部服务器错误"
//
// @Router			/api/v2/workspaces/{workspace_id}/stop [post]
func (s *WorkspaceService) StopWorkspace(
	ctx context.Context,
	req *pb.QueryWorkspaceRequest,
) (*commonpb.SuccessResponse, error) {
	return s.workspaceHandler.StopWorkspace(ctx, req)
}

// DeleteWorkspace 删除开发环境
//
// @Summary		删除开发环境
// @Description	删除一个开发环境（仅限本人/本项目及工程，管理员不能操作）
// @Tags		开发环境管理
// @Accept		json
// @Produce		proto
//
// @Param		workspace_id	path	string	true	"开发环境ID"
//
// @Success		200		{object}	commonpb.SuccessResponse "成功删除开发环境"
// @Failure		400		{object}	commonpb.ErrorResponse	 "请求参数错误"
// @Failure		401		{object}	commonpb.ErrorResponse	 "未授权访问"
// @Failure		403		{object}	commonpb.ErrorResponse	 "权限不足（管理员不能操作）"
// @Failure		404		{object}	commonpb.ErrorResponse	 "开发环境不存在"
// @Failure		409		{object}	commonpb.ErrorResponse	 "状态冲突（只有INIT/STOPPED/FAILED可删除）"
// @Failure		500		{object}	commonpb.ErrorResponse	 "内部服务器错误"
//
// @Router			/api/v2/workspaces/{workspace_id} [delete]
func (s *WorkspaceService) DeleteWorkspace(
	ctx context.Context,
	req *pb.QueryWorkspaceRequest,
) (*commonpb.SuccessResponse, error) {
	return s.workspaceHandler.DeleteWorkspace(ctx, req)
}

// UpdateWorkspace 编辑开发环境
//
// @Summary		编辑开发环境
// @Description	编辑一个开发环境的配置（仅限本人/本项目及工程，管理员不能操作）
// @Tags		开发环境管理
// @Accept		json
// @Produce		proto
//
// @Param		workspace_id	path	string					true	"开发环境ID"
// @Param		request		body	pb.UpdateWorkspaceRequest	true	"编辑开发环境请求参数"
//
// @Success		200		{object}	commonpb.SuccessResponse "成功编辑开发环境"
// @Failure		400		{object}	commonpb.ErrorResponse	 "请求参数错误"
// @Failure		401		{object}	commonpb.ErrorResponse	 "未授权访问"
// @Failure		403		{object}	commonpb.ErrorResponse	 "权限不足（管理员不能操作）"
// @Failure		404		{object}	commonpb.ErrorResponse	 "开发环境不存在"
// @Failure		409		{object}	commonpb.ErrorResponse	 "状态冲突（只有INIT/STOPPED/FAILED可编辑）"
// @Failure		500		{object}	commonpb.ErrorResponse	 "内部服务器错误"
//
// @Router			/api/v2/workspaces/{workspace_id} [put]
func (s *WorkspaceService) UpdateWorkspace(
	ctx context.Context,
	req *pb.UpdateWorkspaceRequest,
) (*commonpb.SuccessResponse, error) {
	return s.workspaceHandler.UpdateWorkspace(ctx, req)
}

// ExtendWorkspace 续期开发环境
//
// @Summary		续期开发环境
// @Description	延长开发环境的TTL时间（仅限本人/本项目及工程，管理员不能操作）
// @Tags		开发环境管理
// @Accept		json
// @Produce		proto
//
// @Param		workspace_id	path	string						true	"开发环境ID"
// @Param		request		body	pb.ExtendWorkspaceRequest	true	"续期开发环境请求参数"
//
// @Success		200		{object}	commonpb.SuccessResponse "成功续期开发环境"
// @Failure		400		{object}	commonpb.ErrorResponse	 "请求参数错误（TTL必须>0且<=336小时）"
// @Failure		401		{object}	commonpb.ErrorResponse	 "未授权访问"
// @Failure		403		{object}	commonpb.ErrorResponse	 "权限不足（管理员不能操作）"
// @Failure		404		{object}	commonpb.ErrorResponse	 "开发环境不存在"
// @Failure		409		{object}	commonpb.ErrorResponse	 "状态冲突（DELETING状态不可续期）"
// @Failure		500		{object}	commonpb.ErrorResponse	 "内部服务器错误"
//
// @Router			/api/v2/workspaces/{workspace_id}/extend [post]
func (s *WorkspaceService) ExtendWorkspace(
	ctx context.Context,
	req *pb.ExtendWorkspaceRequest,
) (*commonpb.SuccessResponse, error) {
	return s.workspaceHandler.ExtendWorkspaceLease(ctx, req)
}

// BatchStopWorkspace 批量停止开发环境
//
// @Summary		批量停止开发环境
// @Description	批量停止多个正在运行的开发环境（仅管理员能操作）
// @Tags		开发环境管理
// @Accept		json
// @Produce		proto
//
// @Param		request	body	pb.BatchWorkspaceRequest	true	"批量停止开发环境请求参数"
//
// @Success		200		{object}	pb.BatchWorkspaceResponse "批量停止开发环境响应"
// @Failure		400		{object}	commonpb.ErrorResponse		 "请求参数错误"
// @Failure		401		{object}	commonpb.ErrorResponse		 "未授权访问"
// @Failure		403		{object}	commonpb.ErrorResponse		 "权限不足（仅管理员能操作）"
// @Failure		500		{object}	commonpb.ErrorResponse		 "内部服务器错误"
//
// @Router			/api/v2/workspaces/batch_stop [post]
func (s *WorkspaceService) BatchStopWorkspace(
	ctx context.Context,
	req *pb.BatchWorkspaceRequest,
) (*pb.BatchWorkspaceResponse, error) {
	return s.workspaceHandler.BatchStopWorkspace(ctx, req)
}

// ListWorkspaces 获取开发环境列表
//
// @Summary		获取开发环境列表
// @Description	根据过滤条件获取开发环境列表（管理员可以查看所有）
// @Tags		开发环境管理
// @Accept		json
// @Produce		proto
//
// @Param		request	query	pb.ListWorkspacesRequest	true	"查询开发环境列表请求参数"
//
// @Success		200		{object}	pb.ListWorkspacesResponse	"成功返回开发环境列表"
// @Failure		400		{object}	commonpb.ErrorResponse		"请求参数错误"
// @Failure		401		{object}	commonpb.ErrorResponse		"未授权访问"
// @Failure		403		{object}	commonpb.ErrorResponse		"权限不足"
// @Failure		500		{object}	commonpb.ErrorResponse		"内部服务器错误"
//
// @Router			/api/v2/workspaces [get]
func (s *WorkspaceService) ListWorkspaces(
	ctx context.Context,
	req *pb.ListWorkspacesRequest,
) (*pb.ListWorkspacesResponse, error) {
	return s.workspaceHandler.ListWorkspaces(ctx, req)
}

// GetWorkspace 获取开发环境详情
//
// @Summary		获取开发环境详情
// @Description	根据ID获取开发环境的详细信息（管理员可以查看）
// @Tags		开发环境管理
// @Accept		json
// @Produce		proto
//
// @Param		workspace_id	path	string	true	"开发环境ID"
//
// @Success		200		{object}	pb.GetWorkspaceDetailResponse	"成功返回开发环境详情"
// @Failure		400		{object}	commonpb.ErrorResponse			"请求参数错误"
// @Failure		401		{object}	commonpb.ErrorResponse			"未授权访问"
// @Failure		403		{object}	commonpb.ErrorResponse			"权限不足"
// @Failure		404		{object}	commonpb.ErrorResponse			"开发环境不存在"
// @Failure		500		{object}	commonpb.ErrorResponse			"内部服务器错误"
//
// @Router			/api/v2/workspaces/{workspace_id} [get]
func (s *WorkspaceService) GetWorkspace(
	ctx context.Context,
	req *pb.QueryWorkspaceRequest,
) (*pb.GetWorkspaceDetailResponse, error) {
	return s.workspaceHandler.GetWorkspace(ctx, req)
}

// GetWorkspaceStats 获取开发环境统计信息
//
// @Summary		获取开发环境统计信息
// @Description	统计当前用户可以查询到的开发环境数量，按运行状态分类（管理员无权限）
// @Tags		开发环境管理
// @Accept		json
// @Produce		proto
//
// @Success		200		{object}	pb.GetWorkspaceStatsResponse "成功获取统计信息"
// @Failure		401		{object} commonpb.ErrorResponse	 "未授权访问"
// @Failure		403		{object} commonpb.ErrorResponse	 "权限不足（管理员无权限）"
// @Failure		500		{object} commonpb.ErrorResponse	 "内部服务器错误"
//
// @Router			/api/v2/workspaces/stats [get]
func (s *WorkspaceService) GetWorkspaceStats(
	ctx context.Context,
	req *pb.GetWorkspaceStatsRequest,
) (*pb.GetWorkspaceStatsResponse, error) {
	return s.workspaceHandler.GetWorkspaceStats(ctx, req)
}

// LoginWorkspace Web登录开发环境
//
// @Summary		Web登录开发环境
// @Description	获取Web登录开发环境的跳转URL和Cookie（仅限本人/本项目及工程，管理员不能操作）
// @Tags		开发环境管理
// @Accept		json
// @Produce		proto
//
// @Param		workspace_id	path	string	true	"开发环境ID"
//
// @Success		200		{object}	pb.WebLoginWorkspaceResponse	"成功返回跳转URL和Cookie"
// @Failure		400		{object}	commonpb.ErrorResponse			"请求参数错误"
// @Failure		401		{object}	commonpb.ErrorResponse			"未授权访问"
// @Failure		403		{object}	commonpb.ErrorResponse			"权限不足（管理员不能操作）"
// @Failure		404		{object}	commonpb.ErrorResponse			"开发环境不存在"
// @Failure		409		{object}	commonpb.ErrorResponse			"状态冲突（只有RUNNING可登录）"
// @Failure		500		{object}	commonpb.ErrorResponse			"内部服务器错误"
//
// @Router			/api/v2/workspaces/login/{workspace_id} [post]
func (s *WorkspaceService) LoginWorkspace(
	ctx context.Context,
	req *pb.QueryWorkspaceRequest,
) (*pb.LoginWorkspaceResponse, error) {
	return s.workspaceHandler.LoginWorkspace(ctx, req)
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
