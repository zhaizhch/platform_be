package service

import (
	"context"
	stderrors "errors"
	"math"
	"strconv"
	"strings"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/usecase"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/serving"
)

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
	if err := types.ValidateHeader(req.Header, true, true, false, true); err != nil {
		// 一般拦截器会正确设置，这里不需要记日志
		return nil, err
	}

	userID, orgID, _, traceID := types.GetHeaderInfo(req.Header)
	// FIXME: 临时处理，临时使用随机的orgID
	if orgID.IsEmpty() {
		req.Header.Context.OrganizationId = types.NewUUID().String()
	}

	task := buildServingTaskCreateParams(req)

	if task == nil || task.Resources == nil || task.Resources.QueueID.IsEmpty() {
		return nil, errors.NewRPCErrorf(
			codes.CreateFailedByValidation,
			"failed to build task ojbect or queue ID is empty",
		)
	}

	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)
	// 2，对project/queue进行通用鉴权
	err := s.client.CheckAuth(ctx, req.Header, "CreateTask", &task.Resources.QueueID)
	if err != nil {
		logger.Error(err)

		return nil, err
	}

	// 通过context传递header信息，避免创建临时对象
	ctx = types.WithHeader(ctx, req.Header)
	_id, err := s.taskMgr.CreateServingTask(ctx, task)
	if err != nil {
		logger.Error(err)
		_errorcode := codes.CreateServingTaskFailed

		switch {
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
	if err := types.ValidateHeader(req.Header, true, false, false, false); err != nil {
		return nil, err
	}

	userID, _, _, traceID := types.GetHeaderInfo(req.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)

	logger := trace.GetLogger(ctx)
	// 1, 解析请求对象
	params, err := buildServingTaskQueryParams(req)
	if err != nil {
		return nil, err
	}
	logger.Debugf("request to list serving task: %+v", params)

	// 2，TODO: 鉴权 (还没想好列表怎么鉴权)

	// 3，调用业务逻辑层
	_list, total, err := s.taskMgr.ListServingTask(ctx, req.Header, params)
	if err != nil {
		logger.Error(err)
		_errorcode := codes.ListServingTaskFailed

		switch { //nolint // there might be other error later
		case stderrors.Is(err, api.ErrPermissionDenied):
			_errorcode = codes.PermissionDenied
		}

		return nil, errors.NewRPCErrorf(_errorcode, "failed to list serving task: %v", err)
	}
	results := make([]*pb.ServingTaskInfo, 0, len(_list))

	// bounds-checked int64 -> int32 conversion for paging total
	var total32 int32
	if total > math.MaxInt32 {
		total32 = math.MaxInt32
	} else if total < 0 {
		total32 = 0
	} else {
		// #nosec G115: safe after explicit bounds check above
		total32 = int32(total)
	}
	for _, st := range _list {
		results = append(results, st.ToDTO())
	}

	return &pb.ListServingTaskResponse{
		List: results,
		Paging: &common.PagingInfo{
			Total:    total32,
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
	_task, err := s.taskMgr.GetServingTask(ctx, req.Header, _id)
	if err != nil {
		logger.Error(err)
		_errorcode := codes.GetServingTaskFailed
		switch {
		case stderrors.Is(err, api.ErrNotFound):
			_errorcode = codes.ServingTaskNotFound
		case stderrors.Is(err, api.ErrPermissionDenied):
			_errorcode = codes.PermissionDenied
		}

		return nil, errors.NewRPCErrorf(_errorcode, "failed to get serving task: %v", err)
	}
	// 4，转换DTO并返回
	return _task.ToDTO(), nil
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
	_task, err := s.taskMgr.GetServingTask(ctx, req.Header, _id)
	if err != nil {
		// map service domain errors from usecase to RPC errors
		_errorcode := codes.DeleteServingTaskFailed

		switch {
		case stderrors.Is(err, api.ErrNotFound):
			// 因为无法鉴权，所以还是返回404，不能算删除幂等
			_errorcode = codes.ServingTaskNotFound
		case stderrors.Is(err, api.ErrPermissionDenied):
			_errorcode = codes.PermissionDenied
		}

		return nil, errors.NewRPCErrorf(_errorcode, "failed to delete serving task: %v", err)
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

// DeleteScopedServingTask 处理清理某个范围内推理任务的请求。
func (s *Service) DeleteScopedServingTask(
	context.Context,
	*pb.ScopedInferenceResourceOpRequest,
) (*common.SuccessResponse, error) {
	return nil, errors.NewRPCError(codes.Unimplemented, "method DeleteScopedServingTask not implemented")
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

	userID, _, _, traceID := types.GetHeaderInfo(req.Header)
	// 设置trace id到上下文中
	ctx = trace.SetTraceInfo(ctx, traceID, userID)

	logger := trace.GetLogger(ctx)
	logger.Debugf("request to update serving task: %v", req.GetId())

	// 2，预先获取一次指定对象，进行实际编辑处理前的校验, 尽可能减少启动数据库事务的可能性
	//    - 检查属主 （它不可变化，无需考虑一致性）
	//    - 检查状态 （预查，因为是变化属性，后面还要应用行级锁）
	_id := types.MustParseUUID(req.Id) // 拦截器已经PGV，这里不会有错误
	_taskPO, err := s.taskMgr.GetServingTaskPO(ctx, req.Header, _id)
	if err != nil {
		logger.Error(err)
		_errorcode := codes.UpdateServingTaskFailed
		switch {
		case stderrors.Is(err, api.ErrNotFound):
			_errorcode = codes.ServingTaskNotFound
		case stderrors.Is(err, api.ErrPermissionDenied):
			_errorcode = codes.PermissionDenied
		}
		return nil, errors.NewRPCErrorf(_errorcode, "failed to update serving task: %v", err)
	}

	update := buildServingTaskUpdateParams(req, _taskPO)
	if update == nil || update.Resources == nil || update.Resources.QueueID.IsEmpty() {
		return nil, errors.NewRPCError(
			codes.UpdateFailedByValidation,
			"failed to build task ojbect or queue ID is empty",
		)
	}
	// 3，对project/queue进行通用操作鉴权
	var queueID *types.UUID
	if update.Resources != nil {
		queueID = &update.Resources.QueueID
	}

	err = s.client.CheckAuth(ctx, req.Header, "ModifyTask", queueID)
	if err != nil {
		logger.Error(err)

		return nil, err
	}
	// 仅当任务处于未部署或部署失败时允许编辑
	if _taskPO.State != int32(api.ServingTaskStateNotDeployed) &&
		_taskPO.State != int32(api.ServingTaskStateDeployFailed) {
		// 非可编辑状态：返回前置条件失败
		return nil, errors.NewRPCError(codes.UpdateFailedByConflict, "serving task is not updatable in current state")
	}

	logger.Infof("starting to update serving task: %v", _id)
	logger.Debugf("request to update serving task: %+v", update)
	// 4，调用业务逻辑层（内部要事务和行级锁）编辑指定的在线推理任务
	if err := s.taskMgr.UpdateServingTask(ctx, _id, update); err != nil {
		logger.Error(err)
		return nil, handleUpdateError(err)
	}

	return &common.SuccessResponse{Id: _id.String()}, nil
}

// ScaleServingTask 处理单个推理任务扩缩容的请求。
func (s *Service) ScaleServingTask(context.Context, *pb.ScaleServingTaskRequest) (*common.SuccessResponse, error) {
	return nil, errors.NewRPCError(codes.Unimplemented, "method ScaleServingTask not implemented")
}

// CancelScaleServingTask 处理单个推理任务取消扩缩容的请求。
func (s *Service) CancelScaleServingTask(
	context.Context,
	*pb.InferenceResourceOpRequest,
) (*common.SuccessResponse, error) {
	return nil, errors.NewRPCError(codes.Unimplemented, "method CancelScaleServingTask not implemented")
}

// StartServingTask 处理单个推理任务的启动请求。
func (s *Service) StartServingTask(context.Context, *pb.InferenceResourceOpRequest) (*common.SuccessResponse, error) {
	return nil, errors.NewRPCError(codes.Unimplemented, "method StartServingTask not implemented")
}

// StopServingTask 处理单个推理任务的停止请求。
func (s *Service) StopServingTask(context.Context, *pb.InferenceResourceOpRequest) (*common.SuccessResponse, error) {
	return nil, errors.NewRPCError(codes.Unimplemented, "method StopServingTask not implemented")
}

// ReportScopedServingTaskByState 处理推理任务按状态统计的请求。
func (s *Service) ReportScopedServingTaskByState(
	context.Context,
	*pb.ScopedInferenceResourceOpRequest,
) (*pb.ScopedResourceReportResponse, error) {
	return nil, errors.NewRPCError(codes.Unimplemented, "method ReportScopedServingTaskByState not implemented")
}

// buildTargetHeader 根据发布范围构建目标权限检查的上下文
func buildTargetHeader(req *pb.PublishServingTaskRequest, task *usecase.ServingTask) (*common.Header, error) {
	// 根据ScopeType构建权限检查的上下文
	targetHeader := &common.Header{
		User: req.Header.User,
		Context: &common.Context{
			InManagementMode: req.Header.Context.InManagementMode,
		},
	}

	// 根据发布范围设置目标上下文
	switch req.ScopeType {
	case 1: // global
		// 全局范围发布，需要平台级权限
		targetHeader.Context.OrganizationId = ""
		targetHeader.Context.ProjectId = ""
	case 2: // org
		// 组织范围发布
		targetHeader.Context.OrganizationId = req.ScopeId
		targetHeader.Context.ProjectId = ""
	case 3: // project
		// 项目范围发布，需要获取项目的组织ID
		// 这里简化处理，假设ScopeId就是项目ID，组织ID从原任务获取
		targetHeader.Context.OrganizationId = task.OrganizationID.String()
		targetHeader.Context.ProjectId = req.ScopeId
	default:
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "invalid scope type: %d", req.ScopeType)
	}

	return targetHeader, nil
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

	// 3. 源项目权限检查 (TODO - 性能提升，需要源和目的一起校验的接口)
	err := s.client.CheckAuth(ctx, req.Header, "PublishTask", nil)
	if err != nil {
		logger.Error(err)

		return nil, err
	}

	// 4. 获取任务详情并检查状态和属主权限
	task, err := s.taskMgr.GetServingTask(ctx, req.Header, taskID)
	if err != nil {
		logger.Error(err)

		_errorcode := codes.GetServingTaskFailed

		switch {
		case stderrors.Is(err, api.ErrNotFound):
			_errorcode = codes.ServingTaskNotFound
		case stderrors.Is(err, api.ErrPermissionDenied):
			_errorcode = codes.PermissionDenied
		}

		return nil, errors.NewRPCErrorf(_errorcode, "failed to get serving task: %v", err)
	}

	// 5. 检查任务状态是否为"已部署"
	if task.State != int32(api.ServingTaskStateDeployed) {
		return nil, errors.NewRPCErrorf(
			codes.PublishFailedByConflict,
			"serving task must be in deployed state to publish, current state: %s",
			api.ServingTaskState(task.State).String(),
		)
	}

	// 6. 检查是否有运行时实例信息
	if task.RuntimeInstance == nil {
		return nil, errors.NewRPCErrorf(
			codes.PublishFailedByConflict,
			"serving task must have runtime instance information to publish",
		)
	}

	// 7. 目标范围的CreateService权限检查
	targetHeader, err := buildTargetHeader(req, task)
	if err != nil {
		return nil, err
	}

	err = s.client.CheckAuth(ctx, targetHeader, "CreateService", nil)
	if err != nil {
		logger.Error(err)
		return nil, errors.NewRPCErrorf(
			codes.PermissionDenied,
			"no permission to create service in target scope: %v",
			err,
		)
	}

	// 8. 构建发布参数
	publishParams := map[string]interface{}{
		"name":        req.Name,
		"description": req.Description,
		"scope_type":  req.ScopeType,
		"scope_id":    req.ScopeId,
	}

	// 9. 调用业务层发布服务
	logger.Infof("starting to publish serving task: %v to scope %d:%s", taskID, req.ScopeType, req.ScopeId)

	if err := s.taskMgr.PublishServingTask(ctx, taskID, publishParams); err != nil {
		logger.Error(err)
		return nil, handlePublishError(err)
	}

	logger.Infof("successfully published serving task: %v", taskID)

	return &common.SuccessResponse{Id: taskID.String()}, nil
}

// buildServingTaskQueryParams builds the query parameters for serving tasks.
func buildServingTaskQueryParams(req *pb.ListServingTaskRequest) (*api.ServingTaskQueryParams, error) {
	params := &api.ServingTaskQueryParams{
		BaseQueryParams: api.BaseQueryParams{
			Paging:    types.NewPagingFromRequest(req.Paging),
			Name:      req.Name,
			CreatorID: req.UserId,
		},
		MachineModel: req.MachineModel,
		DeployMode:   req.DeployMode,
	}

	if req.Header != nil && req.Header.Context != nil {
		params.OrganizationID = types.MustParseUUIDContainEmptyStr(req.Header.Context.OrganizationId)
		params.ProjectID = types.MustParseUUIDContainEmptyStr(req.Header.Context.ProjectId)
		if !req.Header.Context.InManagementMode {
			if params.CreatorID == 0 {
				params.CreatorID = req.Header.User.Id
			} else if params.CreatorID != req.Header.User.Id {
				return nil, errors.NewRPCErrorf(codes.PermissionDenied, "not allow to view task owned by others")
			}
		}
	}

	if req.State != "" {
		states := strings.Split(req.State, ",")
		params.States = make([]int32, 0, len(states))
		for _, s := range states {
			// 使用strconv.ParseInt并指定位数来避免整数溢出
			if state64, err := strconv.ParseInt(s, 10, 32); err == nil {
				params.States = append(params.States, int32(state64))
			}
		}
	}

	return params, nil
}

// buildServingTaskCreateParams builds the parameters to create serving task.
func buildServingTaskCreateParams(req *pb.CreateServingTaskRequest) *api.ServingTaskPO {
	task := &api.ServingTaskPO{
		ServingTaskInfo: api.ServingTaskInfo{
			BaseModel: types.BaseModel{
				ID: types.NewUUID(),
			},
			ProjectID:       types.MustParseUUID(req.Header.Context.ProjectId),
			OrganizationID:  types.MustParseUUID(req.Header.Context.OrganizationId),
			Name:            req.Name,
			Version:         "v1.0",
			DeployMode:      req.DeployMode,
			DesiredReplicas: req.DesiredReplicas,
			State:           int32(api.ServingTaskStateNotDeployed),
			ModelInfo: &api.ModelInfo{
				ID:       types.MustParseUUID(req.ModelId),
				Revision: types.MustParseUUID(req.ModelRev),
			},
			CreatorID: req.Header.User.Id,
		},
		Description:   req.Description,
		ServingConfig: api.BuildServingConfig(req.ServingConfig),
		Resources:     api.BuildServingResourceDemand(req.Demand),
		Epoch:         1,
	}
	return task
}

// buildServingTaskUpdateParams builds the parameters to create serving task.
func buildServingTaskUpdateParams(req *pb.UpdateServingTaskRequest, old *api.ServingTaskPO) *api.ServingTaskPO {
	if req == nil || old == nil {
		return nil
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
	if req.ModelId != "" && req.ModelId != old.ModelInfo.ID.String() {
		// model revision must change when model id changes
		updated.ModelInfo = &api.ModelInfo{
			ID:       types.MustParseUUID(req.ModelId),
			Revision: types.MustParseUUID(req.ModelRev),
		}
	} else if req.ModelRev != "" && req.ModelRev != old.ModelInfo.Revision.String() {
		// only change model revision
		updated.ModelInfo = &api.ModelInfo{
			ID:       old.ModelInfo.ID,
			Revision: types.MustParseUUID(req.ModelRev),
		}
	}
	if req.Demand != nil {
		updated.Resources = api.BuildServingResourceDemand(req.Demand)
	}
	if req.ServingConfig != nil {
		updated.ServingConfig = api.BuildServingConfig(req.ServingConfig)
	}

	// 编辑需要自动更新下列属性
	updated.UpdatedAt = time.Time{}
	updated.State = int32(api.ServingTaskStateNotDeployed)

	return updated
}
