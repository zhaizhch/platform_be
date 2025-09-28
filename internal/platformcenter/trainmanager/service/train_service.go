// Package service implements the gRPC service for managing training tasks.
package service

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/components"
	"gitlab.bjuci.io/platform-be/internal/common/server"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/common"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/infra/mq"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/manager"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/manager/handler"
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
	checkHandler   *handler.CheckHandler
	msgManager     *manager.MsgManager
	mqConsumer     *mq.Consumer
	*trainPlatformServiceHelper
}

// HandleTrainTaskMessage 实现TrainTaskMsgHandler接口，处理MQ消息
func (s *TrainService) HandleTrainTaskMessage(ctx context.Context, msg []byte) error {
	// 委托给msgManager处理具体逻辑
	return s.msgManager.HandleTrainTaskMessage(ctx, msg)
}

// Stop 停止服务，包括停止MQ消费者
func (s *TrainService) Stop() error {
	if s.mqConsumer != nil {
		return s.mqConsumer.Stop()
	}
	return nil
}

// NewTrainService 创建 TrainService 实例
func NewTrainService(comp components.PlatformComponents) (server.PlatformService, error) {
	// 从components中获取gorm.DB实例并初始化manager
	taskMgr := manager.NewTrainTaskManager(comp.GetDB())
	msgManager := manager.NewMsgManager(taskMgr)

	service := &TrainService{
		taskMgr:                    taskMgr,
		trainHandler:               handler.NewTrainHandler(taskMgr, handler.NewMetricsHandler(taskMgr)),
		metricsHandler:             handler.NewMetricsHandler(taskMgr),
		msgManager:                 msgManager,
		checkHandler:               handler.NewCheckHandler(taskMgr),
		trainPlatformServiceHelper: newTrainPlatformServiceHelper("TrainService"),
	}

	// 启动MQ消费者（如果MQ组件可用）
	if comp.GetMQ() != nil {
		// 启动一个goroutine来异步启动MQ消费者
		go func() {
			// 这里使用一个示例队列名，实际应该根据你的需求定义
			consumer, err := mq.RegisterTrainTaskConsumer(types.TrainQueueName, comp.GetMQ(), service)
			if err != nil {
				zap.S().Errorf("Failed to start MQ consumer for train tasks: %v", err)
			} else {
				service.mqConsumer = consumer
				zap.S().Infof("Successfully started MQ consumer for train tasks on queue: %s", types.TrainQueueName)
			}
		}()
	}

	return service, nil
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
	return s.trainHandler.GetTaskDetail(ctx, req, common.JobTypeFinetunes)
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
	return s.trainHandler.GetTaskDetail(ctx, req, common.JobTypeTrainings)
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
	return s.trainHandler.ListTasks(ctx, req, common.JobTypeFinetunes)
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
	return s.trainHandler.ListTasks(ctx, req, common.JobTypeTrainings)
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
	return s.trainHandler.DeleteTask(ctx, req, common.JobTypeFinetunes)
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
	return s.trainHandler.DeleteTask(ctx, req, common.JobTypeTrainings)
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
	return s.trainHandler.CancelTask(ctx, req, common.JobTypeFinetunes)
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
	return s.trainHandler.CancelTask(ctx, req, common.JobTypeTrainings)
}

// CreateMetrics 创建训练指标
//
//	@Summary		创建训练指标
//	@Description	批量创建训练任务的指标数据
//	@Tags			训练指标
//	@Accept			json
//	@Produce		proto
//
//	@Param			request	body		pb.CreateMetricsRequest	true	"创建指标请求参数"
//
//	@Success		200		{object}	commonpb.SuccessResponse	"成功创建训练指标"
//	@Failure		400		{object}	commonpb.SuccessResponse	"请求参数错误"
//	@Failure		401		{object}	commonpb.SuccessResponse	"未授权访问"
//	@Failure		403		{object}	commonpb.SuccessResponse	"权限不足"
//	@Failure		500		{object}	commonpb.SuccessResponse	"内部服务器错误"
//
//	@Router			/api/v2/trainings/metrics [post]
func (s *TrainService) CreateMetrics(
	ctx context.Context,
	req *pb.CreateMetricsRequest,
) (*commonpb.SuccessResponse, error) {
	return s.metricsHandler.CreateMetrics(ctx, req)
}

// GetTrainMetrics 获取训练指标
//
//	@Summary		获取训练指标
//	@Description	根据训练ID获取训练任务的指标数据
//	@Tags			训练指标
//	@Accept			json
//	@Produce		proto
//
//	@Param			request	body		pb.GetTrainMetricsRequest	true	"获取训练指标请求参数"
//
//	@Success		200		{object}	pb.GetTrainMetricsResponse	"成功返回训练指标数据"
//	@Failure		400		{object}	pb.GetTrainMetricsResponse	"请求参数错误"
//	@Failure		401		{object}	pb.GetTrainMetricsResponse	"未授权访问"
//	@Failure		403		{object}	pb.GetTrainMetricsResponse	"权限不足"
//	@Failure		404		{object}	pb.GetTrainMetricsResponse	"任务未找到"
//	@Failure		500		{object}	pb.GetTrainMetricsResponse	"内部服务器错误"
//
//	@Router			/api/v2/trainings/{train_id}/metrics [get]
func (s *TrainService) GetTrainMetrics(
	ctx context.Context,
	req *pb.GetTrainMetricsRequest,
) (*pb.GetTrainMetricsResponse, error) {
	return s.metricsHandler.GetTrainMetrics(ctx, req)
}

// GetTrainMetricsByStep 根据步数获取训练指标
//
//	@Summary		根据步数获取训练指标
//	@Description	根据步数范围获取训练任务的指标数据
//	@Tags			训练指标
//	@Accept			json
//	@Produce		proto
//
//	@Param			request	body		pb.GetTrainMetricsByStepRequest	true	"获取训练指标请求参数"
//
//	@Success		200		{object}	pb.GetTrainMetricsResponse	"成功返回训练指标数据"
//	@Failure		400		{object}	pb.GetTrainMetricsResponse	"请求参数错误"
//	@Failure		401		{object}	pb.GetTrainMetricsResponse	"未授权访问"
//	@Failure		403		{object}	pb.GetTrainMetricsResponse	"权限不足"
//	@Failure		404		{object}	pb.GetTrainMetricsResponse	"任务未找到"
//	@Failure		500		{object}	pb.GetTrainMetricsResponse	"内部服务器错误"
//
//	@Router			/api/v2/trainings/{train_id}/metrics/step [get]
func (s *TrainService) GetTrainMetricsByStep(
	ctx context.Context,
	req *pb.GetTrainMetricsByStepRequest,
) (*pb.GetTrainMetricsResponse, error) {
	return s.metricsHandler.GetTrainMetricsByStep(ctx, req)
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
	return s.trainHandler.CreateFineTuneTask(ctx, req, common.JobTypeFinetunes)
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
	return s.trainHandler.CreateTrainTask(ctx, req, common.JobTypeTrainings)
}

// AttachToServer binds the TrainService to the given gRPC server.
func (s *TrainService) AttachToServer(server *grpc.Server) {
	s.trainPlatformServiceHelper.AttachToServer(server, s)
}

// GetServiceHandlerRegisterFn returns the function to register the service as a grpc-gateway handler.
func (s *TrainService) GetServiceHandlerRegisterFn() server.ServiceHandlerRegisterFn {
	return s.trainPlatformServiceHelper.GetServiceHandlerRegisterFn()
}

// CollectMetrics returns the Prometheus collectors for the service (currently empty).
func (s *TrainService) CollectMetrics() []prometheus.Collector {
	return s.trainPlatformServiceHelper.CollectMetrics()
}

// ServiceName returns the name of the train manager service.
func (s *TrainService) ServiceName() string {
	return s.trainPlatformServiceHelper.ServiceName()
}
