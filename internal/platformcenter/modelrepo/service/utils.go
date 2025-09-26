package service

import (
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/common/util"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/api"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/modelrepo"

	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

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
	case pb.ImportMethod_MANUAL_UPLOAD:
		return types.ImportMethodManualUpload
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

// convertRevisionStateToProto 将API层的RevisionState转换为protobuf的RevisionState
func convertRevisionStateToProto(state api.RevisionState) pb.RevisionState {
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

// convertImportMethodToProto 将API层的ImportMethod转换为protobuf的ImportMethod
func convertImportMethodToProto(method api.ImportMethod) pb.ImportMethod {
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
		ClusterId:      util.DerefString(apiModel.ClusterID),
		OrganizationId: util.DerefString(apiModel.OrganizationID),
		ProjectId:      util.DerefString(apiModel.ProjectID),
		OwnerId:        util.DerefInt64(apiModel.OwnerID),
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
//   - orgUUID: 组织UUID
//   - projectUUID: 项目UUID
//   - permission: 需要检查的权限类型
//
// 返回:
//   - error: 如果没有权限或检查失败，返回相应的错误；否则返回nil
func checkModelPermission(userID int64, orgUUID, projectUUID types.UUID, permission string) error {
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

	//nolint:gocritic // 验证当前组织和项目是否在允许的列表中
	// for _, orgUnit := range allowedOrgUnits {
	//	if (orgUnit.Type == types.OrgUnitTypeOrganization && orgUnit.ID == orgUUID) ||
	//		(orgUnit.Type == types.OrgUnitTypeProject && orgUnit.ID == projectUUID) {
	//		return nil // 有权限
	//	}
	// }

	//	"insufficient permission to perform this operation in the specified organization/project")
}
