// Package handler implements the gRPC service for managing training tasks.
package handler

import (
	"context"
	"encoding/json"
	stderrors "errors"
	"strconv"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/common"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/entity"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/infra/external"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/manager"
	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/trainmanager"

	v1 "github.com/kubeflow/training-operator/pkg/apis/kubeflow.org/v1"
	"go.uber.org/zap"
	"gorm.io/datatypes"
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

// GetTaskDetail 是获取任务详情的公共方法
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
		return nil, err
	}

	_id := types.MustParseUUID(req.GetTrainId())
	zap.S().Infof("starting to get %s: %v", jobType, _id)

	// 3，获取指定对象，并检查属主
	_task, err := h.taskMgr.GetTrainDetail(ctx, _id)
	if err != nil {
		zap.S().Errorf("get train detail failed: %v", err)
		var errorCode codes.ErrorCode
		switch {
		case stderrors.Is(err, api.ErrNotFound):
			errorCode = codes.InvalidArguments
		case stderrors.Is(err, api.ErrPermissionDenied):
			errorCode = codes.PermissionDenied
		default:
			errorCode = codes.GetTrainDetailFailed
		}

		return nil, errors.NewRPCErrorf(errorCode, "failed to get %s: %v", jobType, err)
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

	// 4，检查是否为管理员模式
	if !req.Header.Context.InManagementMode {
		if req.Header.User.Id != _task.UserID {
			zap.S().Warnf("user does not have permission to get %s: %v", jobType, req.GetTrainId())
			return nil, errors.NewRPCErrorf(codes.PermissionDenied, "you are not the owner of this %s", jobType)
		}
	}

	// 5，转换DTO并返回
	detail := h.taskMgr.ConvertToPBTrainDetail(_task)
	return &pb.GetTaskDetailResponse{
		TrainId:     detail.TrainId,
		TrainDetail: detail,
		Metrics:     metricsResponse,
	}, nil
}

// ListTasks 是获取任务列表的公共方法
func (h *TrainHandler) ListTasks(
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
	zap.S().Debugf("request to list %s: %v", jobType, req.JobStatus)

	// 2，对project进行通用鉴权
	_, err := external.CheckAuth(ctx)
	if err != nil {
		zap.S().Errorf("check auth failed: %v", err)
		return nil, err
	}

	projectList, err := external.GetUserInfo(ctx)
	if err != nil {
		zap.S().Errorf("get user info failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.GetTrainDetailFailed, "failed to get user info: %v", err)
	}

	// 3，构建查询参数
	// todo 管理员模式下，可以查询非个人的任务
	params := h.BuildListTasksParams(req, userID, jobType, projectList)

	// 4，查询任务列表
	tasks, total, err := h.taskMgr.ListTasks(ctx, &params)
	if err != nil {
		zap.S().Errorf("list tasks failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.GetTrainDetailFailed, "failed to list %s: %v", jobType, err)
	}

	// 5，转换为PB格式并返回
	list := make([]*pb.TrainListResponse, 0, len(tasks))
	for _, task := range tasks {
		list = append(list, h.taskMgr.ConvertToPBTrainList(task))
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

// BuildListTasksParams 构建任务列表查询参数
func (h *TrainHandler) BuildListTasksParams(
	req *pb.ListTasksRequest,
	userID int64,
	jobType common.JobType,
	projectList []types.UUID,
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

	// 处理项目列表 如果项目列表不为空，则只返回指定项目的任务 如果为空 则使用BaseQueryParams中的ProjectID（如果有）
	if len(projectList) > 0 {
		params.ProjectList = projectList
	} else {
		params.ProjectList = []types.UUID{params.BaseQueryParams.ProjectID}
	}

	return params
}

// DeleteTask 是删除任务的公共方法
// jobType 参数用于指定任务类型，用于日志和错误信息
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

	zap.S().Debugf("request to delete %s: %v", jobType, req.GetTrainId())

	// 2，对project进行通用鉴权
	permissions, err := external.CheckAuth(ctx)
	if err != nil {
		zap.S().Errorf("check auth failed: %v", err)
		return nil, err
	}

	_id := types.MustParseUUID(req.GetTrainId())
	zap.S().Infof("starting to delete %s: %v", jobType, _id)

	// 3，获取指定对象，并检查属主
	_task, err := h.taskMgr.GetTrainDetailLite(ctx, _id)
	if err != nil {
		return h.handleGetTrainDetailError(err, string(jobType))
	}

	// 4，检查是否为管理员模式
	if !req.Header.Context.InManagementMode {
		if req.Header.User.Id != _task.UserID {
			zap.S().Warnf("user does not have permission to get %s: %v", jobType, req.GetTrainId())
			return nil, errors.NewRPCErrorf(codes.PermissionDenied, "you are not the owner of this %s", jobType)
		}
	}

	// 5. 检查任务状态，仅允许删除处于终态的任务
	if _task.UserID != userID {
		// 用户ID不匹配，检查权限数组
		if len(permissions) > 0 {
			zap.S().
				Warnf("user does not have permission to cancel this task. user ID: %v, task owner ID: %v", userID, _task.UserID)
			return nil, errors.NewRPCErrorf(
				codes.PermissionDenied,
				"user does not have permission to cancel this task",
			)
		}
		// 如果permissions为空，则允许继续执行（说明有权限）
		zap.S().
			Debugf("user ID not match but permissions array is empty, allowing cancel operation. user ID: %v, task owner ID: %v", userID, _task.UserID)
	}

	// 终态定义：Succeeded 成功, Failed 失败, Canceled 已取消
	if !h.isTaskInFinalState(_task.TrainStatus) {
		zap.S().Errorf("task is not in final state, cannot delete. current status: %v", _task.TrainStatus)
		return nil, errors.NewRPCErrorf(
			codes.TrainTaskNotDeletable,
			"%s is not in final state, cannot delete: status=%d",
			jobType,
			_task.TrainStatus,
		)
	}

	// 5. 调用 manager 删除任务，传递任务实体
	if err := h.taskMgr.DeleteTrainTask(ctx, _task); err != nil {
		zap.S().Errorf("delete train task failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.TrainTaskNotDeletable, "failed to delete %s: %v", jobType, err)
	}

	zap.S().Infof("task %s with ID %v deleted successfully", jobType, _id)
	return &commonpb.SuccessResponse{}, nil
}

// CancelTask 是取消任务的公共方法
// jobType 参数用于指定任务类型，用于日志和错误信息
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

	taskTypeName := "train task"
	if jobType == common.JobTypeFinetunes {
		taskTypeName = "fine-tune task"
	}

	zap.S().Debugf("request to cancel %s: %v", taskTypeName, req.GetTrainId())

	// 2，对project进行通用鉴权
	permissions, err := external.CheckAuth(ctx)
	if err != nil {
		zap.S().Errorf("check auth failed: %v", err)
		return nil, err
	}

	_id := types.MustParseUUID(req.GetTrainId())
	zap.S().Infof("starting to cancel %s: %v", taskTypeName, _id)

	// 3，获取指定对象，并检查属主
	_task, err := h.taskMgr.GetTrainDetailLite(ctx, _id)
	if err != nil {
		return h.handleGetTrainDetailError(err, taskTypeName)
	}

	// 4. 检查任务状态及权限，仅允许取消处于非终态的任务
	if !req.Header.Context.InManagementMode {
		if req.Header.User.Id != _task.UserID {
			zap.S().Warnf("user does not have permission to get %s: %v", jobType, req.GetTrainId())
			return nil, errors.NewRPCErrorf(codes.PermissionDenied, "you are not the owner of this %s", jobType)
		}
	}
	// 检查用户ID是否匹配以及权限 如果用户ID匹配，则一定有权限修改 如果用户ID不匹配，需要检查是否具有特殊权限
	if _task.UserID != userID {
		hasCancelPermission := h.checkCancelPermission(permissions)
		if !hasCancelPermission {
			zap.S().
				Warnf("user does not have permission to cancel this task. user ID: %v, task owner ID: %v", userID, _task.UserID)
			return nil, errors.NewRPCErrorf(
				codes.PermissionDenied,
				"user does not have permission to cancel this task",
			)
		}

		// 如果permissions为空或者具有取消权限，则允许继续
		zap.S().Debugf("user has permission to cancel task. user ID: %v, task owner ID: %v", userID, _task.UserID)
	}

	// 终态定义：Succeeded 成功, Failed 失败, Canceled 已取消
	if h.isTaskInFinalState(_task.TrainStatus) {
		zap.S().Warnf("task is in final state, cannot cancel. current status: %v", _task.TrainStatus)
		return nil, errors.NewRPCErrorf(
			codes.TrainTaskNotCancellable,
			"%s is in final state, cannot cancel",
			taskTypeName,
		)
	}

	// 5.1 调用jobManager 进行取消JOB
	if err := external.CancelJob(ctx, []types.UUID{_task.TrainID}); err != nil {
		zap.S().Errorf("cancel job failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.TrainTaskNotCancellable, "failed to cancel job: %v", err)
	}

	// 5.2 调用 manager 取消任务，传递任务实体
	if err := h.taskMgr.CancelTrainTask(ctx, _task); err != nil {
		zap.S().Errorf("cancel train task failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.TrainTaskNotCancellable, "failed to cancel %s: %v", taskTypeName, err)
	}

	zap.S().Infof("task %s with ID %v cancelled successfully", taskTypeName, _id)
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
		return nil, err
	}
	// 3 调用外部接口 确认模型，数据集，项目状态，quota可用性 调用runtime 调用获取secret
	trainID := types.NewUUID()
	var token string
	if err := checkTrainResource(ctx); err != nil {
		zap.S().Errorf("check train resource failed: %v", err)
		return nil, err
	}
	// 3.1 生成secret
	if err := external.GenerateSecret(ctx); err != nil {
		return nil, err
	}
	// 3.2 查询runtime
	// todo runtime信息填充
	if err := external.GetRuntime(ctx); err != nil {
		zap.S().Errorf("get runtime failed: %v", err)
		return nil, err
	}

	// 4 构建实体 落盘init状态
	trainEntity := buildEntityFromFineTuneRequest(req)
	trainEntity.TrainID = trainID
	trainEntity.Token = token
	// 4.1 组装yaml
	pytorchJob, err := BuildFineTuneJobCR(req, trainEntity)
	if err != nil {
		zap.S().Errorf("build fine tune job cr failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.CreateTrainTaskFailed, "failed to create %s: %v", jobType, err)
	}
	trainEntity.TrainResultsConfig.Yaml, _ = convertToJSON(pytorchJob)
	trainEntity.TrainResults, _ = convertToJSON(trainEntity.TrainResultsConfig)
	// 4.2 进行落盘入库
	if err := h.taskMgr.AddTrainTask(ctx, trainEntity); err != nil {
		zap.S().Errorf("create train task failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.CreateTrainTaskFailed, "failed to create %s: %v", jobType, err)
	}
	// 5 调用JM创建任务 如成功 更新状态为Start
	if _, err := external.SubmitJob(ctx); err != nil {
		zap.S().Errorf("submit job failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.CreateTrainTaskFailed, "failed to create %s: %v", jobType, err)
	}
	// 6 返回成功
	zap.S().Infof("task %s with ID %v created successfully", jobType, trainID)
	trainEntity.TrainStatus = int32(types.Pending)
	if err := h.taskMgr.UpdateTrainTask(ctx, trainEntity); err != nil {
		zap.S().Errorf("update train task failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.CreateTrainTaskFailed, "failed to create %s: %v", jobType, err)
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
	if err := checkTrainResource(ctx); err != nil {
		zap.S().Errorf("check train resource failed: %v", err)
		return nil, err
	}
	// 3.1 生成secret 未来可用

	// 4 构建实体 落盘init状态
	trainEntity := buildEntityFromTrainRequest(req)
	trainEntity.TrainID = trainID
	trainEntity.Token = token
	// 4.1 组装yaml
	pytorchJob, err := BuildTrainJobCR(req, trainEntity)
	if err != nil {
		zap.S().Errorf("build fine tune job cr failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.CreateTrainTaskFailed, "failed to create %s: %v", jobType, err)
	}
	trainEntity.TrainResultsConfig.Yaml, _ = convertToJSON(pytorchJob)
	trainEntity.TrainResults, _ = convertToJSON(trainEntity.TrainResultsConfig)
	// 4.2 进行落盘入库
	if err := h.taskMgr.AddTrainTask(ctx, trainEntity); err != nil {
		zap.S().Errorf("create train task failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.CreateTrainTaskFailed, "failed to create %s: %v", jobType, err)
	}
	// 5 调用JM创建任务 如成功 更新状态为Start
	if _, err := external.SubmitJob(ctx); err != nil {
		zap.S().Errorf("submit job failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.CreateTrainTaskFailed, "failed to create %s: %v", jobType, err)
	}
	// 6 返回成功
	zap.S().Infof("task %s with ID %v created successfully", jobType, trainID)
	trainEntity.TrainStatus = int32(types.Pending)
	if err := h.taskMgr.UpdateTrainTask(ctx, trainEntity); err != nil {
		zap.S().Errorf("update train task failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.CreateTrainTaskFailed, "failed to create %s: %v", jobType, err)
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

	taskTypeName := "train task"
	if jobType == common.JobTypeFinetunes {
		taskTypeName = "fine-tune task"
	}

	zap.S().Debugf("request to create %s", taskTypeName)

	// 2，对project进行通用鉴权
	_, err := external.CheckAuth(ctx)
	if err != nil {
		zap.S().Errorf("check auth failed: %v", err)
		return err
	}

	return nil
}

// CheckTrainResource 检查训练涉及资源是否可用
func checkTrainResource(ctx context.Context) error {
	if err := external.GetModelStatus(ctx); err != nil {
		return err
	}
	if err := external.GetDatasetStatus(ctx); err != nil {
		return err
	}
	if err := external.PreCheckQuota(ctx); err != nil {
		return err
	}
	if err := external.CheckProjectStatus(ctx); err != nil {
		return err
	}
	if err := external.PreCheckQuota(ctx); err != nil {
		return err
	}

	return nil
}

// handleGetTrainDetailError 处理获取任务详情时的错误
func (h *TrainHandler) handleGetTrainDetailError(err error, taskTypeName string) (*commonpb.SuccessResponse, error) {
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

// checkCancelPermission 检查用户是否具有取消任务的权限
func (h *TrainHandler) checkCancelPermission(permissions []string) bool {
	for _, perm := range permissions {
		if perm == "cancel_task" || perm == "admin" {
			return true
		}
	}
	return false
}

// isTaskInFinalState 检查任务是否处于终态
func (h *TrainHandler) isTaskInFinalState(status int32) bool {
	return status == int32(types.Succeed) ||
		status == int32(types.Failed) ||
		status == int32(types.Cancelled)
}

// convertToJSON 将任意对象转换为datatypes.JSON格式
func convertToJSON(obj interface{}) (datatypes.JSON, error) {
	if obj == nil {
		return datatypes.JSON(nil), nil
	}

	jsonBytes, err := json.Marshal(obj)
	if err != nil {
		return datatypes.JSON(nil), err
	}

	return jsonBytes, nil
}

// buildEntityFromFineTuneRequest 从CreateFinetunesTaskRequest构建TrainDetailEntity
func buildEntityFromFineTuneRequest(req *pb.CreateFinetunesTaskRequest) *entity.TrainDetailEntity {
	result := entity.TrainDetailEntity{
		Name:                      req.GetName(),
		Description:               req.GetDescription(),
		UserID:                    req.GetHeader().GetUser().GetId(),
		ProjectID:                 types.MustParseUUIDContainEmptyStr(req.GetHeader().GetContext().GetProjectId()),
		OrganizationID:            types.MustParseUUIDContainEmptyStr(req.GetHeader().GetContext().GetOrganizationId()),
		JobType:                   string(common.JobTypeFinetunes),
		TrainFramework:            v1.PyTorchJobKind, // 需要从req中获取训练框架
		FineTuneType:              req.FineTuneType,
		FineTuneParameterStrategy: req.FineTuneParameterStrategy,
		TrainStatus:               int32(types.Init),
		Version:                   1,
		RetryCount:                0,
	}

	// 将ResourceIdentifier转换为JSON格式存储
	if model, err := convertToJSON(req.GetModel()); err == nil {
		result.Model = model
	}
	if trainDatasets, err := convertToJSON(req.GetTrainDatasets()); err == nil {
		result.TrainDatasets = trainDatasets
	}
	if hyperParameters, err := convertToJSON(req.GetHyperParameters()); err == nil {
		result.HyperParameters = hyperParameters
	}
	if runtimeConfig, err := convertToJSON(req.GetRuntimeConfig()); err == nil {
		result.RuntimeConfig = runtimeConfig
	}

	return &result
}

// buildEntityFromTrainRequest 从CreateTrainingsTaskRequest构建TrainDetailEntity
func buildEntityFromTrainRequest(req *pb.CreateTrainingsTaskRequest) *entity.TrainDetailEntity {
	result := entity.TrainDetailEntity{
		Name:           req.GetName(),
		Description:    req.GetDescription(),
		UserID:         req.GetHeader().GetUser().GetId(),
		ProjectID:      types.MustParseUUIDContainEmptyStr(req.GetHeader().GetContext().GetProjectId()),
		OrganizationID: types.MustParseUUIDContainEmptyStr(req.GetHeader().GetContext().GetOrganizationId()),
		JobType:        string(common.JobTypeTrainings),
		TrainFramework: req.GetTrainFramework(),
		TrainStatus:    int32(types.Init),
		Version:        1,
		RetryCount:     0,
	}

	// 将ResourceIdentifier转换为JSON格式存储
	if model, err := convertToJSON(req.GetModel()); err == nil {
		result.Model = model
	}
	if trainDatasets, err := convertToJSON(req.GetTrainDatasets()); err == nil {
		result.TrainDatasets = trainDatasets
	}
	if runtimeConfig, err := convertToJSON(req.GetRuntimeConfig()); err == nil {
		result.RuntimeConfig = runtimeConfig
	}

	return &result
}
