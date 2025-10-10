// Package service 实现批量任务管理服务
package service

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/components"
	"gitlab.bjuci.io/platform-be/internal/common/server"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/batchjobsmanager/manager"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/batchjobsmanager/manager/handler"
	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/batchmanager"

	"github.com/prometheus/client_golang/prometheus"
	"google.golang.org/grpc"
)

// BatchService 批量任务服务
type BatchService struct {
	server.PlatformServiceBase
	pb.UnimplementedBatchJobsServiceServer

	batchHandler *handler.BatchHandler
}

// NewBatchService 创建 BatchService 实例
func NewBatchService(comp components.PlatformComponents) (server.PlatformService, error) {
	// 从components中获取gorm.DB实例并初始化manager
	batchManager := manager.NewBatchJobsManager(comp.GetDB())

	service := &BatchService{
		batchHandler: handler.NewBatchHandler(batchManager),
	}

	return service, nil
}

// GetBatchJob 获取批量任务详情
//
//	@Summary		获取批量任务详情
//	@Description	根据任务ID获取批量任务的详细信息
//	@Tags			批量任务管理
//	@Accept			json
//	@Produce		proto
//
//	@Param			request	body		pb.BatchJobDetailRequest	true	"查询任务请求参数"
//
//	@Success		200		{object}	pb.BatchJobDetailResponse	"成功返回批量任务详情"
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

// ListBatchJobs 获取批量任务列表
//
//	@Summary		获取批量任务列表
//	@Description	根据过滤条件获取批量任务列表
//	@Tags			批量任务管理
//	@Accept			json
//	@Produce		proto
//
//	@Param			request	query		pb.ListBatchJobsRequest	true	"查询任务列表请求参数"
//
//	@Success		200		{object}	pb.ListBatchJobsResponse	"成功返回批量任务列表"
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

// DeleteBatchJob 删除批量任务
//
//	@Summary		删除批量任务
//	@Description	根据任务ID删除批量任务，仅允许删除处于终态（成功、失败、取消）的任务
//	@Tags			批量任务管理
//	@Accept			json
//	@Produce		proto
//
//	@Param			request	body		pb.DeleteBatchJobRequest	true	"删除任务请求参数"
//
//	@Success		200		{object}	SuccessResponse	"成功删除批量任务"
//	@Failure		400		{object}	SuccessResponse	"请求参数错误"
//	@Failure		401		{object}	SuccessResponse	"未授权访问"
//	@Failure		403		{object}	SuccessResponse	"权限不足"
//	@Failure		404		{object}	SuccessResponse	"任务未找到"
//	@Failure		409		{object}	SuccessResponse	"任务状态冲突，无法删除"
//	@Failure		500		{object}	SuccessResponse	"内部服务器错误"
//
//	@Router			/api/v2/batch-jobs/delete [post]
func (s *BatchService) DeleteBatchJob(
	ctx context.Context,
	req *pb.DeleteBatchJobRequest,
) (*pb.DeleteBatchJobResponse, error) {
	return s.batchHandler.DeleteBatchJob(ctx, req)
}

// CancelBatchJob 取消批量任务
//
//	@Summary		取消批量任务
//	@Description	根据任务ID取消批量任务，仅允许取消处于非终态的任务
//	@Tags			批量任务管理
//	@Accept			json
//	@Produce		proto
//
//	@Param			request	body		pb.CancelBatchJobRequest	true	"取消任务请求参数"
//
//	@Success		200		{object}	SuccessResponse	"成功取消批量任务"
//	@Failure		400		{object}	SuccessResponse	"请求参数错误"
//	@Failure		401		{object}	SuccessResponse	"未授权访问"
//	@Failure		403		{object}	SuccessResponse	"权限不足"
//	@Failure		404		{object}	SuccessResponse	"任务未找到"
//	@Failure		409		{object}	SuccessResponse	"任务状态冲突，无法取消"
//	@Failure		500		{object}	SuccessResponse	"内部服务器错误"
//
//	@Router			/api/v2/batch-jobs/{job_id}/cancel [post]
func (s *BatchService) CancelBatchJob(
	ctx context.Context,
	req *pb.CancelBatchJobRequest,
) (*pb.CancelBatchJobResponse, error) {
	return s.batchHandler.CancelBatchJob(ctx, req)
}

// CreateBatchJob 创建批量任务
//
// @Summary		创建批量任务
// @Description	创建批量任务
// @Tags			批量任务管理
// @Accept			json
// @Produce		proto
//
// @Param			request	body		pb.CreateBatchJobRequest	true	"创建批量任务请求参数"
//
// @Success		200		{object}	SuccessResponse	"成功创建批量任务"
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
