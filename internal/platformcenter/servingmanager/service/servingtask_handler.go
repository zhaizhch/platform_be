package service

import (
	"context"
	stderrors "errors"
	"fmt"
	"strings"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	commonmq "gitlab.bjuci.io/platform-be/internal/common/mq"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/infra/fsm"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/usecase"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/serving"

	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const (
	// CustomAnnotationPrefix 自定义注解前缀
	CustomAnnotationPrefix = "custom.bjuci.io/"

	requestPathFamilyUnknown   = ""
	requestPathFamilyInference = "inference"
	requestPathFamilyApp       = "app"
)

func detectServingTaskRequestPathFamily(ctx context.Context, header *common.Header) string {
	if md, ok := metadata.FromIncomingContext(ctx); ok {
		switch {
		case hasServingTaskPathPrefix(md.Get("x-original-uri"), "/api/v2/apps"):
			return requestPathFamilyApp
		case hasServingTaskPathPrefix(md.Get("x-original-uri"), "/api/v2/onlineinference"):
			return requestPathFamilyInference
		}
	}

	if header == nil || header.Upload == nil {
		return requestPathFamilyUnknown
	}

	path := header.Upload.XOriginalUri
	switch {
	case strings.HasPrefix(path, "/api/v2/apps"):
		return requestPathFamilyApp
	case strings.HasPrefix(path, "/api/v2/onlineinference"):
		return requestPathFamilyInference
	default:
		return requestPathFamilyUnknown
	}
}

func hasServingTaskPathPrefix(paths []string, prefix string) bool {
	for _, path := range paths {
		if strings.HasPrefix(path, prefix) {
			return true
		}
	}

	return false
}

func applyServingTaskCreatePathPolicy(
	ctx context.Context,
	header *common.Header,
	req *pb.CreateServingTaskRequest,
) error {
	if req == nil {
		return nil
	}

	pathFamily := detectServingTaskRequestPathFamily(ctx, header)
	taskType := api.ServingTaskType(req.TaskType)

	switch pathFamily {
	case requestPathFamilyApp:
		if taskType == api.ServingTaskTypeUnspecified {
			req.TaskType = int32(api.ServingTaskTypeAppGeneral)
			return nil
		}
		if !taskType.IsApp() {
			return errors.NewRPCError(
				codes.InvalidArguments,
				"/api/v2/apps only accepts app task_type (internal 200/210 or 3xx)",
			)
		}
	case requestPathFamilyInference:
		if taskType.IsApp() {
			return errors.NewRPCError(
				codes.InvalidArguments,
				"/api/v2/onlineinference does not accept app task_type (internal 200/210 or 3xx)",
			)
		}
	}

	return nil
}

func enforceServingTaskFamilyForPath(ctx context.Context, header *common.Header, taskType api.ServingTaskType) error {
	pathFamily := detectServingTaskRequestPathFamily(ctx, header)
	switch pathFamily {
	case requestPathFamilyApp:
		if !taskType.IsApp() {
			return errors.NewRPCError(
				codes.InvalidArguments,
				"/api/v2/apps only operates on app tasks (internal 200/210 or 3xx)",
			)
		}
	case requestPathFamilyInference:
		if taskType.IsApp() {
			return errors.NewRPCError(
				codes.InvalidArguments,
				"/api/v2/onlineinference only operates on inference tasks",
			)
		}
	}

	return nil
}

// CreateServingTask 处理创建推理任务的请求。
// 权限：需要指定项目下的 CreateTask 操作权限, 只在普通用户视角。
//
// 请求：使用 CreateServingTaskRequest，包含创建推理任务的所有必须属性。
// 返回：SuccessResponse。
// 可能的错误：
//   - 401 Unauthorized：未通过认证 （一般是上层拦截器负责，但调用IAM接口也可能返回该错误）
//   - 403 PermissionDenied：无权限
//   - 400 InvalidArguments：请求参数不合法
//   - 500 Internal：系统内部错误
func (s *Service) CreateServingTask(
	ctx context.Context,
	req *pb.CreateServingTaskRequest,
) (*common.SuccessResponse, error) {
	// 1, 校验并解析请求对象，获得项目ID
	if err := types.ValidateHeader(req.Header, true, true, true, true); err != nil {
		// 一般拦截器会正确设置，这里不需要记日志
		return nil, err
	}

	userID, _, projID, traceID := types.GetHeaderInfo(req.Header)

	if err := applyServingTaskCreatePathPolicy(ctx, req.Header, req); err != nil {
		return nil, err
	}

	task := buildServingTaskCreateParams(req)

	ctt := api.ServingTaskType(task.TaskType)
	if ctt == api.ServingTaskTypeUnspecified {
		ctt = api.ServingTaskTypeInference
	}
	if ctt.IsGeneralApp() && (strings.TrimSpace(req.ModelId) != "" || strings.TrimSpace(req.ModelRev) != "") {
		return nil, errors.NewRPCError(
			codes.CreateFailedByValidation,
			"model_id is not allowed for general APP task type",
		)
	}

	if task == nil || task.Resources == nil || task.Resources.QueueID.IsEmpty() {
		return nil, errors.NewRPCErrorf(
			codes.CreateFailedByValidation,
			"failed to build task ojbect or queue ID is empty",
		)
	}

	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)
	// 2，对project/queue进行通用鉴权
	queueID := task.Resources.QueueID
	queueName, err := s.client.CheckQueueWithParentID(ctx, req.Header, projID, queueID)
	if err != nil {
		logger.Error(err)
		return nil, errors.NewRPCErrorf(codes.ServingTaskFailedWithQueue, "failed to create serving task: %v", err)
	}
	task.Resources.QueueName = queueName

	err = s.client.CheckAuth(ctx, req.Header, getActionForPriority("CreateTask", task.Resources.Priority), &queueID)
	if err != nil {
		logger.Error(err)
		return nil, err
	}

	ctx = types.WithHeader(ctx, req.Header)
	_id, err := s.taskMgr.CreateServingTask(ctx, task)
	if err != nil {
		logger.Error(err)
		_errorcode := codes.CreateServingTaskFailed

		switch {
		case stderrors.Is(err, api.ErrPermissionDenied):
			_errorcode = codes.PermissionDenied
		case stderrors.Is(err, api.ErrValidation):
			_errorcode = codes.CreateFailedByValidation
		case stderrors.Is(err, api.ErrConflict):
			_errorcode = codes.CreateFailedByConflict
		}

		return nil, errors.NewRPCErrorf(_errorcode, "failed to create serving task: %v", err)
	}

	return &common.SuccessResponse{Id: _id.String()}, nil
}

// ListServingTask 处理查询推理任务的请求。
// 权限：需要指定项目下的 ViewTask 操作权限, 非管理员需要自动增加属主过滤。
//
// 请求：使用 ListServingTaskRequest，需包含过滤条件和分页信息。
// 返回：ListServingTaskResponse。
// 可能的错误：
//   - 401 Unauthorized：未通过认证 （一般是上层拦截器负责，但调用IAM接口也可能返回该错误）
//   - 403 PermissionDenied：无权限
//   - 400 InvalidArguments：请求参数不合法
//   - 500 Internal：系统内部错误
func (s *Service) ListServingTask(
	ctx context.Context,
	req *pb.ListServingTaskRequest,
) (*pb.ListServingTaskResponse, error) {
	userID, _, projectID, traceID := types.GetHeaderInfo(req.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)

	logger := trace.GetLogger(ctx)
	// 1, 解析请求对象
	params, err := buildServingTaskQueryParams(req)
	if err != nil {
		logger.Errorf("failed to build serving task query params: %v", err)
		return nil, err
	}
	switch detectServingTaskRequestPathFamily(ctx, req.Header) {
	case requestPathFamilyApp:
		params.TaskTypeFamily = requestPathFamilyApp
	case requestPathFamilyInference:
		params.TaskTypeFamily = requestPathFamilyInference
	}
	logger.Debugf("serving task query params:\n%s", params.DebugString())

	// 2，鉴权 (如果指定了项目，则需要先鉴权， 保证visible projects列表的正确性)
	if !projectID.IsEmpty() && s.client.CheckAuth(ctx, req.Header, "ViewTask", nil) != nil {
		return nil, errors.NewRPCErrorf(codes.PermissionDenied, "permission denied")
	}

	if !params.QueueID.IsEmpty() && !params.ProjectID.IsEmpty() {
		_, err := s.client.CheckQueueWithParentID(ctx, req.Header, params.ProjectID, params.QueueID)
		if err != nil {
			logger.Error(err)
			return nil, errors.NewRPCErrorf(codes.ListServingTaskFailedWithQueue, "queue is not in the project")
		}
	}

	// 3，调用业务逻辑层
	ctx = types.WithHeader(ctx, req.Header)
	_list, total, err := s.taskMgr.ListServingTask(ctx, params)
	if err != nil {
		logger.Errorf("failed to list serving task: %v", err)
		_errorcode := codes.ListServingTaskFailed

		switch { //nolint // there might be other error later
		case stderrors.Is(err, api.ErrPermissionDenied):
			_errorcode = codes.PermissionDenied
		}

		return nil, errors.NewRPCErrorf(_errorcode, "failed to list serving task: %v", err)
	}
	results := make([]*pb.ServingTaskInfo, 0, len(_list))

	for _, st := range _list {
		results = append(results, st.ToDTO())
	}

	return &pb.ListServingTaskResponse{
		List: results,
		Paging: &common.PagingInfo{
			Total:    total,
			PageSize: params.Paging.PageSize,
			Page:     params.Paging.Page,
		},
	}, nil
}

// GetServingTask 处理单个推理任务的详情查询请求。
// 权限：需要指定项目下的 ViewTask 操作权限，并且非管理员必须是任务属主。
//
// 请求：使用 InferenceResourceOpRequest，需包含服务 id 与项目 project_id。
// 返回：ServingTask。
// 可能的错误：
//   - 401 Unauthorized：未通过认证 （一般是上层拦截器负责，但调用IAM接口也可能返回该错误）
//   - 403 PermissionDenied：无权限
//   - 500 Internal：系统内部错误
func (s *Service) GetServingTask(ctx context.Context, req *pb.InferenceResourceOpRequest) (*pb.ServingTask, error) {
	// 1, 校验并解析请求对象，获得项目ID
	if err := types.ValidateHeader(req.Header, true, true, false, true); err != nil {
		return nil, err
	}

	userID, _, _, traceID := types.GetHeaderInfo(req.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)

	logger := trace.GetLogger(ctx)
	logger.Debugf("request to get serving task: %v", req.GetId())
	// 2，对project进行通用鉴权
	err := s.client.CheckAuth(ctx, req.Header, "ViewTask", nil)
	if err != nil {
		logger.Error(err)

		return nil, err
	}

	_id := types.MustParseUUID(req.Id)
	logger.Infof("starting to get serving task: %v", _id)
	// 3，获取指定对象，并检查属主
	ctx = types.WithHeader(ctx, req.Header)
	_task, err := s.taskMgr.GetServingTask(ctx, _id)
	if err != nil {
		logger.Error(err)
		return nil, s.handleGetTaskError(err)
	}
	if err := enforceServingTaskFamilyForPath(ctx, req.Header, api.ServingTaskType(_task.TaskType)); err != nil {
		return nil, err
	}
	// 4，转换DTO并返回
	return _task.ToDTO(), nil
}

// handleGetTaskError 处理获取任务对象时的错误
func (s *Service) handleGetTaskError(err error) error {
	_errorcode := codes.GetServingTaskFailed
	switch {
	case stderrors.Is(err, api.ErrNotFound):
		_errorcode = codes.ServingTaskNotFound
	case stderrors.Is(err, api.ErrValidation):
		_errorcode = codes.InvalidArguments
	case stderrors.Is(err, api.ErrPermissionDenied):
		_errorcode = codes.PermissionDenied
	}

	return errors.NewRPCErrorf(_errorcode, "failed to get serving task: %v", err)
}

// DeleteServingTask 删除单个推理任务。
// 权限：需要指定项目下的 DeleteTask 操作权限，并且非管理员必须是任务属主。
// 语义：
//   - 当服务处于 未部署/部署失败 时运行删除
//
// 请求：使用 InferenceResourceOpRequest，需包含服务 id 与项目 project_id。
// 返回：common.SuccessResponse。
// 可能的错误：
//   - 401 Unauthorized：未通过认证 （一般是上层拦截器负责，但调用IAM接口也可能返回该错误）
//   - 403 PermissionDenied：无权限
//   - 404 NotFound：服务不存在
//   - 409 Conflict：状态冲突/不允许的状态转移
//   - 500 Internal：系统内部错误
func (s *Service) DeleteServingTask(
	ctx context.Context,
	req *pb.InferenceResourceOpRequest,
) (*common.SuccessResponse, error) {
	// 1, 校验并解析请求对象，获得项目ID
	if err := types.ValidateHeader(req.Header, true, true, false, true); err != nil {
		// 一般拦截器会正确设置，这里不需要记日志
		return nil, err
	}

	userID, _, _, traceID := types.GetHeaderInfo(req.Header)
	// 设置trace id到上下文中
	ctx = trace.SetTraceInfo(ctx, traceID, userID)

	logger := trace.GetLogger(ctx)
	logger.Debugf("request to delete serving task: %v", req.GetId())
	// 2，对project进行通用鉴权
	err := s.client.CheckAuth(ctx, req.Header, "DeleteTask", nil)
	if err != nil {
		logger.Error(err)

		return nil, err
	}

	_id := types.MustParseUUID(req.Id) // 拦截器已经PGV，这里不会有错误
	logger.Infof("starting to delete serving task: %v", _id)
	// 3，预先获取一次指定对象，进行实际删除处理前的校验, 尽可能减少启动数据库事务的可能性
	//    - 检查属主 （它不可变化，无需考虑一致性）
	//    - 检查状态 （预查，因为是变化属性，后面还要应用行级锁）
	ctx = types.WithHeader(ctx, req.Header)
	_task, err := s.taskMgr.GetServingTask(ctx, _id)
	if err != nil {
		logger.Error(err)
		return nil, s.handleGetTaskError(err)
	}
	if err := enforceServingTaskFamilyForPath(ctx, req.Header, api.ServingTaskType(_task.TaskType)); err != nil {
		return nil, err
	}

	if _task != nil {
		// 仅当任务处于未部署或部署失败时允许删除
		if _task.State != int32(api.ServingTaskStateNotDeployed) &&
			_task.State != int32(api.ServingTaskStateDeployFailed) {
			// 非可删除状态：返回前置条件失败
			return nil, errors.NewRPCError(
				codes.ServingDeletionConflict,
				"serving task is not deletable in current state",
			)
		}
	}
	// 4，调用业务逻辑层（内部要事务和行级锁）删除指定的在线推理任务
	if err := s.taskMgr.DeleteServingTask(ctx, _id); err != nil {
		_errorcode := codes.DeleteServingTaskFailed
		if stderrors.Is(err, api.ErrConflict) {
			_errorcode = codes.ServingDeletionConflict
		}

		return nil, errors.NewRPCErrorf(_errorcode, "failed to delete serving task: %v", err)
	}

	return &common.SuccessResponse{}, nil
}

// handleUpdateError 处理更新服务时的错误
func handleUpdateError(err error) error {
	_errorcode := codes.UpdateServingTaskFailed

	switch {
	case stderrors.Is(err, api.ErrNotFound):
		_errorcode = codes.ServingTaskNotFound
	case stderrors.Is(err, api.ErrConflict):
		_errorcode = codes.UpdateFailedByConflict
	case stderrors.Is(err, api.ErrValidation):
		_errorcode = codes.UpdateFailedByValidation
	case stderrors.Is(err, api.ErrPermissionDenied):
		_errorcode = codes.PermissionDenied
	}

	return errors.NewRPCErrorf(_errorcode, "failed to update serving task: %v", err)
}

// UpdateServingTask 处理单个推理任务的更新请求。
// 权限：需要源项目下的 ModifyTask 操作权限。
// 语义：
//   - 仅当任务处于 未部署 或 部署失败 状态时允许编辑
//
// 请求：使用 UpdateServingTaskRequest，需包含服务 id 与更新参数。
// 返回：common.SuccessResponse。
// 可能的错误：
//   - 401 Unauthorized：未通过认证 （一般是上层拦截器负责，但调用IAM接口也可能返回该错误）
//   - 403 PermissionDenied：无权限
//   - 404 NotFound：服务不存在
//   - 400 InvalidArguments：请求参数不合法
//   - 409 Conflict：状态冲突/不允许的状态转移
//   - 500 Internal：系统内部错误
func (s *Service) UpdateServingTask(
	ctx context.Context,
	req *pb.UpdateServingTaskRequest,
) (*common.SuccessResponse, error) {
	// 1, 校验并解析请求对象，获得项目ID
	if err := types.ValidateHeader(req.Header, true, true, false, true); err != nil {
		// 一般拦截器会正确设置，这里不需要记日志
		return nil, err
	}

	userID, _, projID, traceID := types.GetHeaderInfo(req.Header)
	// 设置trace id到上下文中
	ctx = trace.SetTraceInfo(ctx, traceID, userID)

	logger := trace.GetLogger(ctx)
	logger.Debugf("request to update serving task: %v", req.GetId())

	// 2，预先获取一次指定对象，进行实际编辑处理前的校验, 尽可能减少启动数据库事务的可能性
	//    - 检查属主 （它不可变化，无需考虑一致性）
	//    - 检查状态 （预查，因为是变化属性，后面还要应用行级锁）
	_id := types.MustParseUUID(req.Id) // 拦截器已经PGV，这里不会有错误
	ctx = types.WithHeader(ctx, req.Header)
	_taskPO, err := s.taskMgr.GetServingTaskPO(ctx, _id)
	if err != nil {
		logger.Error(err)
		return nil, s.handleGetTaskError(err)
	}
	if err := enforceServingTaskFamilyForPath(ctx, req.Header, api.ServingTaskType(_taskPO.TaskType)); err != nil {
		return nil, err
	}

	update, buildErr := buildServingTaskUpdateParams(req, _taskPO)
	if buildErr != nil {
		return nil, errors.NewRPCError(codes.UpdateFailedByValidation, buildErr.Error())
	}
	if update == nil || update.Resources == nil || update.Resources.QueueID.IsEmpty() {
		return nil, errors.NewRPCError(
			codes.UpdateFailedByValidation,
			"failed to build task ojbect or queue ID is empty",
		)
	}

	// 3，对project/queue进行通用操作鉴权
	queueID := update.Resources.QueueID
	queueName, err := s.client.CheckQueueWithParentID(ctx, req.Header, projID, queueID)
	if err != nil {
		logger.Error(err)
		return nil, errors.NewRPCErrorf(codes.ServingTaskFailedWithQueue, "failed to update serving task: %v", err)
	}
	update.Resources.QueueName = queueName

	err = s.client.CheckAuth(ctx, req.Header, getActionForPriority("ModifyTask", update.Resources.Priority), &queueID)
	if err != nil {
		logger.Error(err)
		return nil, err
	}
	// 仅当任务处于未部署或部署失败时允许编辑
	if update.State != int32(api.ServingTaskStateNotDeployed) &&
		update.State != int32(api.ServingTaskStateDeployFailed) {
		// 非可编辑状态：返回前置条件失败
		return nil, errors.NewRPCError(codes.UpdateFailedByConflict, "serving task is not updatable in current state")
	}

	logger.Infof("starting to update serving task: %v", _id)
	logger.Debugf("request to update serving task: %+v", update)
	ctx = types.WithHeader(ctx, req.Header)
	// 4，调用业务逻辑层（内部要事务和行级锁）编辑指定的在线推理任务
	if err := s.taskMgr.UpdateServingTask(ctx, _id, update); err != nil {
		logger.Error(err)

		return nil, handleUpdateError(err)
	}

	return &common.SuccessResponse{Id: _id.String()}, nil
}

// ScaleServingTask 处理单个推理任务扩缩容的请求。
// 权限：需要指定项目下的 ScaleTask 操作权限，必须是任务属主。
// 语义：
//   - 当服务处于 部署成功 时执行扩缩容
//
// 请求：使用 ScaleServingTaskRequest，需包含服务 id 与项目 project_id。
// 返回：common.SuccessResponse。
// 可能的错误：
//   - 401 Unauthorized：未通过认证 （一般是上层拦截器负责，但调用IAM接口也可能返回该错误）
//   - 403 PermissionDenied：无权限
//   - 404 NotFound：服务不存在
//   - 409 Conflict：状态冲突/不允许的状态转移
//   - 422 Unprocessable Entity：任务参数不合法
//   - 500 Internal：系统内部错误
func (s *Service) ScaleServingTask(
	ctx context.Context,
	req *pb.ScaleServingTaskRequest,
) (*common.SuccessResponse, error) {
	// 1. 校验并解析请求对象
	if err := types.ValidateHeader(req.Header, true, true, false, true); err != nil {
		return nil, err
	}

	userID, _, _, traceID := types.GetHeaderInfo(req.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)

	logger := trace.GetLogger(ctx)
	logger.Infof("request to scale serving task: %v, demand: %+v", req.GetId(), req.Demand)

	_id := types.MustParseUUID(req.Id) // 拦截器已经PGV，这里不会有错误
	// 2. 因为需要对队列鉴权, 先获得任务对象 (该函数会校验属主)
	ctx = types.WithHeader(ctx, req.Header)
	_task, err := s.taskMgr.GetServingTaskPO(ctx, _id)
	if err != nil {
		logger.Error(err)
		return nil, s.handleGetTaskError(err)
	}
	if err := enforceServingTaskFamilyForPath(ctx, req.Header, api.ServingTaskType(_task.TaskType)); err != nil {
		return nil, err
	}

	// 3. 对队列进行补充鉴权
	err = s.client.CheckAuth(ctx, req.Header, getActionForPriority("ScaleTask", _task.Resources.Priority),
		&_task.Resources.QueueID)
	if err != nil {
		logger.Error(err)
		return nil, err
	}

	// 仅当任务处于已部署时允许扩缩容
	if api.ServingTaskState(_task.State) != api.ServingTaskStateDeployed {
		// 非可扩缩容状态：返回前置条件失败
		return nil, errors.NewRPCErrorf(
			codes.ServingTaskOperateStatusConflict,
			"serving task is in a state that is not allowed to scale: %v",
			api.ServingTaskState(_task.State).String(),
		)
	}

	// 4. 构建扩缩容参数（用于验证和更新状态）
	err = buildServingTaskScaleParams(req, _task, false)
	if err != nil {
		return nil, errors.NewRPCError(
			codes.ScaleFailedByValidation,
			"failed to build scale parameters",
		)
	}

	// 5. 先更新状态到ongoing_status（入库）
	logger.Infow("updating task state to scaling before leader check",
		"task_id", _id,
	)
	if err := s.taskMgr.UpdateTaskStateToScaling(ctx, _task, false); err != nil {
		logger.Errorw("failed to update task state to scaling",
			"error", err,
			"task_id", _id,
		)
		return nil, handleOperateTaskError(err)
	}

	if err := s.executeScaleServingTask(ctx, req, _task); err != nil {
		var rpcErr *errors.RPCError
		if stderrors.As(err, &rpcErr) {
			return nil, err
		}
		return nil, handleOperateTaskError(err)
	}

	return &common.SuccessResponse{}, nil
}

func (s *Service) executeScaleServingTask(
	ctx context.Context,
	req *pb.ScaleServingTaskRequest,
	task *api.ServingTaskPO,
) error {
	logger := trace.GetLogger(ctx)
	taskID := task.ID

	if !s.isLeader {
		logger.Infow("not leader, publishing scale operation to MQ", "task_id", taskID)
		if err := s.publishScaleOperationEvent(
			ctx,
			pb.ScaleOperationType_SCALE,
			taskID,
			req.Demand,
			req.Header,
		); err != nil {
			logger.Errorw("failed to publish scale operation event", "error", err, "task_id", taskID)
			return errors.NewRPCErrorf(
				codes.PublishMQEventFailed,
				"failed to publish scale operation event: %v",
				err,
			)
		}
		return nil
	}

	if !task.JobID.IsEmpty() {
		stater := s.getOrCreateServingTaskStater(ctx, task.JobID, task.ID)
		newStateStr := fsm.MapTaskStateToFSMState(
			api.ServingTaskStateScaling,
			api.ServingOngoingStatusSending,
		)
		stater.SetState(newStateStr)
		logger.Infow("updated state machine to scaling+sending",
			"task_id", taskID,
			"job_id", task.JobID,
			"new_state", newStateStr,
		)
	}

	logger.Infow("leader node, executing scale operation directly", "task_id", taskID)
	return s.taskMgr.ScaleServingTask(ctx, task)
}

// CancelScaleServingTask 处理单个推理任务取消扩缩容的请求。
// 权限：需要指定项目下的 ScaleTask 操作权限，必须是任务属主。
// 语义：
//   - 当服务处于 scaling 时执行取消扩缩容
//
// 请求：使用 InferenceResourceOpRequest，需包含服务 id 与项目 project_id。
// 返回：common.SuccessResponse。
// 可能的错误：
//   - 401 Unauthorized：未通过认证 （一般是上层拦截器负责，但调用IAM接口也可能返回该错误）
//   - 403 PermissionDenied：无权限
//   - 404 NotFound：服务不存在
//   - 409 Conflict：状态冲突/不允许的状态转移
//   - 500 Internal：系统内部错误
func (s *Service) CancelScaleServingTask(
	ctx context.Context,
	req *pb.InferenceResourceOpRequest,
) (*common.SuccessResponse, error) {
	// 1. 校验并解析请求对象
	if err := types.ValidateHeader(req.Header, true, true, false, true); err != nil {
		return nil, err
	}

	userID, _, _, traceID := types.GetHeaderInfo(req.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)

	logger := trace.GetLogger(ctx)
	logger.Infof("request to cancel scaling serving task: %v", req.GetId())

	_id := types.MustParseUUID(req.Id) // 拦截器已经PGV，这里不会有错误
	// 2. 因为需要对队列鉴权, 先获得任务对象 (该函数会校验属主)
	ctx = types.WithHeader(ctx, req.Header)
	_task, err := s.taskMgr.GetServingTaskPO(ctx, _id)
	if err != nil {
		logger.Error(err)
		return nil, s.handleGetTaskError(err)
	}
	if err := enforceServingTaskFamilyForPath(ctx, req.Header, api.ServingTaskType(_task.TaskType)); err != nil {
		return nil, err
	}

	// 3. 对队列进行鉴权 (取消和扩缩容是同一种权限)
	err = s.client.CheckAuth(ctx, req.Header, getActionForPriority("ScaleTask", _task.Resources.Priority),
		&_task.Resources.QueueID)
	if err != nil {
		logger.Error(err)
		return nil, err
	}

	// 仅当任务处于 scaling 且 ongoing_status 为 pending 或 sending 时允许取消扩缩容
	if api.ServingTaskState(_task.State) != api.ServingTaskStateScaling ||
		(api.ServingOngoingStatus(_task.OngoingStatus) != api.ServingOngoingStatusPending &&
			api.ServingOngoingStatus(_task.OngoingStatus) != api.ServingOngoingStatusSending) {
		// 非可取消扩缩容状态：返回前置条件失败
		return nil, errors.NewRPCErrorf(codes.ServingTaskOperateStatusConflict,
			"serving task is in a state that is not allowed to cancel scaling: %v, ongoing_status: %v",
			api.ServingTaskState(_task.State).String(), api.ServingOngoingStatus(_task.OngoingStatus))
	}

	// 检查LastReplicas是否存在，取消扩缩容需要知道上一次的副本配置
	if _task.LastReplicas == nil {
		return nil, errors.NewRPCError(
			codes.ServingTaskOperateFailed,
			"last replicas is not set, cannot cancel scaling",
		)
	}

	// 利用task里的LastReplicas构建扩缩容参数（用于验证和更新状态）
	lastReplicas := &pb.ServingScaleInfo{
		Replicas:  _task.LastReplicas.Replicas,
		PReplicas: _task.LastReplicas.PReplicas,
		DReplicas: _task.LastReplicas.DReplicas,
	}
	err = buildServingTaskScaleParams(&pb.ScaleServingTaskRequest{Demand: lastReplicas}, _task, true)
	if err != nil {
		return nil, errors.NewRPCError(codes.ScaleFailedByValidation, "failed to build scale parameters")
	}

	// 先更新状态到ongoing_status（入库）
	logger.Infow("updating task state to scaling before leader check",
		"task_id", _id,
	)
	if err := s.taskMgr.UpdateTaskStateToScaling(ctx, _task, true); err != nil {
		logger.Errorw("failed to update task state to scaling", "error", err, "task_id", _id)
		return nil, handleOperateTaskError(err)
	}

	// 检查是否为leader节点
	if !s.isLeader {
		// 非leader节点：通过MQ通知leader节点执行取消扩缩容（不更新状态机，因为非主节点没有状态机）
		logger.Infow("not leader, publishing cancel scale operation to MQ", "task_id", _id)
		if err := s.publishScaleOperationEvent(
			ctx,
			pb.ScaleOperationType_CANCEL_SCALE,
			_id,
			lastReplicas,
			req.Header,
		); err != nil {
			logger.Errorw("failed to publish cancel scale operation event", "error", err, "task_id", _id)
			return nil, errors.NewRPCErrorf(codes.PublishMQEventFailed,
				"failed to publish cancel scale operation event: %v", err)
		}
		return &common.SuccessResponse{}, nil
	}

	// Leader节点：更新内存中的状态机到 scaling+sending，然后执行取消扩缩容操作（发送JM消息）
	if !_task.JobID.IsEmpty() {
		stater := s.getOrCreateServingTaskStater(ctx, _task.JobID, _task.ID)
		newStateStr := fsm.MapTaskStateToFSMState(
			api.ServingTaskStateScaling,
			api.ServingOngoingStatusSending,
		)
		stater.SetState(newStateStr)
		logger.Infow("updated state machine to scaling+sending",
			"task_id", _id, "job_id", _task.JobID, "new_state", newStateStr)
	}

	logger.Infow("leader node, executing cancel scale operation directly", "task_id", _id)
	if err := s.taskMgr.CancelScaleServingTask(ctx, _task); err != nil {
		return nil, handleOperateTaskError(err)
	}

	return &common.SuccessResponse{}, nil
}

// StartServingTask 处理单个推理任务的启动请求。
// 权限：需要指定项目下的 StartTask 操作权限，必须是任务属主。
// 语义：
//   - 当服务处于 未部署 时执行启动
//
// 请求：使用 InferenceResourceOpRequest，需包含服务 id 与项目 project_id。
// 返回：common.SuccessResponse。
// 可能的错误：
//   - 401 Unauthorized：未通过认证 （一般是上层拦截器负责，但调用IAM接口也可能返回该错误）
//   - 403 PermissionDenied：无权限
//   - 404 NotFound：服务不存在
//   - 409 Conflict：状态冲突/不允许的状态转移
//   - 422 Unprocessable Entity：任务参数不合法
//   - 500 Internal：系统内部错误
func (s *Service) StartServingTask(
	ctx context.Context,
	req *pb.InferenceResourceOpRequest,
) (*common.SuccessResponse, error) {
	// 1. 校验并解析请求对象
	userID, _, projID, traceID := types.GetHeaderInfo(req.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)

	logger := trace.GetLogger(ctx)
	logger.Debugf("request to start serving task: %v, project: %v", req.GetId(), projID)

	// 必须从项目中启动任务
	if projID.IsEmpty() {
		err := errors.NewRPCError(codes.InvalidArguments, "project ID is empty")
		logger.Error(err)
		return nil, err
	}

	_id := types.MustParseUUID(req.Id) // 拦截器已经PGV，这里不会有错误
	// 2，因为需要对队列鉴权, 先获得任务对象
	ctx = types.WithHeader(ctx, req.Header)
	_task, err := s.taskMgr.GetServingTaskPO(ctx, _id)
	if err != nil {
		logger.Errorf("failed to get serving task %v: %v", _id, err)
		return nil, s.handleGetTaskError(err)
	}
	if err := enforceServingTaskFamilyForPath(ctx, req.Header, api.ServingTaskType(_task.TaskType)); err != nil {
		return nil, err
	}
	if _task.ProjectID != projID {
		err := errors.NewRPCError(codes.InvalidArguments, "specified serving task is not in the project")
		logger.Error(err)
		return nil, err
	}

	// 3，对队列进行补充鉴权
	err = s.client.CheckAuth(
		ctx,
		req.Header,
		getActionForPriority("StartTask", _task.Resources.Priority),
		&_task.Resources.QueueID,
	)
	if err != nil {
		logger.Errorf("failed to check auth for queue %v: %v", _task.Resources.QueueID, err)
		return nil, err
	}

	// 仅当任务处于未部署时允许启动
	if api.ServingTaskState(_task.State) != api.ServingTaskStateNotDeployed {
		// 非可启动状态：返回前置条件失败
		err := errors.NewRPCErrorf(
			codes.ServingTaskOperateStatusConflict,
			"serving task is in a state that is not allowed to start: %v",
			api.ServingTaskState(_task.State).String(),
		)
		logger.Errorf("serving task %v is in invalid state for start: %v", _id, err)
		return nil, err
	}

	logger.Infof("starting to deploy serving task: %v", _id)
	// 4，调用业务逻辑层启动指定的在线推理任务
	if err := s.taskMgr.StartServingTask(ctx, _task); err != nil {
		handledErr := handleOperateTaskError(err)
		logger.Errorf("failed to start serving task %v: %v", _id, handledErr)
		return nil, handledErr
	}

	return &common.SuccessResponse{}, nil
}

// StopServingTask 处理单个推理任务的停止请求。
func (s *Service) StopServingTask(
	ctx context.Context,
	req *pb.InferenceResourceOpRequest,
) (*common.SuccessResponse, error) {
	// 1. 校验并解析请求对象
	if err := types.ValidateHeader(req.Header, true, true, false, true); err != nil {
		return nil, err
	}

	userID, _, _, traceID := types.GetHeaderInfo(req.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)

	logger := trace.GetLogger(ctx)
	logger.Debugf("request to stop serving task: %v", req.GetId())

	// 2，与启动不同， 这里仅对项目进行鉴权即可
	err := s.client.CheckAuth(ctx, req.Header, "StopTask", nil)
	if err != nil {
		logger.Error(err)

		return nil, err
	}

	_id := types.MustParseUUID(req.Id) // 拦截器已经PGV，这里不会有错误
	// 3，需要按状态和属主进行预先检验
	ctx = types.WithHeader(ctx, req.Header)
	_task, err := s.taskMgr.GetServingTaskPO(ctx, _id)
	if err != nil {
		logger.Error(err)
		return nil, s.handleGetTaskError(err)
	}
	if err := enforceServingTaskFamilyForPath(ctx, req.Header, api.ServingTaskType(_task.TaskType)); err != nil {
		return nil, err
	}

	// 当任务处于未部署/部署失败/正在停止是不允许停止
	if api.ServingTaskState(_task.State) == api.ServingTaskStateNotDeployed ||
		api.ServingTaskState(_task.State) == api.ServingTaskStateDeployFailed ||
		api.ServingTaskState(_task.State) == api.ServingTaskStateStopping {
		// 非可启动状态：返回前置条件失败
		return nil, errors.NewRPCErrorf(
			codes.ServingTaskOperateStatusConflict,
			"serving task is in a state that is not allowed to stop: %v",
			api.ServingTaskState(_task.State).String(),
		)
	}

	// 4，调用业务逻辑层停止指定的在线推理任务
	if err := s.taskMgr.StopServingTask(ctx, _task); err != nil {
		return nil, handleOperateTaskError(err)
	}

	return &common.SuccessResponse{}, nil
}

// handleOperateTaskError 处理操作任务对象时的错误
func handleOperateTaskError(err error) error {
	_errorcode := codes.ServingTaskOperateFailed
	switch {
	case stderrors.Is(err, api.ErrPermissionDenied):
		_errorcode = codes.PermissionDenied
	case stderrors.Is(err, api.ErrConflict):
		_errorcode = codes.ServingTaskOperateStatusConflict
	case stderrors.Is(err, api.ErrValidation):
		_errorcode = codes.ServingTaskOperatePrecheckFailed
	case stderrors.Is(err, api.ErrJMRejected):
		_errorcode = codes.ServingTaskOperateJMFailed
	case stderrors.Is(err, api.ErrCommitAfterJM):
		_errorcode = codes.ServingTaskOperateCommitFailed
	}

	return errors.NewRPCErrorf(_errorcode, "failed to operate serving task: %v", err)
}

// ReportScopedServingTaskByState 处理推理任务按状态统计的请求 (仅个人工作台)。
// 权限：普通用户仅可查询自己的任务统计。
//
// 请求：使用 ScopedInferenceResourceOpRequest，包含统计范围信息。
// 返回：ScopedResourceReportResponse，包含统计结果，包括total总数和各状态的数量。
// 可能的错误：
//   - 401 Unauthorized：未通过认证 （一般是上层拦截器负责，但调用IAM接口也可能返回该错误）
//   - 403 PermissionDenied：无权限
//   - 400 InvalidArguments：请求参数不合法
//   - 500 Internal：系统内部错误
func (s *Service) ReportScopedServingTaskByState(
	ctx context.Context,
	req *pb.ScopedInferenceResourceOpRequest,
) (*pb.ScopedResourceReportResponse, error) {
	userID, _, projectID, traceID := types.GetHeaderInfo(req.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)

	// 1, 解析请求对象
	param, err := buildScopedServingTaskReportParams(req)
	if err != nil {
		logger.Error(err)
		return nil, err
	}
	switch detectServingTaskRequestPathFamily(ctx, req.Header) {
	case requestPathFamilyApp:
		param.TaskTypeFamily = requestPathFamilyApp
	case requestPathFamilyInference:
		param.TaskTypeFamily = requestPathFamilyInference
	}

	logger.Debugf("request to report serving task: %+v", param)
	// 2，鉴权
	if !projectID.IsEmpty() && s.client.CheckAuth(ctx, req.Header, "ViewTask", nil) != nil {
		return nil, errors.NewRPCErrorf(codes.PermissionDenied, "permission denied")
	}

	// 3，调用业务层进行统计
	report, err := s.taskMgr.ReportScopedServingTasks(ctx, param)
	if err != nil {
		logger.Error(err)
		// 错误前面都校验过了，这里只有数据库失败
		return nil, errors.NewRPCErrorf(codes.ReportServingTaskFailed, "failed to report serving task: %v", err)
	}

	// 4，转换数据返回
	resp := &pb.ScopedResourceReportResponse{Stats: make(map[string]int64, len(report))}
	for k, v := range report {
		resp.Stats[k] = v
	}

	return resp, nil
}

// buildScopedServingTaskReportParams builds the parameters for scoped serving task operation.
func buildScopedServingTaskReportParams(
	req *pb.ScopedInferenceResourceOpRequest,
) (*api.ServingTaskReportParams, error) {
	// 获取当前的组织单元
	orgID, projID, err := types.ExtractOrgAndProjectIDs(req.Header)
	if err != nil {
		return nil, err
	}

	param := &api.ServingTaskReportParams{}

	// 根据请求的scope类型设置相应的范围参数 （注意： 目前仅支持按1个指定组织单元进行统计）
	switch types.OwnerType(req.ScopeType) {
	case types.OwnerTypePlatform:
		param.ScopeType = types.OwnerTypePlatform

	case types.OwnerTypeOrganization:
		if orgID.IsEmpty() {
			return nil, errors.NewRPCError(codes.InvalidArguments, "invalid organization ID")
		}
		param.VisibleOrgs = append(param.VisibleOrgs, orgID)
		param.ScopeType = types.OwnerTypeOrganization

	case types.OwnerTypeProject:
		if projID.IsEmpty() {
			return nil, errors.NewRPCError(codes.InvalidArguments, "invalid project ID")
		}
		param.VisibleProjects = append(param.VisibleProjects, projID)
		param.ScopeType = types.OwnerTypeProject

	default:
		return nil, errors.NewRPCError(codes.InvalidArguments, "unsupported scope type")
	}

	// 设置用户过滤
	param.OwnerID = req.Header.User.Id // 普通用户仅查询自己

	return param, nil
}

// handlePublishError 处理发布服务时的错误
func handlePublishError(err error) error {
	_errorcode := codes.PublishServingTaskFailed

	switch {
	case stderrors.Is(err, api.ErrNotFound):
		_errorcode = codes.ServingTaskNotFound
	case stderrors.Is(err, api.ErrConflict):
		_errorcode = codes.PublishFailedByConflict
	case stderrors.Is(err, api.ErrValidation):
		_errorcode = codes.PublishFailedByValidation
	case stderrors.Is(err, api.ErrPermissionDenied):
		_errorcode = codes.PermissionDenied
	}

	return errors.NewRPCErrorf(_errorcode, "failed to publish serving task: %v", err)
}

// PublishServingTask 处理推理任务的服务发布请求。
// 权限：需要源项目下的 PublishTask 操作权限, 并且是任务属主，同时需要目的组织单元(平台/组织/项目)的CreateService权限。
// 语义：
//   - 当服务处于 部署成功 时进行发布
//
// 请求：使用 PublishServingTaskRequest，需包含服务 id 与源/目的 组织单元 id。
// 返回：common.SuccessResponse。
// 可能的错误：
//   - 401 Unauthorized：未通过认证 （一般是上层拦截器负责，但调用IAM接口也可能返回该错误）
//   - 403 PermissionDenied：无权限
//   - 404 NotFound：服务不存在
//   - 409 Conflict：状态冲突/不允许的状态转移
//   - 500 Internal：系统内部错误
func (s *Service) PublishServingTask(
	ctx context.Context,
	req *pb.PublishServingTaskRequest,
) (*common.SuccessResponse, error) {
	// 1. 校验并解析请求对象
	if err := types.ValidateHeader(req.Header, true, true, false, true); err != nil {
		return nil, err
	}

	userID, _, _, traceID := types.GetHeaderInfo(req.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)

	logger := trace.GetLogger(ctx)
	logger.Debugf("request to publish serving task: %v", req.GetId())

	// 2. 解析任务ID
	taskID := types.MustParseUUID(req.Id)

	// 3. 构建发布参数 (PGV已经校验， 但业务层需要校验非平台的UUID)
	publishParam, err := buildServingTaskPublishParams(req)
	if err != nil {
		logger.Error(err)
		return nil, err
	}

	// 4. 权限检查
	err = s.client.CheckPublishAuth(ctx, req.Header, "PublishTask", publishParam)
	if err != nil {
		logger.Error(err)
		return nil, err
	}

	// 5. 将 header 设置到 context 中，供 usecase 层使用
	ctx = types.WithHeader(ctx, req.Header)

	// 6. 调用业务层发布服务
	logger.Infof("starting to publish serving task: %v to scope %d:%s", taskID, req.ScopeType, req.ScopeId)

	svcID, err := s.taskMgr.PublishServingTask(ctx, taskID, publishParam)
	if err != nil {
		logger.Error(err)

		return nil, handlePublishError(err)
	}

	logger.Infof("successfully published serving task: %v to %v", taskID, svcID)

	return &common.SuccessResponse{Id: svcID.String()}, nil
}

// buildServingTaskPublishParams builds the publishing parameters for serving task.
func buildServingTaskPublishParams(req *pb.PublishServingTaskRequest) (*api.ServingTaskPublishParams, error) {
	params := &api.ServingTaskPublishParams{
		Name:        req.Name,
		Description: req.Description,
		ScopeType:   types.OwnerType(req.ScopeType),
	}
	// PGV会校验发布的类型，目前只有项目/组织/平台
	// 下面校验PGV无法cover的部分
	if params.ScopeType != types.OwnerTypePlatform && req.ScopeId == "" {
		return nil, errors.NewRPCError(codes.PublishFailedByValidation, "invalide scope ID")
	}
	switch params.ScopeType {
	case types.OwnerTypeOrganization:
		params.OrganizationID = types.MustParseUUID(req.ScopeId)
	case types.OwnerTypeProject:
		params.ProjectID = types.MustParseUUID(req.ScopeId)
	}

	return params, nil
}

// buildServingTaskCreateParams builds the parameters to create serving task.
func buildServingTaskCreateParams(req *pb.CreateServingTaskRequest) *api.ServingTaskPO {
	taskType := api.ServingTaskType(req.TaskType)
	// 0 向后兼容，不传时默认为 INFERENCE
	if taskType == api.ServingTaskTypeUnspecified {
		taskType = api.ServingTaskTypeInference
	}

	info := api.ServingTaskInfo{
		BaseModel: types.BaseModel{
			ID: types.NewUUID(),
		},
		ProjectID:       types.MustParseUUID(req.Header.Context.ProjectId),
		OrganizationID:  types.MustParseUUID(req.Header.Context.OrganizationId),
		Name:            req.Name,
		Version:         "v1.0",
		DeployMode:      req.DeployMode,
		TaskType:        int32(taskType),
		DesiredReplicas: req.DesiredReplicas,
		State:           int32(api.ServingTaskStateNotDeployed),
		CreatorID:       req.Header.User.Id,
	}

	// Inference 与内部 APP（200/210）可按请求带入 model_id；通用 3xx 在 usecase 拒绝
	if req.ModelId != "" && (taskType.IsInference() || taskType.UsesInternalAppControlPlaneRestrictions()) {
		info.ModelInfo = &api.ModelInfo{
			ID:       types.MustParseUUID(req.ModelId),
			Revision: types.MustParseUUID(req.ModelRev),
		}
	}

	task := &api.ServingTaskPO{
		ServingTaskInfo: info,
		Description:     req.Description,
		ServingConfig:   api.BuildServingConfig(req.ServingConfig),
		Resources:       api.BuildServingResourceDemand(req.Demand),
		Epoch:           1,
	}
	return task
}

func validateServingTaskUpdateModelRequest(oldType api.ServingTaskType, req *pb.UpdateServingTaskRequest) error {
	if req.ModelId == "" && req.ModelRev == "" {
		return nil
	}
	if oldType.IsGeneralApp() {
		return fmt.Errorf("model_id and model_rev are not allowed for general APP task type")
	}
	if !oldType.IsInference() && !oldType.UsesInternalAppControlPlaneRestrictions() {
		return fmt.Errorf("model_id cannot be updated for this task type")
	}
	return nil
}

func applyServingTaskUpdateModelInfo(
	updated *api.ServingTaskPO,
	req *pb.UpdateServingTaskRequest,
	old *api.ServingTaskPO,
	oldType api.ServingTaskType,
) {
	if !oldType.IsInference() && !oldType.UsesInternalAppControlPlaneRestrictions() {
		return
	}
	oldMID, oldMRev := "", ""
	if old.ModelInfo != nil {
		oldMID = old.ModelInfo.ID.String()
		oldMRev = old.ModelInfo.Revision.String()
	}
	if req.ModelId != "" && req.ModelId != oldMID {
		updated.ModelInfo = &api.ModelInfo{
			ID:       types.MustParseUUID(req.ModelId),
			Revision: types.MustParseUUID(req.ModelRev),
		}
		return
	}
	if req.ModelRev == "" || req.ModelRev == oldMRev {
		return
	}
	id := types.UUID{}
	if old.ModelInfo != nil {
		id = old.ModelInfo.ID
	}
	if id.IsEmpty() && req.ModelId != "" {
		id = types.MustParseUUID(req.ModelId)
	}
	updated.ModelInfo = &api.ModelInfo{
		ID:       id,
		Revision: types.MustParseUUID(req.ModelRev),
	}
}

// buildServingTaskUpdateParams builds the parameters to create serving task.
func buildServingTaskUpdateParams(
	req *pb.UpdateServingTaskRequest,
	old *api.ServingTaskPO,
) (*api.ServingTaskPO, error) {
	if req == nil || old == nil {
		return nil, nil
	}

	// 创建新的对象，继承旧对象的所有字段
	updated := &api.ServingTaskPO{
		ServingTaskInfo: old.ServingTaskInfo,
		Description:     old.Description,
		Resources:       old.Resources,
		ServingConfig:   old.ServingConfig,
		LastReplicas:    old.LastReplicas,
		Epoch:           old.Epoch,
	}

	// 更新请求中提供的字段
	if req.Name != "" {
		updated.Name = req.Name
	}
	// 描述是optional，因为可以更新为空
	if req.Description != nil {
		updated.Description = *req.Description
	}
	if req.DesiredReplicas != 0 {
		updated.DesiredReplicas = req.DesiredReplicas
	}
	if req.DeployMode != 0 {
		updated.DeployMode = req.DeployMode
	}
	oldType := api.ServingTaskType(old.TaskType)
	if err := validateServingTaskUpdateModelRequest(oldType, req); err != nil {
		return nil, err
	}
	applyServingTaskUpdateModelInfo(updated, req, old, oldType)
	if req.Demand != nil {
		updated.Resources = api.BuildServingResourceDemand(req.Demand)
	}
	if req.ServingConfig != nil {
		updated.ServingConfig = api.BuildServingConfig(req.ServingConfig)
	}

	return updated, nil
}

// buildServingTaskScaleParams builds the scale parameters for serving task.
func buildServingTaskScaleParams(req *pb.ScaleServingTaskRequest, task *api.ServingTaskPO, cancelScale bool) error {
	if task == nil || req == nil {
		return errors.NewRPCError(codes.InvalidArguments, "invalid request for scaling serving task")
	}
	if req.Demand == nil {
		return errors.NewRPCError(codes.InvalidArguments, "demand is not set")
	}

	// 检查是否真正改变了scale info
	if err := updateScaleInfo(req.Demand, task, cancelScale); err != nil {
		return err
	}

	// 4. 校验部署模式与资源配置的匹配性
	_, err := usecase.ValidateResourceDemand(api.ServingDeployMode(task.DeployMode), task.Resources)
	if err != nil {
		return errors.NewRPCErrorf(
			codes.ScaleFailedByValidation,
			"invalid resource demand for deploy mode: %d",
			task.DeployMode,
		)
	}

	return nil
}

// updateScaleInfo 检查scale info是否真正发生了改变,并更新task
func updateScaleInfo(scaleInfo *pb.ServingScaleInfo, task *api.ServingTaskPO, cancelScale bool) error {
	var current *api.ServingScaleInfo
	if cancelScale {
		current = nil
	} else {
		current = usecase.BuildCurrentScaleInfo(task)
	}

	// 更新基础副本数
	if scaleInfo.Replicas > 0 {
		task.DesiredReplicas = scaleInfo.Replicas
	}

	// 根据部署模式更新P/D角色的副本数
	switch api.ServingDeployMode(task.DeployMode) {
	case api.ServingDeployModeXpYdMulti, api.ServingDeployModeXpYdPool:
		if task.Resources == nil {
			return errors.NewRPCError(codes.InvalidArguments, "resources is not set for xPyD mode")
		}
		if task.Resources.Roleset == nil {
			return errors.NewRPCError(codes.InvalidArguments, "roleset is not set for xPyD mode")
		}
		if scaleInfo.PReplicas > 0 {
			task.Resources.Roleset.PReplicas = scaleInfo.PReplicas
		}
		if scaleInfo.DReplicas > 0 {
			task.Resources.Roleset.DReplicas = scaleInfo.DReplicas
		}
	}

	update := usecase.BuildCurrentScaleInfo(task)

	if update.Equal(current) {
		return errors.NewRPCError(codes.ScaleFailedByValidation,
			"scale parameters are unchanged, no scaling operation needed")
	}

	if err := usecase.ValidateReplicasDemand(api.ServingDeployMode(task.DeployMode), update); err != nil {
		return err
	}

	task.LastReplicas = current

	return nil
}

// buildServingTaskQueryParams builds the query parameters for serving tasks.
func buildServingTaskQueryParams(req *pb.ListServingTaskRequest) (*api.ServingTaskQueryParams, error) {
	// 拦截器已经处理， 这里仅做防御性校验
	if req == nil || req.Header == nil || req.Header.Context == nil {
		return nil, errors.NewRPCError(codes.UnknownInternalError, "invalid request")
	}

	params := &api.ServingTaskQueryParams{
		BaseQueryParams: api.BaseQueryParams{
			Paging: types.NewPagingFromRequest(req.Paging),
			Name:   req.Name,
		},
	}

	// 设置当前操作的组织结构上下文: 组织/项目ID (平台则都为空)
	if err := setTaskQueryScopeInfo(params, req.Header); err != nil {
		return nil, err
	}

	// 设置用户权限相关的过滤条件
	setUserPermissionFilters(params, req.Header)

	// 设置各种过滤条件
	setFilterConditions(params, req)

	if req.QueueId != "" {
		// proto已经校验过格式了
		params.QueueID = types.MustParseUUIDContainEmptyStr(req.QueueId)

		if params.ProjectID.IsEmpty() {
			return nil, errors.NewRPCError(codes.ListServingTaskFailedWithQueue,
				fmt.Sprintf("project ID is empty when queue ID is provided, queue ID: %s", req.QueueId))
		}
	}

	return params, nil
}

// setOrgAndProjectIDs sets organization and project IDs from header and determines scope type.
func setOrgAndProjectIDs(header *common.Header) (orgID, projID types.UUID, scopeType types.OwnerType, err error) {
	orgID, projID, err = types.ExtractOrgAndProjectIDs(header)
	if err != nil {
		return types.UUID{}, types.UUID{}, types.OwnerTypePlatform, err
	}

	scopeType = types.OwnerTypePlatform
	if !orgID.IsEmpty() {
		scopeType = types.OwnerTypeOrganization
	}
	if !projID.IsEmpty() {
		scopeType = types.OwnerTypeProject
	}

	return orgID, projID, scopeType, nil
}

// setTaskQueryScopeInfo sets the scope type and related IDs based on the request header.
func setTaskQueryScopeInfo(params *api.ServingTaskQueryParams, header *common.Header) error {
	orgID, projID, scopeType, err := setOrgAndProjectIDs(header)
	if err != nil {
		return err
	}

	params.ScopeType = scopeType
	params.OrganizationID = orgID
	params.ProjectID = projID

	return nil
}

// setUserPermissionFilters 设置用户权限相关的过滤条件
func setUserPermissionFilters(params *api.ServingTaskQueryParams, header *common.Header) {
	if !header.Context.InManagementMode {
		// 普通用户仅查询自己的任务
		if header.User != nil && header.User.Id > 0 {
			params.CreatorID = header.User.Id
		}
	}
}

// setFilterConditions 设置各种过滤条件
func setFilterConditions(params *api.ServingTaskQueryParams, req *pb.ListServingTaskRequest) {
	// 设置状态过滤
	if len(req.State) > 0 {
		params.States = convertToServingTaskStates(req.State)
	}

	// 设置健康状态过滤
	if len(req.HealthStatus) > 0 {
		params.HealthStatuses = convertToServingHealthStatuses(req.HealthStatus)
	}

	// 设置部署模式过滤
	if len(req.DeployMode) > 0 {
		params.DeployModes = convertToServingDeployModes(req.DeployMode)
	}

	// 设置优先级过滤
	if len(req.Priority) > 0 {
		params.Priorities = req.Priority // 直接赋值，因为类型已经是 []string
	}

	// 设置任务类型过滤（task_type 范围编码）
	if len(req.TaskType) > 0 {
		params.TaskTypes = convertToServingTaskTypes(req.TaskType)
	}
}

// convertToServingTaskStates 转换状态数组
func convertToServingTaskStates(states []int32) []api.ServingTaskState {
	result := make([]api.ServingTaskState, 0, len(states))
	for _, s := range states {
		result = append(result, api.ServingTaskState(s))
	}
	return result
}

// convertToServingHealthStatuses 转换健康状态数组
func convertToServingHealthStatuses(statuses []int32) []api.ServingHealthStatus {
	result := make([]api.ServingHealthStatus, 0, len(statuses))
	for _, s := range statuses {
		result = append(result, api.ServingHealthStatus(s))
	}
	return result
}

// convertToServingDeployModes 转换部署模式数组
func convertToServingDeployModes(modes []int32) []api.ServingDeployMode {
	result := make([]api.ServingDeployMode, 0, len(modes))
	for _, m := range modes {
		result = append(result, api.ServingDeployMode(m))
	}
	return result
}

// convertToServingTaskTypes 转换任务类型数组
func convertToServingTaskTypes(types []int32) []api.ServingTaskType {
	result := make([]api.ServingTaskType, 0, len(types))
	for _, t := range types {
		result = append(result, api.ServingTaskType(t))
	}
	return result
}

func getActionForPriority(action string, priority types.JobPriority) string {
	if priority == types.High {
		return action + ".Privileged"
	}
	return action
}

// BatchStopServingTask 批量停止推理任务。
// 权限：需要指定项目下的 StopTask 操作权限，并且非管理员必须是任务属主。
// 语义：
//   - 当服务处于 部署成功/部署中/扩缩容中 时执行停止
//
// 请求：使用 BatchStopServingTaskRequest，需包含任务ID列表。
// 返回：common.BatchResponse。
// 可能的错误：
//   - 401 Unauthorized：未通过认证
//   - 403 PermissionDenied：无权限
//   - 400 InvalidArguments：请求参数不合法
//   - 500 Internal：系统内部错误
func (s *Service) BatchStopServingTask(
	ctx context.Context,
	req *pb.BatchStopServingTaskRequest,
) (*common.BatchResponse, error) {
	// 1. 校验并解析请求对象
	userID, _, projectID, traceID := types.GetHeaderInfo(req.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)

	logger := trace.GetLogger(ctx)
	logger.Debugf("request to batch stop serving tasks: count=%d", len(req.Ids))

	ids := make([]types.UUID, 0, len(req.Ids))
	for _, idStr := range req.Ids {
		id := types.MustParseUUID(idStr)
		ids = append(ids, id)
	}

	// 3，如果是在header里指定了项目， 需要先鉴权，其他在业务层鉴权
	if !projectID.IsEmpty() && s.client.CheckAuth(ctx, req.Header, "StopTask", nil) != nil {
		return nil, errors.NewRPCErrorf(codes.PermissionDenied, "permission denied")
	}

	// 4. 批量查询任务
	ctx = types.WithHeader(ctx, req.Header)
	tasks, err := s.taskMgr.GetBatchServingTaskPO(ctx, ids)
	if err != nil {
		logger.Errorf("failed to batch query serving tasks: %v", err)
		switch {
		case stderrors.Is(err, api.ErrNotFound):
			return nil, errors.NewRPCErrorf(codes.ServingTaskNotFound, "all serving tasks not found: %v", err)
		case stderrors.Is(err, api.ErrPermissionDenied):
			return nil, errors.NewRPCErrorf(codes.PermissionDenied, "permission denied: %v", err)
		default:
			return nil, errors.NewRPCErrorf(codes.UnknownInternalError, "failed to query serving tasks: %v", err)
		}
	}

	// 构建任务ID映射
	taskMap := make(map[types.UUID]*api.ServingTaskPO, len(tasks))
	for _, task := range tasks {
		taskMap[task.ID] = task
	}

	// 5. 批量验证和分类
	successIDs := make([]string, 0, len(tasks))
	var failureCount int

	for _, id := range ids {
		task, exists := taskMap[id]
		if !exists {
			// 任务不存在或不在指定scope
			failureCount++
			continue
		}
		if enforceServingTaskFamilyForPath(ctx, req.Header, api.ServingTaskType(task.TaskType)) != nil {
			failureCount++
			continue
		}

		// 检查状态：未部署/部署失败/正在停止不允许停止
		taskState := api.ServingTaskState(task.State)
		if taskState == api.ServingTaskStateNotDeployed ||
			taskState == api.ServingTaskStateDeployFailed ||
			taskState == api.ServingTaskStateStopping {
			failureCount++
			continue
		}

		// 6. 循环调用单个停止接口
		if err := s.taskMgr.StopServingTask(ctx, task); err != nil {
			failureCount++
			continue
		}

		successIDs = append(successIDs, id.String())
	}

	// 7. 构造响应
	var errorResp *common.ErrorResponse
	if failureCount > 0 {
		if len(successIDs) == 0 {
			return nil, errors.NewRPCErrorf(codes.ServingTaskOperateFailed, "all serving tasks failed to stop")
		}
		errorResp = &common.ErrorResponse{
			Code:    "PARTIAL_FAILURE",
			Reason:  "Batch stop completed with failures",
			Message: "Some tasks failed to stop",
		}
	}

	logger.Infof(
		"batch stop serving tasks completed: success=%d, failure=%d",
		len(successIDs),
		failureCount,
	)

	return &common.BatchResponse{
		SucceededIds: successIDs,
		Error:        errorResp,
	}, nil
}

// BatchDeleteServingTask 批量删除推理任务。
// 权限：需要指定项目下的 DeleteTask 操作权限，并且非管理员必须是任务属主。
// 语义：
//   - 当服务处于 未部署/部署失败 时运行删除
//
// 请求：使用 BatchDeleteServingTaskRequest，IDs通过查询参数传递，格式: ?ids=id1&ids=id2&ids=id3
// 返回：common.BatchResponse。
// 可能的错误：
//   - 401 Unauthorized：未通过认证
//   - 403 PermissionDenied：无权限
//   - 400 InvalidArguments：请求参数不合法
//   - 500 Internal：系统内部错误
func (s *Service) BatchDeleteServingTask(
	ctx context.Context,
	req *pb.BatchDeleteServingTaskRequest,
) (*common.BatchResponse, error) {
	// 1. 校验并解析请求对象
	userID, _, projectID, traceID := types.GetHeaderInfo(req.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)

	logger := trace.GetLogger(ctx)
	logger.Debugf("request to batch delete serving tasks: count=%d", len(req.Ids))

	ids := make([]types.UUID, 0, len(req.Ids))
	for _, idStr := range req.Ids {
		id := types.MustParseUUID(idStr)
		ids = append(ids, id)
	}

	// 3. 对项目进行鉴权
	if !projectID.IsEmpty() && s.client.CheckAuth(ctx, req.Header, "DeleteTask", nil) != nil {
		return nil, errors.NewRPCErrorf(codes.PermissionDenied, "permission denied")
	}

	// 4. 批量查询任务
	ctx = types.WithHeader(ctx, req.Header)
	tasks, err := s.taskMgr.GetBatchServingTaskPO(ctx, ids)
	if err != nil {
		logger.Errorf("failed to batch query serving tasks: %v", err)
		if stderrors.Is(err, api.ErrNotFound) {
			return nil, errors.NewRPCErrorf(codes.ServingTaskNotFound, "all serving tasks not found: %v", err)
		}

		if stderrors.Is(err, api.ErrPermissionDenied) {
			return nil, errors.NewRPCErrorf(codes.PermissionDenied, "permission denied: %v", err)
		}

		return nil, errors.NewRPCErrorf(codes.UnknownInternalError, "failed to query serving tasks: %v", err)
	}

	// 构建任务ID映射
	taskMap := make(map[types.UUID]*api.ServingTaskPO, len(tasks))
	for _, task := range tasks {
		taskMap[task.ID] = task
	}

	// 5. 批量验证和分类
	successIDs := make([]string, 0, len(ids))
	var failureCount int

	for _, id := range ids {
		task, exists := taskMap[id]
		if !exists {
			// 任务不存在或不在指定scope
			failureCount++
			continue
		}
		if enforceServingTaskFamilyForPath(ctx, req.Header, api.ServingTaskType(task.TaskType)) != nil {
			failureCount++
			continue
		}

		// 检查状态：仅未部署/部署失败允许删除
		taskState := api.ServingTaskState(task.State)
		if taskState != api.ServingTaskStateNotDeployed &&
			taskState != api.ServingTaskStateDeployFailed {
			failureCount++
			continue
		}

		// 6. 循环调用单个删除接口
		if err := s.taskMgr.DeleteServingTask(ctx, id); err != nil {
			logger.Errorf("failed to delete serving task: %v", err)
			failureCount++
			continue
		}

		successIDs = append(successIDs, id.String())
	}

	// 7. 构造响应
	var errorResp *common.ErrorResponse
	if failureCount > 0 {
		if len(successIDs) == 0 {
			return nil, errors.NewRPCErrorf(codes.DeleteServingTaskFailed, "all serving tasks failed to delete")
		}

		errorResp = &common.ErrorResponse{
			Code:    "PARTIAL_FAILURE",
			Reason:  "Batch delete completed with failures",
			Message: "Some tasks failed to delete",
		}
	}

	logger.Infof(
		"batch delete serving tasks completed: success=%d, failure=%d",
		len(successIDs),
		failureCount,
	)

	return &common.BatchResponse{
		SucceededIds: successIDs,
		Error:        errorResp,
	}, nil
}

// publishScaleOperationEvent 发送扩缩容操作事件到MQ，用于非leader节点通知leader节点
func (s *Service) publishScaleOperationEvent(
	ctx context.Context,
	operationType pb.ScaleOperationType,
	taskID types.UUID,
	demand *pb.ServingScaleInfo,
	header *common.Header,
) error {
	if s.mqClient == nil {
		return fmt.Errorf("MQ client is not available")
	}

	event := &pb.ScaleOperationEvent{
		OperationType: operationType,
		TaskId:        taskID.String(),
		Header:        header,
		PublishedAt:   timestamppb.Now(),
	}
	if demand != nil {
		event.Demand = &pb.ServingScaleInfo{
			Replicas:  demand.Replicas,
			PReplicas: demand.PReplicas,
			DReplicas: demand.DReplicas,
		}
	}

	msg, err := proto.Marshal(event)
	if err != nil {
		return fmt.Errorf("failed to marshal scale operation event: %w", err)
	}

	logger := trace.GetLogger(ctx)
	logger.Infow("publishing scale operation event to MQ",
		"operation_type", operationType.String(),
		"task_id", taskID,
	)

	headers := make(map[string]interface{})
	headers[commonmq.HeaderKeyMessageType] = commonmq.MessageTypeServingOperation
	err = s.mqClient.Publish(
		commonmq.DefaultTopicExchangeName,
		commonmq.RoutingKeyServingManagerScaleOperation,
		msg,
		headers,
	)
	if err != nil {
		logger.Errorw("failed to publish scale operation event to MQ",
			"error", err,
			"operation_type", operationType.String(),
			"task_id", taskID,
		)
		return fmt.Errorf("failed to publish scale operation event: %w", err)
	}

	logger.Infow("successfully published scale operation event to MQ",
		"operation_type", operationType.String(),
		"task_id", taskID,
	)
	return nil
}
