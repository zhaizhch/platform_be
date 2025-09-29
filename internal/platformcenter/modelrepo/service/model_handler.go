// Package service provides the gRPC service implementation for model repository operations.
package service

import (
	"context"
	"fmt"

	apicommon "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/internalapi"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/api"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/modelrepo"

	"go.uber.org/zap"
)

// ListModels 查询模型列表
// 这是模型仓库的核心查询接口，支持多种过滤条件和分页查询
//
// 业务流程:
// 1. 参数验证 - 验证请求参数的完整性和有效性
// 2. 协议转换 - 将 gRPC protobuf 请求转换为内部 API 层请求
// 3. 业务处理 - 调用业务逻辑层进行模型列表查询和过滤
// 4. 响应转换 - 将业务层响应转换为 gRPC protobuf 响应
//
// 支持的查询条件:
// - 分页参数：页码、页大小、排序字段、排序方向
// - 过滤条件：名称、类型、状态、内置标识、推荐标识
// - 范围限制：集群、组织、项目、拥有者
// - 扩展条件：框架列表、属主类型列表
//
// 参数:
//   - ctx: 请求上下文，包含用户认证信息和超时控制
//   - req: gRPC 查询模型列表请求，包含过滤条件和分页参数
//
// 返回:
//   - *pb.ListModelsResponse: 查询成功响应，包含模型列表和分页信息
//   - error: 查询失败时的错误信息
func (s *ModelRepoService) ListModels(ctx context.Context, req *pb.ListModelsRequest) (*pb.ListModelsResponse, error) {
	// 第一步：参数验证
	// 确保请求参数的完整性，防止空指针异常
	if req == nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "request cannot be empty")
	}

	// 将请求头写入上下文，供业务层通过 HeaderFromContext 获取
	if req.Header != nil {
		ctx = types.WithHeader(ctx, req.Header)
	} else {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "header is required")
	}

	// 第二步：使用GetHeaderInfo一步解析用户信息、组织ID和项目ID
	header, ok := types.HeaderFromContext(ctx)
	if !ok {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "failed to get header from context")
	}

	userID, orgUUID, projectUUID, _ := types.GetHeaderInfo(header)

	// 第三步：基本权限检查
	// 在handler层进行基本权限验证，快速屏蔽非授权操作
	if err := checkModelPermission(userID, orgUUID, projectUUID, types.ModelPermissionView); err != nil {
		return nil, err
	}

	// 转换UUID为字符串
	orgID := orgUUID.String()
	projectID := projectUUID.String()

	zap.S().Infof("ListModels: userID=%d, orgID=%s, projectID=%s", userID, orgID, projectID)

	// 第四步：协议转换
	// 将 gRPC protobuf 请求转换为内部 API 层请求结构
	// 这一层转换隔离了外部协议和内部实现，提供了更好的可维护性
	apiReq := &api.ListModelsRequest{
		// 分页参数
		Paging: convertPBPagingRequestToPB(req.Paging),

		// 查询选项
		IncludeRevisions: req.IncludeRevisions,

		// 过滤条件 - 统一使用多值查询
		Names:            req.Names,
		Types:            convertModelTypesToAPI(req.Types),
		States:           req.States,
		Builtin:          req.Builtin,
		Recommended:      req.Recommended,
		ClusterName:      req.ClusterName,
		OrganizationName: req.OrganizationName,
		ProjectName:      req.ProjectName,
		OwnerName:        req.OwnerName,
		Frameworks:       req.Frameworks,
		OwnerTypes:       convertOwnerTypesToAPI(req.Ownertypes),
		Languages:        convertPBLanguagesToAPI(req.Languages),
		Usages:           req.Usages,

		// 用户信息和权限相关字段
		UserInfo:         map[string]string{"id": fmt.Sprintf("%d", userID)},
		CurrentOrgID:     orgID,
		CurrentProjectID: projectID,
		// VisibleOrgIDs和VisibleProjectIDs将在business层通过auth接口获取
	}

	// 第五步：业务处理
	// 调用业务逻辑层进行模型列表查询和过滤
	// 业务层负责条件构建、分页处理、数据查询等核心逻辑
	resp, err := s.modelBusiness.ListModels(ctx, apiReq)
	if err != nil {
		// 检查是否已经是RPC Error
		if errors.IsRPCError(err) {
			return nil, err
		}
		// 如果不是RPC Error，包装成RPC Error
		return nil, errors.NewRPCErrorf(codes.ModelRepoModelListFailed, "failed to list models: %v", err)
	}

	// 第六步：响应转换
	// 将业务层响应转换为 gRPC protobuf 响应格式
	pbModels := make([]*pb.Model, len(resp.Models))
	for i, model := range resp.Models {
		pbModels[i] = convertAPIModelToPB(model)
	}

	return &pb.ListModelsResponse{
		Paging: convertAPIPagingInfoToPB(resp.Paging), // 分页信息，包含总数、当前页等
		Models: pbModels,                              // 模型列表数据
	}, nil
}

// CreateModel 创建模型和第一个版本
// 这是模型仓库的核心接口，实现了模型和版本的原子性创建
//
// 业务流程:
// 1. 参数验证 - 验证请求参数的完整性和有效性
// 2. 协议转换 - 将 gRPC protobuf 请求转换为内部 API 层请求
// 3. 业务处理 - 调用业务逻辑层进行模型和版本的事务性创建
// 4. 响应转换 - 将业务层响应转换为 gRPC protobuf 响应
//
// 支持的导入方式:
// - DOWNLOAD: 从外部平台（如 HuggingFace、ModelScope）下载模型
// - MANUAL_UPLOAD: 手动复制已有文件到指定路径
// - SAVE_AS: 将现有模型另存为新版本
//
// 参数:
//   - ctx: 请求上下文，包含用户认证信息和超时控制
//   - req: gRPC 创建模型请求，包含模型基本信息和版本信息
//
// 返回:
//   - *pb.CreateModelResponse: 创建成功响应，包含新创建的模型ID和版本ID
//   - error: 创建失败时的错误信息
func (s *ModelRepoService) CreateModel(
	ctx context.Context,
	req *pb.CreateModelRequest,
) (*pb.CreateModelResponse, error) {
	// 第一步：参数验证
	// 确保请求参数的完整性，防止空指针异常
	if req == nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "request cannot be empty")
	}

	// 将请求头写入上下文，供业务层通过 HeaderFromContext 获取
	if req.Header != nil {
		ctx = types.WithHeader(ctx, req.Header)
	}

	if req.ModelInfo == nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "model info cannot be empty")
	}
	if req.RevisionInfo == nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "revision info cannot be empty")
	}

	// 第二步：从context获取用户上下文信息
	// 从请求头中获取组织ID和项目ID，这些信息由认证中间件注入
	header, ok := types.HeaderFromContext(ctx)
	if !ok || header == nil || header.Context == nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "missing user context information")
	}

	organizationID := header.Context.OrganizationId
	projectID := header.Context.ProjectId

	if organizationID == "" {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "organization_id is required in context")
	}
	if projectID == "" {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "project_id is required in context")
	}

	// 获取用户ID并进行权限检查
	userID, orgUUID, projectUUID, _ := types.GetHeaderInfo(header)
	if err := checkModelPermission(userID, orgUUID, projectUUID, types.ModelPermissionCreate); err != nil {
		return nil, err
	}

	// 第三步：协议转换
	// 将 gRPC protobuf 请求转换为内部 API 层请求结构
	// 这一层转换隔离了外部协议和内部实现，提供了更好的可维护性
	apiReq := &api.CreateModelRequest{
		ModelInfo: &api.ModelInfo{
			Name:     req.ModelInfo.Name,
			Type:     convertPBModelTypeToAPI(req.ModelInfo.Type),
			Usage:    req.ModelInfo.Usage,
			Language: convertPBLanguageToAPI(req.ModelInfo.Language),
			// ClusterID、OrganizationID、ProjectID由服务端从context中获取
			Frameworks:    req.ModelInfo.Frameworks,
			Description:   req.ModelInfo.Description,
			Readme:        req.ModelInfo.Readme,
			SourceWebsite: convertPBSourceWebsiteToAPI(req.ModelInfo.SourceWebsite),
			SourceModelID: req.ModelInfo.SourceModelId,
			Specs:         convertPBModelSpecsToAPI(req.ModelInfo.Specs),
			ExtraInfo:     req.ModelInfo.ExtraInfo.AsMap(),
		},
		RevisionInfo: &api.RevisionInfo{
			Name:          req.RevisionInfo.Name,
			Description:   req.RevisionInfo.Description,
			ImportMethod:  convertPBImportMethodToAPI(req.RevisionInfo.ImportMethod),
			FileMountPath: req.RevisionInfo.FileMountPath,
			Readme:        req.RevisionInfo.Readme,
			// Files和TotalSize字段由服务端管理，不接受客户端提供的值
			ExtraInfo:         req.RevisionInfo.ExtraInfo.AsMap(),
			SourceVersion:     req.RevisionInfo.SourceVersion,
			SaveAsStoragePath: req.RevisionInfo.SaveasStoragePath,
		},
	}

	// 第四步：业务处理
	// 调用业务逻辑层进行模型和版本的事务性创建
	// 业务层负责数据验证、事务管理、数据持久化等核心逻辑
	resp, err := s.modelBusiness.CreateModel(ctx, apiReq)
	if err != nil {
		// 检查是否已经是RPC Error
		if errors.IsRPCError(err) {
			return nil, err
		}
		// 如果不是RPC Error，包装成RPC Error
		return nil, errors.NewRPCErrorf(codes.ModelRepoModelCreateFailed, "failed to create model: %v", err)
	}

	// 第五步：响应转换
	// 将业务层响应转换为 gRPC protobuf 响应格式
	return &pb.CreateModelResponse{
		ModelId:    resp.ModelID,    // 新创建的模型唯一标识符
		RevisionId: resp.RevisionID, // 新创建的版本唯一标识符
	}, nil
}

// BatchDeleteModels 批量删除模型
func (s *ModelRepoService) BatchDeleteModels(
	ctx context.Context,
	req *pb.BatchDeleteModelsRequest,
) (*pb.BatchDeleteModelsResponse, error) {
	if req == nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "request cannot be empty")
	}
	if req.Header != nil {
		ctx = types.WithHeader(ctx, req.Header)
	} else {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "header is required")
	}

	// 获取用户信息并进行权限检查
	header, ok := types.HeaderFromContext(ctx)
	if !ok {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "failed to get header from context")
	}

	userID, orgUUID, projectUUID, _ := types.GetHeaderInfo(header)
	if err := checkModelPermission(userID, orgUUID, projectUUID, types.ModelPermissionDelete); err != nil {
		return nil, err
	}

	apiReq := &api.BatchDeleteModelsRequest{ModelIDs: req.ModelIds}
	apiResp, err := s.modelBusiness.BatchDeleteModels(ctx, apiReq)
	if err != nil {
		// 检查是否已经是RPC Error
		if errors.IsRPCError(err) {
			return nil, err
		}
		// 如果不是RPC Error，包装成RPC Error
		return nil, errors.NewRPCErrorf(codes.ModelRepoModelDeleteFailed, "batch delete models failed: %v", err)
	}
	pbFailures := make([]*pb.DeleteFailureItem, len(apiResp.Failures))
	for i, f := range apiResp.Failures {
		pbFailures[i] = &pb.DeleteFailureItem{Id: f.ID, ErrorMessage: f.ErrorMessage}
	}
	return &pb.BatchDeleteModelsResponse{AllSuccess: apiResp.AllSuccess, Failures: pbFailures}, nil
}

// GetModel 获取模型详情
func (s *ModelRepoService) GetModel(ctx context.Context, req *pb.GetModelRequest) (*pb.GetModelResponse, error) {
	// 第一步：参数验证
	// 确保请求参数的完整性，防止空指针异常
	if req == nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "request cannot be empty")
	}

	// 将请求头写入上下文，供业务层通过 HeaderFromContext 获取
	if req.Header != nil {
		ctx = types.WithHeader(ctx, req.Header)
	}

	// 第二步：使用GetHeaderInfo一步解析用户信息、组织ID和项目ID
	header, ok := types.HeaderFromContext(ctx)
	if !ok {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "failed to get header from context")
	}

	userID, orgUUID, projectUUID, _ := types.GetHeaderInfo(header)

	// 转换UUID为字符串
	orgID := orgUUID.String()
	projectID := projectUUID.String()

	zap.S().Infof("GetModel: userID=%d, orgID=%s, projectID=%s, modelID=%s, includeRevisions=%v",
		userID, orgID, projectID, req.ModelId, req.IncludeRevisions)

	// 权限检查
	if err := checkModelPermission(userID, orgUUID, projectUUID, types.ModelPermissionView); err != nil {
		return nil, err
	}

	// 第三步：协议转换
	// 将 gRPC protobuf 请求转换为内部 API 层请求结构
	apiReq := &api.GetModelRequest{
		ModelIdentifier: api.ModelIdentifier{
			ModelID: req.ModelId,
		},
		IncludeRevisions: req.IncludeRevisions,
	}

	// 第四步：业务处理
	// 调用业务逻辑层进行模型详情查询
	resp, err := s.modelBusiness.GetModel(ctx, apiReq)
	if err != nil {
		// 检查是否已经是RPC Error
		if errors.IsRPCError(err) {
			return nil, err
		}
		// 如果不是RPC Error，包装成RPC Error
		return nil, errors.NewRPCErrorf(codes.ModelRepoModelGetFailed, "failed to get model: %v", err)
	}

	// 第五步：响应转换
	// 将业务层响应转换为 gRPC protobuf 响应格式
	return &pb.GetModelResponse{
		Model: convertAPIModelToPB(resp.Model),
	}, nil
}

// UpdateModel 更新模型信息
func (s *ModelRepoService) UpdateModel(
	ctx context.Context,
	req *pb.UpdateModelRequest,
) (*common.SuccessResponse, error) {
	if req == nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "request cannot be empty")
	}
	if req.Header != nil {
		ctx = types.WithHeader(ctx, req.Header)
	} else {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "header is required")
	}

	// 获取用户信息
	header, ok := types.HeaderFromContext(ctx)
	if !ok {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "failed to get header from context")
	}

	userID, orgUUID, projectUUID, _ := types.GetHeaderInfo(header)

	// 检查是否为平台管理员
	isAdminUser, err := isAdmin(userID)
	if err != nil {
		return nil, errors.NewRPCErrorf(codes.UnknownInternalError, "failed to check admin permission: %v", err)
	}
	if !isAdminUser {
		return nil, errors.NewRPCErrorf(
			codes.PermissionDenied,
			"only platform administrators can set model recommend status",
		)
	}

	// 权限检查
	if err := checkModelPermission(userID, orgUUID, projectUUID, types.ModelPermissionModify); err != nil {
		return nil, err
	}

	var apiUpdate *api.UpdateModelInfo
	if req.ModelInfo != nil {
		apiUpdate = &api.UpdateModelInfo{
			Name:        req.ModelInfo.Name,
			Usage:       req.ModelInfo.Usage,
			Language:    convertPBLanguageToAPI(req.ModelInfo.Language),
			Frameworks:  req.ModelInfo.Frameworks,
			Description: req.ModelInfo.Description,
			Specs:       convertPBModelSpecsToAPI(req.ModelInfo.Specs),
			ExtraInfo:   req.ModelInfo.ExtraInfo.AsMap(),
		}
	}

	apiReq := &api.UpdateModelRequest{ModelIdentifier: api.ModelIdentifier{ModelID: req.ModelId}, ModelInfo: apiUpdate}
	if err := s.modelBusiness.UpdateModel(ctx, apiReq); err != nil {
		// 检查是否已经是RPC Error
		if errors.IsRPCError(err) {
			return nil, err
		}
		// 如果不是RPC Error，包装成RPC Error
		return nil, errors.NewRPCErrorf(codes.ModelRepoModelUpdateFailed, "failed to update model: %v", err)
	}
	return &common.SuccessResponse{}, nil
}

// SetModelRecommend 设置模型推荐状态
// 只有平台管理员才能推荐或取消推荐模型
func (s *ModelRepoService) SetModelRecommend(
	ctx context.Context,
	req *pb.SetModelRecommendRequest,
) (*common.SuccessResponse, error) {
	if req == nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "request cannot be empty")
	}
	if req.Header != nil {
		ctx = types.WithHeader(ctx, req.Header)
	} else {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "header is required")
	}

	// 获取用户信息
	header, ok := types.HeaderFromContext(ctx)
	if !ok {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "failed to get header from context")
	}

	userID, orgUUID, projectUUID, _ := types.GetHeaderInfo(header)

	// 权限检查
	if err := checkModelPermission(userID, orgUUID, projectUUID, types.ModelPermissionModify); err != nil {
		return nil, err
	}

	apiReq := &api.SetModelRecommendRequest{
		ModelIdentifier: api.ModelIdentifier{ModelID: req.ModelId},
		Recommend:       req.Recommend,
	}
	if err := s.modelBusiness.SetModelRecommend(ctx, apiReq); err != nil {
		// 检查是否已经是RPC Error
		if errors.IsRPCError(err) {
			return nil, err
		}
		// 如果不是RPC Error，包装成RPC Error
		return nil, errors.NewRPCErrorf(codes.ModelRepoModelUpdateFailed, "failed to set model recommend: %v", err)
	}
	return &common.SuccessResponse{}, nil
}

// GetModelStatistics 统计模型数量
func (s *ModelRepoService) GetModelStatistics(
	ctx context.Context,
	req *pb.GetModelStatisticsRequest,
) (*pb.GetModelStatisticsResponse, error) {
	if req == nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "request cannot be empty")
	}
	if req.Header != nil {
		ctx = types.WithHeader(ctx, req.Header)
	} else {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "header is required")
	}

	// 获取用户信息
	// header, ok := types.HeaderFromContext(ctx) // TODO: 等权限检查恢复后再启用
	// if !ok {
	//	return nil, errors.NewRPCErrorf(codes.InvalidArguments, "failed to get header from context")
	// }

	// userID, orgUUID, projectUUID, _ := types.GetHeaderInfo(header) // TODO: 等权限检查恢复后再启用

	// 权限检查：获取用户有viewModel权限的所有组织和项目
	// allowedOrgUnits, err := internalapi.GetOrgUnitsUserHasPermission(userID, types.ModelPermissionView, false)
	// if err != nil {
	//	return nil, errors.NewRPCErrorf(codes.PermissionDenied, "failed to check permissions: %v", err)
	// }

	//nolint:gocritic // hasPermission := false
	// for _, orgUnit := range allowedOrgUnits {
	//	if (orgUnit.Type == types.OrgUnitTypeOrganization && orgUnit.ID == orgUUID) ||
	//		(orgUnit.Type == types.OrgUnitTypeProject && orgUnit.ID == projectUUID) {
	//		hasPermission = true
	//		break
	//	}
	// }

	//	return nil, errors.NewRPCErrorf(
	//		codes.PermissionDenied,
	//		"insufficient permission to view models in this organization/project",
	//	)
	// }

	// 临时实现：跳过权限检查，直接允许访问
	// 等GetOrgUnitsUserHasPermission实现后，恢复上面的逻辑

	var scopeIDPtr *string
	if req.ScopeId != "" {
		sid := req.ScopeId
		scopeIDPtr = &sid
	}
	apiReq := &api.GetModelStatisticsRequest{Scope: req.Scope, ScopeID: scopeIDPtr}
	apiResp, err := s.modelBusiness.GetModelStatistics(ctx, apiReq)
	if err != nil {
		// 检查是否已经是RPC Error
		if errors.IsRPCError(err) {
			return nil, err
		}
		// 如果不是RPC Error，包装成RPC Error
		return nil, errors.NewRPCErrorf(codes.ModelRepoFailOnDBOperations, "failed to get model statistics: %v", err)
	}
	return &pb.GetModelStatisticsResponse{Counts: apiResp.Counts, Total: apiResp.Total}, nil
}

// GetModelUnitWithIDs 根据ID列表获取模型和版本信息
// 这是一个内部API方法，用于批量查询模型和版本的基本信息
//
// 业务流程:
// 1. 参数验证 - 验证请求参数的完整性和有效性
// 2. 业务处理 - 调用业务逻辑层进行批量查询
// 3. 响应返回 - 返回查询结果和失败的ID列表
//
// 参数:
//   - ctx: 请求上下文
//   - req: 包含模型单元列表的请求
//
// 返回:
//   - *api.GetModelUnitWithIDsResponse: 查询结果响应
//   - error: 查询失败时的错误信息
func (s *ModelRepoService) GetModelUnitWithIDs(
	ctx context.Context,
	req *pb.GetModelUnitWithIDsRequest,
) (*pb.GetModelUnitWithIDsResponse, error) {
	// 参数验证
	if req == nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "request cannot be empty")
	}

	if req.Header != nil {
		ctx = types.WithHeader(ctx, req.Header)
	} else {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "header is required")
	}

	// 获取用户信息
	header, ok := types.HeaderFromContext(ctx)
	if !ok {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "failed to get header from context")
	}

	userID, orgUUID, projectUUID, _ := types.GetHeaderInfo(header)

	// 权限检查
	if err := checkModelPermission(userID, orgUUID, projectUUID, types.ModelPermissionView); err != nil {
		return nil, err
	}

	if len(req.ModelUnits) == 0 {
		return &pb.GetModelUnitWithIDsResponse{
			ModelUnits: make(map[string]*pb.ModelUnitInfo),
			BadIds:     nil,
		}, nil
	}

	// 使用批量转换辅助函数转换和验证请求中的 ModelUnits
	conversionResult := convertPBModelUnitsToAPI(req.ModelUnits)

	// 记录转换失败的警告日志
	if len(conversionResult.BadIDs) > 0 {
		for _, badID := range conversionResult.BadIDs {
			zap.S().Warnf("Failed to convert ModelUnit with ID %s: invalid UUID format", badID.String())
		}
	}

	// 构建API请求
	apiReq := &api.GetModelUnitWithIDsRequest{
		ModelUnits: conversionResult.ValidUnits,
	}

	// 调用业务逻辑层
	apiResp, err := s.modelBusiness.GetModelUnitWithIDs(ctx, apiReq)
	if err != nil {
		zap.S().Errorf("GetModelUnitWithIDs failed: %v", err)
		// 检查是否已经是RPC Error
		if errors.IsRPCError(err) {
			return nil, err
		}
		// 如果不是RPC Error，包装成RPC Error
		return nil, errors.NewRPCErrorf(codes.ModelRepoFailOnDBOperations, "failed to get model units: %v", err)
	}

	// 合并预处理阶段的 badIDs 和业务层返回的 badIDs
	// 使用明确的切片合并方式避免 gocritic appendAssign 警告
	conversionResult.BadIDs = append(conversionResult.BadIDs, apiResp.BadIDs...)

	// 使用批量转换辅助函数转换API响应为protobuf响应
	return &pb.GetModelUnitWithIDsResponse{
		ModelUnits: convertAPIModelUnitInfoMapToPB(apiResp.ModelUnits),
		BadIds:     convertUUIDSliceToStringSlice(conversionResult.BadIDs),
	}, nil
}

// DeleteUserModelsInProjects 删除用户在指定项目列表中的所有模型
func (s *ModelRepoService) DeleteUserModelsInProjects(
	ctx context.Context,
	req *pb.DeleteUserModelsInProjectsRequest,
) (*pb.DeleteUserModelsInProjectsResponse, error) {
	// 参数验证
	if req == nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "request cannot be empty")
	}

	if req.Header != nil {
		ctx = types.WithHeader(ctx, req.Header)
	} else {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "header is required")
	}

	// 获取用户信息
	header, ok := types.HeaderFromContext(ctx)
	if !ok {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "failed to get header from context")
	}

	userID, orgUUID, projectUUID, _ := types.GetHeaderInfo(header)

	// 权限检查：获取用户有deleteModel权限的所有组织和项目
	allowedOrgUnits, err := internalapi.GetOrgUnitsUserHasPermission(
		nil,
		userID,
		apicommon.PermissionIDMap[apicommon.PermissionDeleteUserModel],
		false)
	if err != nil {
		zap.S().Debugf("placeholder message to ignore the err before using the real db handle")
		// original code: return nil, errors.NewRPCErrorf(codes.PermissionDenied, "failed to check permissions: %v", err)
	}

	// 验证当前组织和项目是否在允许的列表中
	hasPermission := false
	for _, orgUnit := range allowedOrgUnits {
		if (orgUnit.Type == types.OrgUnitTypeOrganization && orgUnit.ID == orgUUID) ||
			(orgUnit.Type == types.OrgUnitTypeProject && orgUnit.ID == projectUUID) {
			hasPermission = true
			break
		}
	}

	if !hasPermission {
		return nil, errors.NewRPCErrorf(
			codes.PermissionDenied,
			"insufficient permission to delete models in this organization/project",
		)
	}

	apiReq := &api.DeleteUserModelsInProjectsRequest{
		UserID:     req.UserId,
		ProjectIDs: req.ProjectIds,
	}

	// 调用业务逻辑层
	apiResp, err := s.modelBusiness.DeleteUserModelsInProjects(ctx, apiReq)
	if err != nil {
		// 检查是否已经是RPC Error
		if errors.IsRPCError(err) {
			return nil, err
		}
		// 如果不是RPC Error，包装成RPC Error
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoModelDeleteFailed,
			"failed to delete user models in projects: %v",
			err,
		)
	}

	// 转换响应
	pbFailures := make([]*pb.DeleteFailureItem, len(apiResp.Failures))
	for i, f := range apiResp.Failures {
		pbFailures[i] = &pb.DeleteFailureItem{
			Id:           f.ID,
			ErrorMessage: f.ErrorMessage,
		}
	}

	return &pb.DeleteUserModelsInProjectsResponse{
		AllSuccess: apiResp.AllSuccess,
		Failures:   pbFailures,
	}, nil
}
