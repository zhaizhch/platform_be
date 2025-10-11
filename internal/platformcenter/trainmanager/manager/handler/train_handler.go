// Package handler implements the gRPC service for managing training tasks.
package handler

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/common"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/entity"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/infra/external"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/manager"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/manager/errorutil"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/trainutils"
	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/trainmanager"

	"go.uber.org/zap"
)

// TrainHandler 处理训练任务相关的业务逻辑
type TrainHandler struct {
	taskMgr        manager.TrainTaskManagerInterface
	metricsHandler *MetricsHandler
}

// NewTrainHandler 创建一个新的训练任务处理器实例
func NewTrainHandler(taskMgr manager.TrainTaskManagerInterface, metricsHandler *MetricsHandler) *TrainHandler {
	return &TrainHandler{
		taskMgr:        taskMgr,
		metricsHandler: metricsHandler,
	}
}

// GetTaskDetail 获取训练任务详情
func (h *TrainHandler) GetTaskDetail(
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
	zap.S().Debugf("request to get %s: %v", jobType, req.GetTrainId())

	// 2，对project进行通用鉴权
	_, err := external.CheckAuth(ctx)
	if err != nil {
		zap.S().Errorf("check auth failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.PermissionDenied, "permission denied")
	}
	_id := types.MustParseUUID(req.GetTrainId())
	// 3，获取指定对象，并检查主属性
	_task, err := h.taskMgr.GetTrainDetail(ctx, _id)
	if err != nil {
		return nil, errorutil.HandleDBError(err, string(jobType))
	}
	// 3.2 获取metrics详情
	metrics, err := h.taskMgr.GetTrainMetrics(ctx, _task.TrainID, 10)
	if err != nil {
		zap.S().Warnf("get train metrics failed: %v", err)
	}
	var metricsResponse *pb.GetTrainMetricsResponse
	if metrics != nil {
		metricsResponse, err = h.metricsHandler.MetricsDataHandler(metrics)
		if err != nil {
			zap.S().Warnf("metrics data handle failed: %v", err)
		}
	}

	// 4，转换DTO并返回
	detail := manager.ConvertToPBTrainDetail(_task)
	return &pb.GetTaskDetailResponse{
		TrainId:     detail.TrainId,
		TrainDetail: detail,
		Metrics:     metricsResponse,
	}, nil
}

// ListTasks 获取任务列表
func (h *TrainHandler) ListTasks(
	ctx context.Context,
	req *pb.ListTasksRequest,
	jobType common.JobType,
) (*pb.ListTasksResponse, error) {
	// 0 参数校验
	if err := checkListParams(req, string(jobType)); err != nil {
		zap.S().Errorf("check list params failed: %v", err)
		return nil, errors.NewRPCError(codes.InvalidParams, err.Error())
	}

	// 1, 校验并解析请求对象，获得项目ID
	if err := types.ValidateHeader(req.Header, true, true, false, true); err != nil {
		return nil, err
	}

	userID, _, _, traceID := types.GetHeaderInfo(req.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	zap.S().Debugf("request to list %s: %v", jobType, req.JobStatus)

	// 2，对project进行通用鉴权
	_, err := external.CheckAuth(ctx)
	if err != nil {
		zap.S().Errorf("check auth failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.PermissionDenied, "permission denied")
	}

	projectList, err := external.GetUserInfo(ctx)
	if err != nil {
		zap.S().Errorf("get user info failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.PermissionDenied, "permission denied")
	}

	// 3，构建查询参数
	params := manager.BuildListTasksParams(req, userID, jobType, projectList)

	// 4，查询任务列表
	tasks, total, err := h.taskMgr.ListTasks(ctx, &params)
	if err != nil {
		tasks = []*entity.TrainDetailEntity{}
		total = 0
	}

	// 5，转换为PB格式并返回
	list := make([]*pb.TrainListResponse, 0, len(tasks))
	for _, task := range tasks {
		list = append(list, manager.ConvertToPBTrainList(task))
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

// BatchDeleteTask 批量删除任务
func (h *TrainHandler) BatchDeleteTask(
	ctx context.Context,
	req *pb.BatchCancelDeleteRequest,
	jobType common.JobType,
) (*pb.BatchCancelDeleteResponse, error) {
	// 1, 校验并解析请求对象，获得项目ID
	if err := types.ValidateHeader(req.Header, true, true, false, true); err != nil {
		return nil, err
	}
	userID, _, _, traceID := types.GetHeaderInfo(req.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	zap.S().Infof("request to DeleteTask %s: %v", jobType, req.GetTrainIds())

	// 2，对project进行通用鉴权
	permissions, err := external.CheckAuth(ctx)
	if err != nil {
		zap.S().Errorf("check auth failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.PermissionDenied, "permission denied")
	}
	// 解析训练任务ID列表
	trainIDs := make([]types.UUID, 0, len(req.GetTrainIds()))
	for _, id := range req.GetTrainIds() {
		trainIDs = append(trainIDs, types.MustParseUUID(id))
	}

	// 3，筛选可删除的任务
	allowJobIDs, failedJobIDs, failedReasons, err := h.taskMgr.FilterTasksForDelete(
		ctx,
		trainIDs,
		userID,
		permissions,
		req.Header.Context.InManagementMode,
	)
	if err != nil {
		return nil, errors.NewRPCErrorf(codes.TrainTaskNotDeletable, "failed to filter tasks for delete: %v", err)
	}

	// 如果所有任务都失败了，直接返回错误
	if (len(failedJobIDs) == len(trainIDs)) && (len(trainIDs) == 1) {
		return nil, errors.NewRPCErrorf(codes.TrainTaskNotDeletable, "task failed to cancel: %s", failedReasons[0])
	} else if (len(failedJobIDs) == len(trainIDs)) && (len(trainIDs) > 1) {
		return nil, errors.NewRPCErrorf(codes.TrainTaskNotDeletable, "all tasks failed to delete")
	}

	// 4. 调用 manager 删除任务，传递任务实体
	// 批量删除任务（通过更新状态实现软删除）
	failedTasks, err := h.taskMgr.BatchDelete(ctx, allowJobIDs)
	if err != nil {
		return nil, errorutil.HandleDBError(err, string(jobType))
	}

	// 将删除失败的任务ID添加到失败列表中
	for _, failedTask := range failedTasks {
		failedJobIDs = append(failedJobIDs, failedTask.String())
	}

	zap.S().Infof("tasks %s with IDs %v deleted successfully", jobType, trainIDs)
	return &pb.BatchCancelDeleteResponse{
		Success:      len(failedJobIDs) == 0,
		FailedJobIds: failedJobIDs,
	}, nil
}

// BatchCancelTask 批量取消任务
func (h *TrainHandler) BatchCancelTask(
	ctx context.Context,
	req *pb.BatchCancelDeleteRequest,
	jobType common.JobType,
) (*pb.BatchCancelDeleteResponse, error) {
	// 1, 校验并解析请求对象，获得项目ID
	if err := types.ValidateHeader(req.Header, true, true, false, true); err != nil {
		return nil, err
	}
	userID, _, _, traceID := types.GetHeaderInfo(req.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	zap.S().Infof("request to cancel %s: %v", jobType, req.GetTrainIds())

	// 2，对project进行通用鉴权
	permissions, err := external.CheckAuth(ctx)
	if err != nil {
		zap.S().Errorf("check auth failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.PermissionDenied, "permission denied")
	}
	// 解析训练任务ID列表
	trainIDs := make([]types.UUID, 0, len(req.GetTrainIds()))
	for _, id := range req.GetTrainIds() {
		trainIDs = append(trainIDs, types.MustParseUUID(id))
	}

	// 3，筛选可取消的任务
	tasks, failedJobIDs, failedReasons, err := h.taskMgr.FilterTasksForCancel(
		ctx,
		trainIDs,
		userID,
		permissions,
		req.Header.Context.InManagementMode,
	)
	if err != nil {
		return nil, errors.NewRPCErrorf(codes.TrainTaskNotCancellable, "failed to filter tasks for cancel: %v", err)
	}

	// 如果所有任务都失败了，直接返回错误
	if (len(failedJobIDs) == len(trainIDs)) && (len(trainIDs) == 1) {
		return nil, errors.NewRPCErrorf(codes.TrainTaskNotCancellable, "task failed to cancel: %s", failedReasons[0])
	} else if (len(failedJobIDs) == len(trainIDs)) && (len(trainIDs) > 1) {
		return nil, errors.NewRPCErrorf(codes.TrainTaskNotCancellable, "all tasks failed to cancel")
	}

	// 4. 调用jobManager 进行取消JOB
	if err := external.CancelJob(ctx, trainIDs); err != nil {
		return nil, errors.NewRPCErrorf(codes.TrainTaskNotCancellable, "failed to cancel job: %v", err)
	}

	// 5. 准备要取消的任务实体
	taskEntities := manager.PrepareTasksForCancel(tasks)

	// 6. 调用 manager 取消任务，传递任务实体
	failedTasks, err := h.taskMgr.BatchUpdateStatus(ctx, taskEntities)
	if err != nil {
		return nil, errorutil.HandleDBError(err, string(jobType))
	}

	// 将取消失败的任务ID添加到失败列表中
	for _, failedTask := range failedTasks {
		failedJobIDs = append(failedJobIDs, failedTask.TrainID.String())
	}
	zap.S().Infof("tasks %s with IDs %v cancelled successfully", jobType, trainIDs)

	return &pb.BatchCancelDeleteResponse{
		Success:      len(failedJobIDs) == 0,
		FailedJobIds: failedJobIDs,
	}, nil
}

// DeleteTask 删除单个任务
func (h *TrainHandler) DeleteTask(
	ctx context.Context,
	req *pb.QueryTaskRequest,
	jobType common.JobType,
) (*commonpb.SuccessResponse, error) {
	// 1, 校验并解析请求对象，获得项目ID
	if err := types.ValidateHeader(req.Header, true, true, false, true); err != nil {
		return nil, err
	}
	userID, _, _, traceID := types.GetHeaderInfo(req.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	zap.S().Infof("request to delete %s: %v", jobType, req.GetTrainId())

	// 2，对project进行通用鉴权
	_, err := external.CheckAuth(ctx)
	if err != nil {
		zap.S().Errorf("check auth failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.PermissionDenied, "permission denied")
	}

	// 3. 获取训练任务实体
	trainEntity, err := h.taskMgr.GetTrainDetailLite(ctx, types.MustParseUUID(req.GetTrainId()))
	if err != nil {
		return nil, errorutil.HandleDBError(err, string(jobType))
	}

	// 3.1 检查任务是否在可删除状态
	if !manager.IsTaskInFinalState(trainEntity.TrainStatus) {
		return nil, errors.NewRPCErrorf(codes.TrainTaskNotDeletable, "task is not in final state")
	}

	// 4. 调用 manager 删除任务，传递任务实体
	// 删除任务（通过更新状态实现软删除）
	err = h.taskMgr.DeleteTrainTask(ctx, trainEntity)
	if err != nil {
		return nil, errorutil.HandleDBError(err, string(jobType))
	}

	zap.S().Infof("tasks %s with IDs %v deleted successfully", jobType, traceID)
	return &commonpb.SuccessResponse{}, nil
}

// CancelTask 取消单个任务
func (h *TrainHandler) CancelTask(
	ctx context.Context,
	req *pb.QueryTaskRequest,
	jobType common.JobType,
) (*commonpb.SuccessResponse, error) {
	// 1, 校验并解析请求对象，获得项目ID
	if err := types.ValidateHeader(req.Header, true, true, false, true); err != nil {
		return nil, err
	}
	userID, _, _, traceID := types.GetHeaderInfo(req.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	zap.S().Infof("request to cancel %s: %v", jobType, req.GetTrainId())

	// 2，对project进行通用鉴权
	_, err := external.CheckAuth(ctx)
	if err != nil {
		zap.S().Errorf("check auth failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.PermissionDenied, "permission denied")
	}

	// 3. 获取训练任务实体
	trainEntity, err := h.taskMgr.GetTrainDetailLite(ctx, types.MustParseUUID(req.GetTrainId()))
	if err != nil {
		return nil, errorutil.HandleDBError(err, string(jobType))
	}

	// 3.1 检查任务是否在可取消状态
	if manager.IsTaskInFinalState(trainEntity.TrainStatus) || trainEntity.TrainStatus == int32(types.Canceling) {
		return nil, errors.NewRPCErrorf(codes.TrainTaskNotCancellable, "task is in final state or canceling")
	}

	// 4. 调用 manager 取消任务，传递任务实体
	err = h.taskMgr.CancelTrainTask(ctx, trainEntity)
	if err != nil {
		return nil, errorutil.HandleDBError(err, string(jobType))
	}

	zap.S().Infof("tasks %s with IDs %v cancel successfully", jobType, traceID)
	return &commonpb.SuccessResponse{}, nil
}

// CreateFineTuneTask 创建微调任务
func (h *TrainHandler) CreateFineTuneTask(
	ctx context.Context,
	req *pb.CreateFinetunesTaskRequest,
	jobType common.JobType,
) (*commonpb.SuccessResponse, error) {
	// 1 进行头部校验及权限检查
	if err := checkHeaderAndPermission(ctx, req.Header, jobType); err != nil {
		return nil, err
	}
	// 2 进行参数检查
	if err := CheckFineTuneParameters(req); err != nil {
		return nil, errors.NewRPCErrorf(codes.CreateTrainParamError, "failed to create %s: %v", jobType, err)
	}
	// 3 调用外部接口 确认模型，数据集，项目状态，quota可用性 调用runtime 调用获取secret
	trainID := types.NewUUID()
	var token string
	if err := manager.CheckTrainResource(ctx); err != nil {
		return nil, err
	}
	// 3.1 生成secret
	if err := external.GenerateSecret(ctx); err != nil {
		return nil, err
	}
	// 3.2 查询runtime
	// todo runtime信息填充
	if err := external.GetRuntime(ctx); err != nil {
		return nil, err
	}

	// 4 构建实体 落盘init状态
	trainEntity := manager.BuildEntityFromFineTuneRequest(req)
	trainEntity.TrainID = trainID
	trainEntity.Token = token
	// 4.1 组装yaml
	pytorchJob, err := buildFineTuneJobCR(req, trainEntity)
	if err != nil {
		return nil, errors.NewRPCErrorf(codes.CreateTrainTaskFailed, "failed to create %s: %v", jobType, err)
	}
	trainEntity.TrainResultsConfig.Yaml, _ = trainutils.ConvertToJSON(pytorchJob)
	trainEntity.TrainResults, _ = trainutils.ConvertToJSON(trainEntity.TrainResultsConfig)
	// 4.2 进行落盘入库
	if err := h.taskMgr.AddTrainTask(ctx, trainEntity); err != nil {
		return nil, errorutil.HandleDBError(err, string(jobType))
	}
	// 5 调用JM创建任务 如成功 更新状态为Start
	if _, err := external.SubmitJob(ctx); err != nil {
		return nil, errors.NewRPCErrorf(codes.CreateTrainTaskFailed, "failed to create %s: %v", jobType, err)
	}
	// 6 返回成功
	trainEntity.TrainStatus = int32(types.Pending)
	if err := h.taskMgr.UpdateTrainTask(ctx, trainEntity); err != nil {
		return nil, errorutil.HandleDBError(err, string(jobType))
	}

	return &commonpb.SuccessResponse{}, nil
}

// CreateTrainTask 创建训练任务
func (h *TrainHandler) CreateTrainTask(
	ctx context.Context,
	req *pb.CreateTrainingsTaskRequest,
	jobType common.JobType,
) (*commonpb.SuccessResponse, error) {
	// 1 进行头部校验及权限检查
	if err := checkHeaderAndPermission(ctx, req.Header, jobType); err != nil {
		return nil, err
	}

	// 2 进行参数检查
	if err := CheckTrainParameters(req); err != nil {
		return nil, err
	}
	// 3 调用外部接口 确认模型，数据集，项目状态，quota可用性 调用runtime 调用获取secret
	trainID := types.NewUUID()
	var token string
	if err := manager.CheckTrainResource(ctx); err != nil {
		return nil, err
	}
	// 3.1 生成secret 未来可用

	// 4 构建实体 落盘init状态
	trainEntity := manager.BuildEntityFromTrainRequest(req)
	trainEntity.TrainID = trainID
	trainEntity.Token = token
	// 4.1 组装yaml
	pytorchJob, err := BuildTrainJobCR(req, trainEntity)
	if err != nil {
		return nil, errors.NewRPCErrorf(codes.CreateTrainTaskFailed, "failed to create %s: %v", jobType, err)
	}
	trainEntity.TrainResultsConfig.Yaml, _ = trainutils.ConvertToJSON(pytorchJob)
	trainEntity.TrainResults, _ = trainutils.ConvertToJSON(trainEntity.TrainResultsConfig)
	// 4.2 进行落盘入库
	if err := h.taskMgr.AddTrainTask(ctx, trainEntity); err != nil {
		return nil, errorutil.HandleDBError(err, string(jobType))
	}
	// 5 调用JM创建任务 如成功 更新状态为Start
	if _, err := external.SubmitJob(ctx); err != nil {
		return nil, errors.NewRPCErrorf(codes.CreateTrainTaskFailed, "failed to create %s: %v", jobType, err)
	}
	// 6 返回成功
	trainEntity.TrainStatus = int32(types.Pending)
	if err := h.taskMgr.UpdateTrainTask(ctx, trainEntity); err != nil {
		return nil, errorutil.HandleDBError(err, string(jobType))
	}

	return &commonpb.SuccessResponse{}, nil
}

func checkHeaderAndPermission(ctx context.Context, header *commonpb.Header, jobType common.JobType) error {
	// 1, 校验并解析请求对象，获得项目ID
	if err := types.ValidateHeader(header, true, true, false, true); err != nil {
		return err
	}

	userID, _, _, traceID := types.GetHeaderInfo(header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	zap.S().Debugf("request to create %s", jobType)

	// 2，对project进行通用鉴权
	_, err := external.CheckAuth(ctx)
	if err != nil {
		zap.S().Errorf("check auth failed: %v", err)
		return err
	}

	return nil
}
