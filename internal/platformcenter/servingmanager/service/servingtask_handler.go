package service

import (
	"context"
	stderrors "errors"
	"strconv"
	"strings"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/infra/client/iamclient"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/serving"
)

// CreateServingTask 处理创建推理任务的请求。
func (s *Service) CreateServingTask(ctx context.Context, req *pb.CreateServingTaskRequest) (*common.SuccessResponse, error) {
	// 1, 校验并解析请求对象，获得项目ID
	if err := types.ValidateHeader(req.Header, true, true, false, true); err != nil {
		//一般拦截器会正确设置，这里不需要记日志
		return nil, err
	}
	userID, _, _, traceID := types.GetHeaderInfo(req.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)

	logger := trace.GetLogger(ctx)
	logger.Debugf("request to create serving task: %s", req.GetName())
	// 这里还是假的实现， 为了临时验证Trace信息被context传入了业务层
	// 如果请求的 name 字段为 "localfvt-serving-task"，则生成一个 UUID 并返回，
	if req.GetName() == "localfvt-serving-task" {
		id, err := s.taskMgr.CreateServingTask(ctx, nil)
		if err != nil {
			return nil, err
		}
		return &common.SuccessResponse{Id: id.String()}, nil
	}
	return nil, errors.NewRPCError(codes.Unimplemented, "method CreateServingTask not implemented")
}

// ListServingTask 处理查询推理任务的请求。
// 权限：需要指定项目下的 ViewTask 权限, 非管理员需要自动增加属主过滤。
//
// 请求：使用 ListServingTaskRequest，需包含过滤条件和分页信息。
// 返回：ListServingTaskResponse。
// 可能的错误：
//   - 401 Unauthorized：未通过认证 （一般是上层拦截器负责，但调用IAM接口也可能返回该错误）
//   - 403 PermissionDenied：无权限
//   - 400 InvalidArguments：请求参数不合法
//   - 500 Internal：系统内部错误
func (s *Service) ListServingTask(ctx context.Context, req *pb.ListServingTaskRequest) (*pb.ListServingTaskResponse, error) {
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
		switch {
		case stderrors.Is(err, api.ErrPermissionDenied):
			_errorcode = codes.PermissionDenied
		}
		return nil, errors.NewRPCErrorf(_errorcode, "failed to list serving task due to: %v", err)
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
// 权限：需要指定项目下的 ViewTask 权限，并且非管理员必须是任务属主。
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
	userID, _, projectID, traceID := types.GetHeaderInfo(req.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)

	logger := trace.GetLogger(ctx)
	logger.Debugf("request to get serving task: %v", req.GetId())
	logger.Debugf("raw proto: %+v", req)
	// 2，对project进行通用鉴权
	err := iamclient.CheckAuth(ctx, req.Header, "ViewTask", &projectID)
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
		return nil, errors.NewRPCErrorf(_errorcode, "failed to get serving task due to: %v", err)
	}
	// 4，转换DTO并返回
	return _task.ToDTO(), nil
}

// DeleteServingTask 删除单个推理任务。
// 权限：需要指定项目下的 DeleteTask 权限，并且非管理员必须是任务属主。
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
func (s *Service) DeleteServingTask(ctx context.Context, req *pb.InferenceResourceOpRequest) (*common.SuccessResponse, error) {
	// 1, 校验并解析请求对象，获得项目ID
	if err := types.ValidateHeader(req.Header, true, true, false, true); err != nil {
		//一般拦截器会正确设置，这里不需要记日志
		return nil, err
	}
	userID, _, projectID, traceID := types.GetHeaderInfo(req.Header)
	// 设置trace id到上下文中
	ctx = trace.SetTraceInfo(ctx, traceID, userID)

	logger := trace.GetLogger(ctx)
	logger.Debugf("request to delete serving task: %v", req.GetId())
	// 2，对project进行通用鉴权(TODO: IAM接口暂时还没定下来)
	// iamclient.CheckAuth内部调用IAM的gRPC/API来进行鉴权
	err := iamclient.CheckAuth(ctx, req.Header, "DeleteTask", &projectID)
	if err != nil {
		logger.Error(err)
		return nil, err
	}

	_id := types.MustParseUUID(req.Id) //拦截器已经PGV，这里不会有错误
	logger.Infof("starting to delete serving task: %v", _id)
	// 3，预先获取一次指定对象，进行实际删除处理前的校验, 尽可能减少启动数据库事务的可能行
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
		return nil, errors.NewRPCErrorf(_errorcode, "failed to delete serving task due to: %v", err)
	}
	if _task != nil {
		// 仅当任务处于未部署或部署失败时允许删除
		if _task.State != int32(api.ServingTaskStateNotDeployed) && _task.State != int32(api.ServingTaskStateDeployFailed) {
			// 非可删除状态：返回前置条件失败
			return nil, errors.NewRPCError(codes.ServingDeletionConflict, "serving task is not deletable in current state")
		}
	}
	// 4，调用业务逻辑层（内部要事务和行级锁）删除指定的在线推理任务
	if err := s.taskMgr.DeleteServingTask(ctx, _id); err != nil {
		_errorcode := codes.DeleteServingTaskFailed
		switch {
		case stderrors.Is(err, api.ErrConflict):
			// 因为无法鉴权，所以还是返回404，不能算删除幂等
			_errorcode = codes.ServingDeletionConflict
		}
		return nil, errors.NewRPCErrorf(_errorcode, "failed to delete serving task due to: %v", err)
	}
	return &common.SuccessResponse{}, nil
}

// DeleteScopedServingTask 处理清理某个范围内推理任务的请求。
func (s *Service) DeleteScopedServingTask(context.Context, *pb.ScopedInferenceResourceOpRequest) (*common.SuccessResponse, error) {
	return nil, errors.NewRPCError(codes.Unimplemented, "method DeleteScopedServingTask not implemented")
}

// UpdateServingTask 处理单个推理任务的编辑请求。
func (s *Service) UpdateServingTask(context.Context, *pb.UpdateServingTaskRequest) (*common.SuccessResponse, error) {
	return nil, errors.NewRPCError(codes.Unimplemented, "method UpdateServingTask not implemented")
}

// ScaleServingTask 处理单个推理任务扩缩容的请求。
func (s *Service) ScaleServingTask(context.Context, *pb.ScaleServingTaskRequest) (*common.SuccessResponse, error) {
	return nil, errors.NewRPCError(codes.Unimplemented, "method ScaleServingTask not implemented")
}

// ScaleServingTask 处理单个推理任务取消扩缩容的请求。
func (s *Service) CancelScaleServingTask(context.Context, *pb.InferenceResourceOpRequest) (*common.SuccessResponse, error) {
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
func (s *Service) ReportScopedServingTaskByState(context.Context, *pb.ScopedInferenceResourceOpRequest) (*pb.ScopedResourceReportResponse, error) {
	return nil, errors.NewRPCError(codes.Unimplemented, "method ReportScopedServingTaskByState not implemented")
}

// PublishServingTask 处理推理任务的服务发布请求。
func (s *Service) PublishServingTask(context.Context, *pb.PublishServingTaskRequest) (*common.SuccessResponse, error) {
	return nil, errors.NewRPCError(codes.Unimplemented, "method PublishServingTask not implemented")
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
			if state, err := strconv.Atoi(s); err == nil {
				params.States = append(params.States, int32(state))
			}
		}
	}

	return params, nil
}
