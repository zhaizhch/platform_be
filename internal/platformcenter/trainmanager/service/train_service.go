// Package service implements the gRPC service for managing training tasks.
package service

import (
	"context"
	stderrors "errors"
	"strconv"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/components"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/server"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/common"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/infra/external"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/manager"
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

	taskMgr manager.TrainTaskManagerInterface
	*trainPlatformServiceHelper
}

// NewTrainService 创建 TrainService 实例
func NewTrainService(comp components.PlatformComponents) (server.PlatformService, error) {
	// 从components中获取gorm.DB实例并初始化manager
	taskMgr := manager.NewTrainTaskManager(comp.GetDB())

	return &TrainService{
		taskMgr:                    taskMgr,
		trainPlatformServiceHelper: newTrainPlatformServiceHelper("TrainService"),
	}, nil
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
	return s.getTaskDetail(ctx, req, common.JobTypeFinetunes)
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
	return s.getTaskDetail(ctx, req, common.JobTypeTrainings)
}

// getTaskDetail 是获取任务详情的公共方法
// jobType 参数用于指定任务类型，用于日志和错误信息
func (s *TrainService) getTaskDetail(
	ctx context.Context,
	req *pb.QueryTaskRequest,
	jobType common.JobType,
) (*pb.GetTaskDetailResponse, error) {
	// 1, 校验并解析请求对象，获得项目ID
	if err := types.ValidateHeader(req.Header, true, true, false, true); err != nil {
		return nil, err
	}

	userID, _, _, traceID := types.GetHeaderInfo(req.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)

	taskTypeName := "train task"
	if jobType == common.JobTypeFinetunes {
		taskTypeName = "fine-tune task"
	}

	zap.S().Debugf("request to get %s: %v", taskTypeName, req.GetTrainId())

	// 2，对project进行通用鉴权
	err := external.CheckAuth(ctx)
	if err != nil {
		zap.S().Errorf("check auth failed: %v", err)
		return nil, err
	}

	_id := types.MustParseUUID(req.GetTrainId())
	zap.S().Infof("starting to get %s: %v", taskTypeName, _id)

	// 3，获取指定对象，并检查属主
	_task, err := s.taskMgr.GetTrainDetail(ctx, _id)
	if err != nil {
		zap.S().Errorf("get train detail failed: %v", err)
		errorCode := codes.GetTrainDetailFailed
		switch {
		case stderrors.Is(err, api.ErrNotFound):
			errorCode = codes.InvalidArguments
		case stderrors.Is(err, api.ErrPermissionDenied):
			errorCode = codes.PermissionDenied
		}

		return nil, errors.NewRPCErrorf(errorCode, "failed to get %s: %v", taskTypeName, err)
	}

	// 4，转换DTO并返回
	detail := s.taskMgr.ConvertToPBTrainDetail(_task)
	return &pb.GetTaskDetailResponse{
		TrainId:     detail.TrainId,
		TrainDetail: detail,
	}, nil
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
	return s.listTasks(ctx, req, common.JobTypeFinetunes)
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
	return s.listTasks(ctx, req, common.JobTypeTrainings)
}

// listTasks 是获取任务列表的公共方法
func (s *TrainService) listTasks(
	ctx context.Context,
	req *pb.ListTasksRequest,
	jobType common.JobType,
) (*pb.ListTasksResponse, error) {
	// 1, 校验并解析请求对象，获得项目ID
	if err := types.ValidateHeader(req.Header, true, true, false, true); err != nil {
		return nil, err
	}

	userID, _, _, traceID := types.GetHeaderInfo(req.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)

	taskTypeName := "train tasks"
	if jobType == common.JobTypeFinetunes {
		taskTypeName = "fine-tune tasks"
	}

	zap.S().Debugf("request to list %s: %v", taskTypeName, req)

	// 2，对project进行通用鉴权
	err := external.CheckAuth(ctx)
	if err != nil {
		zap.S().Errorf("check auth failed: %v", err)
		return nil, err
	}

	// 3，构建查询参数
	params := s.buildListTasksParams(req, userID, jobType)

	// 4，查询任务列表
	tasks, total, err := s.taskMgr.ListTasks(ctx, &params)
	if err != nil {
		zap.S().Errorf("list tasks failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.GetTrainDetailFailed, "failed to list %s: %v", taskTypeName, err)
	}

	// 5，转换为PB格式并返回
	list := make([]*pb.TrainListResponse, 0, len(tasks))
	for _, task := range tasks {
		list = append(list, s.taskMgr.ConvertToPBTrainList(task))
	}

	return &pb.ListTasksResponse{
		Paging: &commonpb.PagingInfo{
			Page:     req.Paging.GetPage(),
			PageSize: req.Paging.GetPageSize(),
			Total:    total,
		},
		List: list,
	}, nil
}

// buildListTasksParams 构建任务列表查询参数
func (s *TrainService) buildListTasksParams(
	req *pb.ListTasksRequest,
	userID int64,
	jobType common.JobType,
) common.TrainServiceQueryParams {
	params := common.TrainServiceQueryParams{
		BaseQueryParams: common.BaseQueryParams{
			Paging: types.Paging{
				Page:     req.Paging.GetPage(),
				PageSize: req.Paging.GetPageSize(),
				Sort:     req.Paging.GetSort(),
				Order:    req.Paging.GetOrder(),
			},
			Name:   req.GetName(),
			UserID: userID,
		},
		FineTuneType:              req.GetFineTuneType(),
		FineTuneParameterStrategy: req.GetFineTuneParameterStrategy(),
		TrainFramework:            req.GetTrainFramework(),
		Priority:                  req.GetPriority(),
		JobType:                   jobType,
	}

	// 处理项目ID
	if req.Header.Context.ProjectId != "" {
		params.BaseQueryParams.ProjectID = types.MustParseUUID(req.Header.Context.ProjectId)
	}

	// 处理组织ID
	if req.Header.Context.OrganizationId != "" {
		params.BaseQueryParams.OrganizationID = types.MustParseUUID(req.Header.Context.OrganizationId)
	}

	// 处理队列ID
	if req.GetQueueId() != "" {
		params.QueueID = types.MustParseUUID(req.GetQueueId())
	}

	// 处理状态列表
	if len(req.JobStatus) > 0 {
		states := make([]int, 0, len(req.JobStatus))
		for _, status := range req.JobStatus {
			if state, err := strconv.Atoi(status); err == nil {
				states = append(states, state)
			}
		}
		params.BaseQueryParams.States = states
	}

	return params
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
