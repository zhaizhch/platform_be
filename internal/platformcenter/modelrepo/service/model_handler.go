package service

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/api"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/modelrepo"
)

// ListModels 查询模型列表
func (s *ModelRepoService) ListModels(ctx context.Context, req *pb.ListModelsRequest) (*pb.ListModelsResponse, error) {
	_, _ = ctx, req // TODO - 后续完善具体逻辑
	// TODO: 转换protobuf请求到API请求
	apiReq := &api.ListModelsRequest{
		// 实现字段映射
	}

	// TODO: 调用业务逻辑
	_ = apiReq

	// TODO: 转换API响应到protobuf响应
	return &pb.ListModelsResponse{}, nil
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
// - MANUAL_COPY: 手动复制已有文件到指定路径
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
	if req.ModelInfo == nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "model info cannot be empty")
	}
	if req.RevisionInfo == nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "revision info cannot be empty")
	}

	// 第二步：协议转换
	// 将 gRPC protobuf 请求转换为内部 API 层请求结构
	// 这一层转换隔离了外部协议和内部实现，提供了更好的可维护性
	apiReq := &api.CreateModelRequest{
		ModelInfo: &api.ModelInfo{
			Name:           req.ModelInfo.Name,
			Type:           convertModelType(req.ModelInfo.Type),
			Usage:          req.ModelInfo.Usage,
			Language:       convertLanguage(req.ModelInfo.Language),
			ClusterID:      getStringPtr(req.ModelInfo.ClusterId),
			OrganizationID: getStringPtr(req.ModelInfo.OrganizationId),
			ProjectID:      getStringPtr(req.ModelInfo.ProjectId),
			Frameworks:     req.ModelInfo.Frameworks,
			Description:    req.ModelInfo.Description,
			Readme:         req.ModelInfo.Readme,
			SourceWebsite:  convertSourceWebsite(req.ModelInfo.SourceWebsite),
			SourceModelID:  req.ModelInfo.SourceModelId,
			Specs:          convertModelSpecs(req.ModelInfo.Specs),
			ExtraInfo:      req.ModelInfo.ExtraInfo.AsMap(),
		},
		RevisionInfo: &api.RevisionInfo{
			Name:              req.RevisionInfo.Name,
			Description:       req.RevisionInfo.Description,
			ImportMethod:      convertImportMethod(req.RevisionInfo.ImportMethod),
			FileMountPath:     req.RevisionInfo.FileMountPath,
			Readme:            req.RevisionInfo.Readme,
			Files:             req.RevisionInfo.Files.AsMap(),
			ExtraInfo:         req.RevisionInfo.ExtraInfo.AsMap(),
			SourceVersion:     req.RevisionInfo.SourceVersion,
			SaveAsStoragePath: req.RevisionInfo.SaveasStoragePath,
		},
	}

	// 第三步：业务处理
	// 调用业务逻辑层进行模型和版本的事务性创建
	// 业务层负责数据验证、事务管理、数据持久化等核心逻辑
	resp, err := s.modelBusiness.CreateModel(ctx, apiReq)
	if err != nil {
		return nil, errors.NewRPCErrorf(codes.ModelRepoModelCreateFailed, "创建模型失败: %v", err)
	}

	// 第四步：响应转换
	// 将业务层响应转换为 gRPC protobuf 响应格式
	return &pb.CreateModelResponse{
		ModelId:    resp.ModelID,    // 新创建的模型唯一标识符
		RevisionId: resp.RevisionID, // 新创建的版本唯一标识符
	}, nil
}

// ==================== 类型转换辅助函数 ====================
// 以下函数负责在 gRPC protobuf 类型和内部 API 类型之间进行转换
// 这种设计模式提供了协议无关性，便于后续扩展和维护

// convertModelType 转换模型类型
// 将 gRPC protobuf 定义的模型类型转换为内部 API 类型
func convertModelType(pbType pb.ModelType) api.ModelType {
	switch pbType {
	case pb.ModelType_LLM:
		return types.ModelTypeLLM
	case pb.ModelType_EMBEDDING:
		return types.ModelTypeEmbedding
	case pb.ModelType_RERANK:
		return types.ModelTypeRerank
	case pb.ModelType_MLLM:
		return types.ModelTypeMLLM
	default:
		return types.ModelTypeLLM // 默认值
	}
}

// convertLanguage 转换语言类型
// 将 gRPC protobuf 定义的语言类型转换为内部 API 类型
// 支持的语言类型：中文(CN)、英文(EN)、中英文(CN_EN)、其他(OTHERS)
func convertLanguage(pbLang pb.Language) api.Language {
	switch pbLang {
	case pb.Language_CN:
		return types.LanguageCN
	case pb.Language_EN:
		return types.LanguageEN
	case pb.Language_CN_EN:
		return types.LanguageCNEN
	case pb.Language_OTHERS:
		return types.LanguageOthers
	default:
		return types.LanguageCNEN // 默认值
	}
}

// convertSourceWebsite 转换来源网站
// 将 gRPC protobuf 定义的模型来源网站转换为内部 API 类型
// 支持的来源网站：HuggingFace、ModelScope
func convertSourceWebsite(pbWebsite pb.SourceWebsite) api.SourceWebsite {
	switch pbWebsite {
	case pb.SourceWebsite_HUGGINGFACE:
		return types.SourceWebsiteHuggingface
	case pb.SourceWebsite_MODELSCOPE:
		return types.SourceWebsiteModelscope
	default:
		return types.SourceWebsiteModelscope // 默认使用ModelScope
	}
}

// convertImportMethod 转换导入方法
// 将 gRPC protobuf 定义的导入方法转换为内部 API 类型
// 支持的导入方法：下载、手动复制、另存为
func convertImportMethod(pbMethod pb.ImportMethod) api.ImportMethod {
	switch pbMethod {
	case pb.ImportMethod_DOWNLOAD:
		return types.ImportMethodDownload
	case pb.ImportMethod_MANUAL_COPY:
		return types.ImportMethodManualCopy
	case pb.ImportMethod_SAVE_AS:
		return types.ImportMethodSaveAs
	default:
		return types.ImportMethodDownload // 默认值
	}
}

// convertModelSpecs 转换模型规格
func convertModelSpecs(pbSpecs *pb.ModelSpecs) *api.ModelSpecs {
	if pbSpecs == nil {
		return nil
	}

	apiSpecs := &api.ModelSpecs{}

	// 根据protobuf的oneof字段转换
	switch specs := pbSpecs.GetSpecs().(type) {
	case *pb.ModelSpecs_LlmSpecs:
		if specs.LlmSpecs != nil {
			apiSpecs.LLMSpecs = &api.LLMSpecs{
				MaxContextLength: specs.LlmSpecs.MaxContextLength,
				ModelFamily:      specs.LlmSpecs.ModelFamily,
				SupportThinking:  specs.LlmSpecs.SupportThinking,
			}
		}
	case *pb.ModelSpecs_EmbeddingSpecs:
		if specs.EmbeddingSpecs != nil {
			apiSpecs.EmbeddingSpecs = &api.EmbeddingSpecs{
				EmbeddingDimensions: specs.EmbeddingSpecs.EmbeddingDimensions,
				EmbeddingTokens:     specs.EmbeddingSpecs.EmbeddingTokens,
			}
		}
	}

	return apiSpecs
}

// getStringPtr 获取字符串指针，处理空字符串
func getStringPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// BatchDeleteModels 批量删除模型
func (s *ModelRepoService) BatchDeleteModels(
	ctx context.Context,
	req *pb.BatchDeleteModelsRequest,
) (*pb.BatchDeleteModelsResponse, error) {
	_, _ = ctx, req // TODO - 后续完善具体逻辑
	// TODO: 转换protobuf请求到API请求
	apiReq := &api.BatchDeleteModelsRequest{
		// 实现字段映射
	}

	// TODO: 调用业务逻辑
	_ = apiReq

	// TODO: 转换API响应到protobuf响应
	return &pb.BatchDeleteModelsResponse{}, nil
}

// GetModel 获取模型详情
func (s *ModelRepoService) GetModel(ctx context.Context, req *pb.GetModelRequest) (*pb.GetModelResponse, error) {
	_, _ = ctx, req // TODO - 后续完善具体逻辑
	// TODO: 转换protobuf请求到API请求
	apiReq := &api.GetModelRequest{
		// 实现字段映射
	}

	// TODO: 调用业务逻辑
	_ = apiReq

	// TODO: 转换API响应到protobuf响应
	return &pb.GetModelResponse{}, nil
}

// UpdateModel 更新模型信息
func (s *ModelRepoService) UpdateModel(
	_ context.Context,
	_ *pb.UpdateModelRequest,
) (*common.SuccessResponse, error) {
	// TODO: 转换protobuf请求到API请求
	apiReq := &api.UpdateModelRequest{
		// 实现字段映射
	}

	// TODO: 调用业务逻辑
	_ = apiReq

	// TODO: 转换API响应到protobuf响应
	return &common.SuccessResponse{}, nil
}

// UpdateModelReadme 更新模型README
// TODO: 需要在protobuf定义中添加UpdateModelReadmeRequest消息类型
// func (s *ModelRepoService) UpdateModelReadme(ctx context.Context, req *pb.UpdateModelReadmeRequest) (*common.SuccessResponse, error) {
// 	// 转换protobuf请求到API请求
// 	apiReq := &api.UpdateModelReadmeRequest{
// 		// 实现字段映射
// 	}
//
// 	// 调用业务逻辑
// 	err := s.modelBusiness.UpdateModelReadme(ctx, apiReq)
// 	if err != nil {
// 		return nil, err
// 	}
//
// 	// 返回成功响应
// 	return &common.SuccessResponse{Success: true}, nil
// }

// SetModelRecommend 设置模型推荐状态
func (s *ModelRepoService) SetModelRecommend(
	_ context.Context,
	_ *pb.SetModelRecommendRequest,
) (*common.SuccessResponse, error) {
	// TODO: 转换protobuf请求到API请求
	apiReq := &api.SetModelRecommendRequest{
		// 实现字段映射
	}

	// TODO: 调用业务逻辑
	_ = apiReq

	// TODO: 转换API响应到protobuf响应
	return &common.SuccessResponse{}, nil
}

// GetModelStatistics 统计模型数量
func (s *ModelRepoService) GetModelStatistics(
	_ context.Context,
	_ *pb.GetModelStatisticsRequest,
) (*pb.GetModelStatisticsResponse, error) {
	// TODO: 转换protobuf请求到API请求
	apiReq := &api.GetModelStatisticsRequest{
		// 实现字段映射
	}

	// TODO: 调用业务逻辑
	_ = apiReq

	// TODO: 转换API响应到protobuf响应
	return &pb.GetModelStatisticsResponse{}, nil
}
