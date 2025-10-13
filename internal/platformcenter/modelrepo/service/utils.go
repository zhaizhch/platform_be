package service

import (
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/common/util"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/internalapi"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/modelrepo"

	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"
	"gorm.io/gorm"
)

// ==================== 类型转换辅助函数 ====================
// 以下函数负责在 gRPC protobuf 类型和内部 API 类型之间进行转换
// 这种设计模式提供了协议无关性，便于后续扩展和维护

// convertPBModelTypeToAPI 转换模型类型
// 将 gRPC protobuf 定义的模型类型转换为内部 API 类型
func convertPBModelTypeToAPI(pbType pb.ModelType) api.ModelType {
	switch pbType {
	case pb.ModelType_LLM:
		return types.ModelTypeLLM
	case pb.ModelType_EMBEDDING:
		return types.ModelTypeEmbedding
	case pb.ModelType_RERANK:
		return types.ModelTypeRerank
	case pb.ModelType_MLLM:
		return types.ModelTypeMLLM
	case pb.ModelType_MODEL_TYPE_UNSPECIFIED:
		return types.ModelTypeUnspecified
	default:
		return types.ModelTypeLLM // 默认值
	}
}

// convertPBLanguageToAPI 转换语言类型
// 将 gRPC protobuf 定义的语言类型转换为内部 API 类型
// 支持的语言类型：中文(CN)、英文(EN)、中英文(CN_EN)、其他(OTHERS)
func convertPBLanguageToAPI(pbLang pb.Language) api.Language {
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

// convertPBUsageToAPI 转换模型用途
// 将 gRPC protobuf 定义的模型用途转换为内部 API 类型
// 支持的用途：文本生成、代码生成、聊天、嵌入、重排序
func convertPBUsageToAPI(pbUsage pb.Usage) api.Usage {
	switch pbUsage {
	case pb.Usage_USAGE_TEXT_GENERATION:
		return types.UsageTextGeneration
	case pb.Usage_USAGE_CODE_GENERATION:
		return types.UsageCodeGeneration
	case pb.Usage_USAGE_CHAT:
		return types.UsageChat
	case pb.Usage_USAGE_EMBEDDING:
		return types.UsageEmbedding
	case pb.Usage_USAGE_RERANK:
		return types.UsageRerank
	default:
		return types.UsageTextGeneration // 默认值
	}
}

// convertPBSourceWebsiteToAPI 转换来源网站
// 将 gRPC protobuf 定义的模型来源网站转换为内部 API 类型
// 支持的来源网站：HuggingFace、ModelScope
func convertPBSourceWebsiteToAPI(pbWebsite pb.SourceWebsite) api.SourceWebsite {
	switch pbWebsite {
	case pb.SourceWebsite_HUGGINGFACE:
		return types.SourceWebsiteHuggingface
	case pb.SourceWebsite_MODELSCOPE:
		return types.SourceWebsiteModelscope
	default:
		return types.SourceWebsiteModelscope // 默认使用ModelScope
	}
}

// convertPBImportMethodToAPI 转换导入方法
// 将 gRPC protobuf 定义的导入方法转换为内部 API 类型
// 支持的导入方法：下载、手动复制、另存为
func convertPBImportMethodToAPI(pbMethod pb.ImportMethod) api.ImportMethod {
	switch pbMethod {
	case pb.ImportMethod_DOWNLOAD:
		return types.ImportMethodDownload
	case pb.ImportMethod_MANUAL_UPLOAD:
		return types.ImportMethodManualUpload
	case pb.ImportMethod_SAVE_AS:
		return types.ImportMethodSaveAs
	default:
		return types.ImportMethodDownload // 默认值
	}
}

// convertPBModelSpecsToAPI 转换模型规格
func convertPBModelSpecsToAPI(pbSpecs *pb.ModelSpecs) *api.ModelSpecs {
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

// convertAPIRevisionToPB 转换模型版本
func convertAPIRevisionToPB(apiRevision *api.ModelRevision) *pb.ModelRevision {
	if apiRevision == nil {
		return nil
	}

	// 转换时间戳
	var availableAt *timestamppb.Timestamp
	if apiRevision.AvailableAt != nil {
		availableAt = timestamppb.New(*apiRevision.AvailableAt)
	}

	// 转换files和extra_info为structpb
	filesStruct, _ := structpb.NewStruct(apiRevision.Files)
	extraInfoStruct, _ := structpb.NewStruct(apiRevision.ExtraInfo)

	return &pb.ModelRevision{
		Id:                  apiRevision.ID,
		Name:                apiRevision.Name,
		ModelId:             apiRevision.ModelID,
		Description:         apiRevision.Description,
		CreatedAt:           timestamppb.New(apiRevision.CreatedAt),
		AvailableAt:         availableAt,
		UpdatedAt:           timestamppb.New(apiRevision.UpdatedAt),
		State:               convertAPIRevisionStateToPB(apiRevision.State),
		ImportMethod:        convertAPIImportMethodToPB(apiRevision.ImportMethod),
		SourceId:            apiRevision.SourceID,
		FileMountPath:       apiRevision.FileMountPath,
		SaveasStoragePath:   apiRevision.SaveAsStoragePath,
		Readme:              apiRevision.Readme,
		Files:               filesStruct,
		ExtraInfo:           extraInfoStruct,
		TotalSize:           apiRevision.TotalSize,
		UploadEstimatedSize: apiRevision.UploadEstimatedSize,
		UploadModelId:       apiRevision.UploadModelID,
	}
}

// convertAPIModelStateToPB 转换模型状态
// 将内部 API 模型状态转换为 gRPC protobuf 模型状态
// 使用 protobuf 枚举值映射进行转换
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
	case types.RevisionStateAllocated:
		return pb.RevisionState_REVISION_ALLOCATED
	case types.RevisionStateDeleting:
		return pb.RevisionState_REVISION_DELETING
	default:
		return pb.RevisionState_REVISION_STATE_UNSPECIFIED
	}
}

// convertAPISourceWebsiteToPB 转换模型来源
// 将内部 API 模型来源网站转换为 gRPC protobuf 模型来源网站
// 使用 protobuf 枚举值映射进行转换
func convertAPISourceWebsiteToPB(apiSource api.SourceWebsite) pb.SourceWebsite {
	return pb.SourceWebsite(pb.SourceWebsite_value[string(apiSource)])
}

// convertAPIModelTypeToPB 转换模型类型
// 将内部 API 模型类型转换为 gRPC protobuf 模型类型
// 使用 protobuf 枚举值映射进行转换
func convertAPIModelTypeToPB(apiType api.ModelType) pb.ModelType {
	return pb.ModelType(pb.ModelType_value[string(apiType)])
}

// convertAPILanguageToPB 转换语言类型
// 将内部 API 语言类型转换为 gRPC protobuf 语言类型
// 使用 protobuf 枚举值映射进行转换
func convertAPILanguageToPB(apiLanguage api.Language) pb.Language {
	return pb.Language(pb.Language_value[string(apiLanguage)])
}

// convertAPIUsageToPB 转换模型用途
// 将内部 API 模型用途转换为 gRPC protobuf 模型用途
// 支持从TEXT_GENERATION, CHAT等格式转换为USAGE_TEXT_GENERATION, USAGE_CHAT等格式
func convertAPIUsageToPB(apiUsage api.Usage) pb.Usage {
	switch apiUsage {
	case types.UsageTextGeneration:
		return pb.Usage_USAGE_TEXT_GENERATION
	case types.UsageCodeGeneration:
		return pb.Usage_USAGE_CODE_GENERATION
	case types.UsageChat:
		return pb.Usage_USAGE_CHAT
	case types.UsageEmbedding:
		return pb.Usage_USAGE_EMBEDDING
	case types.UsageRerank:
		return pb.Usage_USAGE_RERANK
	default:
		return pb.Usage_USAGE_UNSPECIFIED
	}
}

// convertPBUsagesToAPI 转换模型用途列表
// 将 gRPC protobuf 定义的模型用途列表转换为内部 API 类型
func convertPBUsagesToAPI(pbUsages []pb.Usage) []api.Usage {
	if pbUsages == nil {
		return nil
	}
	apiUsages := make([]api.Usage, len(pbUsages))
	for i, pbUsage := range pbUsages {
		apiUsages[i] = convertPBUsageToAPI(pbUsage)
	}
	return apiUsages
}

// convertAPISpecsToPB 转换模型规格
// 将内部 API 模型规格转换为 gRPC protobuf 模型规格
//
// 参数:
//   - apiSpecs: 内部 API 模型规格，可能为 nil
//
// 返回值:
//   - *pb.ModelSpecs: protobuf 模型规格，如果输入为 nil 则返回 nil
func convertAPISpecsToPB(apiSpecs *api.ModelSpecs) *pb.ModelSpecs {
	if apiSpecs == nil {
		return nil
	}

	pbSpecs := &pb.ModelSpecs{}

	// 转换LLM规格
	if apiSpecs.LLMSpecs != nil {
		pbSpecs.Specs = &pb.ModelSpecs_LlmSpecs{
			LlmSpecs: &pb.LLMSpecs{
				MaxContextLength: apiSpecs.LLMSpecs.MaxContextLength,
				ModelFamily:      apiSpecs.LLMSpecs.ModelFamily,
				SupportThinking:  apiSpecs.LLMSpecs.SupportThinking,
			},
		}
	}

	// 转换Embedding规格
	if apiSpecs.EmbeddingSpecs != nil {
		pbSpecs.Specs = &pb.ModelSpecs_EmbeddingSpecs{
			EmbeddingSpecs: &pb.EmbeddingSpecs{
				EmbeddingDimensions: apiSpecs.EmbeddingSpecs.EmbeddingDimensions,
				EmbeddingTokens:     apiSpecs.EmbeddingSpecs.EmbeddingTokens,
			},
		}
	}

	// 转换其他规格（如果存在）
	//
	//nolint:revive // TODO: 后续根据需要扩展
	if len(apiSpecs.OtherSpecs) > 0 {
		// 对于其他规格，我们将其转换为protobuf的Struct类型
		// 注意：这里需要根据实际的protobuf定义来实现
		// 目前先保持为空，后续可以根据需要扩展
	}

	return pbSpecs
}

// convertMapToStruct 转换map到protobuf Struct
// 将 Go 的 map[string]interface{} 转换为 protobuf 的 Struct 类型
// 主要用于转换模型的额外信息字段 (ExtraInfo)
//
// 参数:
//   - m: Go 原生 map，键为字符串，值为任意类型
//
// 返回值:
//   - *structpb.Struct: protobuf Struct，如果输入为 nil 则返回 nil
//
// 注意: 转换过程中的错误会被忽略，失败时返回 nil
func convertMapToStruct(m map[string]interface{}) *structpb.Struct {
	if m == nil {
		return nil
	}
	s, _ := structpb.NewStruct(m)
	return s
}

// convertAPIImportMethodToPB 将API层的ImportMethod转换为protobuf的ImportMethod
func convertAPIImportMethodToPB(method api.ImportMethod) pb.ImportMethod {
	switch method {
	case types.ImportMethodDownload:
		return pb.ImportMethod_DOWNLOAD
	case types.ImportMethodManualUpload:
		return pb.ImportMethod_MANUAL_UPLOAD
	case types.ImportMethodSaveAs:
		return pb.ImportMethod_SAVE_AS
	default:
		return pb.ImportMethod_IMPORT_METHOD_UNSPECIFIED
	}
}

// convertPBLanguagesToAPI 转换语言列表
// 将 gRPC protobuf 定义的语言列表转换为内部 API 类型列表
func convertPBLanguagesToAPI(pbLanguages []pb.Language) []api.Language {
	apiLanguages := make([]api.Language, len(pbLanguages))
	for i, pbLang := range pbLanguages {
		apiLanguages[i] = convertPBLanguageToAPI(pbLang)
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
		Id:               apiModel.ID,
		Name:             apiModel.Name,
		Type:             convertAPIModelTypeToPB(apiModel.Type),
		Usage:            convertAPIUsageToPB(apiModel.Usage),
		Language:         convertAPILanguageToPB(apiModel.Language),
		CreatorId:        apiModel.CreatorID,
		CreatorName:      apiModel.CreatorName,
		Builtin:          apiModel.Builtin,
		Recommended:      apiModel.Recommended,
		ClusterId:        util.DerefString(apiModel.ClusterID),
		ClusterName:      apiModel.ClusterName,
		OrganizationId:   util.DerefString(apiModel.OrganizationID),
		OrganizationName: apiModel.OrganizationName,
		ProjectId:        util.DerefString(apiModel.ProjectID),
		ProjectName:      apiModel.ProjectName,
		OwnerId:          util.DerefInt64(apiModel.OwnerID),
		OwnerName:        apiModel.OwnerName,
		Ownertype:        convertAPIOwnerTypeToPB(apiModel.OwnerType),
		Frameworks:       apiModel.Frameworks,
		Description:      apiModel.Description,
		Readme:           apiModel.Readme,
		State:            convertAPIModelStateToPB(apiModel.State),
		CreatedAt:        timestamppb.New(apiModel.CreatedAt),
		UpdatedAt:        timestamppb.New(apiModel.UpdatedAt),
		SourceWebsite:    convertAPISourceWebsiteToPB(apiModel.SourceWebsite),
		SourceModelId:    apiModel.SourceModelID,
		Specs:            pbSpecs,
		ExtraInfo:        convertMapToStruct(apiModel.ExtraInfo),
		Revisions:        pbRevisions,
	}
}

// convertPBPagingRequestToPB 处理分页请求并提供默认值
// 对 gRPC protobuf 分页请求进行预处理，为空值或无效值提供合理的默认值
// 这不是类型转换函数，而是参数标准化函数
//
// 参数:
//   - pbPaging: protobuf 分页请求，可能为 nil 或包含无效值
//
// 返回值:
//   - *common.PagingRequest: 标准化后的分页请求，保证包含有效的默认值
//
// 默认值规则:
//   - Page: 1 (第一页)
//   - PageSize: types.DefaultPageSize (默认每页条数)
//   - Sort: types.DefaultSortField (默认按创建时间排序)
//   - Order: types.SortOrderDesc (默认降序)
func convertPBPagingRequestToPB(pbPaging *common.PagingRequest) *common.PagingRequest {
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

// convertModelTypesToAPI 转换模型类型列表
// 将 gRPC protobuf 定义的模型类型列表转换为内部 API 类型列表
func convertModelTypesToAPI(pbTypes []pb.ModelType) []api.ModelType {
	apiTypes := make([]api.ModelType, len(pbTypes))
	for i, pbType := range pbTypes {
		apiTypes[i] = convertPBModelTypeToAPI(pbType)
	}
	return apiTypes
}

// convertOwnerTypesToAPI 转换属主类型列表
// 将 gRPC protobuf 定义的属主类型列表转换为内部 API 类型列表
// 支持的属主类型：个人、项目、组织、平台
func convertOwnerTypesToAPI(pbOwnerTypes []pb.OwnerType) []api.OwnerType {
	apiOwnerTypes := make([]api.OwnerType, len(pbOwnerTypes))
	for i, pbOwnerType := range pbOwnerTypes {
		apiOwnerTypes[i] = convertPBOwnerTypeToAPI(pbOwnerType)
	}
	return apiOwnerTypes
}

// convertPBOwnerTypeToAPI 转换属主类型
// 将 gRPC protobuf 定义的属主类型转换为内部 API 类型
func convertPBOwnerTypeToAPI(pbOwnerType pb.OwnerType) api.OwnerType {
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

// convertAPIOwnerTypeToPB 转换属主类型
// 将内部 API 属主类型转换为 gRPC protobuf 属主类型
func convertAPIOwnerTypeToPB(apiOwnerType api.OwnerType) pb.OwnerType {
	switch apiOwnerType {
	case types.OwnerTypeUser:
		return pb.OwnerType_USER
	case types.OwnerTypeProject:
		return pb.OwnerType_PROJECT
	case types.OwnerTypeOrganization:
		return pb.OwnerType_ORGANIZATION
	case types.OwnerTypePlatform:
		return pb.OwnerType_PLATFORM
	default:
		return pb.OwnerType_OWNER_TYPE_UNSPECIFIED // 默认值
	}
}

// convertAPIPagingInfoToPB 转换分页信息
// 将内部 API 分页信息转换为 gRPC protobuf 分页信息
func convertAPIPagingInfoToPB(apiPaging *common.PagingInfo) *common.PagingInfo {
	if apiPaging == nil {
		return nil
	}
	return &common.PagingInfo{
		Page:     apiPaging.Page,     // 当前页码
		PageSize: apiPaging.PageSize, // 每页大小
		Total:    apiPaging.Total,    // 总记录数
	}
}

// convertPBModelUnitToAPI 转换单个protobuf ModelUnit为API ModelUnit
// 返回转换后的ModelUnit和可能的错误（如UUID解析失败）
func convertPBModelUnitToAPI(pbUnit *pb.ModelUnit) (*api.ModelUnit, error) {
	if pbUnit == nil {
		return nil, fmt.Errorf("protobuf ModelUnit is nil")
	}

	uuid, err := types.ParseUUID(pbUnit.Id)
	if err != nil {
		return nil, fmt.Errorf("invalid UUID format: %s", pbUnit.Id)
	}

	return &api.ModelUnit{
		Type: pbUnit.Type,
		ID:   uuid,
	}, nil
}

// convertAPIModelUnitInfoToPB 转换API ModelUnitInfo为protobuf ModelUnitInfo
func convertAPIModelUnitInfoToPB(apiUnit *api.ModelUnitInfo) *pb.ModelUnitInfo {
	if apiUnit == nil {
		return nil
	}

	return &pb.ModelUnitInfo{
		Type: apiUnit.Type,
		Id:   apiUnit.ID.String(),
		Name: apiUnit.Name,
	}
}

// ModelUnitConversionResult 批量转换ModelUnit的结果
type ModelUnitConversionResult struct {
	ValidUnits []*api.ModelUnit // 成功转换的单元
	BadIDs     []types.UUID     // 转换失败的ID列表
}

// convertPBModelUnitsToAPI 批量转换protobuf ModelUnit为API ModelUnit
// 这个辅助函数封装了常见的批量转换模式，提供容错处理
//
// 功能特性:
//   - 批量转换: 一次处理多个 ModelUnit
//   - 容错处理: 转换失败的单元不会影响其他单元的转换
//   - 错误收集: 将转换失败的 ID 收集到 BadIDs 列表中
//   - 空值跳过: 自动跳过 nil 的 ModelUnit
//
// 参数:
//   - pbUnits: protobuf ModelUnit 列表，可能包含 nil 元素
//
// 返回值:
//   - *ModelUnitConversionResult: 转换结果，包含成功转换的单元和失败的ID列表
//
// 使用场景: 主要用于 BatchGetModelUnitWithIDs 等需要批量处理且容错的场景
func convertPBModelUnitsToAPI(pbUnits []*pb.ModelUnit) *ModelUnitConversionResult {
	result := &ModelUnitConversionResult{
		ValidUnits: make([]*api.ModelUnit, 0, len(pbUnits)),
		BadIDs:     make([]types.UUID, 0),
	}

	for _, pbUnit := range pbUnits {
		if pbUnit == nil {
			continue // 跳过空的单元
		}

		// 使用单元级别的转换函数
		apiUnit, err := convertPBModelUnitToAPI(pbUnit)
		if err != nil {
			// 转换失败的ID记录到 BadIDs 中
			// 这里我们尝试解析原始ID，如果解析失败则跳过
			if uuid, parseErr := types.ParseUUID(pbUnit.Id); parseErr == nil {
				result.BadIDs = append(result.BadIDs, uuid)
			}
			// 注意：这里不记录日志，让调用方决定如何处理错误
			continue
		}

		result.ValidUnits = append(result.ValidUnits, apiUnit)
	}

	return result
}

// convertAPIModelUnitInfoMapToPB 批量转换API ModelUnitInfo映射为protobuf ModelUnitInfo映射
// 将业务层返回的 ModelUnitInfo 映射转换为 protobuf 响应格式
//
// 参数:
//   - apiUnits: API 层 ModelUnitInfo 映射，键为单元ID字符串，值为单元信息
//
// 返回值:
//   - map[string]*pb.ModelUnitInfo: protobuf ModelUnitInfo 映射，如果输入为 nil 则返回 nil
//
// 特性:
//   - 空值安全: 自动跳过 nil 的 ModelUnitInfo
//   - 保持映射结构: 维持原有的键值对应关系
func convertAPIModelUnitInfoMapToPB(apiUnits map[string]*api.ModelUnitInfo) map[string]*pb.ModelUnitInfo {
	if apiUnits == nil {
		return nil
	}

	pbUnits := make(map[string]*pb.ModelUnitInfo, len(apiUnits))
	for key, apiUnit := range apiUnits {
		if apiUnit != nil {
			pbUnits[key] = convertAPIModelUnitInfoToPB(apiUnit)
		}
	}

	return pbUnits
}

// convertUUIDSliceToStringSlice 转换UUID切片为字符串切片
// 将内部使用的 UUID 类型转换为 protobuf 兼容的字符串格式
//
// 参数:
//   - uuids: UUID 切片，可能为 nil
//
// 返回值:
//   - []string: 字符串切片，每个元素为对应 UUID 的字符串表示，如果输入为 nil 则返回 nil
//
// 使用场景: 主要用于将 BadIDs 等 UUID 列表转换为 protobuf 响应格式
func convertUUIDSliceToStringSlice(uuids []types.UUID) []string {
	if uuids == nil {
		return nil
	}

	strings := make([]string, len(uuids))
	for i, uuid := range uuids {
		strings[i] = uuid.String()
	}

	return strings
}

// ==================== Header 解析和权限校验函数 ====================

// UserContext 用户上下文信息
// 包含从 header 中解析出的用户身份和组织信息
type UserContext struct {
	UserID         int64           // 用户ID
	OrganizationID types.UUID      // 组织ID，可能为空
	ProjectID      types.UUID      // 项目ID，可能为空
	OwnerType      types.OwnerType // 资源所有者类型
	OwnerID        string          // 资源所有者ID
}

// ParseUserContextFromHeader 从 header 中解析用户上下文信息
// 这是 service 层的通用函数，用于从请求头中提取用户身份和组织信息
//
// 功能：
// 1. 从 header 中提取 user id、organization id、project id
// 2. 验证 ID 格式的有效性
// 3. 根据解析结果设置 owner type 和 owner id
//
// 参数：
// - header *common.Header: 请求头信息
//
// 返回值：
// - *UserContext: 解析出的用户上下文信息
// - error: 解析失败时的错误信息
func ParseUserContextFromHeader(header *common.Header) (*UserContext, error) {
	if header == nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "header is required")
	}

	userContext := &UserContext{}

	// 解析用户ID
	if err := parseUserID(header, userContext); err != nil {
		return nil, err
	}

	// 解析组织ID和项目ID（可能为空）
	if err := parseContextIDs(header, userContext); err != nil {
		return nil, err
	}

	// 设置 owner type 和 owner id
	userContext.OwnerType, userContext.OwnerID = determineOwnerTypeAndID(
		userContext.UserID,
		userContext.OrganizationID,
		userContext.ProjectID,
	)

	return userContext, nil
}

// parseUserID 解析用户ID
func parseUserID(header *common.Header, userContext *UserContext) error {
	if header.User == nil || header.User.Id == 0 {
		return errors.NewRPCErrorf(codes.InvalidArguments, "user information is required in header")
	}
	userContext.UserID = header.User.Id
	return nil
}

// parseContextIDs 解析组织ID和项目ID
func parseContextIDs(header *common.Header, userContext *UserContext) error {
	if header.Context == nil {
		return nil
	}

	// 解析组织ID
	if err := parseOrganizationID(header.Context, userContext); err != nil {
		return err
	}

	// 解析项目ID
	return parseProjectID(header.Context, userContext)
}

// parseOrganizationID 解析组织ID
func parseOrganizationID(context *common.Context, userContext *UserContext) error {
	if orgIDStr := context.OrganizationId; orgIDStr != "" {
		orgID, err := types.ParseUUID(orgIDStr)
		if err != nil {
			return errors.NewRPCErrorf(
				codes.InvalidArguments,
				"invalid organization ID format: %v", err)
		}
		userContext.OrganizationID = orgID
	}
	return nil
}

// parseProjectID 解析项目ID
func parseProjectID(context *common.Context, userContext *UserContext) error {
	if projectIDStr := context.ProjectId; projectIDStr != "" {
		projectID, err := types.ParseUUID(projectIDStr)
		if err != nil {
			return errors.NewRPCErrorf(
				codes.InvalidArguments,
				"invalid project ID format: %v", err)
		}
		userContext.ProjectID = projectID
	}
	return nil
}

// determineOwnerTypeAndID 根据用户信息确定资源所有者类型和ID
//
// 优先级规则：
// 1. 如果有 project id，则为项目级资源 (PROJECT)
// 2. 如果只有 organization id，则为组织级资源 (ORGANIZATION)
// 3. 如果都没有，则为个人资源 (PERSONAL)
//
// 参数：
// - userID int64: 用户ID
// - organizationID types.UUID: 组织ID，可能为空
// - projectID types.UUID: 项目ID，可能为空
//
// 返回值：
// - types.OwnerType: 资源所有者类型
// - string: 资源所有者ID
func determineOwnerTypeAndID(
	userID int64,
	organizationID, projectID types.UUID,
) (ownershipType types.OwnerType, ownerShipID string) {
	// 如果有项目ID，则为项目级资源
	if !projectID.IsEmpty() {
		return types.OwnerTypeProject, projectID.String()
	}

	// 如果只有组织ID，则为组织级资源
	if !organizationID.IsEmpty() {
		return types.OwnerTypeOrganization, organizationID.String()
	}

	// 否则为个人资源
	return types.OwnerTypeUser, fmt.Sprintf("%d", userID)
}

// checkModelPermission 检查用户是否有指定的模型权限
// 这是一个通用的权限检查函数，用于验证用户在特定组织或项目中是否具有相应的模型操作权限
//
// 参数:
//   - userID: 用户ID
//   - orgUUID: 组织UUID（可选，为空UUID时不检查组织级权限）
//   - projectUUID: 项目UUID（可选，为空UUID时不检查项目级权限）
//   - permission: 需要检查的权限类型
//
// 注意: orgUUID 和 projectUUID 不能同时为空
//
// 返回:
//   - error: 如果没有权限或检查失败，返回相应的错误；否则返回nil
func checkModelPermission(userID int64, orgUUID types.UUID, projectUUID types.UUID, permission string) error {
	// 验证参数：orgUUID 和 projectUUID 不能同时为空
	if orgUUID.IsEmpty() && projectUUID.IsEmpty() {
		return errors.NewRPCErrorf(codes.InvalidArguments, "orgUUID and projectUUID cannot both be empty")
	}

	_ = userID
	_ = orgUUID
	_ = projectUUID
	_ = permission
	return nil
	//nolint:gocritic // TODO: 临时注释掉权限检查，等GetOrgUnitsUserHasPermission实现后再恢复
	// 获取用户有指定权限的所有组织和项目
	// allowedOrgUnits, err := internalapi.GetOrgUnitsUserHasPermission(userID, permission, false)
	// if err != nil {
	//	return errors.NewRPCErrorf(codes.PermissionDenied, "failed to check permissions: %v", err)
	// }

	//nolint:gocritic // 验证当前组织和项目是否在允许的列表中，必须同时通过组织和项目权限检查
	// var hasOrgPermission, hasProjectPermission bool
	// for _, orgUnit := range allowedOrgUnits {
	//	// 检查组织级权限（如果提供了 orgUUID）
	//	if !orgUUID.IsEmpty() && orgUnit.Type == types.OrgUnitTypeOrganization && orgUnit.ID == orgUUID {
	//		hasOrgPermission = true
	//	}
	//	// 检查项目级权限（如果提供了 projectUUID）
	//	if !projectUUID.IsEmpty() && orgUnit.Type == types.OrgUnitTypeProject && orgUnit.ID == projectUUID {
	//		hasProjectPermission = true
	//	}
	// }
	// // 必须同时有组织权限和项目权限才能通过验证
	// if hasOrgPermission && hasProjectPermission {
	//	return nil
	// }

	// return errors.NewRPCErrorf(codes.PermissionDenied,
	//	"insufficient permission to perform this operation in the specified organization/project")
}

// isAdmin 检查用户是否为平台管理员
//
// 功能说明：
// 该函数用于检查指定用户是否具有平台管理员权限。
// 平台管理员拥有对所有模型的访问和管理权限，不受组织和项目权限限制。
//
// 参数：
// - userID int64: 用户ID
//
// 返回值：
// - bool: 如果用户是平台管理员返回 true，否则返回 false
// - error: 检查过程中的错误，如果发生错误则返回相应错误信息
//
// TODO: 未来实现步骤
// 1. 调用 IAM 服务的 GetUser 接口获取用户详细信息
// 2. 检查用户的全局角色列表 (global_role_name_list)
// 3. 判断是否包含 "Admin" 角色（对应 PlatformRoleAdmin）
// 4. 根据角色信息返回相应的权限判断结果
//
// 实现示例（未来）：
// ```go
// // 调用 IAM 服务获取用户信息
//
//	userInfo, err := iamService.GetUser(ctx, &pb.GetUserRequest{
//	    Header: &common.Header{User: &common.User{Id: userID}},
//	    UserId: userID,
//	})
//
//	if err != nil {
//	    return false, fmt.Errorf("failed to get user info: %v", err)
//	}
//
// // 检查是否包含平台管理员角色
//
//	for _, roleName := range userInfo.GlobalRoleNameList {
//	    if roleName == "Admin" { // 对应 internal/api/iam_vars.go 中的 PlatformRoleAdmin
//	        return true, nil
//	    }
//	}
//
// return false, nil
// ```
//
//nolint:unparam // error return is kept for future IAM integration
func isAdmin(userID int64) (bool, error) {
	// TODO: 实现真正的平台管理员权限检查逻辑
	// 需要调用 IAM 服务获取用户角色信息并检查是否包含 "Admin" 角色

	// 临时实现：可以根据需要添加特定的管理员用户ID判断
	if userID == 1 { // 假设用户ID为1的是管理员
		return true, nil
	}

	return false, nil
}

// checkOrgUnitActive 检查组织单元（组织或项目）是否处于活跃状态
// 根据提供的组织ID和项目ID，智能判断需要检查的组织单元类型
//
// 参数:
//   - db: 数据库连接
//   - orgUUID: 组织UUID，如果为空则只检查项目
//   - projectUUID: 项目UUID，如果为空则只检查组织
//
// 返回:
//   - error: 如果组织单元不活跃或检查失败，返回相应错误
func checkOrgUnitActive(db *gorm.DB, orgUUID, projectUUID types.UUID) error {
	// 如果项目ID存在，优先检查项目状态（项目状态会递归检查其父组织）
	if !projectUUID.IsEmpty() {
		pass, err := internalapi.IsOrgUnitActive(
			db,
			internalapi.OrgUnit{
				Type: string(types.OrgUnitTypeProject),
				ID:   projectUUID,
			})
		if err != nil {
			return errors.NewRPCErrorf(codes.FailOnDBOperations, "failed to check project status: %v", err)
		}
		if !pass {
			return errors.NewRPCErrorf(codes.InactiveUserOrOrgUnit, "project or its parent organization is inactive")
		}
		return nil
	}

	// 如果只有组织ID，检查组织状态
	if !orgUUID.IsEmpty() {
		pass, err := internalapi.IsOrgUnitActive(
			db,
			internalapi.OrgUnit{
				Type: string(types.OrgUnitTypeOrganization),
				ID:   orgUUID,
			})
		if err != nil {
			return errors.NewRPCErrorf(codes.FailOnDBOperations, "failed to check organization status: %v", err)
		}
		if !pass {
			return errors.NewRPCErrorf(codes.InactiveUserOrOrgUnit, "organization is inactive")
		}
		return nil
	}

	// 如果组织ID和项目ID都为空，返回错误
	return errors.NewRPCErrorf(codes.InvalidArguments, "both organization ID and project ID are empty")
}
