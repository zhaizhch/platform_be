// Package service implements the gRPC service for managing training tasks.
package service

import (
	"context"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/components"
	"gitlab.bjuci.io/platform-be/internal/common/config"
	mqutil "gitlab.bjuci.io/platform-be/internal/common/mq"
	"gitlab.bjuci.io/platform-be/internal/common/offlinejob/mq"
	"gitlab.bjuci.io/platform-be/internal/common/redis"
	"gitlab.bjuci.io/platform-be/internal/common/runtime"
	"gitlab.bjuci.io/platform-be/internal/common/server"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/internalapi"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/manager"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/manager/handler"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/trainutils"
	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/trainmanager"

	"github.com/prometheus/client_golang/prometheus"
	"go.uber.org/zap"
	"google.golang.org/grpc"
)

// TrainService is online inference service
type TrainService struct {
	server.PlatformServiceBase
	pb.UnimplementedTrainServiceServer

	taskMgr        manager.TrainTaskManagerInterface
	trainHandler   *handler.TrainHandler
	metricsHandler *handler.MetricsHandler
	msgManager     *manager.MsgManager
	mqConsumer     *mq.Consumer
	failoverMgr    *FailoverManager
	serviceName    string
}

// NewTrainService 创建 TrainService 实例
func NewTrainService(comp components.PlatformComponents,
	grpcClients *internalapi.GRPCClients,
	factory *runtime.FactoryWithAdapter,
) (server.PlatformService, error) {
	// 从components中获取gorm.DB实例并初始化manager
	db := comp.GetDB()
	taskMgr := manager.NewTrainTaskManager(db)
	msgManager := manager.NewMsgManager(taskMgr)

	// 初始化metricsHandler用于训练处理器和自身使用
	metricsHandler := handler.NewMetricsHandler(taskMgr, db)
	trainHandler, err := handler.NewTrainHandler(taskMgr, metricsHandler, db, grpcClients, factory)
	if err != nil {
		return nil, err
	}

	// 初始化trainHandler，并传递endpoint参数用于gRPC客户端初始化
	service := &TrainService{
		taskMgr:        taskMgr,
		trainHandler:   trainHandler,
		metricsHandler: metricsHandler,
		msgManager:     msgManager,
		serviceName:    "TrainService",
	}

	// 初始化故障转移管理器
	service.failoverMgr = NewFailoverManager(taskMgr, trainHandler, comp)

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
				consumer, err = mq.RegisterTrainTaskConsumer(types.TrainQueueName,
					comp.GetMQ(), service, mqutil.RoutingKeyJobManagerTraining)
				if err == nil {
					break
				}
				zap.S().Errorf("Failed to start MQ consumer for train tasks: %v. Retrying in %v...", err, retryInterval)
				time.Sleep(retryInterval)
			}

			service.mqConsumer = consumer
			zap.S().Infof("Successfully started MQ consumer for train tasks on queue: %s", types.TrainQueueName)
		}()
	}

	isFailover := trainutils.GetTrainConfig().Basic.IsFailover
	if !isFailover {
		zap.S().Infof("Failover is disabled, skipping failover process")
		return service, nil
	}

	// 等待服务完全启动，改为基于Redis连接健康检查的等待机制
	ctx := context.Background()
	zap.S().Debugf("redis client is %v", comp.GetRedis())
	runFlag, err := redis.RequireFailover(ctx,
		comp.GetRedis(), redis.TrainFailoverLockKey, 10*time.Minute)
	if err != nil {
		zap.S().Errorf("Failed to require failover: %v", err)
		return nil, err
	}

	if runFlag {
		// 执行同步非终态任务的逻辑
		err = service.failoverMgr.SyncNonTerminalJobs(ctx)
		if err != nil {
			zap.S().Errorf("Failed to sync non-terminal jobs: %v", err)
			return nil, err
		}
	}

	zap.S().Info("Successfully completed failover process")

	return service, nil
}

// HandleJobManagerMessage 实现TaskMsgHandler接口，处理MQ消息
func (s *TrainService) HandleJobManagerMessage(ctx context.Context, msg []byte) error {
	// 委托给msgManager处理具体逻辑
	return s.msgManager.HandleJobManagerMessage(ctx, msg)
}

// Stop 停止服务，包括停止MQ消费者
func (s *TrainService) Stop() error {
	if s.mqConsumer != nil {
		return s.mqConsumer.Stop()
	}
	return nil
}

// GetFineTuneTask 获取微调任务详情
//
//	@Summary		获取微调任务详情
//	@Description	根据训练ID获取微调任务的详细信息
//	@Tags			训练管理
//	@Accept			json
//	@Produce		proto
//
//	@Param			request	body		pb.QueryTaskRequest	true	"查询任务请求参数"
//
//	@Success		200		{object}	pb.GetTaskDetailResponse	"成功返回训练任务详情"
//	@Failure		400		{object}	pb.GetTaskDetailResponse	"请求参数错误"
//	@Failure		401		{object}	pb.GetTaskDetailResponse	"未授权访问"
//	@Failure		403		{object}	pb.GetTaskDetailResponse	"权限不足"
//	@Failure		404		{object}	pb.GetTaskDetailResponse	"任务未找到"
//	@Failure		500		{object}	pb.GetTaskDetailResponse	"内部服务器错误"
//
//	@Router			/api/v2/finetunes/{train_id} [get]
func (s *TrainService) GetFineTuneTask(
	ctx context.Context,
	req *pb.QueryTaskRequest,
) (*pb.GetTaskDetailResponse, error) {
	return s.trainHandler.GetTaskDetail(ctx, req, api.JobTypeFinetunes)
}

// GetTrainTask 获取训练任务详情
//
//	@Summary		获取训练任务详情
//	@Description	根据训练ID获取训练任务的详细信息
//	@Tags			训练管理
//	@Accept			json
//	@Produce		proto
//
//	@Param			request	body		pb.QueryTaskRequest	true	"查询任务请求参数"
//
//	@Success		200		{object}	pb.GetTaskDetailResponse	"成功返回训练任务详情"
//	@Failure		400		{object}	pb.GetTaskDetailResponse	"请求参数错误"
//	@Failure		401		{object}	pb.GetTaskDetailResponse	"未授权访问"
//	@Failure		403		{object}	pb.GetTaskDetailResponse	"权限不足"
//	@Failure		404		{object}	pb.GetTaskDetailResponse	"任务未找到"
//	@Failure		500		{object}	pb.GetTaskDetailResponse	"内部服务器错误"
//
//	@Router			/api/v2/trainings/{train_id} [get]
func (s *TrainService) GetTrainTask(
	ctx context.Context,
	req *pb.QueryTaskRequest,
) (*pb.GetTaskDetailResponse, error) {
	return s.trainHandler.GetTaskDetail(ctx, req, api.JobTypeTrainings)
}

// ListFineTuneTasks 获取微调任务列表
//
//	@Summary		获取微调任务列表
//	@Description	根据过滤条件获取微调任务列表
//	@Tags			训练管理
//	@Accept			json
//	@Produce		proto
//
//	@Param			request	query		pb.ListTasksRequest	true	"查询任务列表请求参数"
//
//	@Success		200		{object}	pb.ListTasksResponse	"成功返回训练任务列表"
//	@Failure		400		{object}	pb.ListTasksResponse	"请求参数错误"
//	@Failure		401		{object}	pb.ListTasksResponse	"未授权访问"
//	@Failure		403		{object}	pb.ListTasksResponse	"权限不足"
//	@Failure		500		{object}	pb.ListTasksResponse	"内部服务器错误"
//
//	@Router			/api/v2/finetunes [get]
func (s *TrainService) ListFineTuneTasks(
	ctx context.Context,
	req *pb.ListTasksRequest,
) (*pb.ListTasksResponse, error) {
	return s.trainHandler.ListTasks(ctx, req, api.JobTypeFinetunes)
}

// ListTrainTasks 获取训练任务列表
//
//	@Summary		获取训练任务列表
//	@Description	根据过滤条件获取训练任务列表
//	@Tags			训练管理
//	@Accept			json
//	@Produce		proto
//
//	@Param			request	query		pb.ListTasksRequest	true	"查询任务列表请求参数"
//
//	@Success		200		{object}	pb.ListTasksResponse	"成功返回训练任务列表"
//	@Failure		400		{object}	pb.ListTasksResponse	"请求参数错误"
//	@Failure		401		{object}	pb.ListTasksResponse	"未授权访问"
//	@Failure		403		{object}	pb.ListTasksResponse	"权限不足"
//	@Failure		500		{object}	pb.ListTasksResponse	"内部服务器错误"
//
//	@Router			/api/v2/trainings [get]
func (s *TrainService) ListTrainTasks(
	ctx context.Context,
	req *pb.ListTasksRequest,
) (*pb.ListTasksResponse, error) {
	return s.trainHandler.ListTasks(ctx, req, api.JobTypeTrainings)
}

// CreateFineTuneTask 创建微调任务
//
// @Summary		创建微调任务
// @Description	创建微调任务
// @Tags			训练管理
// @Accept			json
// @Produce		proto
//
// @Param			request	body		pb.CreateFinetunesTaskRequest	true	"创建微调任务请求参数"
//
// @Success		200		{object}	commonpb.SuccessResponse	"成功创建微调任务"
// @Failure		400		{object}	commonpb.SuccessResponse	"请求参数错误"
// @Failure		401		{object}	commonpb.SuccessResponse	"未授权访问"
// @Failure		403		{object}	commonpb.SuccessResponse	"权限不足"
// @Failure		500		{object}	commonpb.SuccessResponse	"内部服务器错误"
//
// @Router			/api/v2/finetunes [post]
func (s *TrainService) CreateFineTuneTask(
	ctx context.Context,
	req *pb.CreateFinetunesTaskRequest,
) (*commonpb.SuccessResponse, error) {
	return s.trainHandler.CreateFineTuneTask(ctx, req, api.JobTypeFinetunes)
}

// CreateTrainTask 创建训练任务
//
// @Summary		创建训练任务
// @Description	创建训练任务
// @Tags			训练管理
// @Accept			json
// @Produce		proto
//
// @Param			request	body		pb.CreateTrainingsTaskRequest	true	"创建训练任务请求参数"
//
// @Success		200		{object}	commonpb.SuccessResponse	"成功创建训练任务"
// @Failure		400		{object}	commonpb.SuccessResponse	"请求参数错误"
// @Failure		401		{object}	commonpb.SuccessResponse	"未授权访问"
// @Failure		403		{object}	commonpb.SuccessResponse	"权限不足"
// @Failure		500		{object}	commonpb.SuccessResponse	"内部服务器错误"
//
// @Router			/api/v2/trainings [post]
func (s *TrainService) CreateTrainTask(
	ctx context.Context,
	req *pb.CreateTrainingsTaskRequest,
) (*commonpb.SuccessResponse, error) {
	return s.trainHandler.CreateTrainTask(ctx, req, api.JobTypeTrainings)
}

// CancelFineTuneTask 取消微调任务
//
//	@Summary		取消微调任务
//	@Description	根据训练ID取消微调任务，仅允许取消处于非终态的任务
//	@Tags			训练管理
//	@Accept			json
//	@Produce		proto
//
//	@Param			request	body		pb.QueryTaskRequest	true	"取消任务请求参数"
//
//	@Success		200		{object}	commonpb.SuccessResponse	"成功取消训练任务"
//	@Failure		400		{object}	commonpb.SuccessResponse	"请求参数错误"
//	@Failure		401		{object}	commonpb.SuccessResponse	"未授权访问"
//	@Failure		403		{object}	commonpb.SuccessResponse	"权限不足"
//	@Failure		404		{object}	commonpb.SuccessResponse	"任务未找到"
//	@Failure		409		{object}	commonpb.SuccessResponse	"任务状态冲突，无法取消"
//	@Failure		500		{object}	commonpb.SuccessResponse	"内部服务器错误"
//
//	@Router			/api/v2/finetunes/{train_id}/cancel [post]
func (s *TrainService) CancelFineTuneTask(
	ctx context.Context,
	req *pb.QueryTaskRequest,
) (*commonpb.SuccessResponse, error) {
	return s.trainHandler.CancelTask(ctx, req, api.JobTypeFinetunes)
}

// CancelTrainTask 取消训练任务
//
//	@Summary		取消训练任务
//	@Description	根据训练ID取消训练任务，仅允许取消处于非终态的任务
//	@Tags			训练管理
//	@Accept			json
//	@Produce		proto
//
//	@Param			request	body		pb.QueryTaskRequest	true	"取消任务请求参数"
//
//	@Success		200		{object}	commonpb.SuccessResponse	"成功取消训练任务"
//	@Failure		400		{object}	commonpb.SuccessResponse	"请求参数错误"
//	@Failure		401		{object}	commonpb.SuccessResponse	"未授权访问"
//	@Failure		403		{object}	commonpb.SuccessResponse	"权限不足"
//	@Failure		404		{object}	commonpb.SuccessResponse	"任务未找到"
//	@Failure		409		{object}	commonpb.SuccessResponse	"任务状态冲突，无法取消"
//	@Failure		500		{object}	commonpb.SuccessResponse	"内部服务器错误"
//
//	@Router			/api/v2/trainings/{train_id}/cancel [post]
func (s *TrainService) CancelTrainTask(
	ctx context.Context,
	req *pb.QueryTaskRequest,
) (*commonpb.SuccessResponse, error) {
	// 返回成功响应
	return s.trainHandler.CancelTask(ctx, req, api.JobTypeTrainings)
}

// DeleteFineTuneTask 删除微调任务
//
//	@Summary		删除微调任务
//	@Description	根据训练ID删除微调任务，仅允许删除处于终态（成功、失败、取消）的任务
//	@Tags			训练管理
//	@Accept			json
//	@Produce		proto
//
//	@Param			request	body		pb.QueryTaskRequest	true	"删除任务请求参数"
//
//	@Success		200		{object}	commonpb.SuccessResponse	"成功删除训练任务"
//	@Failure		400		{object}	commonpb.SuccessResponse	"请求参数错误"
//	@Failure		401		{object}	commonpb.SuccessResponse	"未授权访问"
//	@Failure		403		{object}	commonpb.SuccessResponse	"权限不足"
//	@Failure		404		{object}	commonpb.SuccessResponse	"任务未找到"
//	@Failure		409		{object}	commonpb.SuccessResponse	"任务状态冲突，无法删除"
//	@Failure		500		{object}	commonpb.SuccessResponse	"内部服务器错误"
//
//	@Router			/api/v2/finetunes/{train_id} [delete]
func (s *TrainService) DeleteFineTuneTask(
	ctx context.Context,
	req *pb.QueryTaskRequest,
) (*commonpb.SuccessResponse, error) {
	return s.trainHandler.DeleteTask(ctx, req, api.JobTypeFinetunes)
}

// DeleteTrainTask 删除训练任务
//
//	@Summary		删除训练任务
//	@Description	根据训练ID删除训练任务，仅允许删除处于终态（成功、失败、取消）的任务
//	@Tags			训练管理
//	@Accept			json
//	@Produce		proto
//
//	@Param			request	body		pb.QueryTaskRequest	true	"删除任务请求参数"
//
//	@Success		200		{object}	commonpb.SuccessResponse	"成功删除训练任务"
//	@Failure		400		{object}	commonpb.SuccessResponse	"请求参数错误"
//	@Failure		401		{object}	commonpb.SuccessResponse	"未授权访问"
//	@Failure		403		{object}	commonpb.SuccessResponse	"权限不足"
//	@Failure		404		{object}	commonpb.SuccessResponse	"任务未找到"
//	@Failure		409		{object}	commonpb.SuccessResponse	"任务状态冲突，无法删除"
//	@Failure		500		{object}	commonpb.SuccessResponse	"内部服务器错误"
//
//	@Router			/api/v2/trainings/{train_id} [delete]
func (s *TrainService) DeleteTrainTask(
	ctx context.Context,
	req *pb.QueryTaskRequest,
) (*commonpb.SuccessResponse, error) {
	// 返回成功响应
	return s.trainHandler.DeleteTask(ctx, req, api.JobTypeTrainings)
}

// BatchCancelFineTuneTask 批量取消微调任务
//
//	@Summary		批量取消微调任务
//	@Description	批量取消微调任务，仅允许取消处于非终态的任务
//	@Tags			训练管理
//	@Accept			json
//	@Produce		proto
//
//	@Param			request	body		pb.BatchCancelDeleteRequest	true	"批量取消任务请求参数"
//
//	@Success		200		{object}	pb.BatchCancelDeleteResponse	"成功批量取消训练任务"
//	@Failure		400		{object}	pb.BatchCancelDeleteResponse	"请求参数错误"
//	@Failure		401		{object}	pb.BatchCancelDeleteResponse	"未授权访问"
//	@Failure		403		{object}	pb.BatchCancelDeleteResponse	"权限不足"
//	@Failure		404		{object}	pb.BatchCancelDeleteResponse	"任务未找到"
//	@Failure		409		{object}	pb.BatchCancelDeleteResponse	"任务状态冲突，无法取消"
//	@Failure		500		{object}	pb.BatchCancelDeleteResponse	"内部服务器错误"
//
//	@Router			/api/v2/finetunes/cancel [post]
func (s *TrainService) BatchCancelFineTuneTask(
	ctx context.Context,
	req *pb.BatchCancelDeleteRequest,
) (*pb.BatchCancelDeleteResponse, error) {
	return s.trainHandler.BatchCancelTask(ctx, req, api.JobTypeFinetunes)
}

// BatchCancelTrainTask 批量取消训练任务
//
//	@Summary		批量取消训练任务
//	@Description	批量取消训练任务，仅允许取消处于非终态的任务
//	@Tags			训练管理
//	@Accept			json
//	@Produce		proto
//
//	@Param			request	body		pb.BatchCancelDeleteRequest	true	"批量取消任务请求参数"
//
//	@Success		200		{object}	pb.BatchCancelDeleteResponse	"成功批量取消训练任务"
//	@Failure		400		{object}	pb.BatchCancelDeleteResponse	"请求参数错误"
//	@Failure		401		{object}	pb.BatchCancelDeleteResponse	"未授权访问"
//	@Failure		403		{object}	pb.BatchCancelDeleteResponse	"权限不足"
//	@Failure		404		{object}	pb.BatchCancelDeleteResponse	"任务未找到"
//	@Failure		409		{object}	pb.BatchCancelDeleteResponse	"任务状态冲突，无法取消"
//	@Failure		500		{object}	pb.BatchCancelDeleteResponse	"内部服务器错误"
//
//	@Router			/api/v2/trainings/cancel [post]
func (s *TrainService) BatchCancelTrainTask(
	ctx context.Context,
	req *pb.BatchCancelDeleteRequest,
) (*pb.BatchCancelDeleteResponse, error) {
	return s.trainHandler.BatchCancelTask(ctx, req, api.JobTypeTrainings)
}

/**************************** 训练指标 相关接口*/

// CreateMetrics 创建训练任务指标
//
// @Summary		创建训练任务指标
// @Description	创建训练任务指标，仅允许创建处于终态（成功、失败、取消）的任务
// @Tags			训练管理
// @Accept			json
// @Produce		proto
//
// @Param			request	body		pb.CreateMetricsRequest	true	"创建任务指标请求参数"
//
// @Success		200		{object}	commonpb.SuccessResponse	"成功创建训练任务指标"
// @Failure		400		{object}	commonpb.SuccessResponse	"请求参数错误"
// @Failure		401		{object}	commonpb.SuccessResponse	"未授权访问"
// @Failure		403		{object}	commonpb.SuccessResponse	"权限不足"
// @Failure		404		{object}	commonpb.SuccessResponse	"任务未找到"
// @Failure		409		{object}	commonpb.SuccessResponse	"任务状态冲突，无法创建"
// @Failure		500		{object}	commonpb.SuccessResponse	"内部服务器错误"
//
// @Router			/api/v2/trainings/metrics [post]
func (s *TrainService) CreateMetrics(
	ctx context.Context,
	req *pb.CreateMetricsRequest,
) (*commonpb.SuccessResponse, error) {
	return s.metricsHandler.CreateMetrics(ctx, req)
}

// GetTrainMetrics 获取训练任务指标
//
// @Summary		获取训练任务指标
// @Description	获取训练任务指标
// @Tags			训练管理
// @Accept			json
// @Produce		proto
//
// @Param			request	query		TrainServiceQueryParams	true	"获取任务指标请求参数"
//
// @Success		200		{object}	pb.GetTrainMetricsResponse	"成功获取训练任务指标"
// @Failure		400		{object}	commonpb.SuccessResponse	"请求参数错误"
// @Failure		401		{object}	commonpb.SuccessResponse	"未授权访问"
// @Failure		403		{object}	commonpb.SuccessResponse	"权限不足"
// @Failure		404		{object}	commonpb.SuccessResponse	"任务未找到"
// @Failure		500		{object}	commonpb.SuccessResponse	"内部服务器错误"
//
// @Router			/api/v2/trainings/{train_id}/metrics [get]
func (s *TrainService) GetTrainMetrics(
	ctx context.Context,
	req *pb.GetTrainMetricsRequest,
) (*pb.GetTrainMetricsResponse, error) {
	return s.metricsHandler.GetTrainMetrics(ctx, req)
}

// GetTrainMetricsByStep 获取训练任务指定步数指标
//
// @Summary		获取训练任务指定步数指标
// @Description	获取训练任务指定步数指标
// @Tags			训练管理
// @Accept			json
// @Produce		proto
//
// @Param			request	query		TrainServiceQueryParams	true	"获取任务指定步数指标请求参数"
//
// @Success		200		{object}	pb.GetTrainMetricsResponse	"成功获取训练任务指定步数指标"
// @Failure		400		{object}	commonpb.SuccessResponse	"请求参数错误"
// @Failure		401		{object}	commonpb.SuccessResponse	"未授权访问
// @Failure		403		{object}	commonpb.SuccessResponse	"权限不足"
// @Failure		404		{object}	commonpb.SuccessResponse	"任务未找到"
// @Failure		500		{object}	commonpb.SuccessResponse	"内部服务器错误"
//
// @Router			/api/v2/trainings/{train_id}/metrics/step [get]
func (s *TrainService) GetTrainMetricsByStep(
	ctx context.Context,
	req *pb.GetTrainMetricsByStepRequest,
) (*pb.GetTrainMetricsResponse, error) {
	return s.metricsHandler.GetTrainMetricsByStep(ctx, req)
}

// AttachToServer binds the TrainService to the given gRPC server.
func (s *TrainService) AttachToServer(server *grpc.Server) {
	pb.RegisterTrainServiceServer(server, s)
}

// GetServiceHandlerRegisterFn returns the function to register the service as a grpc-gateway handler.
func (s *TrainService) GetServiceHandlerRegisterFn() server.ServiceHandlerRegisterFn {
	return pb.RegisterTrainServiceHandler
}

// CollectMetrics returns the Prometheus collectors for the service (currently empty).
func (s *TrainService) CollectMetrics() []prometheus.Collector {
	return []prometheus.Collector{}
}

// ServiceName returns the name of the train manager service.
func (s *TrainService) ServiceName() string {
	return s.serviceName
}
