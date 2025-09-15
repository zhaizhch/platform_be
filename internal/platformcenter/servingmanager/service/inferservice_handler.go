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
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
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
		return nil, err
	}

	logger.Debugf("request to list inference service: %+v", params)
	// 2，TODO: 鉴权

	// 3，调用业务层进行查询
	_list, total, err := s.svcMgr.ListInferService(ctx, req.Header, params)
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
	_svc, err := s.svcMgr.GetInferService(ctx, req.Header, _id)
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
	// 3，只能编辑名称和描述，直接调用业务逻辑层编辑指定的推理服务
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
	// 3，没有复杂逻辑，直接调用业务逻辑层删除指定的推理服务
	if err := s.svcMgr.DeleteInferService(ctx, _id); err != nil {
		_errorcode := codes.DeleteInferServiceFailed
		switch {
		case stderrors.Is(err, api.ErrNotFound):
			_errorcode = codes.InferServiceNotFound
		case stderrors.Is(err, api.ErrConflict):
			_errorcode = codes.DeleteFailedByNonShare
		}
		return nil, errors.NewRPCErrorf(_errorcode, "failed to delete inference service: %v", err)
	}

	return &common.SuccessResponse{}, nil
}

// DeleteScopedInferenceService 处理清理某个范围内的发布服务请求。
func (s *Service) DeleteScopedInferenceService(
	ctx context.Context,
	req *pb.ScopedInferenceResourceOpRequest,
) (*common.SuccessResponse, error) {
	_, _ = ctx, req // TODO: implement
	return nil, errors.NewRPCError(codes.Unimplemented, "method DeleteScopedInferenceService not implemented")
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

	// 1, 解析请求对象
	param, err := buildScopedInferenceOpParams(req)
	if err != nil {
		logger.Error(err)
		return nil, err
	}

	logger.Debugf("request to report inference service: %+v", param)
	// 2，TODO: 鉴权

	// TODO: 调用项目管理的API，获得 用户在scope下有权限的组织/项目列表， 并更新param参数

	// 3，调用业务层进行查询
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
		param.OrgIDs = append(param.OrgIDs, orgID)

	case types.OwnerTypeProject:
		if projID.IsEmpty() {
			return nil, errors.NewRPCError(codes.InvalidArguments, "invalid project ID format")
		}
		param.ProjIDs = append(param.ProjIDs, projID)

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
	params := &api.InferServiceQueryParams{
		BaseQueryParams: api.BaseQueryParams{
			Paging: types.NewPagingFromRequest(req.Paging),
			Name:   req.Name,
		},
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
		params.States = make([]api.ServingTaskState, 0, len(states))
		for _, s := range states {
			// 使用strconv.ParseInt并指定位数来避免整数溢出
			if state64, err := strconv.ParseInt(s, 10, 32); err == nil {
				params.States = append(params.States, api.ServingTaskState(state64))
			}
		}
	}

	// TODO - still need more filters to cover PRD

	return params, nil
}
