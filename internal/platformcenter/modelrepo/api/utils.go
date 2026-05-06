package api

import (
	"fmt"
	"regexp"
	"strings"

	"gitlab.bjuci.io/platform-be/internal/common/types"
)

func inferCategoryFromType(modelType types.ModelType) types.ModelCategory {
	switch modelType {
	case types.ModelTypeLLM, types.ModelTypeEmbedding, types.ModelTypeRerank, types.ModelTypeNLPOther:
		return types.ModelCategoryNLP
	case types.ModelTypeMLLM, types.ModelTypeMultimodalOther:
		return types.ModelCategoryMultimodal
	case types.ModelTypeImageGeneration,
		types.ModelTypeImageDetection,
		types.ModelTypeImageClassification,
		types.ModelTypeVideoGeneration,
		types.ModelTypeVideoDetection,
		types.ModelTypeVideoClassification,
		types.ModelTypeCVOther:
		return types.ModelCategoryCV
	case types.ModelTypeTTS,
		types.ModelTypeTextToAudio,
		types.ModelTypeASR,
		types.ModelTypeAudioToAudio,
		types.ModelTypeAudioClassification,
		types.ModelTypeVAD,
		types.ModelTypeAudioOther:
		return types.ModelCategoryAudio
	case types.ModelTypeMachineLearning, types.ModelTypeOtherOther:
		return types.ModelCategoryOther
	default:
		return ""
	}
}

// IsLegacyUsageValue 临时兼容老 usage 取值（不做映射/改写），仅在校验时放行。
// TODO(compat): 等老 UT/前端升级后，删除该兼容分支，让 taxonomy 校验严格收敛到 canonical usages。
func IsLegacyUsageValue(u Usage) bool {
	s := strings.TrimSpace(string(u))
	if s == "" {
		return false
	}

	// 老接口英文枚举/短值：不区分大小写
	switch strings.ToUpper(s) {
	case "TEXT_GENERATION", "CODE_GENERATION", "CHAT", "EMBEDDING", "RERANK":
		return true
	case "USAGE_TEXT_GENERATION", "USAGE_CODE_GENERATION", "USAGE_CHAT", "USAGE_EMBEDDING", "USAGE_RERANK":
		return true
	}

	// 老 UI 中文标签
	switch s {
	case "文本生成", "代码生成", "对话", "嵌入", "重排":
		return true
	default:
		return false
	}
}

// NormalizeLegacyCreateModelInfo fills missing category for old UI clients.
func NormalizeLegacyCreateModelInfo(mi *ModelInfo) {
	if mi == nil {
		return
	}
	if mi.Category == "" {
		mi.Category = inferCategoryFromType(mi.Type)
	}
}

// NormalizeUsages trims, drops empty/UNSPECIFIED, and de-duplicates while keeping order.
// Note: This function does NOT map legacy values to canonical.
func NormalizeUsages(usages []Usage) []Usage {
	if len(usages) == 0 {
		return nil
	}
	out := make([]Usage, 0, len(usages))
	seen := make(map[Usage]struct{}, len(usages))
	for _, u := range usages {
		u = Usage(strings.TrimSpace(string(u)))
		if u == "" {
			continue
		}
		if u == "" || u == types.UsageUnspecified {
			continue
		}
		if _, ok := seen[u]; ok {
			continue
		}
		seen[u] = struct{}{}
		out = append(out, u)
	}
	return out
}

// Legacy values are allowed for compatibility (no rewrite), but should not participate in strict taxonomy validation.
func stripLegacyUsages(usages []Usage) []Usage {
	if len(usages) == 0 {
		return nil
	}
	out := make([]Usage, 0, len(usages))
	for _, u := range usages {
		if IsLegacyUsageValue(u) {
			continue
		}
		out = append(out, u)
	}
	return out
}

// ValidateModelInfo 验证模型信息
// 根据模型类型和导入方式验证模型信息的完整性
func ValidateModelInfo(modelInfo *ModelInfo, revisionInfo *RevisionInfo) error {
	if modelInfo == nil {
		return fmt.Errorf("model info is required")
	}

	if err := validateLanguage(modelInfo.Language); err != nil {
		return err
	}

	// taxonomy 校验（usages 可选）
	// CreateModel：旧 UI 可不传 category；usages 允许临时透传老值（仅校验放行，不做改写）。
	modelInfo.Usages = NormalizeUsages(modelInfo.Usages)
	usages := modelInfo.Usages
	strictUsages := stripLegacyUsages(usages)
	inferredCategory := inferCategoryFromType(modelInfo.Type)
	if modelInfo.Category == "" {
		return fmt.Errorf("category is required: provide category or a supported type for auto-inference")
	}
	if modelInfo.Category != inferredCategory {
		return fmt.Errorf("category does not match type: category=%s type=%s", modelInfo.Category, modelInfo.Type)
	}
	for _, u := range strictUsages {
		if err := types.ValidateModelTaxonomy(modelInfo.Category, modelInfo.Type, &u); err != nil {
			return fmt.Errorf("invalid taxonomy: %w", err)
		}
	}

	// 验证sourceWebsite和sourceModelId在download时的必填性
	if revisionInfo != nil && revisionInfo.ImportMethod == types.ImportMethodDownload {
		if modelInfo.SourceWebsite == "" || modelInfo.SourceWebsite == types.SourceWebsiteUnspecified {
			return fmt.Errorf("source_website is required for download import method")
		}
		if strings.TrimSpace(modelInfo.SourceModelID) == "" {
			return fmt.Errorf("source_model_id is required for download import method")
		}
	}

	// 验证specs字段
	if err := ValidateModelSpecs(modelInfo.Specs, modelInfo.Type); err != nil {
		return fmt.Errorf("specs validation failed: %w", err)
	}

	return nil
}

func validateLanguage(lang types.Language) error {
	switch lang {
	case types.LanguageEN, types.LanguageCN, types.LanguageCNEN, types.LanguageOthers:
		return nil
	default:
		return fmt.Errorf("invalid language: %s", lang)
	}
}

// ValidateModelSpecs 验证模型规格信息
// 根据模型类型验证对应的规格信息
//
//nolint:gocyclo // 函数包含多个模型类型的验证逻辑，复杂度较高但逻辑清晰
func ValidateModelSpecs(specs *ModelSpecs, modelType ModelType) error {
	switch modelType {
	case types.ModelTypeLLM:
		// LLM：弱校验
		// - specs 必须存在（因为 model_family 在 specs 内）
		// - model_family 必填
		// - max_context_length 可选；如提供则必须为正数（0 视为未提供）
		// - 不允许携带 embedding 字段
		if specs == nil {
			return fmt.Errorf("specs is required for LLM models")
		}
		if specs.ModelFamily == "" {
			return fmt.Errorf("model_family is required for LLM models")
		}
		if specs.MaxContextLength < 0 {
			return fmt.Errorf("max_context_length must be positive when provided")
		}
		if specs.EmbeddingDimensions > 0 || specs.EmbeddingTokens > 0 {
			return fmt.Errorf("embedding fields are not allowed for LLM models")
		}
		// SupportThinking：bool 零值即有效业务值，无法区分“未传”与“显式 false”，不做必填校验

	case types.ModelTypeEmbedding:
		// Embedding：弱校验
		// - specs 可为空
		// - embedding_dimensions / embedding_tokens 可选；如提供则必须为正数（0 视为未提供）
		// - 不允许携带 LLM 字段
		if specs == nil {
			return nil
		}
		if specs.EmbeddingDimensions < 0 {
			return fmt.Errorf("embedding_dimensions must be positive when provided")
		}
		if specs.EmbeddingTokens < 0 {
			return fmt.Errorf("embedding_tokens must be positive when provided")
		}
		if specs.MaxContextLength != 0 || specs.ModelFamily != "" || specs.SupportThinking {
			return fmt.Errorf("llm fields are not allowed for EMBEDDING models")
		}

	case types.ModelTypeRerank:
		// RERANK：弱校验
		// - specs 可为空；如提供则不允许携带 LLM/Embedding 字段
		if specs == nil {
			return nil
		}
		if specs.MaxContextLength > 0 || specs.ModelFamily != "" || specs.SupportThinking {
			return fmt.Errorf("llm fields are not allowed for RERANK models")
		}
		if specs.EmbeddingDimensions > 0 || specs.EmbeddingTokens > 0 {
			return fmt.Errorf("embedding fields are not allowed for RERANK models")
		}

	case types.ModelTypeMLLM:
		// MLLM：弱校验（与 LLM 一致）
		if specs == nil {
			return fmt.Errorf("specs is required for MLLM models")
		}
		if specs.ModelFamily == "" {
			return fmt.Errorf("model_family is required for MLLM models and cannot be empty")
		}
		if specs.MaxContextLength < 0 {
			return fmt.Errorf("max_context_length must be positive when provided")
		}
		if specs.EmbeddingDimensions > 0 || specs.EmbeddingTokens > 0 {
			return fmt.Errorf("embedding fields are not allowed for MLLM models")
		}
	}

	return nil
}

// ValidateRevisionInfoByImportMethod 根据导入方式验证版本信息
// 这是API层的验证，用于在请求到达业务层之前进行完整的参数检查
//
// 注意：
//   - 此函数只验证 revision_info 中的字段
//   - 对于 DOWNLOAD 方式，model 的 source_website 和 source_model_id 的验证在业务层进行
//     （因为需要从数据库读取 model 信息）
//
//nolint:gocyclo // 复杂度19，但逻辑清晰：按导入方式分支验证，每个分支职责单一，拆分会降低可读性
func ValidateRevisionInfoByImportMethod(revision *RevisionInfo) error {
	if revision == nil {
		return fmt.Errorf("revision info is required")
	}

	// 验证ImportMethod的合法性
	if err := validateImportMethod(revision.ImportMethod); err != nil {
		return err
	}

	// 根据导入方式验证相应的字段
	switch revision.ImportMethod {
	case types.ImportMethodDownload:
		// 下载方式：SaveAsStoragePath 应为空
		if revision.SaveAsStoragePath != "" {
			return fmt.Errorf("saveas_storage_path should be empty for download import method")
		}
		// source_version 是可选的，用于指定从外部平台下载的版本标识（如 git commit hash 或版本号）
		// 如果未指定，worker 会自动获取

	case types.ImportMethodSaveAs:
		// 另存为方式：SaveAsStoragePath 必填且格式正确
		if revision.SaveAsStoragePath == "" {
			return fmt.Errorf("saveas_storage_path is required for save-as import method")
		}
		// 使用path_utils_regex验证路径格式
		if err := validateSaveAsStoragePath(revision.SaveAsStoragePath); err != nil {
			return fmt.Errorf("invalid saveas_storage_path format: %w", err)
		}
		// 另存为方式：source_version 应该为空（不使用外部源版本）
		if revision.SourceVersion != nil && *revision.SourceVersion != "" {
			return fmt.Errorf("source_version should be empty for save-as import method")
		}

	case types.ImportMethodManualUpload:
		// 手动复制方式：SaveAsStoragePath 应为空
		if revision.SaveAsStoragePath != "" {
			return fmt.Errorf("saveas_storage_path should be empty for manual upload import method")
		}
		// 验证UploadModelID必填且格式正确
		if revision.UploadModelID == nil || *revision.UploadModelID == "" {
			return fmt.Errorf("upload_model_id is required for manual upload import method")
		}
		if err := validateUploadModelID(*revision.UploadModelID); err != nil {
			return fmt.Errorf("invalid upload_model_id format: %w", err)
		}
		// 验证UploadEstimatedSize必填且为正数
		if revision.UploadEstimatedSize == nil {
			return fmt.Errorf("upload_estimated_size is required for manual upload import method")
		}
		if *revision.UploadEstimatedSize <= 0 {
			return fmt.Errorf("upload_estimated_size must be positive for manual upload import method")
		}
		// 手动上传方式：source_version 应该为空（不使用外部源版本）
		if revision.SourceVersion != nil && *revision.SourceVersion != "" {
			return fmt.Errorf("source_version should be empty for manual upload import method")
		}
	}

	return nil
}

// validateImportMethod 验证导入方法的合法性
// 统一的ImportMethod验证逻辑，避免重复代码
func validateImportMethod(importMethod ImportMethod) error {
	validMethods := []ImportMethod{
		types.ImportMethodDownload,
		types.ImportMethodSaveAs,
		types.ImportMethodManualUpload,
	}

	for _, validMethod := range validMethods {
		if importMethod == validMethod {
			return nil
		}
	}

	return fmt.Errorf("unsupported import method: %v, must be one of: DOWNLOAD, SAVE_AS, MANUAL_UPLOAD", importMethod)
}

// validateUploadModelID 验证UploadModelID的格式
// 格式要求：xx/xx，其中xx为字母、数字、下划线、连字符的组合
func validateUploadModelID(uploadModelID string) error {
	if uploadModelID == "" {
		return fmt.Errorf("upload_model_id cannot be empty")
	}

	// 检查格式：必须包含一个斜杠，且斜杠前后都有内容
	parts := strings.Split(uploadModelID, "/")
	if len(parts) != 2 {
		return fmt.Errorf("upload_model_id must be in format 'xx/xx'")
	}

	// 验证斜杠前后的部分都不为空
	if parts[0] == "" || parts[1] == "" {
		return fmt.Errorf("upload_model_id cannot have empty parts, format should be 'xx/xx'")
	}

	// 验证每个部分只包含允许的字符：字母、数字、下划线、连字符、点号
	validPattern := `^[a-zA-Z0-9._-]+$`
	matched, err := regexp.MatchString(validPattern, parts[0])
	if err != nil || !matched {
		return fmt.Errorf(
			"upload_model_id first part contains invalid characters, only letters, numbers, underscores, hyphens, and dots are allowed",
		)
	}

	matched, err = regexp.MatchString(validPattern, parts[1])
	if err != nil || !matched {
		return fmt.Errorf(
			"upload_model_id second part contains invalid characters, only letters, numbers, underscores, hyphens, and dots are allowed",
		)
	}

	return nil
}

// ValidateCreateModelRequest 验证创建模型请求的完整性
// 整合了模型信息、版本信息和导入方式的验证
func ValidateCreateModelRequest(req *CreateModelRequest) error {
	if req == nil {
		return fmt.Errorf("create model request is required")
	}
	if req.ModelInfo == nil {
		return fmt.Errorf("model info is required")
	}
	if req.RevisionInfo == nil {
		return fmt.Errorf("revision info is required")
	}

	NormalizeLegacyCreateModelInfo(req.ModelInfo)

	// 验证模型信息
	if err := ValidateModelInfo(req.ModelInfo, req.RevisionInfo); err != nil {
		return fmt.Errorf("model info validation failed: %w", err)
	}

	// 验证版本信息
	if err := ValidateRevisionInfoByImportMethod(req.RevisionInfo); err != nil {
		return fmt.Errorf("revision info validation failed: %w", err)
	}

	return nil
}

// validateSaveAsStoragePath 验证另存为存储路径格式
//
// 使用path_utils_regex进行严格的路径格式验证，确保：
// 1. 路径格式正确（支持Local Path、HostPath、PVC Path）
// 2. 路径安全性（防止路径遍历攻击、危险字符等）
// 3. 路径长度限制
//
// 支持的路径格式：
// - Local Path: /data/models/existing-model
// - HostPath: hostpath:///data/models:existing-model
// - PVC Path: pvc://model-storage:existing-model
//
// 参数:
//   - path: 待验证的存储路径
//
// 返回:
//   - error: 验证失败时的错误信息
func validateSaveAsStoragePath(path string) error {
	// 使用path_utils_regex进行路径验证
	pathValidationResult := ValidatePathWithRegex(path)
	if !pathValidationResult.IsValid {
		return fmt.Errorf("path validation failed: %s", pathValidationResult.ErrorMsg)
	}

	// 验证路径类型是否支持
	switch pathValidationResult.PathType {
	case PathTypeLocal, PathTypeHostPath, PathTypePVC:
		// 支持的路径类型
		return nil
	default:
		return fmt.Errorf("unsupported path type: %s", GetPathTypeString(pathValidationResult.PathType))
	}
}
