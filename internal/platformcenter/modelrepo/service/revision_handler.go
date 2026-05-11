package service

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/common/util"
	authinternalapi "gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/internalapi"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/api"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/modelrepo"

	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// ListModelRevisions 获取指定模型的所有版本列表
// 这是模型版本管理的核心查询接口，支持分页查询指定模型的所有版本
//
// 业务流程:
// 1. 参数验证 - 验证请求参数的完整性和有效性
// 2. 协议转换 - 将 gRPC protobuf 请求转换为内部 API 层请求
// 3. 业务处理 - 调用业务逻辑层进行模型版本列表查询
// 4. 响应转换 - 将业务层响应转换为 gRPC protobuf 响应
//
// 参数:
//   - ctx: 请求上下文，包含用户认证信息和超时控制
//   - req: gRPC 查询模型版本列表请求，包含模型ID和分页参数
//
// 返回:
//   - *pb.ListModelRevisionsResponse: 查询成功响应，包含版本列表和分页信息
//   - error: 查询失败时的错误信息
func (s *ModelRepoService) ListModelRevisions(
	ctx context.Context,
	req *pb.ListModelRevisionsRequest,
) (*pb.ListModelRevisionsResponse, error) {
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

	// 转换UUID为字符串
	orgID := orgUUID.String()
	projectID := projectUUID.String()

	trace.GetLogger(ctx).Infof("ListModelRevisions: userID=%d, orgID=%s, projectID=%s, modelID=%s, inManagementMode=%v",
		userID, orgID, projectID, req.ModelId, inManagementMode)

	// 第三步：基本权限检查
	// 非管理模式时允许 orgUUID 和 projectUUID 为空（可能是平台或组织级别）
	// 管理模式时跳过成员关系检查
	if err := s.checkListModelRevisionsPermissions(userID, orgUUID, projectUUID, inManagementMode); err != nil {
		return nil, err
	}

	// 第四步：协议转换
	// 将 gRPC protobuf 请求转换为内部 API 层请求结构
	// 这一层转换隔离了外部协议和内部实现，提供了更好的可维护性
	apiReq := &api.ListModelRevisionsRequest{
		ModelID: req.ModelId,
		Paging:  req.Paging,
	}

	// 第五步：业务处理
	// 调用业务逻辑层进行模型版本列表查询
	// 业务层负责条件构建、分页处理、数据查询等核心逻辑
	apiResp, err := s.revisionBusiness.ListModelRevisions(ctx, apiReq)
	if err != nil {
		// 检查是否已经是RPC Error
		if errors.IsRPCError(err) {
			return nil, err
		}
		// 如果不是RPC Error，包装成RPC Error
		return nil, errors.NewRPCErrorf(codes.ModelRepoRevisionListFailed, "failed to list model revisions: %v", err)
	}

	// 第六步：响应转换
	// 将业务层响应转换为 gRPC protobuf 响应格式
	pbRevisions := make([]*pb.ModelRevision, len(apiResp.Revisions))
	for i, revision := range apiResp.Revisions {
		// 转换时间戳
		createdAt := timestamppb.New(revision.CreatedAt)
		updatedAt := timestamppb.New(revision.UpdatedAt)
		var availableAt *timestamppb.Timestamp
		if revision.AvailableAt != nil {
			availableAt = timestamppb.New(*revision.AvailableAt)
		}

		// 转换files和extra_info为structpb
		filesStruct, _ := structpb.NewStruct(revision.Files)
		extraInfoStruct, _ := structpb.NewStruct(revision.ExtraInfo)

		pbRevisions[i] = &pb.ModelRevision{
			Id:                  revision.ID,
			Name:                revision.Name,
			ModelId:             revision.ModelID,
			Description:         revision.Description,
			CreatedAt:           createdAt,
			AvailableAt:         availableAt,
			UpdatedAt:           updatedAt,
			State:               convertAPIRevisionStateToPB(revision.State),
			ImportMethod:        convertAPIImportMethodToPB(revision.ImportMethod),
			SourceId:            revision.SourceID,
			FileMountPath:       revision.FileMountPath,
			SaveasStoragePath:   revision.SaveAsStoragePath,
			Readme:              revision.Readme,
			Files:               filesStruct,
			TotalSize:           revision.TotalSize,
			UploadEstimatedSize: revision.UploadEstimatedSize,
			UploadModelId:       revision.UploadModelID,
			ExtraInfo:           extraInfoStruct,
		}
	}

	return &pb.ListModelRevisionsResponse{
		Paging:    apiResp.Paging,
		Revisions: pbRevisions,
	}, nil
}

// CreateModelRevision 为指定模型创建新版本
// 这是模型版本管理的核心创建接口，支持多种导入方式创建新版本
//
// 业务流程:
// 1. 参数验证 - 验证请求参数的完整性和有效性
// 2. 协议转换 - 将 gRPC protobuf 请求转换为内部 API 层请求
// 3. 业务处理 - 调用业务逻辑层进行版本创建和导入处理
// 4. 响应转换 - 将业务层响应转换为 gRPC protobuf 响应
//
// 支持的导入方式:
// - DOWNLOAD: 从外部平台（如 HuggingFace、ModelScope）下载模型
// - MANUAL_UPLOAD: 手动复制已有文件到指定路径
// - SAVE_AS: 将现有模型另存为新版本
//
// 参数:
//   - ctx: 请求上下文，包含用户认证信息和超时控制
//   - req: gRPC 创建模型版本请求，包含模型ID和版本信息
//
// 返回:
//   - *pb.CreateModelRevisionResponse: 创建成功响应，包含新创建的版本ID
//   - error: 创建失败时的错误信息
func (s *ModelRepoService) CreateModelRevision(
	ctx context.Context,
	req *pb.CreateModelRevisionRequest,
) (*pb.CreateModelRevisionResponse, error) {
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

	// 转换UUID为字符串
	orgID := orgUUID.String()
	projectID := projectUUID.String()

	trace.GetLogger(ctx).
		Infof("CreateModelRevision: userID=%d, orgID=%s, projectID=%s, modelID=%s, revisionName=%s, inManagementMode=%v",
			userID, orgID, projectID, req.ModelId, req.RevisionInfo.Name, inManagementMode)

	// 第三步：基本权限检查
	// CreateModelRevision 需要 orgUUID 和 projectUUID 都不为空
	// 管理模式（代管）下不允许创建版本（含 CreateModel 触发的首个版本）
	if err := s.checkCreateModelRevisionPermissions(userID, orgUUID, projectUUID, inManagementMode); err != nil {
		return nil, err
	}

	// 第四步：协议转换
	// 将 gRPC protobuf 请求转换为内部 API 层请求结构
	// 这一层转换隔离了外部协议和内部实现，提供了更好的可维护性
	var descPtr *string
	if req.RevisionInfo.Description != nil {
		descPtr = req.RevisionInfo.Description
	}
	apiReq := &api.CreateModelRevisionRequest{
		ModelID: req.ModelId,
		Revision: &api.RevisionInfo{
			Name:         req.RevisionInfo.Name,
			Description:  descPtr,
			ImportMethod: convertPBImportMethodToAPI(req.RevisionInfo.ImportMethod),
			// FileMountPath字段已删除，由服务端自动生成
			Readme:              req.RevisionInfo.Readme,
			ExtraInfo:           req.RevisionInfo.ExtraInfo.AsMap(),
			SourceVersion:       req.RevisionInfo.SourceVersion,
			SaveAsStoragePath:   req.RevisionInfo.SaveasStoragePath,
			UploadEstimatedSize: req.RevisionInfo.UploadEstimatedSize,
			UploadModelID:       req.RevisionInfo.UploadModelId,
		},
	}

	// API层验证：根据导入方式验证版本信息
	if err := api.ValidateRevisionInfoByImportMethod(apiReq.Revision); err != nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "revision validation failed: %v", err)
	}

	// 第五步：业务处理
	// 调用业务逻辑层进行版本创建和导入处理
	// 业务层负责数据验证、事务管理、数据持久化等核心逻辑
	apiResp, err := s.revisionBusiness.CreateModelRevision(ctx, apiReq)
	if err != nil {
		// 检查是否已经是RPC Error
		if errors.IsRPCError(err) {
			return nil, err
		}
		// 如果不是RPC Error，包装成RPC Error
		return nil, errors.NewRPCErrorf(codes.ModelRepoRevisionCreateFailed, "failed to create model revision: %v", err)
	}

	// 第六步：响应转换
	// 将业务层响应转换为 gRPC protobuf 响应格式
	pbResp := &pb.CreateModelRevisionResponse{
		RevisionId: apiResp.RevisionID,
	}
	// 如果包含工单ID，设置工单ID字段
	if apiResp.TicketID != nil {
		pbResp.TicketId = apiResp.TicketID
	}

	return pbResp, nil
}

// RedownloadRevision 重新下载版本
// 重新触发指定模型版本的下载流程，适用于下载失败或需要更新的场景
//
// 业务流程:
// 1. 参数验证 - 验证请求参数的完整性和有效性
// 2. 协议转换 - 将 gRPC protobuf 请求转换为内部 API 层请求
// 3. 业务处理 - 调用业务逻辑层重新触发下载流程
// 4. 响应转换 - 返回操作结果
//
// 参数:
//   - ctx: 请求上下文，包含用户认证信息和超时控制
//   - req: gRPC 重新下载版本请求，包含模型ID和版本ID
//
// 返回:
//   - *common.SuccessResponse: 操作成功响应
//   - error: 操作失败时的错误信息
func (s *ModelRepoService) RedownloadRevision(
	ctx context.Context,
	req *pb.RedownloadRevisionRequest,
) (*common.SuccessResponse, error) {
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

	// 转换UUID为字符串
	orgID := orgUUID.String()
	projectID := projectUUID.String()

	trace.GetLogger(ctx).
		Infof("RedownloadRevision: userID=%d, orgID=%s, projectID=%s, modelID=%s, revisionID=%s, inManagementMode=%v",
			userID, orgID, projectID, req.ModelId, req.RevisionId, inManagementMode)

	// 第三步：基本权限检查
	// RedownloadRevision 需要 orgUUID 和 projectUUID 都不为空
	// 管理模式时跳过成员关系检查
	if err := s.checkRedownloadRevisionPermissions(userID, orgUUID, projectUUID, inManagementMode); err != nil {
		return nil, err
	}

	// 第四步：协议转换
	// 将 gRPC protobuf 请求转换为内部 API 层请求结构
	apiReq := &api.RedownloadRevisionRequest{
		ModelRevisionIdentifier: api.ModelRevisionIdentifier{ModelID: req.ModelId, RevisionID: req.RevisionId},
	}

	// 第五步：业务处理
	// 调用业务逻辑层重新触发版本下载流程
	err := s.revisionBusiness.RedownloadRevision(ctx, apiReq)
	if err != nil {
		// 检查是否已经是RPC Error
		if errors.IsRPCError(err) {
			return nil, err
		}
		// 如果不是RPC Error，包装成RPC Error
		return nil, errors.NewRPCErrorf(codes.ModelRepoRevisionDownloadFailed, "failed to redownload revision: %v", err)
	}

	// 第六步：响应转换
	// 返回操作成功响应
	return &common.SuccessResponse{}, nil
}

// GetModelRevision 获取模型版本详情
// 根据模型ID和版本ID获取指定版本的详细信息，包括版本元数据、状态、文件信息等
//
// 业务流程:
// 1. 参数验证 - 验证请求参数的完整性和有效性
// 2. 权限检查 - 验证用户对指定模型的读取权限
// 3. 协议转换 - 将 gRPC protobuf 请求转换为内部 API 层请求
// 4. 业务处理 - 调用业务逻辑层获取版本详情
// 5. 响应转换 - 将业务层响应转换为 gRPC protobuf 响应格式
//
// 参数:
//   - ctx: 请求上下文，包含用户认证信息和超时控制
//   - req: gRPC 获取模型版本请求，包含模型ID和版本ID
//
// 返回:
//   - *pb.GetModelRevisionResponse: 模型版本详情响应
//   - error: 操作失败时的错误信息
func (s *ModelRepoService) GetModelRevision(
	ctx context.Context,
	req *pb.GetModelRevisionRequest,
) (*pb.GetModelRevisionResponse, error) {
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

	// 转换UUID为字符串
	orgID := orgUUID.String()
	projectID := projectUUID.String()

	trace.GetLogger(ctx).
		Infof("GetModelRevision: userID=%d, orgID=%s, projectID=%s, modelID=%s, revisionID=%s, inManagementMode=%v",
			userID, orgID, projectID, req.ModelId, req.RevisionId, inManagementMode)

	// 第三步：基本权限检查
	// 非管理模式时允许 orgUUID 和 projectUUID 为空（可能是平台或组织级别）
	// 管理模式时跳过成员关系检查
	if err := s.checkGetModelRevisionPermissions(userID, orgUUID, projectUUID, inManagementMode); err != nil {
		return nil, err
	}

	// 第四步：协议转换
	// 将 gRPC protobuf 请求转换为内部 API 层请求结构
	// 这一层转换隔离了外部协议和内部实现，提供了更好的可维护性

	apiReq := &api.GetModelRevisionRequest{
		ModelRevisionIdentifier: api.ModelRevisionIdentifier{ModelID: req.ModelId, RevisionID: req.RevisionId},
	}

	// 第五步：业务处理
	// 调用业务逻辑层获取模型版本详情
	// 业务层负责数据查询、数据转换等核心逻辑
	apiResp, err := s.revisionBusiness.GetModelRevision(ctx, apiReq)
	if err != nil {
		// 检查是否已经是RPC Error
		if errors.IsRPCError(err) {
			return nil, err
		}
		// 如果不是RPC Error，包装成RPC Error
		return nil, errors.NewRPCErrorf(codes.ModelRepoRevisionGetFailed, "failed to get model revision: %v", err)
	}

	// 第六步：响应转换
	// 将业务层响应转换为 gRPC protobuf 响应格式
	rev := apiResp.Revision
	var availableAt *timestamppb.Timestamp
	if rev.AvailableAt != nil {
		availableAt = timestamppb.New(*rev.AvailableAt)
	}
	filesStruct, _ := structpb.NewStruct(rev.Files)
	extraInfoStruct, _ := structpb.NewStruct(rev.ExtraInfo)
	confStruct, _ := structpb.NewStruct(rev.Conf)
	pbRev := &pb.ModelRevision{
		Id:                  rev.ID,
		Name:                rev.Name,
		ModelId:             rev.ModelID,
		Description:         rev.Description,
		CreatedAt:           timestamppb.New(rev.CreatedAt),
		AvailableAt:         availableAt,
		UpdatedAt:           timestamppb.New(rev.UpdatedAt),
		State:               convertAPIRevisionStateToPB(rev.State),
		ImportMethod:        convertAPIImportMethodToPB(rev.ImportMethod),
		SourceId:            rev.SourceID,
		FileMountPath:       rev.FileMountPath,
		SaveasStoragePath:   rev.SaveAsStoragePath,
		Readme:              rev.Readme,
		Files:               filesStruct,
		ExtraInfo:           extraInfoStruct,
		Conf:                confStruct,
		TotalSize:           rev.TotalSize,
		UploadEstimatedSize: rev.UploadEstimatedSize,
		UploadModelId:       rev.UploadModelID,
	}
	return &pb.GetModelRevisionResponse{Revision: pbRev}, nil
}

// GetModelRevisionDownloadProgress 获取模型版本下载进度
// 根据模型ID和版本ID获取指定版本的下载进度信息
//
// 业务流程:
// 1. 参数验证 - 验证请求参数的完整性和有效性
// 2. 权限检查 - 验证用户对指定模型的读取权限
// 3. 协议转换 - 将 gRPC protobuf 请求转换为内部 API 层请求
// 4. 业务处理 - 调用业务逻辑层获取下载进度
// 5. 响应转换 - 将业务层响应转换为 gRPC protobuf 响应格式
//
// 参数:
//   - ctx: 请求上下文，包含用户认证信息和超时控制
//   - req: gRPC 获取下载进度请求，包含模型ID和版本ID
//
// 返回:
//   - *pb.GetModelRevisionDownloadProgressResponse: 下载进度响应
//   - error: 操作失败时的错误信息
func (s *ModelRepoService) GetModelRevisionDownloadProgress(
	ctx context.Context,
	req *pb.GetModelRevisionDownloadProgressRequest,
) (*pb.GetModelRevisionDownloadProgressResponse, error) {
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

	// 转换UUID为字符串
	orgID := orgUUID.String()
	projectID := projectUUID.String()

	trace.GetLogger(ctx).
		Infof("GetModelRevisionDownloadProgress: userID=%d, orgID=%s, projectID=%s, modelID=%s, revisionID=%s, inManagementMode=%v",
			userID, orgID, projectID, req.ModelId, req.RevisionId, inManagementMode)

	// 第三步：基本权限检查
	// 非管理模式时允许 orgUUID 和 projectUUID 为空（可能是平台或组织级别）
	// 管理模式时跳过成员关系检查
	// 使用与 GetModelRevision 相同的权限检查
	if err := s.checkGetModelRevisionPermissions(userID, orgUUID, projectUUID, inManagementMode); err != nil {
		return nil, err
	}

	// 第四步：协议转换
	// 将 gRPC protobuf 请求转换为内部 API 层请求结构
	apiReq := &api.GetModelRevisionDownloadProgressRequest{
		ModelRevisionIdentifier: api.ModelRevisionIdentifier{ModelID: req.ModelId, RevisionID: req.RevisionId},
	}

	// 第五步：业务处理
	// 调用业务逻辑层获取下载进度
	apiResp, err := s.revisionBusiness.GetModelRevisionDownloadProgress(ctx, apiReq)
	if err != nil {
		// 检查是否已经是RPC Error
		if errors.IsRPCError(err) {
			return nil, err
		}
		// 如果不是RPC Error，包装成RPC Error
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoRevisionDownloadProgressFailed,
			"failed to get download progress: %v",
			err,
		)
	}

	// 第六步：响应转换
	// 将业务层响应转换为 gRPC protobuf 响应格式
	return &pb.GetModelRevisionDownloadProgressResponse{
		Progress:    apiResp.Progress,
		CurrentSize: apiResp.CurrentSize,
		TotalSize:   apiResp.TotalSize,
	}, nil
}

// BatchDeleteModelRevisions 批量删除模型版本
// 批量删除指定模型的多个版本，支持部分成功的场景，返回删除失败的版本信息
//
// 业务流程:
// 1. 参数验证 - 验证请求参数的完整性和有效性
// 2. 权限检查 - 验证用户对指定模型的删除权限
// 3. 协议转换 - 将 gRPC protobuf 请求转换为内部 API 层请求
// 4. 业务处理 - 调用业务逻辑层进行批量删除操作
// 5. 响应转换 - 将业务层响应转换为 gRPC protobuf 响应格式
//
// 特性:
// - 支持批量操作，提高删除效率
// - 部分成功机制：即使某些版本删除失败，其他版本仍可成功删除
// - 详细的失败信息：返回每个失败版本的具体错误原因
// - 事务安全：确保数据一致性
//
// 参数:
//   - ctx: 请求上下文，包含用户认证信息和超时控制
//   - req: gRPC 批量删除模型版本请求，包含模型ID和版本ID列表
//
// 返回:
//   - *pb.BatchDeleteModelRevisionsResponse: 批量删除响应，包含成功标志和失败详情
//   - error: 操作失败时的错误信息
func (s *ModelRepoService) BatchDeleteModelRevisions(
	ctx context.Context,
	req *pb.BatchDeleteModelRevisionsRequest,
) (*pb.BatchDeleteModelRevisionsResponse, error) {
	if req == nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "request is nil")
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
		Infof("BatchDeleteModelRevisions: userID=%d, orgID=%s, projectID=%s, modelID=%s, revisionCount=%d, inManagementMode=%v",
			userID, orgID, projectID, req.ModelId, len(req.RevisionIds), inManagementMode)

	// 删除模型不需要检查组织和项目状态是不是active

	// 权限检查：BatchDeleteModelRevisions 需要 orgUUID 和 projectUUID 都不为空
	// 管理模式时跳过成员关系检查
	if err := s.checkBatchDeleteModelRevisionsPermissions(userID, orgUUID, projectUUID, inManagementMode); err != nil {
		return nil, err
	}

	apiReq := &api.BatchDeleteModelRevisionsRequest{
		ModelID:     req.ModelId,
		RevisionIDs: req.RevisionIds,
		Force:       req.Force,
	}
	apiResp, err := s.revisionBusiness.BatchDeleteModelRevisions(ctx, apiReq)
	if err != nil {
		// 检查是否已经是RPC Error
		if errors.IsRPCError(err) {
			return nil, err
		}
		// 如果不是RPC Error，包装成RPC Error
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoRevisionDeleteFailed,
			"failed to batch delete model revisions: %v",
			err,
		)
	}
	pbFailures := make([]*pb.DeleteFailureItem, len(apiResp.Failures))
	for i, f := range apiResp.Failures {
		pbFailures[i] = &pb.DeleteFailureItem{
			Id:           f.ID,
			ErrorMessage: f.ErrorMessage,
			ErrorCode:    f.ErrorCode,
		}
	}
	return &pb.BatchDeleteModelRevisionsResponse{AllSuccess: apiResp.AllSuccess, Failures: pbFailures}, nil
}

// ShareModelRevision 分享模型版本
// 将指定的模型版本分享到不同的范围（组织、项目或公开），创建新的模型和版本副本
//
// 业务流程:
// 1. 参数验证 - 验证请求参数的完整性和有效性
// 2. 权限检查 - 验证用户对指定模型的分享权限
// 3. 协议转换 - 将 gRPC protobuf 请求转换为内部 API 层请求
// 4. 业务处理 - 调用业务逻辑层进行模型版本分享操作
// 5. 响应转换 - 将业务层响应转换为 gRPC protobuf 响应格式
//
// 分享机制:
// - 支持多种分享范围：组织内分享、项目内分享、公开分享
// - 创建新模型：在目标范围内创建新的模型实体
// - 版本复制：将原版本的内容和元数据复制到新模型下
// - 权限隔离：分享后的模型具有独立的权限管理
//
// 支持的分享范围:
// - ORGANIZATION: 分享到指定组织
// - PROJECT: 分享到指定项目
// - PUBLIC: 公开分享
//
// 参数:
//   - ctx: 请求上下文，包含用户认证信息和超时控制
//   - req: gRPC 分享模型版本请求，包含原模型版本标识、分享范围和新模型信息
//
// 返回:
//   - *pb.ShareModelRevisionResponse: 分享成功响应，包含新创建的模型ID和版本ID
//   - error: 分享失败时的错误信息
//
//nolint:gocyclo,funlen // 函数包含复杂的模型版本分享逻辑，包括权限检查和分享处理，复杂度较高但逻辑清晰
func (s *ModelRepoService) ShareModelRevision(
	ctx context.Context,
	req *pb.ShareModelRevisionRequest,
) (*pb.ShareModelRevisionResponse, error) {
	if req == nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "request is nil")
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
		Infof("ShareModelRevision: userID=%d, orgID=%s, projectID=%s, modelID=%s, revisionID=%s, shareScope=%v, inManagementMode=%v",
			userID, orgID, projectID, req.ModelId, req.RevisionId, req.ShareScope, inManagementMode)

	// 分享源区域的权限检查：ShareModelRevision 允许 projectUUID 为空
	// 对于平台模型（orgUUID 和 projectUUID 都为空），跳过此检查
	// 因为平台模型不需要组织或项目上下文，权限检查在业务层完成
	// 管理模式时跳过成员关系检查
	if !orgUUID.IsEmpty() || !projectUUID.IsEmpty() {
		if err := s.checkShareModelRevisionSourcePermissions(userID, orgUUID, projectUUID, inManagementMode); err != nil {
			return nil, err
		}
	}

	// 1) 原模型/版本标识
	modelID := req.ModelId
	revisionID := req.RevisionId

	// 2) 分享范围（share_scope / scope_id / description）
	shareScope := req.ShareScope
	var scopeIDPtr *string
	if req.ScopeId != "" {
		sid := req.ScopeId
		scopeIDPtr = &sid
	}
	var descPtr *string
	if req.Description != nil {
		descPtr = req.Description
	}

	// 分享目标区域的权限检查
	// 根据shareScope的取值，判定是分享到平台，组织还是项目，
	// 如果是平台，不需要平台管理员权限检查，任何人都可以分享到平台
	// 如果是组织，需要调用checkModelPermission，传入组织id，检查组织内是否有创建模型的权限
	// 如果是项目，需要调用checkModelPermission，传入项目id，检查组织内是否有创建模型的权限
	switch shareScope {
	case types.PlatformLevel:
		// 平台级分享：不需要平台管理员权限检查，任何人都可以分享到平台
		// 权限检查已在business层完成
	case types.OrganizationLevel:
		// 组织分享需要在目标组织内有创建模型的权限
		if scopeIDPtr == nil || *scopeIDPtr == "" {
			return nil, errors.NewRPCErrorf(codes.InvalidArguments, "scope_id is required for organization share")
		}
		targetOrgUUID, err := types.ParseUUID(*scopeIDPtr)
		if err != nil {
			return nil, errors.NewRPCErrorf(codes.InvalidArguments, "invalid organization id: %v", err)
		}
		// 检查在目标组织内是否有创建模型的权限
		if err := s.checkShareModelRevisionTargetPermissions(userID, targetOrgUUID, types.UUID{}, inManagementMode); err != nil {
			return nil, err
		}
	case types.ProjectLevel:
		// 项目分享需要在目标项目内有创建模型的权限
		if scopeIDPtr == nil || *scopeIDPtr == "" {
			return nil, errors.NewRPCErrorf(codes.InvalidArguments, "scope_id is required for project share")
		}
		targetProjectUUID, err := types.ParseUUID(*scopeIDPtr)
		if err != nil {
			return nil, errors.NewRPCErrorf(codes.InvalidArguments, "invalid project id: %v", err)
		}
		// 检查在目标项目内是否有创建模型的权限
		if err := s.checkShareModelRevisionTargetPermissions(userID, types.UUID{}, targetProjectUUID, inManagementMode); err != nil {
			return nil, err
		}
	default:
		// 不支持的分享范围，私人用户不可以作为分享目标
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "unsupported share scope: %s", shareScope)
	}

	// 3) 新模型信息（model_info）
	var apiModelInfo *api.ShareModelInfo
	if req.ModelInfo != nil {
		apiModelInfo = &api.ShareModelInfo{
			Name:        util.DerefString(req.ModelInfo.Name),
			Description: util.DerefString(req.ModelInfo.Description),
			Readme:      req.ModelInfo.Readme,
		}
	}

	// 4) 新版本命名信息（revision_name / revision_description）
	var revNamePtr *string
	if req.RevisionName != nil {
		revNamePtr = req.RevisionName
	}
	var revDescPtr *string
	if req.RevisionDescription != nil {
		revDescPtr = req.RevisionDescription
	}

	// 组装 API 请求
	apiReq := &api.ShareModelRevisionRequest{
		ModelRevisionIdentifier: api.ModelRevisionIdentifier{ModelID: modelID, RevisionID: revisionID},
		ShareScope:              shareScope,
		ScopeID:                 scopeIDPtr,
		Description:             descPtr,
		ModelInfo:               apiModelInfo,
		RevisionName:            revNamePtr,
		RevisionDescription:     revDescPtr,
	}
	apiResp, err := s.revisionBusiness.ShareModelRevision(ctx, apiReq)
	if err != nil {
		// 检查是否已经是RPC Error
		if errors.IsRPCError(err) {
			return nil, err
		}
		// 如果不是RPC Error，包装成RPC Error
		return nil, errors.NewRPCErrorf(codes.ModelRepoRevisionShareFailed, "failed to share model revision: %v", err)
	}
	return &pb.ShareModelRevisionResponse{ModelId: apiResp.NewModelID, RevisionId: apiResp.NewRevisionID}, nil
}

// UpdateModelRevisionReadme 更新模型版本README
// 更新指定模型版本的README内容，如果该版本是模型的最新版本，则同时更新到模型的README
//
// 业务流程:
// 1. 参数验证 - 验证请求参数的完整性和有效性
// 2. 协议转换 - 将 gRPC protobuf 请求转换为内部 API 层请求
// 3. 业务处理 - 调用业务逻辑层更新版本README，并检查是否需要同步更新模型README
// 4. 响应转换 - 返回操作结果
//
// 参数:
//   - ctx: 请求上下文，包含用户认证信息和超时控制
//   - req: gRPC 更新模型版本README请求
//
// 返回:
//   - *common.SuccessResponse: 更新成功响应
//   - error: 更新失败时的错误信息
func (s *ModelRepoService) UpdateModelRevisionReadme(
	ctx context.Context,
	req *pb.UpdateModelRevisionReadmeRequest,
) (*common.SuccessResponse, error) {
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
		Infof("UpdateModelRevisionReadme: userID=%d, orgID=%s, projectID=%s, modelID=%s, revisionID=%s, inManagementMode=%v",
			userID, orgID, projectID, req.ModelId, req.RevisionId, inManagementMode)

	// 权限检查：UpdateModelRevisionReadme 需要 orgUUID 和 projectUUID 都不为空
	// 管理模式时跳过成员关系检查
	if err := s.checkUpdateModelRevisionReadmePermissions(userID, orgUUID, projectUUID, inManagementMode); err != nil {
		return nil, err
	}

	// 第三步：协议转换
	// 将 gRPC protobuf 请求转换为内部 API 层请求结构
	apiReq := &api.UpdateModelRevisionReadmeRequest{
		ModelRevisionIdentifier: api.ModelRevisionIdentifier{
			ModelID:    req.ModelId,
			RevisionID: req.RevisionId,
		},
		Readme: req.Readme,
	}

	// 第四步：业务处理
	// 调用业务逻辑层进行模型版本README更新
	err := s.revisionBusiness.UpdateModelRevisionReadme(ctx, apiReq)
	if err != nil {
		trace.GetLogger(ctx).Errorf("UpdateModelRevisionReadme failed: %v", err)
		// 检查是否已经是RPC Error
		if errors.IsRPCError(err) {
			return nil, err
		}
		// 如果不是RPC Error，包装成RPC Error
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoRevisionUpdateFailed,
			"failed to update model revision readme: %v",
			err,
		)
	}

	trace.GetLogger(ctx).
		Infof("UpdateModelRevisionReadme completed successfully for modelID=%s, revisionID=%s", req.ModelId, req.RevisionId)

	// 第五步：响应转换
	// 返回成功响应
	return &common.SuccessResponse{
		Id: "", // 更新操作不需要返回新的ID
	}, nil
}

// BatchGetModelRevisionQuotaUsages 获取模型版本配额占用情况
// 获取全量模型版本配额占用情况，用于配额管理和监控
//
// 业务流程:
// 1. 参数验证 - 验证请求参数的完整性和有效性
// 2. 权限检查 - 验证用户权限
// 3. 业务处理 - 调用业务逻辑层获取配额占用情况
// 4. 响应转换 - 将业务层响应转换为 gRPC protobuf 响应格式
//
// 参数:
//   - ctx: 请求上下文，包含用户认证信息和超时控制
//   - req: gRPC 获取模型版本配额占用情况请求
//
// 返回:
//   - *pb.BatchGetModelRevisionQuotaUsagesResponse: 配额占用情况响应
//   - error: 操作失败时的错误信息
func (s *ModelRepoService) BatchGetModelRevisionQuotaUsages(
	ctx context.Context,
	req *pb.BatchGetModelRevisionQuotaUsagesRequest,
) (*pb.BatchGetModelRevisionQuotaUsagesResponse, error) {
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

	// 转换UUID为字符串
	orgID := orgUUID.String()
	projectID := projectUUID.String()

	trace.GetLogger(ctx).Infof("BatchGetModelRevisionQuotaUsages: userID=%d, orgID=%s, projectID=%s",
		userID, orgID, projectID)

	// 第三步：基本权限检查
	// BatchGetModelRevisionQuotaUsages 通过 Service key 访问，不关心 orgUUID 和 projectUUID 是否为空
	if err := s.checkBatchGetModelRevisionQuotaUsagesPermissions(ctx); err != nil {
		return nil, err
	}

	// 第四步：业务处理
	// 调用业务逻辑层获取模型版本配额占用情况
	// 业务层负责数据查询、数据转换等核心逻辑
	apiResp, err := s.revisionBusiness.BatchGetModelRevisionQuotaUsages(ctx)
	if err != nil {
		// 检查是否已经是RPC Error
		if errors.IsRPCError(err) {
			return nil, err
		}
		// 如果不是RPC Error，包装成RPC Error
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"failed to get model revision quota usage: %v",
			err,
		)
	}

	// 第五步：响应转换
	// 将业务层响应转换为 gRPC protobuf 响应格式
	pbQuotaUsages := make([]*pb.ModelRevisionQuotaUsage, len(apiResp.QuotaUsages))
	for i, usage := range apiResp.QuotaUsages {
		pbUsage := &pb.ModelRevisionQuotaUsage{
			RevisionId: usage.RevisionID,
			ModelId:    usage.ModelID,
			OwnerType:  types.OwnerType(usage.OwnerType).String(),
			TotalSize:  usage.TotalSize,
		}

		// 处理可选字段，只有非空时才设置
		if usage.OrganizationID != nil {
			pbUsage.OrganizationId = *usage.OrganizationID
		}
		if usage.ProjectID != nil {
			pbUsage.ProjectId = *usage.ProjectID
		}
		if usage.OwnerID != nil {
			pbUsage.OwnerId = *usage.OwnerID
		}

		pbQuotaUsages[i] = pbUsage
	}

	return &pb.BatchGetModelRevisionQuotaUsagesResponse{
		QuotaUsages: pbQuotaUsages,
	}, nil
}

// BatchPreCheckRevisionInfo 批量预检查模型版本信息
// 根据版本ID列表批量查询模型版本的基本信息，包括模型ID、版本ID和文件挂载路径
//
// 业务流程:
// 1. 参数验证 - 验证请求参数的完整性和有效性
// 2. 权限检查 - 验证用户权限
// 3. 协议转换 - 将 gRPC protobuf 请求转换为内部 API 层请求
// 4. 业务处理 - 调用业务逻辑层进行批量查询
// 5. 响应转换 - 将业务层响应转换为 gRPC protobuf 响应格式
//
// 参数:
//   - ctx: 请求上下文，包含用户认证信息和超时控制
//   - req: gRPC 批量查询模型版本路径请求，包含版本ID列表
//
// 返回:
//   - *pb.BatchPreCheckRevisionInfoResponse: 批量查询响应，包含版本信息列表和未找到的ID列表
//   - error: 操作失败时的错误信息
func (s *ModelRepoService) BatchPreCheckRevisionInfo(
	ctx context.Context,
	req *pb.BatchPreCheckRevisionInfoRequest,
) (*pb.BatchPreCheckRevisionInfoResponse, error) {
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

	// 转换UUID为字符串
	orgID := orgUUID.String()
	projectID := projectUUID.String()

	trace.GetLogger(ctx).
		Infof("BatchPreCheckRevisionInfo: userID=%d, orgID=%s, projectID=%s, revisionCount=%d, inManagementMode=%v",
			userID, orgID, projectID, len(req.RevisionIds), inManagementMode)

	// 第三步：基本权限检查
	// BatchPreCheckRevisionInfo 允许 orgUUID 和 projectUUID 为空
	// 管理模式时跳过成员关系检查
	if err := s.checkBatchPreCheckRevisionInfoPermissions(userID, orgUUID, projectUUID, inManagementMode); err != nil {
		return nil, err
	}

	// 第四步：协议转换
	// 将 gRPC protobuf 请求转换为内部 API 层请求结构
	apiReq := &api.BatchPreCheckRevisionInfoRequest{
		RevisionIDs:  req.RevisionIds,
		IncludeModel: req.IncludeModel,
	}

	// 第五步：业务处理
	// 调用业务逻辑层进行批量查询
	// 业务层负责数据查询、数据转换等核心逻辑
	apiResp, err := s.revisionBusiness.BatchPreCheckRevisionInfo(ctx, apiReq)
	if err != nil {
		// 检查是否已经是RPC Error
		if errors.IsRPCError(err) {
			return nil, err
		}
		// 如果不是RPC Error，包装成RPC Error
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoRevisionGetFailed,
			"failed to batch get model revisions: %v",
			err,
		)
	}

	// 第六步：响应转换
	// 将业务层响应转换为 gRPC protobuf 响应格式
	pbRevisionInfos := make([]*pb.ModelRevisionInfo, len(apiResp.RevisionInfos))
	for i, info := range apiResp.RevisionInfos {
		// 转换ModelSpecs对象
		var pbModelSpecs *pb.ModelSpecs
		if info.ModelSpecs != nil {
			pbModelSpecs = &pb.ModelSpecs{
				MaxContextLength:    info.ModelSpecs.MaxContextLength,
				ModelFamily:         info.ModelSpecs.ModelFamily,
				SupportThinking:     info.ModelSpecs.SupportThinking,
				EmbeddingDimensions: info.ModelSpecs.EmbeddingDimensions,
				EmbeddingTokens:     info.ModelSpecs.EmbeddingTokens,
			}
		}

		pbRevisionInfos[i] = &pb.ModelRevisionInfo{
			RevisionId:    info.RevisionID,
			ModelId:       info.ModelID,
			FileMountPath: info.FileMountPath,
			State:         info.State,
			SourceName:    info.SourceName,
			ModelType:     info.ModelType,
			ModelUsages:   []string(info.ModelUsages),
			ModelLanguage: info.ModelLanguage,
			ModelSpecs:    pbModelSpecs,
		}
	}

	return &pb.BatchPreCheckRevisionInfoResponse{
		RevisionInfos: pbRevisionInfos,
		Success:       apiResp.Success,
	}, nil
}

// ==================== 权限检查方法 ====================

// checkListModelRevisionsPermissions 检查 ListModelRevisions 权限
// 非管理模式时允许 orgUUID 和 projectUUID 为空（可能是平台或组织级别）
// 管理模式时跳过成员关系检查
func (s *ModelRepoService) checkListModelRevisionsPermissions(
	userID int64,
	orgUUID, projectUUID types.UUID,
	inManagementMode bool,
) error {
	return s.checkUserMembership(userID, orgUUID, projectUUID, inManagementMode, false)
}

// checkCreateModelRevisionPermissions 检查 CreateModelRevision 权限
// CreateModelRevision 需要 orgUUID 和 projectUUID 都不为空
// 该接口需要组织/项目活跃，因此 failOnNonActive 设置为 true
// 管理模式下禁止创建版本，与 CreateModel 行为一致
func (s *ModelRepoService) checkCreateModelRevisionPermissions(
	userID int64,
	orgUUID, projectUUID types.UUID,
	inManagementMode bool,
) error {
	if inManagementMode {
		return errors.NewRPCErrorf(
			codes.PermissionDenied,
			"creating model revisions is not allowed in management mode",
		)
	}
	return s.checkUserMembership(userID, orgUUID, projectUUID, inManagementMode, true)
}

// checkRedownloadRevisionPermissions 检查 RedownloadRevision 权限
// RedownloadRevision 需要 orgUUID 和 projectUUID 都不为空
// 该接口需要组织/项目活跃，因此 failOnNonActive 设置为 true
func (s *ModelRepoService) checkRedownloadRevisionPermissions(
	userID int64,
	orgUUID, projectUUID types.UUID,
	inManagementMode bool,
) error {
	return s.checkUserMembership(userID, orgUUID, projectUUID, inManagementMode, true)
}

// checkRemanualUploadPermissions 检查 RemanualUpload 权限
// RemanualUpload 需要 orgUUID 和 projectUUID 都不为空
// 该接口需要组织/项目活跃，因此 failOnNonActive 设置为 true
func (s *ModelRepoService) checkRemanualUploadPermissions(
	userID int64,
	orgUUID, projectUUID types.UUID,
	inManagementMode bool,
) error {
	return s.checkUserMembership(userID, orgUUID, projectUUID, inManagementMode, true)
}

// checkGetModelRevisionPermissions 检查 GetModelRevision 权限
// 非管理模式时允许 orgUUID 和 projectUUID 为空（可能是平台或组织级别）
// 管理模式时跳过成员关系检查
func (s *ModelRepoService) checkGetModelRevisionPermissions(
	userID int64,
	orgUUID, projectUUID types.UUID,
	inManagementMode bool,
) error {
	return s.checkUserMembership(userID, orgUUID, projectUUID, inManagementMode, false)
}

// checkBatchDeleteModelRevisionsPermissions 检查 BatchDeleteModelRevisions 权限
// BatchDeleteModelRevisions 需要 orgUUID 和 projectUUID 都不为空
// 管理模式时跳过成员关系检查
func (s *ModelRepoService) checkBatchDeleteModelRevisionsPermissions(
	userID int64,
	orgUUID, projectUUID types.UUID,
	inManagementMode bool,
) error {
	return s.checkUserMembership(userID, orgUUID, projectUUID, inManagementMode, false)
}

// checkShareModelRevisionSourcePermissions 检查 ShareModelRevision 源区域权限
// ShareModelRevision 允许 projectUUID 为空
// 该接口需要组织/项目活跃，因此 failOnNonActive 设置为 true
func (s *ModelRepoService) checkShareModelRevisionSourcePermissions(
	userID int64,
	orgUUID, projectUUID types.UUID,
	inManagementMode bool,
) error {
	return s.checkUserMembership(userID, orgUUID, projectUUID, inManagementMode, true)
}

// checkShareModelRevisionTargetPermissions 检查 ShareModelRevision 目标区域权限
// 根据目标区域类型进行权限检查，支持组织、项目、平台等不同范围
// 该接口需要组织/项目活跃，因此 failOnNonActive 设置为 true
func (s *ModelRepoService) checkShareModelRevisionTargetPermissions(
	userID int64,
	orgUUID, projectUUID types.UUID,
	inManagementMode bool,
) error {
	return s.checkUserMembership(userID, orgUUID, projectUUID, inManagementMode, true)
}

// checkUpdateModelRevisionReadmePermissions 检查 UpdateModelRevisionReadme 权限
// UpdateModelRevisionReadme 需要 orgUUID 和 projectUUID 都不为空
// 该接口需要组织/项目活跃，因此 failOnNonActive 设置为 true
func (s *ModelRepoService) checkUpdateModelRevisionReadmePermissions(
	userID int64,
	orgUUID, projectUUID types.UUID,
	inManagementMode bool,
) error {
	return s.checkUserMembership(userID, orgUUID, projectUUID, inManagementMode, true)
}

// checkBatchGetModelRevisionQuotaUsagesPermissions 检查 BatchGetModelRevisionQuotaUsages 权限
// BatchGetModelRevisionQuotaUsages 允许 service token 或 global admin 访问
// 用于配额管理和监控，管理员需要查看配额使用情况
func (s *ModelRepoService) checkBatchGetModelRevisionQuotaUsagesPermissions(ctx context.Context) error {
	return s.checkServiceTokenOrGlobalAdmin(ctx, "BatchGetModelRevisionQuotaUsages")
}

// checkBatchPreCheckRevisionInfoPermissions 检查 BatchPreCheckRevisionInfo 权限
// BatchPreCheckRevisionInfo 允许 orgUUID 和 projectUUID 为空
// 该接口需要组织/项目活跃，因此 failOnNonActive 设置为 true
func (s *ModelRepoService) checkBatchPreCheckRevisionInfoPermissions(
	userID int64,
	orgUUID, projectUUID types.UUID,
	inManagementMode bool,
) error {
	return s.checkUserMembership(userID, orgUUID, projectUUID, inManagementMode, true)
}

// checkCompleteUploadPermissions 检查 CompleteUpload 权限
// 仅允许 service token 调用，这是工单流程的一部分，不应绕过
// 注意：此函数保留用于测试兼容性，实际调用应使用 checkServiceTokenOnly
func (s *ModelRepoService) checkCompleteUploadPermissions(
	ctx context.Context,
	userID int64,
	userName string,
) error {
	_ = ctx // 保留 ctx 参数以保持接口一致性，当前未使用
	// 检查 userID 不可为空
	if userID <= 0 {
		return errors.NewRPCErrorf(codes.InvalidArguments, "userID cannot be empty")
	}

	// 仅允许 service token 调用
	if !authinternalapi.IsServiceUser(userID, userName) {
		return errors.NewRPCErrorf(
			codes.PermissionDenied,
			"CompleteUpload requires service token",
		)
	}

	return nil
}

// CompleteUpload 完成手动上传
// 转发请求到 worker 的 complete 接口，完成手动上传流程
//
// 此接口使用 service token 鉴权，不需要检查用户权限和 org/project
// 这是工单流程的一部分，应由工单系统调用
//
// 业务流程:
// 1. 参数验证 - 验证请求参数的完整性和有效性
// 2. 权限检查 - 验证 service token
// 3. 协议转换 - 将 gRPC protobuf 请求转换为业务层请求
// 4. 业务处理 - 调用业务逻辑层完成上传
// 5. 响应转换 - 将业务层响应转换为 gRPC protobuf 响应
//
// 参数:
//   - ctx: 请求上下文，包含 service token 认证信息
//   - req: gRPC 完成上传请求，包含模型ID、版本ID和README文件名
//
// 返回:
//   - *pb.CompleteUploadResponse: 完成上传响应，包含文件统计信息
//   - error: 操作失败时的错误信息
func (s *ModelRepoService) CompleteUpload(
	ctx context.Context,
	req *pb.CompleteUploadRequest,
) (*pb.CompleteUploadResponse, error) {
	// 第一步：参数验证
	if req == nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "request cannot be empty")
	}

	// 将请求头写入上下文
	if req.Header != nil {
		ctx = types.WithHeader(ctx, req.Header)
	} else {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "header is required")
	}

	// 获取 header（用于业务层）
	header, ok := types.HeaderFromContext(ctx)
	if !ok {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "failed to get header from context")
	}

	userID, _, _, traceID := types.GetHeaderInfo(header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)

	// 仅允许 service token 调用
	if err := s.checkServiceTokenOnly(ctx, "CompleteUpload"); err != nil {
		return nil, err
	}

	logger := trace.GetLogger(ctx)
	logger.Infof("CompleteUpload: modelID=%s, revisionID=%s",
		req.ModelId, req.RevisionId)

	// 第二步：协议转换
	// 将 gRPC protobuf 请求转换为业务层请求结构
	apiReq := &api.CompleteUploadRequest{
		ModelRevisionIdentifier: api.ModelRevisionIdentifier{
			ModelID:    req.ModelId,
			RevisionID: req.RevisionId,
		},
	}
	if req.ReadmeFilename != nil {
		readmeFilename := *req.ReadmeFilename
		apiReq.ReadmeFilename = &readmeFilename
	}

	// 第三步：业务处理
	// 调用业务逻辑层完成上传
	apiResp, err := s.revisionBusiness.CompleteUpload(ctx, apiReq)
	if err != nil {
		logger.Errorf("CompleteUpload failed: modelID=%s, revisionID=%s, err=%v", req.ModelId, req.RevisionId, err)
		// 检查是否已经是RPC Error
		if errors.IsRPCError(err) {
			return nil, err
		}
		// 如果不是RPC Error，包装成RPC Error
		return nil, errors.NewRPCErrorf(codes.ModelRepoRevisionUploadFailed, "failed to complete upload: %v", err)
	}

	// 第四步：响应转换
	// 将业务层响应转换为 gRPC protobuf 响应
	return &pb.CompleteUploadResponse{
		Message:     apiResp.Message,
		ModelId:     apiResp.ModelID,
		RevisionId:  apiResp.RevisionID,
		SourceId:    apiResp.SourceID,
		FileCount:   apiResp.FileCount,
		TotalSize:   apiResp.TotalSize,
		StoragePath: apiResp.StoragePath,
	}, nil
}

// RemanualUpload 重新手动上传
// 将 revision 的状态改为 IMPORTING，用于重新触发手动上传流程，同时创建工单
//
// 此接口使用用户 token 鉴权，需要检查用户权限和 org/project 成员关系
// 需要 orgUUID 和 projectUUID 都不为空，与 RedownloadRevision 保持一致
// 需要组织/项目活跃（failOnNonActive 设置为 true）
//
// 业务流程:
// 1. 参数验证 - 验证请求参数的完整性和有效性
// 2. 权限检查 - 验证用户是否为组织/项目成员，并检查组织/项目是否活跃
// 3. 协议转换 - 将 gRPC protobuf 请求转换为业务层请求
// 4. 业务处理 - 调用业务逻辑层重新手动上传
// 5. 响应转换 - 将业务层响应转换为 gRPC protobuf 响应
//
// 参数:
//   - ctx: 请求上下文，包含用户认证信息
//   - req: gRPC 重新手动上传请求，包含模型ID和版本ID
//
// 返回:
//   - *pb.RemanualUploadResponse: 重新上传响应，包含创建的工单ID
//   - error: 操作失败时的错误信息
func (s *ModelRepoService) RemanualUpload(
	ctx context.Context,
	req *pb.RemanualUploadRequest,
) (*pb.RemanualUploadResponse, error) {
	// 第一步：参数验证
	if req == nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "request cannot be empty")
	}

	// 将请求头写入上下文
	if req.Header != nil {
		ctx = types.WithHeader(ctx, req.Header)
	} else {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "header is required")
	}

	// 获取 header（用于业务层）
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

	// 检查用户权限（需要组织/项目活跃，因此 failOnNonActive 设置为 true）
	// RemanualUpload 需要 orgUUID 和 projectUUID 都不为空，与 RedownloadRevision 保持一致
	if err := s.checkRemanualUploadPermissions(userID, orgUUID, projectUUID, inManagementMode); err != nil {
		logger := trace.GetLogger(ctx)
		logger.Errorf("Permission check failed for RemanualUpload: %v", err)
		return nil, err
	}

	logger := trace.GetLogger(ctx)
	logger.Infof("RemanualUpload: modelID=%s, revisionID=%s",
		req.ModelId, req.RevisionId)

	// 第二步：协议转换
	// 将 gRPC protobuf 请求转换为业务层请求结构
	apiReq := &api.RemanualUploadRequest{
		ModelRevisionIdentifier: api.ModelRevisionIdentifier{
			ModelID:    req.ModelId,
			RevisionID: req.RevisionId,
		},
	}

	// 第三步：业务处理
	// 调用业务逻辑层重新手动上传
	apiResp, err := s.revisionBusiness.RemanualUpload(ctx, apiReq)
	if err != nil {
		// 检查是否已经是RPC Error
		if errors.IsRPCError(err) {
			return nil, err
		}
		// 如果不是RPC Error，包装成RPC Error
		return nil, errors.NewRPCErrorf(codes.ModelRepoRevisionUploadFailed, "failed to remanual upload: %v", err)
	}

	// 第四步：响应转换
	// 将业务层响应转换为 gRPC protobuf 响应
	return &pb.RemanualUploadResponse{
		TicketId: apiResp.TicketID,
	}, nil
}

// AcceptRevision 验收模型版本（imported -> available），配额已在 CompleteUpload 时扣减
func (s *ModelRepoService) AcceptRevision(
	ctx context.Context,
	req *pb.AcceptRevisionRequest,
) (*pb.AcceptRevisionResponse, error) {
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
	userID, _, _, traceID := types.GetHeaderInfo(header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)

	// 仅允许 service token 调用
	if err := s.checkServiceTokenOnly(ctx, "AcceptRevision"); err != nil {
		return nil, err
	}

	// proto 校验已经保证了 UUID 的合法性，使用 MustParse
	revisionUUID := types.MustParseUUID(req.RevisionId)

	apiResp, bizErr := s.revisionBusiness.AcceptRevision(ctx, revisionUUID)
	if bizErr != nil {
		if errors.IsRPCError(bizErr) {
			return nil, bizErr
		}
		return nil, errors.NewRPCErrorf(codes.UnknownInternalError, "failed to accept revision: %v", bizErr)
	}

	return &pb.AcceptRevisionResponse{
		RevisionId: apiResp.RevisionID,
		ModelId:    apiResp.ModelID,
		OldState:   apiResp.OldState,
		NewState:   apiResp.NewState,
		QuotaSize:  apiResp.QuotaSize,
	}, nil
}
