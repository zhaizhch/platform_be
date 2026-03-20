package service

import (
	"context"
	stderrors "errors"
	"strconv"
	"strings"

	commonapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/dataplane"
	"gitlab.bjuci.io/platform-be/internal/common/db"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/internalapi"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/infra/client"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/usecase"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbcenter "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/modelrepo"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/serving"
)

// ListInferenceService 处理查询发布的推理服务的请求。
// 权限：需要指定组织单元下的 ViewService 操作权限。
//
// 请求：使用 ListInferenceServiceRequest，需包含过滤条件和分页信息。
// 返回：ListInferenceServiceResponse。
// 可能的错误：
//   - 400 InvalidArguments：请求参数不合法
//   - 401 Unauthorized：未通过认证 （一般是上层拦截器负责，但调用IAM接口也可能返回该错误）
//   - 403 PermissionDenied：无权限
//   - 500 Internal：系统内部错误
func (s *Service) ListInferenceService(
	ctx context.Context,
	req *pb.ListInferenceServiceRequest,
) (*pb.ListInferenceServiceResponse, error) {
	userID, _, _, traceID := types.GetHeaderInfo(req.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)

	// 1, 解析请求对象
	params, err := buildInferenceServiceQueryParams(req)
	if err != nil {
		logger.Errorf("failed to build inference service query params: %v", err)
		return nil, err
	}
	logger.Debugf("inference service query params:\n%s", params.DebugString())

	// 2，需要先鉴权 (没提供项目/组织ID时， 由业务层过滤)
	err = s.client.CheckAuth(ctx, req.Header, "ViewService", nil)
	if err != nil {
		logger.Error(err)
		return nil, errors.NewRPCErrorf(codes.PermissionDenied, "permission denied")
	}

	// 3，调用业务层进行查询
	ctx = types.WithHeader(ctx, req.Header)
	_list, total, err := s.svcMgr.ListInferService(ctx, params)
	if err != nil {
		logger.Error(err)
		_errorcode := codes.ListServingTaskFailed

		switch { //nolint // there might be other error later
		case stderrors.Is(err, api.ErrPermissionDenied):
			_errorcode = codes.PermissionDenied
		}

		return nil, errors.NewRPCErrorf(_errorcode, "failed to list inference service: %v", err)
	}

	results := make([]*pb.InferenceService, 0, len(_list))
	for _, st := range _list {
		results = append(results, st.ToDTO())
	}

	return &pb.ListInferenceServiceResponse{
		List: results,
		Paging: &common.PagingInfo{
			Total:    total,
			PageSize: params.Paging.PageSize,
			Page:     params.Paging.Page,
		},
	}, nil
}

// ListInferenceServiceByOpenai 处理查询发布的在线推理服务的请求。
// 权限：需要指定组织单元下的 ViewService 操作权限。
//
// 请求：使用 ListInferenceServiceByOpenaiRequest，需包含过滤条件。
// 返回：ListInferenceServiceByOpenaiResponse。
// 可能的错误：
//   - 400 InvalidArguments：请求参数不合法
//   - 401 Unauthorized：未通过认证 （一般是上层拦截器负责，但调用IAM接口也可能返回该错误）
//   - 403 PermissionDenied：无权限
//   - 500 Internal：系统内部错误
func (s *Service) ListInferenceServiceByOpenai(
	ctx context.Context,
	req *pb.ListInferenceServiceByOpenaiRequest,
) (*pb.ListInferenceServiceByOpenaiResponse, error) {
	userID, _, _, traceID := types.GetHeaderInfo(req.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)

	// 1, 解析请求对象
	params, err := buildInferenceServiceByOpenaiQueryParams(req)
	if err != nil {
		logger.Errorf("failed to build inference service query params: %v", err)
		return nil, err
	}

	// 3，调用业务层进行查询
	_list, err := s.svcMgr.ListInferService2(ctx, req.Header, params)
	if err != nil {
		logger.Error(err)
		var code codes.ErrorCode

		switch {
		case stderrors.Is(err, api.ErrPermissionDenied):
			code = codes.PermissionDenied
		default:
			code = codes.ListServingTaskFailed
		}

		return nil, errors.NewRPCErrorf(code, "failed to list inference service: %v", err)
	}

	// 4，数据结构转换
	results, err := convertInferServices2InUseModels(ctx, s.client, _list, req.DetailsMode)
	if err != nil {
		logger.Errorf("failed to convertInferServices2InUserModels: %v", err)
		return nil, err
	}

	return &pb.ListInferenceServiceByOpenaiResponse{
		Object: "list",
		Data:   results,
	}, nil
}

// AuthorizeInferenceService 验证用户是否可以使用模型推理服务。
// 请求：AuthorizeInferenceServiceRequest。
// 返回：AuthorizeInferenceServiceResponse。
// 可能的错误：
//   - 400 InvalidArguments：请求参数不合法
//   - 401 Unauthorized：未通过认证 （一般是上层拦截器负责，但调用IAM接口也可能返回该错误）
//   - 403 PermissionDenied：无权限
//   - 500 Internal：系统内部错误
func (s *Service) AuthorizeInferenceService(
	ctx context.Context,
	req *pb.AuthorizeInferenceServiceRequest,
) (*pb.AuthorizeInferenceServiceResponse, error) {
	if req.Header.Context.InManagementMode {
		return nil, errors.NewRPCError(codes.InvalidArguments,
			"InferenceServicePermissionVerify is not supported in management mode")
	}

	userID, _, _, traceID := types.GetHeaderInfo(req.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)

	// 1，如果是在header里指定了项目， 需要先鉴权，其他在业务层鉴权
	if s.client.CheckAuth(ctx, req.Header, "ViewService", nil) != nil {
		return nil, errors.NewRPCErrorf(codes.PermissionDenied, "permission denied")
	}

	// 2, 解析请求对象
	params, err := buildAuthorizeInferenceServiceRequestQueryParams(req)
	if err != nil {
		logger.Errorf("failed to buildAuthorizeInferenceServiceRequestQueryParams: %v", err)
		return nil, err
	}
	logger.Debugf("inference service permission verify query params:\n%s", params.DebugString())

	// 3，查发布列表
	success, deployMode, err := s.svcMgr.AuthorizeInferenceService(ctx, req.Header, params)
	if err != nil {
		logger.Error(err)
		code := codes.ListServingTaskFailed
		if stderrors.Is(err, api.ErrPermissionDenied) {
			code = codes.PermissionDenied
		}
		return nil, errors.NewRPCErrorf(code, "failed to AuthorizeInferenceService: %v", err)
	}

	if !success {
		return &pb.AuthorizeInferenceServiceResponse{Success: false}, nil
	}

	// routing-strategy
	defaultHeaders := make([]*pb.HeaderValue, 0, 2)
	apiDeployMode := api.ServingDeployMode(deployMode)
	if apiDeployMode == api.ServingDeployModeXpYdMulti || apiDeployMode == api.ServingDeployModeXpYdPool {
		defaultHeaders = append(defaultHeaders, &pb.HeaderValue{
			Key:   api.HeaderRoutingStrategy,
			Value: api.RoutingStrategyPD,
		})
	}
	defaultHeaders = append(defaultHeaders, &pb.HeaderValue{
		Key: "user", Value: strconv.Itoa(int(userID)),
	})

	return &pb.AuthorizeInferenceServiceResponse{Success: true, DefaultHeaders: defaultHeaders}, nil
}

// AuthorizeAppService 验证用户是否可以访问 APP 数据面。
// inferproxy 通过 gRPC 调用此方法（无 HTTP binding）；仅当路由头为 platform 时调用。
// 根据 APP 的 auth_mode 决定:
//   - "platform": 平台统一鉴权，返回身份 headers
//   - "passthrough" 或空: 直接放行（与 validateAndCompleteApp 默认一致）
func (s *Service) AuthorizeAppService(
	ctx context.Context,
	req *pb.AuthorizeAppServiceRequest,
) (*pb.AuthorizeAppServiceResponse, error) {
	userID, _, _, traceID := types.GetHeaderInfo(req.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)

	// 1. Fetch task first to determine auth_mode before any auth check.
	taskID, err := types.ParseUUID(req.TaskId)
	if err != nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "invalid task_id: %v", err)
	}

	task, err := s.taskMgr.GetServingTaskPO(ctx, taskID)
	if err != nil {
		logger.Errorf("AuthorizeAppService: failed to get task %s: %v", req.TaskId, err)
		return nil, errors.NewRPCErrorf(codes.ListServingTaskFailed, "task not found: %v", err)
	}

	if !api.ServingTaskType(task.TaskType).IsApp() {
		return nil, errors.NewRPCErrorf(
			codes.FailedPrecondition,
			"task %s is not an APP serving task",
			req.TaskId,
		)
	}

	// 2. Determine auth_mode (empty defaults to passthrough, same as validateAndCompleteApp)
	authMode := dataplane.AppAuthModePassthrough
	if task.ServingConfig != nil && task.ServingConfig.CustomBackend != nil {
		if m := strings.TrimSpace(task.ServingConfig.CustomBackend.AuthMode); m != "" {
			authMode = m
		}
	}

	// 3. passthrough: skip all platform auth; the APP handles authentication itself.
	if strings.EqualFold(authMode, dataplane.AppAuthModePassthrough) {
		return &pb.AuthorizeAppServiceResponse{
			Success:  true,
			AuthMode: dataplane.AppAuthModePassthrough,
		}, nil
	}

	// 4. platform: GetServingTaskPO 已校验 ServingTask 可见范围（项目上下文 + 属主/管理态），此处不再做 ViewService 等市场类 IAM 校验。

	userIDStr := strconv.Itoa(int(userID))
	identityHeaders := []*pb.HeaderValue{
		{Key: "x-platform-user-id", Value: userIDStr},
	}

	return &pb.AuthorizeAppServiceResponse{
		Success:         true,
		AuthMode:        dataplane.AppAuthModePlatform,
		UserId:          userIDStr,
		IdentityHeaders: identityHeaders,
	}, nil
}

// GetInferenceService 处理发布的推理服务的详情查询请求（包括共享）。
// 权限：需要指定组织单元下的 ViewService 操作权限。
//
// 请求：使用 InferenceResourceOpRequest，需包含服务 id 与 对应的组织单元的ID (平台/组织/项目)。
// 返回：InferenceServiceDetail。
// 可能的错误：
//   - 401 Unauthorized：未通过认证 （一般是上层拦截器负责，但调用IAM接口也可能返回该错误）
//   - 403 PermissionDenied：无权限
//   - 404 NotFound：服务不存在
//   - 500 Internal：系统内部错误
func (s *Service) GetInferenceService(
	ctx context.Context,
	req *pb.InferenceResourceOpRequest,
) (*pb.InferenceServiceDetail, error) {
	// 1, 校验并解析请求对象，这里组织/项目ID都可能为空
	userID, _, _, traceID := types.GetHeaderInfo(req.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)

	logger := trace.GetLogger(ctx)
	logger.Debugf("request to get inference service: %v", req.GetId())
	// 2，对操作进行通用鉴权
	err := s.client.CheckAuth(ctx, req.Header, "ViewService", nil)
	if err != nil {
		logger.Error(err)
		return nil, err
	}

	_id := types.MustParseUUID(req.Id)
	logger.Infof("starting to get inference service: %v", _id)
	// 3，获取指定对象，并检查属主
	ctx = types.WithHeader(ctx, req.Header)
	_svc, err := s.svcMgr.GetInferService(ctx, _id)
	if err != nil {
		logger.Error(err)

		_errorcode := codes.GetInferServiceFailed

		switch {
		case stderrors.Is(err, api.ErrNotFound):
			_errorcode = codes.InferServiceNotFound
		case stderrors.Is(err, api.ErrPermissionDenied):
			_errorcode = codes.PermissionDenied
		}

		return nil, errors.NewRPCErrorf(_errorcode, "failed to get inference service: %v", err)
	}
	// 4，转换DTO并返回
	return _svc.ToDTO(), nil
}

// UpdateInferenceService 处理发布的推理服务的属性更新请求。
// 权限：需要指定组织单元下的 ModifyService 操作权限。
//
// 请求：使用 UpdateInferenceServiceRequest，需包含服务 id 与 对应的组织单元的ID (平台/组织/项目)。
// 返回：SuccessResponse。
// 可能的错误：
//   - 401 Unauthorized：未通过认证 （一般是上层拦截器负责，但调用IAM接口也可能返回该错误）
//   - 403 PermissionDenied：无权限
//   - 404 NotFound：服务不存在
//   - 422 UnprocessableEntity：非共享不允许编辑
//   - 500 Internal：系统内部错误
func (s *Service) UpdateInferenceService(
	ctx context.Context,
	req *pb.UpdateInferenceServiceRequest,
) (*common.SuccessResponse, error) {
	// 1, 校验并解析请求对象，这里组织/项目ID都可能为空
	userID, _, _, traceID := types.GetHeaderInfo(req.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)

	logger := trace.GetLogger(ctx)
	logger.Debugf("request to update inference service: %v", req.GetId())
	// 2，对操作进行通用鉴权 (普通用户这一步就被拦截)
	err := s.client.CheckAuth(ctx, req.Header, "ModifyService", nil)
	if err != nil {
		logger.Error(err)
		return nil, err
	}

	_id := types.MustParseUUID(req.Id) // 拦截器已经PGV，这里不会有错误
	logger.Infof("starting to update inference service: %v", _id)
	// 3，将 header 设置到 context 中，供 usecase 层使用
	ctx = types.WithHeader(ctx, req.Header)
	// 4，只能编辑名称和描述，直接调用业务逻辑层编辑指定的推理服务
	updateParams := &api.InferServiceUpdateParams{
		Name:        req.Name,
		Description: req.Description,
	}
	if err := s.svcMgr.UpdateInferService(ctx, _id, updateParams); err != nil {
		_errorcode := codes.UpdateInferServiceFailed

		switch {
		case stderrors.Is(err, api.ErrNotFound):
			_errorcode = codes.InferServiceNotFound
		case stderrors.Is(err, api.ErrConflict):
			_errorcode = codes.UpdateFailedByNonShare
		case stderrors.Is(err, api.ErrPermissionDenied):
			_errorcode = codes.PermissionDenied
		}

		return nil, errors.NewRPCErrorf(_errorcode, "failed to update inference service: %v", err)
	}

	return &common.SuccessResponse{Id: _id.String()}, nil
}

// DeleteInferenceService 处理发布的推理服务的删除请求。
// 权限：需要指定组织单元下的 DeleteService 权限。
//
// 请求：使用 InferenceResourceOpRequest，需包含服务 id 与 对应的组织单元的ID (平台/组织/项目)。
// 返回：SuccessResponse。
// 可能的错误：
//   - 401 Unauthorized：未通过认证 （一般是上层拦截器负责，但调用IAM接口也可能返回该错误）
//   - 403 PermissionDenied：无权限
//   - 404 NotFound：服务不存在
//   - 422 UnprocessableEntity：非共享不允许编辑
//   - 500 Internal：系统内部错误
func (s *Service) DeleteInferenceService(
	ctx context.Context,
	req *pb.InferenceResourceOpRequest,
) (*common.SuccessResponse, error) {
	// 1, 校验并解析请求对象，这里组织/项目ID都可能为空
	userID, _, _, traceID := types.GetHeaderInfo(req.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)

	logger := trace.GetLogger(ctx)
	logger.Debugf("request to delete inference service: %v", req.GetId())
	// 2，对操作进行通用鉴权
	err := s.client.CheckAuth(ctx, req.Header, "DeleteService", nil)
	if err != nil {
		logger.Error(err)
		return nil, err
	}

	_id := types.MustParseUUID(req.Id) // 拦截器已经PGV，这里不会有错误
	logger.Infof("starting to delete inference service: %v", _id)
	// 3，将 header 设置到 context 中，供 usecase 层使用
	ctx = types.WithHeader(ctx, req.Header)
	// 4，调用业务逻辑层删除指定的推理服务
	if err := s.svcMgr.DeleteInferService(ctx, _id); err != nil {
		_errorcode := codes.DeleteInferServiceFailed
		switch {
		case stderrors.Is(err, api.ErrNotFound):
			_errorcode = codes.InferServiceNotFound
		case stderrors.Is(err, api.ErrConflict):
			_errorcode = codes.DeleteFailedByNonShare
		case stderrors.Is(err, api.ErrPermissionDenied):
			_errorcode = codes.PermissionDenied
		}
		return nil, errors.NewRPCErrorf(_errorcode, "failed to delete inference service: %v", err)
	}

	return &common.SuccessResponse{}, nil
}

// BatchDeleteInferenceService 处理批量删除推理服务的请求。
// 权限：需要每个服务对应的组织单元下的 DeleteService 操作权限。
//
// 请求：使用 BatchDeleteInferenceServiceRequest，需包含服务ID列表（1-100个）。
// 返回：BatchResponse，包含成功处理的ID列表和错误信息（如果有）。
// 可能的错误：
//   - 400 InvalidArguments：请求参数不合法
//   - 401 Unauthorized：未通过认证 （一般是上层拦截器负责，但调用IAM接口也可能返回该错误）
//   - 403 PermissionDenied：无权限
//   - 500 Internal：系统内部错误
func (s *Service) BatchDeleteInferenceService(
	ctx context.Context,
	req *pb.BatchDeleteInferenceServiceRequest,
) (*common.BatchResponse, error) {
	userID, _, _, traceID := types.GetHeaderInfo(req.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)

	// 1. 参数校验和解析
	if len(req.Ids) == 0 {
		return nil, errors.NewRPCError(codes.InvalidArguments, "ids list is empty")
	}

	ids := make([]types.UUID, 0, len(req.Ids))
	for _, idStr := range req.Ids {
		id := types.MustParseUUID(idStr)
		ids = append(ids, id)
	}

	logger.Infof("request to batch delete inference services: count=%d", len(ids))

	// 只允许在管理模式下进行批量删除
	if !req.Header.Context.InManagementMode {
		return nil, errors.NewRPCErrorf(
			codes.InvalidArguments,
			"batch delete inference services is only supported in management mode",
		)
	}
	// 2，需要先鉴权，其他在业务层鉴权
	err := s.client.CheckAuth(ctx, req.Header, "DeleteService", nil)
	if err != nil {
		logger.Error(err)
		return nil, errors.NewRPCErrorf(codes.PermissionDenied, "permission denied")
	}

	// 3. 调用业务层进行批量删除
	ctx = types.WithHeader(ctx, req.Header)
	result, err := s.svcMgr.BatchDeleteInferService(ctx, ids)
	if err != nil {
		logger.Error(err)
		if stderrors.Is(err, api.ErrNotFound) {
			return nil, errors.NewRPCErrorf(codes.InferServiceNotFound, "inference service not found: %v", err)
		}

		return nil, errors.NewRPCErrorf(
			codes.BatchDeleteInferServiceFailed,
			"failed to batch delete inference services: %v",
			err,
		)
	}

	// 4. 直接返回BatchResponse（无需转换，因为proto已经定义为BatchResponse）
	logger.Infof(
		"batch delete inference services completed: success=%d",
		len(result.SucceededIds),
	)

	return result, nil
}

// DeleteScopedInferenceService 处理清理某个范围内的发布服务请求。
// 权限：系统内部调用， 按servicetoken进行特殊鉴权。
//
// 用于处理三种清理场景：
// 1. 彻底删除用户 - 删除指定用户的所有推理服务（is_remove_member=true, user_id>0）
// 2. 从组织单元删除用户成员 - 删除用户在指定组织/项目中的推理服务（is_remove_member=true, user_id>0, scope_id非空）
// 3. 彻底删除组织单元 - 删除指定组织/项目中的所有推理服务（is_remove_member=false, user_id=0, scope_id非空）
//
// 请求：使用 DeleteWithScopeRequest，包含范围类型、范围ID、是否删除成员标志、用户ID。
// 返回：SuccessResponse。
// 可能的错误：
//   - 400 InvalidArguments：请求参数不合法
//   - 500 Internal：系统内部错误
func (s *Service) DeleteScopedInferenceService(
	ctx context.Context,
	req *common.DeleteWithScopeRequest,
) (*common.SuccessResponse, error) {
	userID, _, _, traceID := types.GetHeaderInfo(req.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)

	logger.Infof(
		"request to delete scoped inference services: scopeType=%d, scopeID=%s, isRemoveMember=%v, userID=%d",
		req.ScopeType, req.ScopeId, req.IsRemoveMember, req.UserId,
	)

	// 1. 解析并验证参数（先验证参数，再检查权限）
	scopeType := types.ScopeType(req.ScopeType)
	scopeID := types.MustParseUUIDContainEmptyStr(req.ScopeId)
	if scopeType != types.ScopePlatform && scopeType != types.ScopeOrganization && scopeType != types.ScopeProject {
		return nil, errors.NewRPCError(codes.InvalidArguments, "invalid scope type")
	}
	if scopeID.IsEmpty() && scopeType != types.ScopePlatform {
		return nil, errors.NewRPCError(codes.InvalidArguments, "invalid scope ID format")
	}
	if req.UserId <= 0 && req.IsRemoveMember {
		return nil, errors.NewRPCError(codes.InvalidArguments, "invalid user ID")
	}

	// 验证参数组合的有效性
	// SCOPE_PLATFORM + isRemoveMember=false 是无效组合（平台级删除需要指定范围或删除用户）
	if scopeType == types.ScopePlatform && !req.IsRemoveMember {
		return nil, errors.NewRPCError(codes.InvalidArguments,
			"invalid scope type: platform scope requires is_remove_member=true to delete user services")
	}

	// 2. 对service token进行特殊鉴权（参数验证通过后再检查权限）
	if !internalapi.IsServiceUser(userID, "") && !internalapi.IsGlobalAdmin(db.Primary(), userID) {
		return nil, errors.NewRPCError(
			codes.PermissionDenied,
			"only service token and global admincan delete scoped inference services",
		)
	}

	// 3. 转换ScopeType到OwnerType
	ownerType := types.ParseOwnerType(scopeType.String())
	if !ownerType.IsValid() {
		return nil, errors.NewRPCError(codes.InvalidArguments, "invalid scope type conversion")
	}

	// 4. 调用业务层进行批量删除
	err := s.svcMgr.DeleteScopedInferService(
		ctx,
		ownerType,
		scopeID,
		req.IsRemoveMember,
		req.UserId,
	)
	if err != nil {
		logger.Errorf("failed to delete scoped inference services: %v", err)
		return nil, errors.NewRPCError(codes.ScopedDeleteServiceFailed, err.Error())
	}

	logger.Infof("successfully deleted scoped inference services")
	return &common.SuccessResponse{}, nil
}

// ReportScopedInferenceServices 处理某个范围内的发布服务统计请求。
// 权限：需要指定组织单元下的 ViewService 权限 (即成员即可， 只能统一自己能看到的服务)。
//
// 请求：使用 ScopedInferenceResourceOpRequest，需包含服务 id 与 对应的组织单元的ID (平台/组织/项目)。
// 返回：ScopedResourceReportResponse。
// 可能的错误：
//   - 401 Unauthorized：未通过认证 （一般是上层拦截器负责，但调用IAM接口也可能返回该错误）
//   - 403 PermissionDenied：无权限
//   - 400 InvalidArguments：请求参数不合法
//   - 500 Internal：系统内部错误
func (s *Service) ReportScopedInferenceServices(
	ctx context.Context,
	req *pb.ScopedInferenceResourceOpRequest,
) (*pb.ScopedResourceReportResponse, error) {
	userID, _, _, traceID := types.GetHeaderInfo(req.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)

	if req.Header.Context.InManagementMode {
		return nil, errors.NewRPCError(codes.InvalidArguments,
			"report inference services is not supported in management mode")
	}

	// 1, 解析请求对象
	param, err := buildScopedInferenceOpParams(req)
	if err != nil {
		logger.Error(err)
		return nil, err
	}

	logger.Debugf("request to report inference services:\n%s", param.DebugString())

	// 2，需要先鉴权
	err = s.client.CheckAuth(ctx, req.Header, "ViewService", nil)
	if err != nil {
		logger.Error(err)
		return nil, errors.NewRPCErrorf(codes.PermissionDenied, "permission denied")
	}

	// 3，调用业务层进行查询 (内部构建可见范围)
	ctx = types.WithHeader(ctx, req.Header)
	report, err := s.svcMgr.ReportScopedInferServices(ctx, param)
	if err != nil {
		logger.Error(err)
		// 错误前面都校验过了，这里只有数据库失败
		return nil, errors.NewRPCErrorf(codes.ReportInferServiceFailed, "failed to report inference service: %v", err)
	}

	// 4，转换数据返回
	resp := &pb.ScopedResourceReportResponse{Stats: make(map[string]int64, len(report))}
	for k, v := range report {
		resp.Stats[k] = v
	}

	return resp, nil
}

// buildScopedInferenceOpParams builds the parameters for scoped operation.
func buildScopedInferenceOpParams(req *pb.ScopedInferenceResourceOpRequest) (*api.InferServiceReportParams, error) {
	// 获取当前的组织单元
	orgID, projID, err := types.ExtractOrgAndProjectIDs(req.Header)
	if err != nil {
		return nil, err
	}

	param := &api.InferServiceReportParams{
		ScopeType: types.OwnerType(req.ScopeType),
	}
	if !req.Header.Context.InManagementMode {
		param.OwnerID = req.Header.User.Id // 普通用户仅查询自己
	}

	switch param.ScopeType {
	case types.OwnerTypeOrganization:
		if orgID.IsEmpty() {
			return nil, errors.NewRPCError(codes.InvalidArguments, "invalid organization ID format")
		}
		param.OrganizationID = orgID

	case types.OwnerTypeProject:
		if projID.IsEmpty() {
			return nil, errors.NewRPCError(codes.InvalidArguments, "invalid project ID format")
		}
		param.OrganizationID = orgID
		param.ProjectID = projID

	case types.OwnerTypePlatform:
		// Platform 级无 ScopeID，留空即可
		return param, nil

	default:
		return nil, errors.NewRPCError(codes.InvalidArguments, "unsupported scope type")
	}

	return param, nil
}

// buildInferenceServiceQueryParams builds the query parameters for inference services.
func buildInferenceServiceQueryParams(req *pb.ListInferenceServiceRequest) (*api.InferServiceQueryParams, error) {
	// 拦截器已经处理， 这里仅做防御性校验
	if req == nil || req.Header == nil || req.Header.Context == nil {
		return nil, errors.NewRPCError(codes.UnknownInternalError, "invalid request")
	}

	params := &api.InferServiceQueryParams{
		BaseQueryParams: api.BaseQueryParams{
			Paging: types.NewPagingFromRequest(req.Paging),
			Name:   req.Name,
		},
		IncludeAncestorShared: req.IncludeAncestorShared,
		ModelID:               req.ModelId,
	}

	orgID, projID, scopeType, err := setOrgAndProjectIDs(req.Header)
	if err != nil {
		return nil, err
	}

	params.ScopeType = scopeType
	params.OrganizationID = orgID
	params.ProjectID = projID

	// 如果是向上查询所有共享，则需要检查是否项目级别
	if params.IncludeAncestorShared {
		if params.ScopeType != types.OwnerTypeProject {
			return nil, errors.NewRPCError(
				codes.InvalidArguments, "include ancestor shared is only supported for project level")
		}
		// 如果是项目级别，需要检查是否管理员
		if req.Header.Context.InManagementMode {
			return nil, errors.NewRPCError(
				codes.InvalidArguments, "parameter 'include_ancestor_shared' is only supported for non-management mode")
		}
	}

	if !req.Header.Context.InManagementMode {
		params.CreatorID = req.Header.User.Id
	}

	setOwnerTypes(params, req.OwnerType)
	setModelTypes(params, req.ModelType)

	if len(req.State) > 0 {
		params.States = make([]api.InferServiceState, 0, len(req.State))
		for _, s := range req.State {
			params.States = append(params.States, api.InferServiceState(s))
		}
	}

	if len(req.HealthStatus) > 0 {
		params.HealthStatuses = convertToServingHealthStatuses(req.HealthStatus)
	}
	// 注意: visibleOrgs和visibleProjects在业务层设置

	return params, nil
}

// buildInferenceServiceByOpenaiQueryParams builds the query parameters for active inference services.
func buildInferenceServiceByOpenaiQueryParams(
	req *pb.ListInferenceServiceByOpenaiRequest,
) (*api.InferServiceQueryParams, error) {
	// 拦截器已经处理， 这里仅做防御性校验
	if req == nil || req.Header == nil || req.Header.Context == nil {
		return nil, errors.NewRPCError(codes.UnknownInternalError, "invalid request")
	}

	params := &api.InferServiceQueryParams{
		BaseQueryParams: api.BaseQueryParams{
			Name:   req.Name,
			Paging: types.NewNoPaging(),
		},
		ModelID: req.ModelId,
	}

	orgID, projID, scopeType, err := setOrgAndProjectIDs(req.Header)
	if err != nil {
		return nil, err
	}

	params.ScopeType = scopeType
	params.OrganizationID = orgID
	params.ProjectID = projID
	params.States = []api.InferServiceState{api.InferServiceStateOn}
	params.Protocol = "openai"

	if !req.Header.Context.InManagementMode {
		params.CreatorID = req.Header.User.Id
	}

	setModelTypes(params, req.ModelType)
	setOwnerTypes(params, req.OwnerType)
	if len(req.HealthStatus) > 0 {
		params.HealthStatuses = convertToServingHealthStatuses(req.HealthStatus)
	}

	return params, nil
}

func buildAuthorizeInferenceServiceRequestQueryParams(
	req *pb.AuthorizeInferenceServiceRequest,
) (*api.InferServiceQueryParams, error) {
	// 拦截器已经处理， 这里仅做防御性校验
	if req == nil || req.Header == nil || req.Header.Context == nil {
		return nil, errors.NewRPCError(codes.UnknownInternalError, "invalid request")
	}

	orgID, projID, _, err := setOrgAndProjectIDs(req.Header)
	if err != nil {
		return nil, err
	}

	params := &api.InferServiceQueryParams{}
	params.ProjectID = projID
	params.ModelID = req.ModelId
	params.OrganizationID = orgID
	params.CreatorID = req.Header.GetUser().Id
	return params, nil
}

// setOwnerTypes sets the owner types based on request or scope type.
func setOwnerTypes(params *api.InferServiceQueryParams, ownerTypes []common.Ownership) {
	if len(ownerTypes) > 0 {
		params.OwnerTypes = convertToOwnerTypes(ownerTypes)
		return
	}

	// 用户没有提供所属类型, 则根据scope类型获取实际有访问权限的组织和项目
	switch params.ScopeType {
	case types.OwnerTypePlatform:
		// 平台级别：添加平台、组织和项目
		params.OwnerTypes = []types.OwnerType{
			types.OwnerTypePlatform,
			types.OwnerTypeOrganization,
			types.OwnerTypeProject,
			types.OwnerTypeUser,
		}
	case types.OwnerTypeOrganization:
		// 组织级别：添加组织和项目
		params.OwnerTypes = []types.OwnerType{
			types.OwnerTypeOrganization,
			types.OwnerTypeProject,
			types.OwnerTypeUser,
		}
	case types.OwnerTypeProject:
		// 项目级别：仅添加项目
		params.OwnerTypes = []types.OwnerType{
			types.OwnerTypeProject,
		}
		if params.IncludeAncestorShared {
			// 向上查询所有共享，则需要添加平台和组织
			params.OwnerTypes = append(params.OwnerTypes, types.OwnerTypePlatform, types.OwnerTypeOrganization)
		} else {
			params.OwnerTypes = append(params.OwnerTypes, types.OwnerTypeUser)
		}
	}
}

// convertToOwnerTypes 转换归属类型数组
func convertToOwnerTypes(ownerTypes []common.Ownership) []types.OwnerType {
	result := make([]types.OwnerType, 0, len(ownerTypes))
	for _, t := range ownerTypes {
		result = append(result, types.OwnerType(t.Enum().Number()))
	}
	return result
}

// convertInferServices2InUseModels 数据结构[]*usecase.InferService转换为[]*pb.InUseModel，调rpc服务获取model_name
func convertInferServices2InUseModels(
	ctx context.Context,
	client client.ExternalClient,
	_list []*usecase.InferService,
	detailsModel bool,
) ([]*pb.InUseModel, error) {
	if len(_list) == 0 {
		return nil, nil
	}

	idmap := make(map[types.UUID]struct{}, len(_list))
	units := make([]*commonapi.ModelUnit, 0, len(_list))
	for _, st := range _list {
		if st.ModelInfo != nil {
			if _, ok := idmap[st.ModelInfo.ID]; !ok {
				idmap[st.ModelInfo.ID] = struct{}{}
				unit := &commonapi.ModelUnit{Type: "model", ID: st.ModelInfo.ID}
				units = append(units, unit)
			}
		} else {
			return nil, errors.NewRPCErrorf(codes.UnknownInternalError, "invalid request empty model_info[%s]", st.ID.String())
		}
	}

	id2ModelUnitInfo, err := client.BatchGetModelUnitWithIDs(ctx, units)
	if err != nil {
		return nil, errors.NewRPCErrorf(codes.UnknownInternalError, "failed to BatchGetModelUnitWithIDs: %v", err)
	}

	var servedNameMap map[string]struct{}
	results := make([]*pb.InUseModel, 0, len(_list))
	if !detailsModel {
		servedNameMap = make(map[string]struct{}, len(units))
	}
	for _, st := range _list {
		// 详情模式全部返回
		if detailsModel {
			result := st.ToDTOOInUseModel(detailsModel)
			result.ModelName = id2ModelUnitInfo[st.ModelInfo.ID.String()].Name
			results = append(results, result)
			continue
		}

		// 简略模式，去重返回
		if st.ModelInfo != nil {
			if _, ok := servedNameMap[st.ModelInfo.ServedName]; !ok {
				servedNameMap[st.ModelInfo.ServedName] = struct{}{}
				result := st.ToDTOOInUseModel(detailsModel)
				result.ModelName = id2ModelUnitInfo[st.ModelInfo.ID.String()].Name
				results = append(results, result)
			}
		}
	}

	return results, nil
}

// setModelTypes convert int modelType to string modelType
func setModelTypes(params *api.InferServiceQueryParams, modelTypes []pbcenter.ModelType) {
	if len(modelTypes) == 0 {
		return
	}

	params.ModelTypes = make([]types.ModelType, 0, len(modelTypes))
	for _, modelType := range modelTypes {
		switch modelType {
		case pbcenter.ModelType_LLM:
			params.ModelTypes = append(params.ModelTypes, types.ModelTypeLLM)
		case pbcenter.ModelType_EMBEDDING:
			params.ModelTypes = append(params.ModelTypes, types.ModelTypeEmbedding)
		case pbcenter.ModelType_RERANK:
			params.ModelTypes = append(params.ModelTypes, types.ModelTypeRerank)
		case pbcenter.ModelType_MLLM:
			params.ModelTypes = append(params.ModelTypes, types.ModelTypeMLLM)
		}
	}
}
