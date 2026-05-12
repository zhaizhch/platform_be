// Package service provides the gRPC service implementation for model repository operations.
package service

import (
	"context"
	"fmt"
	"strings"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/constants"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/modelrepo"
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

	userID, orgUUID, projectUUID, traceID := types.GetHeaderInfo(header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)

	// 获取管理模式
	inManagementMode := false
	if header.Context != nil {
		inManagementMode = header.Context.GetInManagementMode()
	}

	// 第三步：基本权限检查
	// ListModels 允许 orgUUID 和 projectUUID 为空，但需要检查用户是否加入了相应的组织和项目
	// 管理模式时跳过成员关系检查
	if err := s.checkListModelsPermissions(userID, orgUUID, projectUUID, inManagementMode); err != nil {
		return nil, err
	}

	// 转换UUID为字符串
	orgID := orgUUID.String()
	projectID := projectUUID.String()

	trace.GetLogger(ctx).Infof("ListModels: userID=%d, orgID=%s, projectID=%s", userID, orgID, projectID)

	// 第四步：协议转换
	// 将 gRPC protobuf 请求转换为内部 API 层请求结构
	// 这一层转换隔离了外部协议和内部实现，提供了更好的可维护性
	apiReq := &api.ListModelsRequest{
		// 分页参数
		Paging: convertPBPagingRequestToPB(req.Paging),

		// 查询选项
		IncludeRevisions: req.IncludeRevisions,

		// 过滤条件 - 统一使用多值查询
		Names:          req.Names,
		Types:          ConvertModelTypesToAPI(req.Types),
		States:         req.States,
		Builtin:        req.Builtin,
		Recommended:    req.Recommended,
		ClusterID:      req.ClusterId,
		OrganizationID: req.OrganizationId,
		ProjectID:      req.ProjectId,
		OwnerID:        req.OwnerId,
		CreatorID:      req.CreatorId,
		Frameworks:     req.Frameworks,
		OwnerTypes:     convertOwnerTypesToAPI(req.Ownertypes),
		Languages:      convertPBLanguagesToAPI(req.Languages),
		Usages:         convertPBUsagesToAPI(req.Usages),
		Tags:           req.Tags,
		Categories:     convertPBCategoriesToAPI(req.Categories),
		SystemTags:     req.SystemTags,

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
	pbModels := make([]*pb.ModelListItem, len(resp.Models))
	for i, model := range resp.Models {
		pbModels[i] = ConvertAPIModelListItemToPB(model)
	}

	return &pb.ListModelsResponse{
		Paging: convertAPIPagingInfoToPB(resp.Paging), // 分页信息，包含总数、当前页等
		Models: pbModels,                              // 模型列表数据
	}, nil
}

// ListAvailableModels 查询可用模型列表（模型与版本均为 AVAILABLE）
func (s *ModelRepoService) ListAvailableModels(
	ctx context.Context,
	req *pb.ListModelsRequest,
) (*pb.ListAvailableModelsResponse, error) {
	if req == nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "request cannot be empty")
	}

	if req.Header != nil {
		ctx = types.WithHeader(ctx, req.Header)
	} else {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "header is required")
	}

	header, ok := types.HeaderFromContext(ctx)
	if !ok {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "failed to get header from context")
	}

	userID, orgUUID, projectUUID, traceID := types.GetHeaderInfo(header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)

	inManagementMode := false
	if header.Context != nil {
		inManagementMode = header.Context.GetInManagementMode()
	}

	if err := s.checkListModelsPermissions(userID, orgUUID, projectUUID, inManagementMode); err != nil {
		return nil, err
	}

	orgID := orgUUID.String()
	projectID := projectUUID.String()

	apiReq := &api.ListModelsRequest{
		Paging: convertPBPagingRequestToPB(req.Paging),

		// 过滤条件（复用 ListModelsRequest）
		Names:          req.Names,
		Types:          ConvertModelTypesToAPI(req.Types),
		States:         req.States,
		Builtin:        req.Builtin,
		Recommended:    req.Recommended,
		ClusterID:      req.ClusterId,
		OrganizationID: req.OrganizationId,
		ProjectID:      req.ProjectId,
		OwnerID:        req.OwnerId,
		CreatorID:      req.CreatorId,
		Frameworks:     req.Frameworks,
		OwnerTypes:     convertOwnerTypesToAPI(req.Ownertypes),
		Languages:      convertPBLanguagesToAPI(req.Languages),
		Usages:         convertPBUsagesToAPI(req.Usages),
		Tags:           req.Tags,
		Categories:     convertPBCategoriesToAPI(req.Categories),
		SystemTags:     req.SystemTags,

		UserInfo:         map[string]string{"id": fmt.Sprintf("%d", userID)},
		CurrentOrgID:     orgID,
		CurrentProjectID: projectID,
	}

	resp, err := s.modelBusiness.ListAvailableModels(ctx, apiReq)
	if err != nil {
		if errors.IsRPCError(err) {
			return nil, err
		}
		return nil, errors.NewRPCErrorf(codes.ModelRepoModelListFailed, "failed to list available models: %v", err)
	}

	pbModels := make([]*pb.AvailableModelItem, 0, len(resp.Models))
	for _, m := range resp.Models {
		pbModels = append(pbModels, ConvertAPIAvailableModelItemToPB(m))
	}

	return &pb.ListAvailableModelsResponse{
		Paging: convertAPIPagingInfoToPB(resp.Paging),
		Models: pbModels,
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
// - DOWNLOAD: 从外部平台（如 HuggingFace Mirror、ModelScope）下载模型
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
	userID, orgUUID, projectUUID, traceID := types.GetHeaderInfo(header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)

	// 获取管理模式
	inManagementMode := false
	if header.Context != nil {
		inManagementMode = header.Context.GetInManagementMode()
	}

	trace.GetLogger(ctx).Infof("CreateModel: userID=%d, orgID=%s, projectID=%s, modelName=%s, inManagementMode=%v",
		userID, orgUUID.String(), projectUUID.String(), req.ModelInfo.Name, inManagementMode)

	// 第三步：基本权限检查
	// CreateModel 需要 orgUUID 和 projectUUID 都不为空，检查用户是否加入了相应的组织和项目
	// 管理模式下不允许创建模型，与普通成员场景一致返回无权限
	if err := s.checkCreateModelPermissions(userID, orgUUID, projectUUID, inManagementMode); err != nil {
		return nil, err
	}

	// 第三步：协议转换
	// 将 gRPC protobuf 请求转换为内部 API 层请求结构
	// 这一层转换隔离了外部协议和内部实现，提供了更好的可维护性
	apiReq := &api.CreateModelRequest{
		ModelInfo: &api.ModelInfo{
			Name:     req.ModelInfo.Name,
			Category: convertPBCategoryToAPI(req.ModelInfo.Category),
			Type:     convertPBModelTypeToAPI(req.ModelInfo.Type),
			Usages:   convertPBUsagesToAPI(req.ModelInfo.Usages),
			Language: convertPBLanguageToAPI(req.ModelInfo.Language),
			// ClusterID、OrganizationID、ProjectID由服务端从context中获取
			Frameworks:    req.ModelInfo.Frameworks,
			Description:   req.ModelInfo.Description,
			Readme:        req.ModelInfo.Readme,
			Tags:          req.ModelInfo.Tags,
			SourceWebsite: convertPBSourceWebsiteToAPI(req.ModelInfo.SourceWebsite),
			SourceModelID: req.ModelInfo.SourceModelId,
			Specs:         convertPBModelSpecsToAPI(req.ModelInfo.Specs),
			ExtraInfo:     req.ModelInfo.ExtraInfo.AsMap(),
		},
		RevisionInfo: &api.RevisionInfo{
			Name:         req.RevisionInfo.Name,
			Description:  req.RevisionInfo.Description,
			ImportMethod: convertPBImportMethodToAPI(req.RevisionInfo.ImportMethod),
			// FileMountPath字段已删除，由服务端自动生成
			Readme: req.RevisionInfo.Readme,
			// Files和TotalSize字段由服务端管理，不接受客户端提供的值
			ExtraInfo:           req.RevisionInfo.ExtraInfo.AsMap(),
			SourceVersion:       req.RevisionInfo.SourceVersion,
			SaveAsStoragePath:   req.RevisionInfo.SaveasStoragePath,
			UploadEstimatedSize: req.RevisionInfo.UploadEstimatedSize,
			UploadModelID:       req.RevisionInfo.UploadModelId,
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
	pbResp := &pb.CreateModelResponse{
		ModelId:    resp.ModelID,
		RevisionId: resp.RevisionID,
	}
	// 如果包含工单ID，设置工单ID字段
	if resp.TicketID != nil {
		pbResp.TicketId = resp.TicketID
	}

	return pbResp, nil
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

	userID, orgUUID, projectUUID, traceID := types.GetHeaderInfo(header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)

	// 获取管理模式
	inManagementMode := false
	if header.Context != nil {
		inManagementMode = header.Context.GetInManagementMode()
	}

	// 转换UUID为字符串
	orgID := orgUUID.String()
	projectID := projectUUID.String()

	trace.GetLogger(ctx).
		Infof("BatchDeleteModels: userID=%d, orgID=%s, projectID=%s, modelCount=%d, inManagementMode=%v",
			userID, orgID, projectID, len(req.ModelIds), inManagementMode)

	// 删除模型不需要检查组织和项目状态是不是active

	// 权限检查：BatchDeleteModels 需要 orgUUID 和 projectUUID 都不为空
	// 管理模式时跳过成员关系检查
	if err := s.checkBatchDeleteModelsPermissions(userID, orgUUID, projectUUID, inManagementMode); err != nil {
		return nil, err
	}

	apiReq := &api.BatchDeleteModelsRequest{
		ModelIDs: req.ModelIds,
		Force:    req.Force,
	}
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
		pbFailures[i] = &pb.DeleteFailureItem{
			Id:           f.ID,
			ErrorMessage: f.ErrorMessage,
			ErrorCode:    f.ErrorCode,
		}
	}

	// 返回响应，包含所有失败详情，让客户端能够看到每个模型失败的具体原因
	// 即使全部失败，也返回响应而不是错误，这样客户端可以查看 Failures 字段了解每个模型的失败原因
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

	userID, orgUUID, projectUUID, traceID := types.GetHeaderInfo(header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)

	// 获取管理模式
	inManagementMode := false
	if header.Context != nil {
		inManagementMode = header.Context.GetInManagementMode()
	}

	// 转换UUID为字符串
	orgID := orgUUID.String()
	projectID := projectUUID.String()

	trace.GetLogger(ctx).
		Infof("GetModel: userID=%d, orgID=%s, projectID=%s, modelID=%s, includeRevisions=%v, inManagementMode=%v",
			userID, orgID, projectID, req.ModelId, req.IncludeRevisions, inManagementMode)

	// 权限检查：GetModel 允许 orgUUID 和 projectUUID 为空
	// 因为查看平台级或组织级共享模型时，可能不需要项目ID
	// 业务层会根据模型类型进行更细粒度的权限检查
	// 管理模式时跳过成员关系检查
	if err := s.checkGetModelPermissions(userID, orgUUID, projectUUID, inManagementMode); err != nil {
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
		Model: ConvertAPIModelToPB(resp.Model),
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

	userID, orgUUID, projectUUID, traceID := types.GetHeaderInfo(header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)

	// 获取管理模式
	inManagementMode := false
	if header.Context != nil {
		inManagementMode = header.Context.GetInManagementMode()
	}

	// 转换UUID为字符串
	orgID := orgUUID.String()
	projectID := projectUUID.String()

	trace.GetLogger(ctx).Infof("UpdateModel: userID=%d, orgID=%s, projectID=%s, modelID=%s, inManagementMode=%v",
		userID, orgID, projectID, req.ModelId, inManagementMode)

	if err := s.checkUpdateModelPermissions(userID, orgUUID, projectUUID, inManagementMode); err != nil {
		return nil, err
	}

	var apiUpdate *api.UpdateModelInfo
	if req.ModelInfo != nil {
		// 处理Description字段：如果客户端传递了description（即使是空字符串），也要设置
		var description *string
		if req.ModelInfo.Description != nil {
			// 客户端明确传递了description字段，使用传递的值（可能是空字符串）
			description = req.ModelInfo.Description
		}
		// 如果客户端没有传递description字段，description保持为nil，表示不更新该字段

		// 处理Tags字段：如果客户端传递了tags数组，则更新（包括空数组）
		var tags []string
		if req.ModelInfo.Tags != nil {
			tags = req.ModelInfo.Tags
		}
		// 如果客户端没有传递tags字段，tags保持为nil，表示不更新该字段

		// 处理Usages字段：nil 表示不更新；空数组表示清空（置为 []）
		var usages []api.Usage
		if req.ModelInfo.Usages != nil {
			usages = convertPBUsagesToAPI(req.ModelInfo.Usages)
		}

		// 处理Language字段：如果客户端传递了language字段，则转换；否则不更新
		var language api.Language
		if req.ModelInfo.Language != nil {
			language = convertPBLanguageToAPI(*req.ModelInfo.Language)
		}

		apiUpdate = &api.UpdateModelInfo{
			Name:        req.ModelInfo.Name,
			Usages:      usages,
			Language:    language,
			Frameworks:  req.ModelInfo.Frameworks,
			Description: description,
			Tags:        tags,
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

	userID, orgUUID, projectUUID, traceID := types.GetHeaderInfo(header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)

	// 转换UUID为字符串
	orgID := orgUUID.String()
	projectID := projectUUID.String()

	trace.GetLogger(ctx).Infof("SetModelRecommend: userID=%d, orgID=%s, projectID=%s, modelID=%s, recommend_score=%d",
		userID, orgID, projectID, req.ModelId, req.RecommendScore)

	// 注意：对于平台共享模型的推荐操作，不需要检查组织和项目状态
	// 因为平台共享模型没有组织和项目ID，且只能在管理员模式下操作

	// 获取管理模式
	inManagementMode := false
	if header.Context != nil {
		inManagementMode = header.Context.GetInManagementMode()
	}

	// 添加调试日志，确认管理模式的实际值
	trace.GetLogger(ctx).Infof("SetModelRecommend: inManagementMode=%v, header.Context=%v",
		inManagementMode, header.Context != nil)

	// 权限检查：SetModelRecommend 需要检查用户是否为平台管理员和管理模式
	if err := s.checkSetModelRecommendPermissions(ctx, userID, inManagementMode); err != nil {
		return nil, err
	}

	apiReq := &api.SetModelRecommendRequest{
		ModelIdentifier: api.ModelIdentifier{ModelID: req.ModelId},
		RecommendScore:  req.RecommendScore,
	}
	if req.Slogan != nil {
		s := req.GetSlogan()
		apiReq.Slogan = &s
	}
	if req.ImageId != nil {
		img := req.GetImageId()
		apiReq.ImageID = &img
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

// ListRecommendedModels 推荐模型列表（constants.RecommendModeTop / constants.RecommendModeGeneral / constants.RecommendModeAll）
func (s *ModelRepoService) ListRecommendedModels(
	ctx context.Context,
	req *pb.ListRecommendedModelsRequest,
) (*pb.ListRecommendedModelsResponse, error) {
	if req == nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "request cannot be empty")
	}
	if req.Header != nil {
		ctx = types.WithHeader(ctx, req.Header)
	} else {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "header is required")
	}
	header, ok := types.HeaderFromContext(ctx)
	if !ok {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "failed to get header from context")
	}
	userID, orgUUID, projectUUID, traceID := types.GetHeaderInfo(header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	inManagementMode := false
	if header.Context != nil {
		inManagementMode = header.Context.GetInManagementMode()
	}
	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	switch mode {
	case constants.RecommendModeAll:
		if err := s.checkSetModelRecommendPermissions(ctx, userID, inManagementMode); err != nil {
			return nil, err
		}
	case constants.RecommendModeTop, constants.RecommendModeGeneral:
		if err := s.checkListModelsPermissions(userID, orgUUID, projectUUID, inManagementMode); err != nil {
			return nil, err
		}
	default:
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "invalid mode %q", req.Mode)
	}

	apiResp, err := s.modelBusiness.ListRecommendedModels(ctx, &api.ListRecommendedModelsRequest{
		Mode:        req.Mode,
		Paging:      req.Paging,
		Names:       req.Names,
		Types:       ConvertModelTypesToAPI(req.Types),
		States:      req.States,
		Builtin:     req.Builtin,
		Recommended: req.Recommended,
		ClusterID:   req.ClusterId,
		OwnerID:     req.OwnerId,
		CreatorID:   req.CreatorId,
		Frameworks:  req.Frameworks,
		OwnerTypes:  convertOwnerTypesToAPI(req.Ownertypes),
		Languages:   convertPBLanguagesToAPI(req.Languages),
		Usages:      convertPBUsagesToAPI(req.Usages),
		Tags:        req.Tags,
		Categories:  convertPBCategoriesToAPI(req.Categories),
		SystemTags:  req.SystemTags,
	})
	if err != nil {
		if errors.IsRPCError(err) {
			return nil, err
		}
		return nil, errors.NewRPCErrorf(codes.ModelRepoModelListFailed, "failed to list recommended models: %v", err)
	}
	pbItems := make([]*pb.RecommendedModelListItem, 0, len(apiResp.Items))
	for _, it := range apiResp.Items {
		pbItems = append(pbItems, ConvertAPIRecommendedModelListItemToPB(it))
	}
	out := &pb.ListRecommendedModelsResponse{Items: pbItems}
	if mode == constants.RecommendModeAll && apiResp.Paging != nil {
		out.Paging = convertAPIPagingInfoToPB(apiResp.Paging)
	}
	return out, nil
}

// BatchGetModelRecommendFlags 批量查询模型推荐角标
func (s *ModelRepoService) BatchGetModelRecommendFlags(
	ctx context.Context,
	req *pb.BatchGetModelRecommendFlagsRequest,
) (*pb.BatchGetModelRecommendFlagsResponse, error) {
	if req == nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "request cannot be empty")
	}
	if req.Header != nil {
		ctx = types.WithHeader(ctx, req.Header)
	} else {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "header is required")
	}
	header, ok := types.HeaderFromContext(ctx)
	if !ok {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "failed to get header from context")
	}
	userID, orgUUID, projectUUID, traceID := types.GetHeaderInfo(header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	inManagementMode := false
	if header.Context != nil {
		inManagementMode = header.Context.GetInManagementMode()
	}
	if err := s.checkListModelsPermissions(userID, orgUUID, projectUUID, inManagementMode); err != nil {
		return nil, err
	}
	apiResp, err := s.modelBusiness.BatchGetModelRecommendFlags(ctx, &api.BatchGetModelRecommendFlagsRequest{
		Type: req.Type,
		IDs:  req.Ids,
	})
	if err != nil {
		if errors.IsRPCError(err) {
			return nil, err
		}
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "batch get recommend flags failed: %v", err)
	}
	items := make([]*pb.ModelRecommendFlagItem, 0, len(apiResp.Items))
	for _, it := range apiResp.Items {
		if it == nil {
			continue
		}
		items = append(items, &pb.ModelRecommendFlagItem{
			Id:        it.ID,
			IsTop:     it.IsTop,
			IsGeneral: it.IsGeneral,
		})
	}
	return &pb.BatchGetModelRecommendFlagsResponse{
		Type:  apiResp.Type,
		Items: items,
	}, nil
}

// GetModelStatistics 统计模型数量
// 与ListModels的主要区别：统计只关心当前组织或项目下的模型，不包含上级共享模型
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

	// 获取用户信息进行基本权限检查
	header, ok := types.HeaderFromContext(ctx)
	if !ok {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "failed to get header from context")
	}

	userID, orgUUID, projectUUID, traceID := types.GetHeaderInfo(header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)

	// 获取管理模式
	inManagementMode := false
	if header.Context != nil {
		inManagementMode = header.Context.GetInManagementMode()
	}

	// 基本权限检查：GetModelStatistics 允许 orgUUID 和 projectUUID 为空
	// 管理模式时跳过成员关系检查
	if err := s.checkGetModelStatisticsPermissions(userID, orgUUID, projectUUID, inManagementMode); err != nil {
		return nil, err
	}

	trace.GetLogger(ctx).
		Infof("GetModelStatistics: userID=%d, orgID=%s, projectID=%s", userID, orgUUID.String(), projectUUID.String())

	// 业务处理：调用业务逻辑层进行模型统计查询
	// 统计范围从header中的用户信息和权限相关字段确定，与ListModelsInStatistics使用相同的方法
	// 业务层负责权限检查、条件构建、数据查询等核心逻辑
	apiResp, err := s.modelBusiness.GetModelStatistics(ctx)
	if err != nil {
		// 检查是否已经是RPC Error
		if errors.IsRPCError(err) {
			return nil, err
		}
		// 如果不是RPC Error，包装成RPC Error
		return nil, errors.NewRPCErrorf(codes.ModelRepoFailOnDBOperations, "failed to get model statistics: %v", err)
	}

	// 响应转换：将业务层响应转换为 gRPC protobuf 响应格式
	return &pb.GetModelStatisticsResponse{
		Total:              apiResp.Total,              // 模型总数
		PrivateModelsCount: apiResp.PrivateModelsCount, // 用户私人模型数量
		SharedModelsCount:  apiResp.SharedModelsCount,  // 用户可见的共享模型数量
	}, nil
}

// ListModelsInStatistics 获取统计模式下的模型列表（分页）
// 复用 ListModelsRequest，通过用户信息和权限相关字段确定统计范围
// 与 ListModels 的区别：统计只关心当前组织或项目下的模型，不包含上级共享模型
func (s *ModelRepoService) ListModelsInStatistics(
	ctx context.Context,
	req *pb.ListModelsRequest,
) (*pb.ListModelsInStatisticsResponse, error) {
	if req == nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "request cannot be empty")
	}
	if req.Header != nil {
		ctx = types.WithHeader(ctx, req.Header)
	} else {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "header is required")
	}

	// 获取用户信息进行基本权限检查
	header, ok := types.HeaderFromContext(ctx)
	if !ok {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "failed to get header from context")
	}

	userID, orgUUID, projectUUID, traceID := types.GetHeaderInfo(header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)

	// 获取管理模式
	inManagementMode := false
	if header.Context != nil {
		inManagementMode = header.Context.GetInManagementMode()
	}

	// 基本权限检查：ListModelsInStatistics 允许 orgUUID 和 projectUUID 为空
	// 管理模式时跳过成员关系检查
	if err := s.checkGetModelStatisticsPermissions(userID, orgUUID, projectUUID, inManagementMode); err != nil {
		return nil, err
	}

	trace.GetLogger(ctx).
		Infof("ListModelsInStatistics: userID=%d, orgID=%s, projectID=%s", userID, orgUUID.String(), projectUUID.String())

	// 协议转换：将 gRPC protobuf 请求转换为内部 API 层请求结构
	// 复用 ListModelsRequest，通过用户信息和权限相关字段确定统计范围，不再需要 scope 和 scope_id 参数
	apiReq := &api.ListModelsRequest{
		// 分页参数
		Paging: convertPBPagingRequestToPB(req.Paging),

		// 查询选项
		IncludeRevisions: req.IncludeRevisions,

		// 过滤条件 - 统一使用多值查询
		Names:          req.Names,
		Types:          ConvertModelTypesToAPI(req.Types),
		States:         req.States,
		Builtin:        req.Builtin,
		Recommended:    req.Recommended,
		ClusterID:      req.ClusterId,
		OrganizationID: req.OrganizationId,
		ProjectID:      req.ProjectId,
		OwnerID:        req.OwnerId,
		CreatorID:      req.CreatorId,
		Frameworks:     req.Frameworks,
		OwnerTypes:     convertOwnerTypesToAPI(req.Ownertypes),
		Languages:      convertPBLanguagesToAPI(req.Languages),
		Usages:         convertPBUsagesToAPI(req.Usages),
		Tags:           req.Tags,
		Categories:     convertPBCategoriesToAPI(req.Categories),
		SystemTags:     req.SystemTags,

		// 用户信息和权限相关字段
		UserInfo:         map[string]string{"id": fmt.Sprintf("%d", userID)},
		CurrentOrgID:     orgUUID.String(),
		CurrentProjectID: projectUUID.String(),
		// VisibleOrgIDs和VisibleProjectIDs将在business层通过auth接口获取
	}

	// 业务处理：调用业务逻辑层进行模型列表查询
	// 业务层负责权限检查、条件构建、数据查询等核心逻辑
	apiResp, err := s.modelBusiness.ListModelsInStatistics(ctx, apiReq)
	if err != nil {
		// 检查是否已经是RPC Error
		if errors.IsRPCError(err) {
			return nil, err
		}
		// 如果不是RPC Error，包装成RPC Error
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"failed to list models in statistics: %v",
			err,
		)
	}

	// 响应转换：将业务层响应转换为 gRPC protobuf 响应格式
	pbModels := make([]*pb.ModelListItem, len(apiResp.Models))
	for i, model := range apiResp.Models {
		pbModels[i] = ConvertAPIModelListItemToPB(model)
	}

	return &pb.ListModelsInStatisticsResponse{
		Paging: convertAPIPagingInfoToPB(apiResp.Paging), // 分页信息
		Models: pbModels,                                 // 模型列表数据
	}, nil
}

// BatchGetModelUnitWithIDs 根据ID列表获取模型和版本信息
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
//   - *api.BatchGetModelUnitWithIDsResponse: 查询结果响应
//   - error: 查询失败时的错误信息
func (s *ModelRepoService) BatchGetModelUnitWithIDs(
	ctx context.Context,
	req *pb.BatchGetModelUnitWithIDsRequest,
) (*pb.BatchGetModelUnitWithIDsResponse, error) {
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

	userID, orgUUID, projectUUID, traceID := types.GetHeaderInfo(header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)

	// 获取管理模式
	inManagementMode := false
	if header.Context != nil {
		inManagementMode = header.Context.GetInManagementMode()
	}

	// 转换UUID为字符串
	orgID := orgUUID.String()
	projectID := projectUUID.String()

	trace.GetLogger(ctx).
		Infof("BatchGetModelUnitWithIDs: userID=%d, orgID=%s, projectID=%s, modelUnitsCount=%d, inManagementMode=%v",
			userID, orgID, projectID, len(req.ModelUnits), inManagementMode)

	// 权限检查：BatchGetModelUnitWithIDs 允许 orgUUID 和 projectUUID 为空
	// 管理模式时跳过成员关系检查
	if err := s.checkBatchGetModelUnitWithIDsPermissions(userID, orgUUID, projectUUID, inManagementMode); err != nil {
		return nil, err
	}

	if len(req.ModelUnits) == 0 {
		return &pb.BatchGetModelUnitWithIDsResponse{
			ModelUnits: make(map[string]*pb.ModelUnitInfo),
			BadIds:     nil,
		}, nil
	}

	// 使用批量转换辅助函数转换和验证请求中的 ModelUnits
	conversionResult := convertPBModelUnitsToAPI(req.ModelUnits)

	// 记录转换失败的警告日志
	if len(conversionResult.BadIDs) > 0 {
		for _, badID := range conversionResult.BadIDs {
			trace.GetLogger(ctx).Warnf("Failed to convert ModelUnit with ID %s: invalid UUID format", badID.String())
		}
	}

	// 构建API请求
	apiReq := &api.BatchGetModelUnitWithIDsRequest{
		ModelUnits: conversionResult.ValidUnits,
	}

	// 调用业务逻辑层
	apiResp, err := s.modelBusiness.BatchGetModelUnitWithIDs(ctx, apiReq)
	if err != nil {
		trace.GetLogger(ctx).Errorf("BatchGetModelUnitWithIDs failed: %v", err)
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
	return &pb.BatchGetModelUnitWithIDsResponse{
		ModelUnits: convertAPIModelUnitInfoMapToPB(apiResp.ModelUnits),
		BadIds:     convertUUIDSliceToStringSlice(conversionResult.BadIDs),
	}, nil
}

// DeleteWithScope 根据作用域删除模型
// 这是一个通用的删除接口，支持按平台、组织、项目作用域删除模型
//
// 业务流程:
// 1. 参数验证 - 验证请求参数的完整性和有效性
// 2. 权限校验 - 检查用户是否有权限执行删除操作
// 3. 协议转换 - 将 gRPC protobuf 请求转换为内部 API 层请求
// 4. 业务处理 - 调用业务逻辑层进行模型删除
// 5. 响应转换 - 将业务层响应转换为 gRPC protobuf 响应
//
// 支持的删除模式:
// - 删除指定作用域下的所有模型（is_remove_member=false）
// - 删除指定用户在指定作用域下的模型（is_remove_member=true）
//
// 参数:
//   - ctx: 请求上下文，包含用户认证信息和超时控制
//   - req: gRPC 删除模型请求，包含作用域信息和删除模式
//
// 返回:
//   - *common.BooleanResponse: 删除结果响应
//   - error: 删除失败时的错误信息
func (s *ModelRepoService) DeleteWithScope(
	ctx context.Context,
	req *common.DeleteWithScopeRequest,
) (*common.BooleanResponse, error) {
	// 参数验证
	if err := s.validateDeleteWithScopeRequest(req); err != nil {
		return nil, err
	}

	// 将请求头写入上下文，供权限检查和业务层使用
	if req.Header != nil {
		ctx = types.WithHeader(ctx, req.Header)
	} else {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "header is required")
	}

	// 权限校验（内部会从 context 读取 header 并验证）
	if err := s.checkDeleteWithScopePermissions(ctx); err != nil {
		return nil, err
	}

	// 构建business层参数
	ownerType, organizationID, projectID, userID, err := s.buildDeleteWithScopeParams(ctx, req)
	if err != nil {
		return nil, err
	}

	// 调用business层
	success, err := s.executeDeleteWithScope(ctx, ownerType, organizationID, projectID, req.IsRemoveMember, userID)
	if err != nil {
		return nil, err
	}

	// 响应转换
	return s.buildDeleteWithScopeResponse(ctx, success), nil
}

// validateDeleteWithScopeRequest 验证删除请求参数
func (s *ModelRepoService) validateDeleteWithScopeRequest(req *common.DeleteWithScopeRequest) error {
	if req == nil {
		return errors.NewRPCErrorf(codes.InvalidArguments, "request cannot be empty")
	}

	// scope_type只能是platform / organization / project
	if req.ScopeType != common.ScopeType_SCOPE_PLATFORM &&
		req.ScopeType != common.ScopeType_SCOPE_ORGANIZATION &&
		req.ScopeType != common.ScopeType_SCOPE_PROJECT {
		return errors.NewRPCErrorf(
			codes.InvalidArguments,
			"scope_type must be platform, organization, or project for model delete",
		)
	}

	// 如果is_remove_member是false，scope_type不可以是platform
	if !req.IsRemoveMember && req.ScopeType == common.ScopeType_SCOPE_PLATFORM {
		return errors.NewRPCErrorf(
			codes.InvalidArguments,
			"scope_type cannot be platform when is_remove_member is false for model delete",
		)
	}

	// 如果is_remove_member是true，user_id必须提供
	if req.IsRemoveMember && req.UserId <= 0 {
		return errors.NewRPCErrorf(
			codes.InvalidArguments,
			"user_id is required when is_remove_member is true for model delete",
		)
	}

	return nil
}

// buildDeleteWithScopeParams 构建删除参数
func (s *ModelRepoService) buildDeleteWithScopeParams(
	ctx context.Context,
	req *common.DeleteWithScopeRequest,
) (ownerType types.OwnerType, organizationID *types.UUID, projectID *types.UUID, userID *int64, err error) {
	switch req.ScopeType {
	case common.ScopeType_SCOPE_PLATFORM:
		ownerType = types.OwnerTypePlatform
		trace.GetLogger(ctx).Debugf("buildDeleteWithScopeParams: set ownerType to PLATFORM")
	case common.ScopeType_SCOPE_ORGANIZATION:
		ownerType = types.OwnerTypeOrganization
		trace.GetLogger(ctx).Debugf("buildDeleteWithScopeParams: set ownerType to ORGANIZATION")
		orgUUID, err := types.ParseUUID(req.ScopeId)
		if err != nil {
			return 0, nil, nil, nil, errors.NewRPCErrorf(
				codes.InvalidArguments,
				"invalid organization ID format: %v",
				err,
			)
		}
		organizationID = &orgUUID
		trace.GetLogger(ctx).Debugf("buildDeleteWithScopeParams: parsed organizationID=%s", organizationID.String())
	case common.ScopeType_SCOPE_PROJECT:
		ownerType = types.OwnerTypeProject
		trace.GetLogger(ctx).Debugf("buildDeleteWithScopeParams: set ownerType to PROJECT")
		projectUUID, err := types.ParseUUID(req.ScopeId)
		if err != nil {
			return 0, nil, nil, nil, errors.NewRPCErrorf(codes.InvalidArguments, "invalid project ID format: %v", err)
		}
		projectID = &projectUUID
		trace.GetLogger(ctx).Debugf("buildDeleteWithScopeParams: parsed projectID=%s", projectID.String())
	}

	// 如果is_remove_member是true，传入user_id
	if req.IsRemoveMember {
		userID = &req.UserId
		trace.GetLogger(ctx).Debugf("buildDeleteWithScopeParams: set userID=%d", *userID)
	}

	return ownerType, organizationID, projectID, userID, nil
}

// executeDeleteWithScope 执行删除操作
func (s *ModelRepoService) executeDeleteWithScope(
	ctx context.Context,
	ownerType types.OwnerType,
	organizationID *types.UUID,
	projectID *types.UUID,
	isRemoveMember bool,
	userID *int64,
) (bool, error) {
	success, err := s.modelBusiness.DeleteWithScope(
		ctx,
		ownerType,
		organizationID,
		projectID,
		isRemoveMember,
		userID,
	)
	if err != nil {
		// 检查是否已经是RPC Error
		if errors.IsRPCError(err) {
			return false, err
		}
		// 如果不是RPC Error，包装成RPC Error
		return false, errors.NewRPCErrorf(
			codes.ModelRepoModelDeleteFailed,
			"failed to delete models with scope: %v",
			err,
		)
	}

	return success, nil
}

// buildDeleteWithScopeResponse 构建删除响应
func (s *ModelRepoService) buildDeleteWithScopeResponse(ctx context.Context, success bool) *common.BooleanResponse {
	trace.GetLogger(ctx).Infof("buildDeleteWithScopeResponse: deletion completed, success=%t", success)
	return &common.BooleanResponse{
		Pass: success,
	}
}

// ==================== 权限检查方法 ====================

// checkListModelsPermissions 检查 ListModels 权限
// ListModels 允许 orgUUID 和 projectUUID 为空，但需要检查用户是否加入了相应的组织和项目
// 管理模式时跳过成员关系检查
func (s *ModelRepoService) checkListModelsPermissions(
	userID int64,
	orgUUID, projectUUID types.UUID,
	inManagementMode bool,
) error {
	return s.checkUserMembership(userID, orgUUID, projectUUID, inManagementMode, false)
}

// checkCreateModelPermissions 检查 CreateModel 权限
// CreateModel 需要 orgUUID 和 projectUUID 都不为空，检查用户是否加入了相应的组织和项目
// 该接口需要组织/项目活跃，因此 failOnNonActive 设置为 true
// 管理模式下禁止创建模型，避免管理员绕过成员检查后落入配额逻辑并返回误导性的配额错误
func (s *ModelRepoService) checkCreateModelPermissions(
	userID int64,
	orgUUID, projectUUID types.UUID,
	inManagementMode bool,
) error {
	if inManagementMode {
		return errors.NewRPCErrorf(
			codes.PermissionDenied,
			"creating models is not allowed in management mode",
		)
	}
	return s.checkUserMembership(userID, orgUUID, projectUUID, inManagementMode, true)
}

// checkBatchDeleteModelsPermissions 检查 BatchDeleteModels 权限
// BatchDeleteModels 需要 orgUUID 和 projectUUID 都不为空
// 管理模式时跳过成员关系检查
func (s *ModelRepoService) checkBatchDeleteModelsPermissions(
	userID int64,
	orgUUID, projectUUID types.UUID,
	inManagementMode bool,
) error {
	return s.checkUserMembership(userID, orgUUID, projectUUID, inManagementMode, false)
}

// checkGetModelPermissions 检查 GetModel 权限
// GetModel 允许 orgUUID 和 projectUUID 为空
// 因为查看平台级或组织级共享模型时，可能不需要项目ID或组织ID
// 业务层会根据模型类型进行更细粒度的权限检查
// 管理模式时跳过成员关系检查
func (s *ModelRepoService) checkGetModelPermissions(
	userID int64,
	orgUUID, projectUUID types.UUID,
	inManagementMode bool,
) error {
	return s.checkUserMembership(userID, orgUUID, projectUUID, inManagementMode, false)
}

// checkUpdateModelPermissions 检查 UpdateModel 权限
// UpdateModel 需要 orgUUID 和 projectUUID 都不为空
// 该接口需要组织/项目活跃，因此 failOnNonActive 设置为 true
func (s *ModelRepoService) checkUpdateModelPermissions(
	userID int64,
	orgUUID, projectUUID types.UUID,
	inManagementMode bool,
) error {
	return s.checkUserMembership(userID, orgUUID, projectUUID, inManagementMode, true)
}

// checkSetModelRecommendPermissions 检查 SetModelRecommend 权限
// SetModelRecommend 需要检查用户是否为平台管理员，且必须在管理模式下
func (s *ModelRepoService) checkSetModelRecommendPermissions(
	ctx context.Context,
	userID int64,
	inManagementMode bool,
) error {
	// 检查 userID 不可为空
	if userID <= 0 {
		return errors.NewRPCErrorf(codes.InvalidArguments, "userID cannot be empty")
	}

	// 检查是否在管理模式下
	if !inManagementMode {
		return errors.NewRPCErrorf(
			codes.PermissionDenied,
			"model recommendation can only be set in management mode",
		)
	}

	// 检查用户是否为平台管理员
	isAdminUser, err := s.authClient.IsPlatformAdmin(ctx, userID)
	if err != nil {
		return errors.NewRPCErrorf(codes.UnknownInternalError, "failed to check admin permission: %v", err)
	}
	if !isAdminUser {
		return errors.NewRPCErrorf(
			codes.PermissionDenied,
			"only platform administrators can set model recommend status",
		)
	}

	return nil
}

// checkGetModelStatisticsPermissions 检查 GetModelStatistics 权限
// GetModelStatistics 允许 orgUUID 和 projectUUID 为空
// 管理模式时跳过成员关系检查
func (s *ModelRepoService) checkGetModelStatisticsPermissions(
	userID int64,
	orgUUID, projectUUID types.UUID,
	inManagementMode bool,
) error {
	return s.checkUserMembership(userID, orgUUID, projectUUID, inManagementMode, false)
}

// checkBatchGetModelUnitWithIDsPermissions 检查 BatchGetModelUnitWithIDs 权限
// BatchGetModelUnitWithIDs 允许 orgUUID 和 projectUUID 为空
// 管理模式时跳过成员关系检查
func (s *ModelRepoService) checkBatchGetModelUnitWithIDsPermissions(
	userID int64,
	orgUUID, projectUUID types.UUID,
	inManagementMode bool,
) error {
	return s.checkUserMembership(userID, orgUUID, projectUUID, inManagementMode, false)
}

// checkDeleteWithScopePermissions 检查 DeleteWithScope 权限
// DeleteWithScope 允许 service token 或 global admin 访问
// 用于系统级资源清理操作，管理员也可能需要清理废弃的组织/项目
func (s *ModelRepoService) checkDeleteWithScopePermissions(ctx context.Context) error {
	return s.checkServiceTokenOrGlobalAdmin(ctx, "DeleteWithScope")
}

// CheckModelAccessPermission 检查用户是否有模型访问权限
// 只检查模型归属和权限,不检查用户 membership 和组织项目是否 active
// 这个接口的 header 里没有 org id 或 project id
func (s *ModelRepoService) CheckModelAccessPermission(
	ctx context.Context,
	req *pb.CheckModelAccessPermissionRequest,
) (*pb.CheckModelAccessPermissionResponse, error) {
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

	// 第二步：获取用户信息
	header, ok := types.HeaderFromContext(ctx)
	if !ok {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "failed to get header from context")
	}

	userID, _, _, traceID := types.GetHeaderInfo(header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)

	if userID <= 0 {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "user id is required")
	}

	if req.ModelId == "" {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "model id is required")
	}

	trace.GetLogger(ctx).Infof("CheckModelAccessPermission: userID=%d, modelID=%s", userID, req.ModelId)

	// 第三步：协议转换
	// 将 gRPC protobuf 请求转换为内部 API 层请求结构
	apiReq := &api.CheckModelAccessPermissionRequest{
		ModelIdentifier: api.ModelIdentifier{
			ModelID: req.ModelId,
		},
	}
	// 如果提供了 revision_id，添加到请求中
	if req.RevisionId != nil && *req.RevisionId != "" {
		apiReq.RevisionID = *req.RevisionId
	}

	// 第四步：业务处理
	// 调用业务逻辑层进行模型访问权限检查
	resp, err := s.modelBusiness.CheckModelAccessPermission(ctx, apiReq)
	if err != nil {
		// 检查是否已经是RPC Error
		if errors.IsRPCError(err) {
			return nil, err
		}
		// 如果不是RPC Error，包装成RPC Error
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"failed to check model access permission: %v",
			err,
		)
	}

	// 第五步：响应转换
	// 将业务层响应转换为 gRPC protobuf 响应格式
	pbResp := &pb.CheckModelAccessPermissionResponse{
		HasPermission: resp.HasPermission,
	}

	// 如果有拒绝原因，添加到响应中
	if resp.DenialReason != nil {
		pbResp.DenialReason = convertAPIDenialReasonToPB(resp.DenialReason)
	}

	// 只有在有权限时才返回模型归属信息，避免信息泄露
	if resp.HasPermission {
		pbResp.OwnerType = convertAPIOwnerTypeToPB(resp.OwnerType)

		// 直接赋值三个 id，因为存入时就是按 type 存的
		if resp.OrganizationID != nil {
			pbResp.OrganizationId = resp.OrganizationID
		}
		if resp.ProjectID != nil {
			pbResp.ProjectId = resp.ProjectID
		}
		if resp.UserID != nil {
			pbResp.UserId = resp.UserID
		}
	}

	return pbResp, nil
}
