// Package service 实现批处理任务管理服务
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
	"gitlab.bjuci.io/platform-be/internal/platformcenter/batchjobsmanager/handler"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/batchjobsmanager/manager"
	traininternalapi "gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/internalapi"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/trainutils"
	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/batchmanager"

	"github.com/prometheus/client_golang/prometheus"
	"go.uber.org/zap"
	"google.golang.org/grpc"
)

// BatchService 批处理任务服务
type BatchService struct {
	server.PlatformServiceBase
	pb.UnimplementedBatchJobsServiceServer

	batchHandler *handler.BatchHandler
	failoverMgr  *FailoverManager
	msgManager   *manager.MsgManager
	mqConsumer   *mq.Consumer
}

// NewBatchService 创建 BatchService 实例
func NewBatchService(comp components.PlatformComponents,
	grpcClients *traininternalapi.GRPCClients,
	factory *runtime.FactoryWithAdapter,
) (server.PlatformService, error) {
	// 从components中获取gorm.DB实例并初始化manager
	db := comp.GetDB()
	batchManager := manager.NewBatchJobsManager(comp.GetDB())
	batchHandler, err := handler.NewBatchHandler(batchManager, db, grpcClients, factory)
	if err != nil {
		return nil, err
	}

	// 初始化msgManager用于处理MQ消息
	msgManager := manager.NewMsgManager(batchManager)

	service := &BatchService{
		batchHandler: batchHandler,
		msgManager:   msgManager,
	}

	// 初始化故障转移管理器
	service.failoverMgr = NewFailoverManager(batchManager, batchHandler, comp)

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
				consumer, err = mq.RegisterTrainTaskConsumer(types.BatchJobQueueName,
					comp.GetMQ(), service, mqutil.RoutingKeyJobManagerOfflineInfer)
				if err == nil {
					break
				}
				zap.S().Errorf("Failed to start MQ consumer for batch jobs: %v. Retrying in %v...", err, retryInterval)
				time.Sleep(retryInterval)
			}

			service.mqConsumer = consumer
			zap.S().Infof("Successfully started MQ consumer for batch jobs on queue: %s", types.BatchJobQueueName)
		}()
	}

	isFailover := trainutils.GetTrainConfig().Basic.IsFailover
	if !isFailover {
		zap.S().Infof("Failover is disabled, skipping failover process")
		return service, nil
	}

	// 等待服务完全启动，改为基于Redis连接健康检查的等待机制
	ctx := context.Background()
	runFlag, err := redis.RequireFailover(ctx,
		comp.GetRedis(), redis.BatchFailoverLockKey, 10*time.Minute)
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

// HandleJobManagerMessage 实现TrainTaskMsgHandler接口，处理MQ消息
func (s *BatchService) HandleJobManagerMessage(ctx context.Context, msg []byte) error {
	// 委托给msgManager处理具体逻辑
	return s.msgManager.HandleJobManagerMessage(ctx, msg)
}

// Stop 停止服务，包括停止MQ消费者
func (s *BatchService) Stop() error {
	if s.mqConsumer != nil {
		return s.mqConsumer.Stop()
	}
	return nil
}

// GetBatchJob 获取批处理任务详情
//
//	@Summary		获取批处理任务详情
//	@Description	根据任务ID获取批处理任务的详细信息
//	@Tags			批处理任务管理
//	@Accept			json
//	@Produce		proto
//
//	@Param			request	body		pb.BatchJobDetailRequest	true	"查询任务请求参数"
//
//	@Success		200		{object}	pb.BatchJobDetailResponse	"成功返回批处理任务详情"
//	@Failure		400		{object}	pb.BatchJobDetailResponse	"请求参数错误"
//	@Failure		401		{object}	pb.BatchJobDetailResponse	"未授权访问"
//	@Failure		403		{object}	pb.BatchJobDetailResponse	"权限不足"
//	@Failure		404		{object}	pb.BatchJobDetailResponse	"任务未找到"
//	@Failure		500		{object}	pb.BatchJobDetailResponse	"内部服务器错误"
//
//	@Router			/api/v2/batch-jobs/{job_id} [get]
func (s *BatchService) GetBatchJob(
	ctx context.Context,
	req *pb.BatchJobDetailRequest,
) (*pb.BatchJobDetailResponse, error) {
	return s.batchHandler.GetBatchJobDetail(ctx, req)
}

// ListBatchJobs 获取批处理任务列表
//
//	@Summary		获取批处理任务列表
//	@Description	根据过滤条件获取批处理任务列表
//	@Tags			批处理任务管理
//	@Accept			json
//	@Produce		proto
//
//	@Param			request	query		pb.ListBatchJobsRequest	true	"查询任务列表请求参数"
//
//	@Success		200		{object}	pb.ListBatchJobsResponse	"成功返回批处理任务列表"
//	@Failure		400		{object}	pb.ListBatchJobsResponse	"请求参数错误"
//	@Failure		401		{object}	pb.ListBatchJobsResponse	"未授权访问"
//	@Failure		403		{object}	pb.ListBatchJobsResponse	"权限不足"
//	@Failure		500		{object}	pb.ListBatchJobsResponse	"内部服务器错误"
//
//	@Router			/api/v2/batch-jobs [get]
func (s *BatchService) ListBatchJobs(
	ctx context.Context,
	req *pb.ListBatchJobsRequest,
) (*pb.ListBatchJobsResponse, error) {
	return s.batchHandler.ListBatchJobs(ctx, req)
}

// BatchDeleteBatchJob 批量删除批处理任务
//
//	@Summary		删除批处理任务
//	@Description	根据任务ID删除批处理任务，仅允许删除处于终态（成功、失败、取消）的任务
//	@Tags			批处理任务管理
//	@Accept			json
//	@Produce		proto
//
//	@Param			request	body		pb.BatchDealBatchJobRequest	true	"删除任务请求参数"
//
//	@Success		200		{object}	pb.BatchDealBatchJobResponse	"成功删除批处理任务"
//	@Failure		400		{object}	pb.BatchDealBatchJobResponse	"请求参数错误"
//	@Failure		401		{object}	pb.BatchDealBatchJobResponse	"未授权访问"
//	@Failure		403		{object}	pb.BatchDealBatchJobResponse	"权限不足"
//	@Failure		404		{object}	pb.BatchDealBatchJobResponse	"任务未找到"
//	@Failure		409		{object}	pb.BatchDealBatchJobResponse	"任务状态冲突，无法删除"
//	@Failure		500		{object}	pb.BatchDealBatchJobResponse	"内部服务器错误"
//
//	@Router			/api/v2/batch-jobs/delete [post]
func (s *BatchService) BatchDeleteBatchJob(
	ctx context.Context,
	req *pb.BatchDealBatchJobRequest,
) (*pb.BatchDealBatchJobResponse, error) {
	return s.batchHandler.BatchDeleteBatchJob(ctx, req)
}

// BatchCancelBatchJob 批量取消批处理任务
//
//	@Summary		取消批处理任务
//	@Description	根据任务ID取消批处理任务，仅允许取消处于非终态的任务
//	@Tags			批处理任务管理
//	@Accept			json
//	@Produce		proto
//
//	@Param			request	body		pb.BatchDealBatchJobRequest	true	"取消任务请求参数"
//
//	@Success		200		{object}	pb.BatchDealBatchJobResponse	"成功取消批处理任务"
//	@Failure		400		{object}	pb.BatchDealBatchJobResponse	"请求参数错误"
//	@Failure		401		{object}	pb.BatchDealBatchJobResponse	"未授权访问"
//	@Failure		403		{object}	pb.BatchDealBatchJobResponse	"权限不足"
//	@Failure		404		{object}	pb.BatchDealBatchJobResponse	"任务未找到"
//	@Failure		409		{object}	pb.BatchDealBatchJobResponse	"任务状态冲突，无法取消"
//	@Failure		500		{object}	pb.BatchDealBatchJobResponse	"内部服务器错误"
//
//	@Router			/api/v2/batch-jobs/cancel [post]
func (s *BatchService) BatchCancelBatchJob(
	ctx context.Context,
	req *pb.BatchDealBatchJobRequest,
) (*pb.BatchDealBatchJobResponse, error) {
	return s.batchHandler.BatchCancelBatchJob(ctx, req)
}

// DeleteBatchJob 删除单个批处理任务
//
//	@Summary		删除单个批处理任务
//	@Description	根据任务ID删除单个批处理任务，仅允许删除处于终态（成功、失败、取消）的任务
//	@Tags			批处理任务管理
//	@Accept			json
//	@Produce		proto
//
//	@Param			job_id	path		string	true	"任务ID"
//
//	@Success		200		{object}	commonpb.SuccessResponse	"成功删除批处理任务"
//	@Failure		400		{object}	commonpb.SuccessResponse	"请求参数错误"
//	@Failure		401		{object}	commonpb.SuccessResponse	"未授权访问"
//	@Failure		403		{object}	commonpb.SuccessResponse	"权限不足"
//	@Failure		404		{object}	commonpb.SuccessResponse	"任务未找到"
//	@Failure		409		{object}	commonpb.SuccessResponse	"任务状态冲突，无法删除"
//	@Failure		500		{object}	commonpb.SuccessResponse	"内部服务器错误"
//
//	@Router			/api/v2/batch-jobs/{job_id} [delete]
func (s *BatchService) DeleteBatchJob(
	ctx context.Context,
	req *pb.DealBatchJobRequest,
) (*commonpb.SuccessResponse, error) {
	return s.batchHandler.DeleteBatchJob(ctx, req)
}

// CancelBatchJob 取消单个批处理任务
//
//	@Summary		取消单个批处理任务
//	@Description	根据任务ID取消单个批处理任务，仅允许取消处于非终态的任务
//	@Tags			批处理任务管理
//	@Accept			json
//	@Produce		proto
//
//	@Param			job_id	path		string	true	"任务ID"
//	@Param			request	body		pb.DealBatchJobRequest	true	"取消任务请求参数"
//
//	@Success		200		{object}	commonpb.SuccessResponse	"成功取消批处理任务"
//	@Failure		400		{object}	commonpb.SuccessResponse	"请求参数错误"
//	@Failure		401		{object}	commonpb.SuccessResponse	"未授权访问"
//	@Failure		403		{object}	commonpb.SuccessResponse	"权限不足"
//	@Failure		404		{object}	commonpb.SuccessResponse	"任务未找到"
//	@Failure		409		{object}	commonpb.SuccessResponse	"任务状态冲突，无法取消"
//	@Failure		500		{object}	commonpb.SuccessResponse	"内部服务器错误"
//
//	@Router			/api/v2/batch-jobs/{job_id}/cancel [post]
func (s *BatchService) CancelBatchJob(
	ctx context.Context,
	req *pb.DealBatchJobRequest,
) (*commonpb.SuccessResponse, error) {
	return s.batchHandler.CancelBatchJob(ctx, req)
}

// CreateBatchJob 创建批处理任务
//
// @Summary		创建批处理任务
// @Description	创建批处理任务
// @Tags			批处理任务管理
// @Accept			json
// @Produce		proto
//
// @Param			request	body		pb.CreateBatchJobRequest	true	"创建批处理任务请求参数"
//
// @Success		200		{object}	SuccessResponse	"成功创建批处理任务"
// @Failure		400		{object}	SuccessResponse	"请求参数错误"
// @Failure		401		{object}	SuccessResponse	"未授权访问"
// @Failure		403		{object}	SuccessResponse	"权限不足"
// @Failure		500		{object}	SuccessResponse	"内部服务器错误"
//
// @Router			/api/v2/batch-jobs [post]
func (s *BatchService) CreateBatchJob(
	ctx context.Context,
	req *pb.CreateBatchJobRequest,
) (*commonpb.SuccessResponse, error) {
	return s.batchHandler.CreateBatchJob(ctx, req)
}

// AttachToServer 绑定服务到 gRPC 服务器
func (s *BatchService) AttachToServer(server *grpc.Server) {
	pb.RegisterBatchJobsServiceServer(server, s)
}

// GetServiceHandlerRegisterFn 返回 grpc-gateway 处理器注册函数
func (s *BatchService) GetServiceHandlerRegisterFn() server.ServiceHandlerRegisterFn {
	return pb.RegisterBatchJobsServiceHandler
}

// CollectMetrics 返回服务的 Prometheus 收集器
func (s *BatchService) CollectMetrics() []prometheus.Collector {
	return []prometheus.Collector{}
}

// ServiceName 返回服务名称
func (s *BatchService) ServiceName() string {
	return "BatchJobsService"
}
