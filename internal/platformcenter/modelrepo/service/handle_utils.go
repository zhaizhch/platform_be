package service

import (
	"context"
	"fmt"
	"strings"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/common/util"
	authinternalapi "gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/internalapi"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/api"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/modelrepo"

	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// ==================== 类型转换辅助函数 ====================
// 以下函数负责在 gRPC protobuf 类型和内部 API 类型之间进行转换
// 这种设计模式提供了协议无关性，便于后续扩展和维护

var pbModelTypeToAPI = map[pb.ModelType]api.ModelType{
	pb.ModelType_LLM:                    types.ModelTypeLLM,
	pb.ModelType_EMBEDDING:              types.ModelTypeEmbedding,
	pb.ModelType_RERANK:                 types.ModelTypeRerank,
	pb.ModelType_MLLM:                   types.ModelTypeMLLM,
	pb.ModelType_IMAGE_GENERATION:       types.ModelTypeImageGeneration,
	pb.ModelType_IMAGE_DETECTION:        types.ModelTypeImageDetection,
	pb.ModelType_IMAGE_CLASSIFICATION:   types.ModelTypeImageClassification,
	pb.ModelType_VIDEO_GENERATION:       types.ModelTypeVideoGeneration,
	pb.ModelType_VIDEO_DETECTION:        types.ModelTypeVideoDetection,
	pb.ModelType_VIDEO_CLASSIFICATION:   types.ModelTypeVideoClassification,
	pb.ModelType_TTS:                    types.ModelTypeTTS,
	pb.ModelType_TEXT_TO_AUDIO:          types.ModelTypeTextToAudio,
	pb.ModelType_ASR:                    types.ModelTypeASR,
	pb.ModelType_AUDIO_TO_AUDIO:         types.ModelTypeAudioToAudio,
	pb.ModelType_AUDIO_CLASSIFICATION:   types.ModelTypeAudioClassification,
	pb.ModelType_VAD:                    types.ModelTypeVAD,
	pb.ModelType_NLP_OTHER:              types.ModelTypeNLPOther,
	pb.ModelType_MULTIMODAL_OTHER:       types.ModelTypeMultimodalOther,
	pb.ModelType_CV_OTHER:               types.ModelTypeCVOther,
	pb.ModelType_AUDIO_OTHER:            types.ModelTypeAudioOther,
	pb.ModelType_MACHINE_LEARNING:       types.ModelTypeMachineLearning,
	pb.ModelType_OTHER_OTHER:            types.ModelTypeOtherOther,
	pb.ModelType_MODEL_TYPE_UNSPECIFIED: types.ModelTypeUnspecified,
}

// convertPBModelTypeToAPI 转换模型类型
// 将 gRPC protobuf 定义的模型类型转换为内部 API 类型
func convertPBModelTypeToAPI(pbType pb.ModelType) api.ModelType {
	if t, ok := pbModelTypeToAPI[pbType]; ok {
		return t
	}
	return types.ModelTypeUnspecified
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

// convertPBUsageToAPI converts protobuf usage string to API usage.
// Protobuf contract uses canonical kebab-case string, e.g. "text-generation".
func convertPBUsageToAPI(pbUsage string) api.Usage {
	return api.Usage(pbUsage)
}

// convertPBSourceWebsiteToAPI 转换来源网站
// 将 gRPC protobuf 定义的模型来源网站转换为内部 API 类型
// 支持的来源网站：HuggingFace、ModelScope
func convertPBSourceWebsiteToAPI(pbWebsite pb.SourceWebsite) api.SourceWebsite {
	switch pbWebsite {
	case pb.SourceWebsite_HUGGINGFACE_MIRROR:
		return types.SourceWebsiteHuggingface
	case pb.SourceWebsite_MODELSCOPE:
		return types.SourceWebsiteModelscope
	default:
		return "" // 未指定时返回空字符串，符合数据库约束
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

	// 直接映射扁平结构的字段
	apiSpecs.MaxContextLength = pbSpecs.MaxContextLength
	apiSpecs.ModelFamily = pbSpecs.ModelFamily
	apiSpecs.SupportThinking = pbSpecs.SupportThinking
	apiSpecs.EmbeddingDimensions = pbSpecs.EmbeddingDimensions
	apiSpecs.EmbeddingTokens = pbSpecs.EmbeddingTokens
	apiSpecs.SchemaVersion = pbSpecs.SchemaVersion

	return apiSpecs
}

// convertAPIRevisionToPB converts an API ModelRevision to protobuf ModelRevision.
//
// Impact scope:
//   - This function is only used when building `pb.Model.Revisions` from `api.Model.Revisions`
//     in `ConvertAPIModelToPB` (e.g. GetModel with include_revisions, and CreateModel response
//     paths that return a `pb.Model` containing revisions).
//   - It is NOT used by `ListModelRevisions` or `GetModelRevision`, which manually assemble
//     `pb.ModelRevision` in `revision_handler.go`.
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
// 状态流转顺序：
//   - 工单方式（MANUAL_UPLOAD）：CREATED -> ALLOCATED -> IMPORTING -> IMPORT_COMMITTING -> IMPORTED -> AVAILABLE
//   - 非工单方式（DOWNLOAD、SAVE_AS）：CREATED -> ALLOCATED -> IMPORTING -> AVAILABLE
//   - 分享流程（SHARE）：CREATED -> ALLOCATED -> AVAILABLE
//
// 注意：IMPORT_COMMITTING 是 revision 状态，映射到模型的 IMPORTING 状态，不是 model 状态
func convertAPIModelStateToPB(apiState api.ModelState) pb.ModelState {
	switch apiState {
	case types.ModelStateCreated:
		return pb.ModelState_CREATED
	case types.ModelStateAllocated:
		return pb.ModelState_ALLOCATED
	case types.ModelStateImporting:
		return pb.ModelState_IMPORTING
	case types.ModelStateImported:
		return pb.ModelState_IMPORTED
	case types.ModelStateAvailable:
		return pb.ModelState_AVAILABLE
	case types.ModelStateUnavailable:
		return pb.ModelState_UNAVAILABLE
	case types.ModelStateDeleting:
		return pb.ModelState_DELETING
	default:
		// 如果出现未知状态（包括不应该出现的 IMPORT_COMMITTING），返回 UNSPECIFIED
		// 注意：IMPORT_COMMITTING 是 revision 状态，不应该出现在 models 表中
		// 如果数据库约束正确，这里不应该执行到
		return pb.ModelState_MODEL_STATE_UNSPECIFIED
	}
}

// convertAPIRevisionStateToPB 转换版本状态
// 状态流转顺序：CREATED -> ALLOCATED -> IMPORTING -> IMPORT_COMMITTING -> IMPORTED -> AVAILABLE / UNAVAILABLE -> DELETING
func convertAPIRevisionStateToPB(state api.RevisionState) pb.RevisionState {
	switch state {
	case types.RevisionStateCreated:
		return pb.RevisionState_REVISION_CREATED
	case types.RevisionStateAllocated:
		return pb.RevisionState_REVISION_ALLOCATED
	case types.RevisionStateImporting:
		return pb.RevisionState_REVISION_IMPORTING
	case types.RevisionStateImportCommitting:
		return pb.RevisionState_REVISION_IMPORT_COMMITTING
	case types.RevisionStateImported:
		return pb.RevisionState_REVISION_IMPORTED
	case types.RevisionStateAvailable:
		return pb.RevisionState_REVISION_AVAILABLE
	case types.RevisionStateUnavailable:
		return pb.RevisionState_REVISION_UNAVAILABLE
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
	// NOTE: Protobuf enum names share one scope across enums.
	// Model type uses `OTHER_OTHER` while internal/DB uses "OTHER_OTHER".
	if string(apiType) == string(types.ModelTypeOtherOther) {
		return pb.ModelType_OTHER_OTHER
	}
	return pb.ModelType(pb.ModelType_value[string(apiType)])
}

// convertAPILanguageToPB 转换语言类型
// 将内部 API 语言类型转换为 gRPC protobuf 语言类型
// 使用 protobuf 枚举值映射进行转换
func convertAPILanguageToPB(apiLanguage api.Language) pb.Language {
	return pb.Language(pb.Language_value[string(apiLanguage)])
}

// convertPBUsagesToAPI converts protobuf usage strings to API.
func convertPBUsagesToAPI(pbUsages []string) []api.Usage {
	if pbUsages == nil {
		return nil
	}
	apiUsages := make([]api.Usage, len(pbUsages))
	for i, pbUsage := range pbUsages {
		apiUsages[i] = convertPBUsageToAPI(pbUsage)
	}
	return apiUsages
}

func convertPBCategoriesToAPI(pbCategories []pb.ModelCategory) []types.ModelCategory {
	if pbCategories == nil {
		return nil
	}
	out := make([]types.ModelCategory, 0, len(pbCategories))
	for _, c := range pbCategories {
		if c == pb.ModelCategory_MODEL_CATEGORY_UNSPECIFIED {
			continue
		}
		switch c {
		case pb.ModelCategory_NLP:
			out = append(out, types.ModelCategoryNLP)
		case pb.ModelCategory_MULTIMODAL:
			out = append(out, types.ModelCategoryMultimodal)
		case pb.ModelCategory_CV:
			out = append(out, types.ModelCategoryCV)
		case pb.ModelCategory_AUDIO:
			out = append(out, types.ModelCategoryAudio)
		case pb.ModelCategory_OTHER:
			out = append(out, types.ModelCategoryOther)
		}
	}
	return out
}

func convertPBCategoryToAPI(pbCategory pb.ModelCategory) types.ModelCategory {
	switch pbCategory {
	case pb.ModelCategory_NLP:
		return types.ModelCategoryNLP
	case pb.ModelCategory_MULTIMODAL:
		return types.ModelCategoryMultimodal
	case pb.ModelCategory_CV:
		return types.ModelCategoryCV
	case pb.ModelCategory_AUDIO:
		return types.ModelCategoryAudio
	case pb.ModelCategory_OTHER:
		return types.ModelCategoryOther
	default:
		return ""
	}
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

	// 直接映射扁平结构的字段
	pbSpecs.MaxContextLength = apiSpecs.MaxContextLength
	pbSpecs.ModelFamily = apiSpecs.ModelFamily
	pbSpecs.SupportThinking = apiSpecs.SupportThinking
	pbSpecs.EmbeddingDimensions = apiSpecs.EmbeddingDimensions
	pbSpecs.EmbeddingTokens = apiSpecs.EmbeddingTokens
	pbSpecs.SchemaVersion = apiSpecs.SchemaVersion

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

// ConvertAPIModelToPB 转换API模型到protobuf模型
// 将内部 API 模型实体转换为 gRPC protobuf 模型实体
// 处理复杂的嵌套结构和可选字段
func ConvertAPIModelToPB(apiModel *api.Model) *pb.Model {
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
		Category:         pb.ModelCategory(pb.ModelCategory_value[string(apiModel.Category)]),
		Type:             convertAPIModelTypeToPB(apiModel.Type),
		Usages:           usagesToStringSlice(apiModel.Usages),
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
		Tags:             apiModel.Tags,
		State:            convertAPIModelStateToPB(apiModel.State),
		CreatedAt:        timestamppb.New(apiModel.CreatedAt),
		UpdatedAt:        timestamppb.New(apiModel.UpdatedAt),
		SourceWebsite:    convertAPISourceWebsiteToPB(apiModel.SourceWebsite),
		SourceModelId:    apiModel.SourceModelID,
		Specs:            pbSpecs,
		ExtraInfo:        convertMapToStruct(apiModel.ExtraInfo),
		Revisions:        pbRevisions,
		SystemTags:       apiModel.SystemTags,
	}
}

// ConvertAPIRecommendedModelListItemToPB 推荐列表单项 API -> protobuf
func ConvertAPIRecommendedModelListItemToPB(item *api.RecommendedModelListItem) *pb.RecommendedModelListItem {
	if item == nil {
		return nil
	}
	out := &pb.RecommendedModelListItem{
		Model: ConvertAPIModelToPB(item.Model),
	}
	out.Slogan = item.Slogan
	out.ImageId = item.ImageID
	if item.RecommendedAt != nil {
		out.RecommendedAt = timestamppb.New(*item.RecommendedAt)
	}
	out.Operator = item.Operator
	out.RecommendScore = item.RecommendScore
	return out
}

func usagesToStringSlice(usages []api.Usage) []string {
	if len(usages) == 0 {
		return []string{}
	}
	out := make([]string, 0, len(usages))
	for _, u := range usages {
		s := strings.TrimSpace(string(u))
		if s == "" || api.Usage(s) == types.UsageUnspecified {
			continue
		}
		out = append(out, s)
	}
	return out
}

// ConvertAPIModelListItemToPB converts lightweight API model list item to protobuf list item.
func ConvertAPIModelListItemToPB(item *api.ModelListItem) *pb.ModelListItem {
	if item == nil {
		return nil
	}

	var pbRevisions []*pb.ModelRevisionListItem
	if item.Revisions != nil {
		pbRevisions = make([]*pb.ModelRevisionListItem, len(item.Revisions))
		for i, revision := range item.Revisions {
			pbRevisions[i] = &pb.ModelRevisionListItem{
				Id:    revision.ID,
				Name:  revision.Name,
				State: convertAPIRevisionStateToPB(revision.State),
			}
		}
	}

	out := &pb.ModelListItem{
		Id:               item.ID,
		Name:             item.Name,
		State:            convertAPIModelStateToPB(item.State),
		Ownertype:        convertAPIOwnerTypeToPB(item.OwnerType),
		Builtin:          item.Builtin,
		CreatorId:        item.CreatorID,
		CreatorName:      item.CreatorName,
		OwnerName:        item.OwnerName,
		Category:         pb.ModelCategory(pb.ModelCategory_value[string(item.Category)]),
		Type:             convertAPIModelTypeToPB(item.Type),
		Usages:           usagesToStringSlice(item.Usages),
		Language:         convertAPILanguageToPB(item.Language),
		Recommended:      item.Recommended,
		CreatedAt:        timestamppb.New(item.CreatedAt),
		UpdatedAt:        timestamppb.New(item.UpdatedAt),
		Revisions:        pbRevisions,
		SystemTags:       item.SystemTags,
		OrganizationName: item.OrganizationName,
		ProjectName:      item.ProjectName,
	}
	if item.OrganizationID != nil {
		org := *item.OrganizationID
		out.OrganizationId = &org
	}
	if item.ProjectID != nil {
		pid := *item.ProjectID
		out.ProjectId = &pid
	}
	if item.OwnerID != nil {
		oid := *item.OwnerID
		out.OwnerId = &oid
	}
	return out
}

// ConvertAPIAvailableModelItemToPB converts available model item to protobuf.
func ConvertAPIAvailableModelItemToPB(item *api.AvailableModelItem) *pb.AvailableModelItem {
	if item == nil {
		return nil
	}

	pbRevs := make([]*pb.AvailableRevisionItem, 0, len(item.Revisions))
	for _, r := range item.Revisions {
		if r == nil {
			continue
		}
		pbRevs = append(pbRevs, &pb.AvailableRevisionItem{
			Id:   r.ID,
			Name: r.Name,
		})
	}

	out := &pb.AvailableModelItem{
		Id:        item.ID,
		Name:      item.Name,
		Ownertype: convertAPIOwnerTypeToPB(item.OwnerType),
		Builtin:   item.Builtin,
		Revisions: pbRevs,
		Category:  pb.ModelCategory(pb.ModelCategory_value[string(item.Category)]),
		Type:      convertAPIModelTypeToPB(item.Type),
		Usages:    usagesToStringSlice(item.Usages),
	}

	if item.OrganizationID != nil {
		out.OrganizationId = item.OrganizationID
	}
	if item.ProjectID != nil {
		out.ProjectId = item.ProjectID
	}
	if item.OwnerID != nil {
		out.OwnerId = item.OwnerID
	}

	return out
}

// convertPBPagingRequestToPB 处理分页请求
// 对 gRPC protobuf 分页请求进行预处理
// 如果 paging 为 nil 或 pageSize 为 -1，返回原样（nil 或包含 pageSize=-1），表示返回全部数据
// 这不是类型转换函数，而是参数传递函数
//
// 参数:
//   - pbPaging: protobuf 分页请求，可能为 nil 或包含 pageSize=-1
//
// 返回值:
//   - *common.PagingRequest: 原样返回，允许业务层判断是否需要返回全部数据
func convertPBPagingRequestToPB(pbPaging *common.PagingRequest) *common.PagingRequest {
	// 返回原样，允许业务层判断是否需要返回全部数据
	// 如果 paging 为 nil 或 pageSize 为 -1，业务层会返回全部数据
	return pbPaging
}

// ConvertModelTypesToAPI 转换模型类型列表
// 将 gRPC protobuf 定义的模型类型列表转换为内部 API 类型列表
func ConvertModelTypesToAPI(pbTypes []pb.ModelType) []api.ModelType {
	apiTypes := make([]api.ModelType, len(pbTypes))
	for i, pbType := range pbTypes {
		apiTypes[i] = convertPBModelTypeToAPI(pbType)
	}
	return apiTypes
}

// convertOwnerTypesToAPI 转换属主类型列表
// 将 gRPC protobuf 定义的属主类型列表转换为内部 API 类型列表
// 支持的属主类型：个人、项目、组织、平台
func convertOwnerTypesToAPI(pbOwnerTypes []common.Ownership) []api.OwnerType {
	apiOwnerTypes := make([]api.OwnerType, len(pbOwnerTypes))
	for i, pbOwnerType := range pbOwnerTypes {
		apiOwnerTypes[i] = convertPBOwnerTypeToAPI(pbOwnerType)
	}
	return apiOwnerTypes
}

// convertPBOwnerTypeToAPI 转换属主类型
// 将 gRPC protobuf 定义的属主类型转换为内部 API 类型
func convertPBOwnerTypeToAPI(pbOwnerType common.Ownership) api.OwnerType {
	switch pbOwnerType {
	case common.Ownership_user:
		return types.OwnerTypeUser
	case common.Ownership_project:
		return types.OwnerTypeProject
	case common.Ownership_organization:
		return types.OwnerTypeOrganization
	case common.Ownership_platform:
		return types.OwnerTypePlatform
	default:
		return types.OwnerTypeUser // 默认值
	}
}

// convertAPIDenialReasonToPB 转换拒绝原因
// 将内部 API 拒绝原因转换为 gRPC protobuf 拒绝原因
func convertAPIDenialReasonToPB(apiReason *api.DenialReason) *pb.DenialReason {
	if apiReason == nil {
		return nil
	}
	pbReason := pb.DenialReason(*apiReason)
	return &pbReason
}

// convertAPIOwnerTypeToPB 转换属主类型
// 将内部 API 属主类型转换为 gRPC protobuf 属主类型
func convertAPIOwnerTypeToPB(apiOwnerType api.OwnerType) common.Ownership {
	switch apiOwnerType {
	case types.OwnerTypeUser:
		return common.Ownership_user
	case types.OwnerTypeProject:
		return common.Ownership_project
	case types.OwnerTypeOrganization:
		return common.Ownership_organization
	case types.OwnerTypePlatform:
		return common.Ownership_platform
	default:
		return common.Ownership_OWNERSHIP_UNSPECIFIED // 默认值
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

// checkOrgUnitMembership 检查用户在单个组织单元（组织或项目）中的成员关系
// 这是一个辅助函数，用于统一处理组织和项目的成员检查逻辑
//
// 参数:
//   - userID: 用户ID
//   - orgUnitID: 组织单元UUID（组织或项目），不能为空
//   - orgUnitType: 组织单元类型（types.OrganizationLevel 或 types.ProjectLevel）
//   - failOnNonActive: 是否在非活跃组织/项目时失败
//   - inManagementMode: 是否处于管理模式
//   - checkMemberFunc: 检查成员关系的函数（IsOrganizationMember 或 IsProjectMember）
//
// 返回:
//   - error: 如果检查失败，返回相应的错误；否则返回nil
//
// 注意：
//   - 当 failOnNonActive=true 时，如果检查失败，可能是用户不是成员，也可能是组织单元被冻结
//   - 具体的错误原因应该由 IAM 层返回细粒度错误码，这里只返回统一的权限错误信息
func (s *ModelRepoService) checkOrgUnitMembership(
	userID int64,
	orgUnitID types.UUID,
	orgUnitType string,
	failOnNonActive bool,
	inManagementMode bool,
	checkMemberFunc func(int64, types.UUID, bool, bool) (bool, error),
) error {
	// 注意：orgUnitID 和 orgUnitType 的有效性由调用方 checkUserMembership 保证
	// 调用方在调用此函数前已经检查了 !orgUUID.IsEmpty() 和 !projectUUID.IsEmpty()
	// orgUnitType 传入的是常量 types.OrganizationLevel 或 types.ProjectLevel，不可能为空
	isMember, err := checkMemberFunc(userID, orgUnitID, failOnNonActive, inManagementMode)
	if err != nil {
		return errors.NewRPCErrorf(
			codes.PermissionDenied,
			"failed to check %s membership: %v",
			orgUnitType,
			err,
		)
	}

	if isMember {
		return nil
	}

	// 检查失败时，返回统一的错误信息
	// 注意：具体的失败原因（不是成员 vs 组织单元被冻结）应该由 IAM 层通过错误码区分
	// 这里只返回统一的权限错误，避免在业务层做冗余的二次检查
	return errors.NewRPCErrorf(
		codes.PermissionDenied,
		"user %d does not have permission to access %s %s, user may not be a member or the %s is in a non-operational state",
		userID,
		orgUnitType,
		orgUnitID.String(),
		orgUnitType,
	)
}

// checkUserMembership 检查用户成员关系
// 这是一个通用的内部工具函数，用于检查用户是否加入了相应的组织和项目
//
// 参数:
//   - userID: 用户ID
//   - orgUUID: 组织UUID（可选，为空时不检查组织权限）
//   - projectUUID: 项目UUID（可选，为空时不检查项目权限）
//   - inManagementMode: 是否处于管理模式，会传递到底层的权限检查接口
//   - failOnNonActive: 是否在非活跃组织/项目时失败
//
// 返回:
//   - error: 如果检查失败，返回相应的错误；否则返回nil
func (s *ModelRepoService) checkUserMembership(
	userID int64,
	orgUUID, projectUUID types.UUID,
	inManagementMode bool,
	failOnNonActive bool,
) error {
	// 检查 userID 不可为空
	if userID <= 0 {
		return errors.NewRPCErrorf(codes.InvalidArguments, "userID cannot be empty")
	}

	// 检查组织权限（如果组织ID不为空）
	if !orgUUID.IsEmpty() {
		if err := s.checkOrgUnitMembership(
			userID,
			orgUUID,
			types.OrganizationLevel,
			failOnNonActive,
			inManagementMode,
			s.authClient.IsOrganizationMember,
		); err != nil {
			return err
		}
	}

	// 检查项目权限（如果项目ID不为空）
	if !projectUUID.IsEmpty() {
		if err := s.checkOrgUnitMembership(
			userID,
			projectUUID,
			types.ProjectLevel,
			failOnNonActive,
			inManagementMode,
			s.authClient.IsProjectMember,
		); err != nil {
			return err
		}
	}

	return nil
}

// ==================== Service Token 权限检查函数 ====================

// extractUserInfoFromContext 从 context 中提取用户信息
// 这是一个通用的辅助函数，用于从 context 中提取 userID 和 userName
// 封装了 types.HeaderFromContext 和 types.GetHeaderInfo 的组合使用，并统一错误处理
//
// 注意：虽然 common 包中已有 types.HeaderFromContext 和 types.GetHeaderInfo，
// 但此函数提供了更高层次的抽象：
// 1. 统一错误处理（返回 RPC 错误而非 bool）
// 2. 同时返回 userID 和 userName（GetHeaderInfo 不返回 userName）
// 3. 简化调用方的代码
//
// 参数:
//   - ctx: 请求上下文
//
// 返回:
//   - userID: 用户ID
//   - userName: 用户名
//   - error: 如果提取失败，返回相应的错误；否则返回nil
func (s *ModelRepoService) extractUserInfoFromContext(ctx context.Context) (userID int64, userName string, err error) {
	header, ok := types.HeaderFromContext(ctx)
	if !ok {
		return 0, "", errors.NewRPCErrorf(codes.InvalidArguments, "failed to get header from context")
	}

	// 使用 common 包中的 GetHeaderInfo 提取 userID
	userID, _, _, _ = types.GetHeaderInfo(header)

	// GetHeaderInfo 不返回 userName，需要单独提取
	if header.User != nil {
		userName = header.User.GetUsername()
	}

	return userID, userName, nil
}

// checkServiceTokenOnly 检查是否仅允许 service token 调用
// 用于需要严格限制为系统内部调用的接口（如工单流程相关接口）
//
// 参数:
//   - ctx: 请求上下文
//   - operationName: 操作名称，用于错误消息（如 "CompleteUpload"）
//
// 返回:
//   - error: 如果检查失败，返回相应的错误；否则返回nil
func (s *ModelRepoService) checkServiceTokenOnly(ctx context.Context, operationName string) error {
	userID, userName, err := s.extractUserInfoFromContext(ctx)
	if err != nil {
		return err
	}

	// 检查 userID 是否有效
	if userID <= 0 {
		return errors.NewRPCErrorf(codes.InvalidArguments, "userID is required")
	}

	// 仅允许 service token 调用
	if !authinternalapi.IsServiceUser(userID, userName) {
		return errors.NewRPCErrorf(
			codes.PermissionDenied,
			"%s requires service token",
			operationName,
		)
	}

	return nil
}

// checkServiceTokenOrGlobalAdmin 检查是否允许 service token 或 global admin 调用
// 用于需要系统级权限但也要支持管理员操作的接口（如资源清理、监控查询等）
//
// 参数:
//   - ctx: 请求上下文
//   - operationName: 操作名称，用于错误消息（如 "DeleteWithScope"）
//
// 返回:
//   - error: 如果检查失败，返回相应的错误；否则返回nil
func (s *ModelRepoService) checkServiceTokenOrGlobalAdmin(ctx context.Context, operationName string) error {
	userID, userName, err := s.extractUserInfoFromContext(ctx)
	if err != nil {
		return err
	}

	// 检查 userID 是否有效
	if userID <= 0 {
		return errors.NewRPCErrorf(codes.InvalidArguments, "userID is required")
	}

	// 允许 service token 或 global admin
	if !authinternalapi.IsServiceUser(userID, userName) {
		// 检查是否为 global admin
		db := s.comp.GetDB()
		if !authinternalapi.IsGlobalAdmin(db, userID) {
			return errors.NewRPCErrorf(
				codes.PermissionDenied,
				"%s requires service token or global admin permission",
				operationName,
			)
		}
	}

	return nil
}
