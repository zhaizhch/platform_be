package service

import (
	"context"
	stderrors "errors"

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
//   - 401 Unauthorized：未通过认证 （一般是上层拦截器负责，但调用IAM接口也可能返回该错误）
//   - 403 PermissionDenied：无权限
//   - 400 InvalidArguments：请求参数不合法
//   - 500 Internal：系统内部错误
func (s *Service) ListInferenceService(
	ctx context.Context,
	req *pb.ListInferenceServiceRequest,
) (*pb.ListInferenceServiceResponse, error) {
	_, _ = ctx, req // TODO: implement
	return nil, errors.NewRPCError(codes.Unimplemented, "method PublishServingTask not implemented")
}

// GetInferenceService 处理发布的推理服务的详情查询请求（包括共享）。
// 权限：需要指定组织单元下的 ViewService 操作权限。
//
// 请求：使用 InferenceResourceOpRequest，需包含服务 id 与 对应的组织单元的ID (平台/组织/项目)。
// 返回：InferenceServiceDetail。
// 可能的错误：
//   - 401 Unauthorized：未通过认证 （一般是上层拦截器负责，但调用IAM接口也可能返回该错误）
//   - 403 PermissionDenied：无权限
//   - 500 Internal：系统内部错误
func (s *Service) GetInferenceService(
	ctx context.Context,
	req *pb.InferenceResourceOpRequest,
) (*pb.InferenceServiceDetail, error) {
	// 1, 校验并解析请求对象，这里组织/项目ID都可能为空
	userID, _, projectID, traceID := types.GetHeaderInfo(req.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)

	logger := trace.GetLogger(ctx)
	logger.Debugf("request to get inference service: %v", req.GetId())
	// 2，对操作进行通用鉴权
	err := s.client.CheckAuth(ctx, req.Header, "ViewService", &projectID)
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
//   - 500 Internal：系统内部错误
func (s *Service) UpdateInferenceService(
	ctx context.Context,
	req *pb.UpdateInferenceServiceRequest,
) (*common.SuccessResponse, error) {
	_, _ = ctx, req // TODO: implement
	return nil, errors.NewRPCError(codes.Unimplemented, "method PublishServingTask not implemented")
}

// DeleteInferenceService 处理发布的推理服务的删除请求。
// 权限：需要指定组织单元下的 DeleteService 权限。
//
// 请求：使用 InferenceResourceOpRequest，需包含服务 id 与 对应的组织单元的ID (平台/组织/项目)。
// 返回：SuccessResponse。
// 可能的错误：
//   - 401 Unauthorized：未通过认证 （一般是上层拦截器负责，但调用IAM接口也可能返回该错误）
//   - 403 PermissionDenied：无权限
//   - 500 Internal：系统内部错误
func (s *Service) DeleteInferenceService(
	ctx context.Context,
	req *pb.InferenceResourceOpRequest,
) (*common.SuccessResponse, error) {
	_, _ = ctx, req // TODO: implement
	return nil, errors.NewRPCError(codes.Unimplemented, "method PublishServingTask not implemented")
}

// DeleteScopedInferenceService 处理清理某个范围内的发布服务请求。
func (s *Service) DeleteScopedInferenceService(
	ctx context.Context,
	req *pb.ScopedInferenceResourceOpRequest,
) (*common.SuccessResponse, error) {
	_, _ = ctx, req // TODO: implement
	return nil, errors.NewRPCError(codes.Unimplemented, "method PublishServingTask not implemented")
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
	_, _ = ctx, req // TODO: implement
	return nil, errors.NewRPCError(codes.Unimplemented, "method PublishServingTask not implemented")
}
