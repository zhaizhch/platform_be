package service

import (
	"context"
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/api"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/modelrepo"

	"go.uber.org/zap"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"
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
	// 将请求头写入上下文，供业务层通过 HeaderFromContext 获取
	if req != nil && req.Header != nil {
		ctx = types.WithHeader(ctx, req.Header)
	}
	// 第一步：参数验证
	// 确保请求参数的完整性，防止空指针异常
	if req == nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "request cannot be empty")
	}

	// 验证protobuf字段约束
	if err := req.Validate(); err != nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "request validation failed: %v", err)
	}

	// 第二步：使用GetHeaderInfo一步解析用户信息、组织ID和项目ID
	header, ok := types.HeaderFromContext(ctx)
	if !ok {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "failed to get header from context")
	}

	userID, orgUUID, projectUUID, _ := types.GetHeaderInfo(header)

	// 验证用户ID有效性
	if userID == 0 {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "user ID is required")
	}

	// 转换UUID为字符串
	orgID := orgUUID.String()
	projectID := projectUUID.String()

	zap.S().Infof("ListModels: userID=%d, orgID=%s, projectID=%s", userID, orgID, projectID)

	// 第三步：协议转换
	// 将 gRPC protobuf 请求转换为内部 API 层请求结构
	// 这一层转换隔离了外部协议和内部实现，提供了更好的可维护性
	apiReq := &api.ListModelsRequest{
		// 分页参数
		Paging: convertPagingRequest(req.Paging),

		// 查询选项
		IncludeRevisions: req.IncludeRevisions,

		// 过滤条件 - 统一使用多值查询
		Names:            req.Names,
		Types:            convertModelTypes(req.Types),
		States:           req.States,
		Builtin:          req.Builtin,
		Recommended:      req.Recommended,
		ClusterName:      req.ClusterName,
		OrganizationName: req.OrganizationName,
		ProjectName:      req.ProjectName,
		OwnerName:        req.OwnerName,
		Frameworks:       req.Frameworks,
		OwnerTypes:       convertOwnerTypes(req.Ownertypes),
		Languages:        convertLanguages(req.Languages),
		Usages:           req.Usages,

		// 用户信息和权限相关字段
		UserInfo:         map[string]string{"id": fmt.Sprintf("%d", userID)},
		CurrentOrgID:     orgID,
		CurrentProjectID: projectID,
		// VisibleOrgIDs和VisibleProjectIDs将在business层通过auth接口获取
	}

	// 第四步：业务处理
	// 调用业务逻辑层进行模型列表查询和过滤
	// 业务层负责条件构建、分页处理、数据查询等核心逻辑
	resp, err := s.modelBusiness.ListModels(ctx, apiReq)
	if err != nil {
		return nil, errors.NewRPCErrorf(codes.ModelRepoModelListFailed, "查询模型列表失败: %v", err)
	}

	// 第五步：响应转换
	// 将业务层响应转换为 gRPC protobuf 响应格式
	pbModels := make([]*pb.Model, len(resp.Models))
	for i, model := range resp.Models {
		pbModels[i] = convertAPIModelToPB(model)
	}

	return &pb.ListModelsResponse{
		Paging: convertPagingInfo(resp.Paging), // 分页信息，包含总数、当前页等
		Models: pbModels,                       // 模型列表数据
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
	// 将请求头写入上下文，供业务层通过 HeaderFromContext 获取
	if req != nil && req.Header != nil {
		ctx = types.WithHeader(ctx, req.Header)
	}
	// 第一步：参数验证
	// 确保请求参数的完整性，防止空指针异常
	if req == nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "request cannot be empty")
	}

	// 验证 protobuf 字段约束
	if err := req.Validate(); err != nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "request validation failed: %v", err)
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

// convertPagingRequest 转换分页请求
// 将 gRPC protobuf 定义的分页请求转换为内部 API 类型
// 提供默认值处理，确保分页参数的有效性
func convertPagingRequest(pbPaging *common.PagingRequest) *common.PagingRequest {
	if pbPaging == nil {
		return &common.PagingRequest{
			Page:     1,                      // 默认第一页
			PageSize: types.DefaultPageSize,  // 默认每页条数
			Sort:     types.DefaultSortField, // 默认按创建时间排序
			Order:    types.SortOrderDesc,    // 默认降序
		}
	}
	return pbPaging
}

// convertModelTypes 转换模型类型列表
// 将 gRPC protobuf 定义的模型类型列表转换为内部 API 类型列表
func convertModelTypes(pbTypes []pb.ModelType) []api.ModelType {
	apiTypes := make([]api.ModelType, len(pbTypes))
	for i, pbType := range pbTypes {
		apiTypes[i] = convertModelType(pbType)
	}
	return apiTypes
}

// convertOwnerTypes 转换属主类型列表
// 将 gRPC protobuf 定义的属主类型列表转换为内部 API 类型列表
// 支持的属主类型：个人、项目、组织、平台
func convertOwnerTypes(pbOwnerTypes []pb.OwnerType) []api.OwnerType {
	apiOwnerTypes := make([]api.OwnerType, len(pbOwnerTypes))
	for i, pbOwnerType := range pbOwnerTypes {
		apiOwnerTypes[i] = convertOwnerType(pbOwnerType)
	}
	return apiOwnerTypes
}

// convertOwnerType 转换属主类型
// 将 gRPC protobuf 定义的属主类型转换为内部 API 类型
func convertOwnerType(pbOwnerType pb.OwnerType) api.OwnerType {
	switch pbOwnerType {
	case pb.OwnerType_USER:
		return types.OwnerTypeUser
	case pb.OwnerType_PROJECT:
		return types.OwnerTypeProject
	case pb.OwnerType_ORGANIZATION:
		return types.OwnerTypeOrganization
	case pb.OwnerType_PLATFORM:
		return types.OwnerTypePlatform
	default:
		return types.OwnerTypeUser // 默认值
	}
}

// convertPagingInfo 转换分页信息
// 将内部 API 分页信息转换为 gRPC protobuf 分页信息
func convertPagingInfo(apiPaging *common.PagingInfo) *common.PagingInfo {
	if apiPaging == nil {
		return nil
	}
	return &common.PagingInfo{
		Page:     apiPaging.Page,     // 当前页码
		PageSize: apiPaging.PageSize, // 每页大小
		Total:    apiPaging.Total,    // 总记录数
	}
}

// convertAPIModelTypeToPB 转换模型类型
func convertAPIModelTypeToPB(apiType api.ModelType) pb.ModelType {
	return pb.ModelType(pb.ModelType_value[string(apiType)])
}

// convertAPILanguageToPB 转换语言类型
func convertAPILanguageToPB(apiLanguage api.Language) pb.Language {
	return pb.Language(pb.Language_value[string(apiLanguage)])
}

// convertAPISpecsToPB 转换模型规格
func convertAPISpecsToPB(apiSpecs *api.ModelSpecs) *pb.ModelSpecs {
	if apiSpecs == nil {
		return nil
	}
	pbSpecs := &pb.ModelSpecs{}
	if apiSpecs.LLMSpecs != nil {
		pbSpecs.Specs = &pb.ModelSpecs_LlmSpecs{
			LlmSpecs: &pb.LLMSpecs{
				MaxContextLength: apiSpecs.LLMSpecs.MaxContextLength,
				ModelFamily:      apiSpecs.LLMSpecs.ModelFamily,
				SupportThinking:  apiSpecs.LLMSpecs.SupportThinking,
			},
		}
	} else if apiSpecs.EmbeddingSpecs != nil {
		pbSpecs.Specs = &pb.ModelSpecs_EmbeddingSpecs{
			EmbeddingSpecs: &pb.EmbeddingSpecs{
				// 根据实际的EmbeddingSpecs字段填充
			},
		}
	}
	return pbSpecs
}

// convertAPIRevisionToPB 转换模型版本
func convertAPIRevisionToPB(apiRevision *api.ModelRevision) *pb.ModelRevision {
	if apiRevision == nil {
		return nil
	}
	return &pb.ModelRevision{
		Id:          apiRevision.ID,
		Name:        apiRevision.Name,
		Description: apiRevision.Description,
		State:       convertAPIRevisionStateToPB(apiRevision.State),
		CreatedAt:   timestamppb.New(apiRevision.CreatedAt),
		UpdatedAt:   timestamppb.New(apiRevision.UpdatedAt),
	}
}

// convertAPIModelStateToPB 转换模型状态
func convertAPIModelStateToPB(apiState api.ModelState) pb.ModelState {
	return pb.ModelState(pb.ModelState_value[string(apiState)])
}

// convertAPIRevisionStateToPB 转换版本状态
func convertAPIRevisionStateToPB(state api.RevisionState) pb.RevisionState {
	switch state {
	case types.RevisionStateImporting:
		return pb.RevisionState_REVISION_IMPORTING
	case types.RevisionStateAvailable:
		return pb.RevisionState_REVISION_AVAILABLE
	case types.RevisionStateUnavailable:
		return pb.RevisionState_REVISION_UNAVAILABLE
	default:
		return pb.RevisionState_REVISION_STATE_UNSPECIFIED
	}
}

// convertAPISourceWebsiteToPB 转换模型来源
func convertAPISourceWebsiteToPB(apiSource api.SourceWebsite) pb.SourceWebsite {
	return pb.SourceWebsite(pb.SourceWebsite_value[string(apiSource)])
}

// convertMapToStruct 转换map到protobuf Struct
func convertMapToStruct(m map[string]interface{}) *structpb.Struct {
	if m == nil {
		return nil
	}
	s, _ := structpb.NewStruct(m)
	return s
}

// getStringValue 获取字符串指针的值
func getStringValue(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// getInt64Value 获取int64指针的值
func getInt64Value(i *int64) int64 {
	if i == nil {
		return 0
	}
	return *i
}

// convertLanguages 转换语言类型列表
// 将 gRPC protobuf 定义的语言类型列表转换为内部 API 类型列表
func convertLanguages(pbLanguages []pb.Language) []api.Language {
	apiLanguages := make([]api.Language, len(pbLanguages))
	for i, pbLang := range pbLanguages {
		apiLanguages[i] = convertLanguage(pbLang)
	}
	return apiLanguages
}

// convertAPIModelToPB 转换API模型到protobuf模型
// 将内部 API 模型实体转换为 gRPC protobuf 模型实体
// 处理复杂的嵌套结构和可选字段
func convertAPIModelToPB(apiModel *api.Model) *pb.Model {
	if apiModel == nil {
		return nil
	}

	// 转换模型规格
	var pbSpecs *pb.ModelSpecs
	if apiModel.Specs != nil {
		pbSpecs = convertAPISpecsToPB(apiModel.Specs)
	}

	// 转换版本列表（如果包含）
	var pbRevisions []*pb.ModelRevision
	if apiModel.Revisions != nil {
		pbRevisions = make([]*pb.ModelRevision, len(apiModel.Revisions))
		for i, revision := range apiModel.Revisions {
			pbRevisions[i] = convertAPIRevisionToPB(revision)
		}
	}

	return &pb.Model{
		Id:             apiModel.ID,
		Name:           apiModel.Name,
		Type:           convertAPIModelTypeToPB(apiModel.Type),
		Usage:          apiModel.Usage,
		Language:       convertAPILanguageToPB(apiModel.Language),
		CreatorId:      apiModel.CreatorID,
		Builtin:        apiModel.Builtin,
		Recommended:    apiModel.Recommended,
		ClusterId:      getStringValue(apiModel.ClusterID),
		OrganizationId: getStringValue(apiModel.OrganizationID),
		ProjectId:      getStringValue(apiModel.ProjectID),
		OwnerId:        getInt64Value(apiModel.OwnerID),
		Frameworks:     apiModel.Frameworks,
		Description:    apiModel.Description,
		Readme:         apiModel.Readme,
		State:          convertAPIModelStateToPB(apiModel.State),
		CreatedAt:      timestamppb.New(apiModel.CreatedAt),
		UpdatedAt:      timestamppb.New(apiModel.UpdatedAt),
		SourceWebsite:  convertAPISourceWebsiteToPB(apiModel.SourceWebsite),
		SourceModelId:  apiModel.SourceModelID,
		Specs:          pbSpecs,
		ExtraInfo:      convertMapToStruct(apiModel.ExtraInfo),
		Revisions:      pbRevisions,
	}
}
