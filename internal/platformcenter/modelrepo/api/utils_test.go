//go:build test

package api

import (
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/common/util"

	"github.com/stretchr/testify/assert"
)

func usagePtr(u Usage) *Usage {
	return &u
}

// TestValidateModelInfo_SourceWebsite 测试SourceWebsite字段的验证逻辑
func TestValidateModelInfo_SourceWebsite(t *testing.T) {
	tests := []struct {
		name         string
		modelInfo    *ModelInfo
		revisionInfo *RevisionInfo
		expectError  bool
		errorMsg     string
		description  string
	}{
		{
			name: "正常的下载方式创建模型",
			modelInfo: &ModelInfo{
				Name:     "test-model",
				Category: types.ModelCategoryNLP,
				Type:     types.ModelTypeLLM,
				Specs: &ModelSpecs{
					MaxContextLength: 32768,
					ModelFamily:      "TestFamily",
				},
				Usage:         usagePtr(types.UsageTextGeneration),
				Language:      types.LanguageCNEN,
				SourceWebsite: types.SourceWebsiteHuggingface,
				SourceModelID: "test/model",
			},
			revisionInfo: &RevisionInfo{
				Name:         "v1.0.0",
				ImportMethod: types.ImportMethodDownload,
			},
			expectError: false,
			description: "设置了有效的SourceWebsite，应该通过验证",
		},
		{
			name: "下载方式但SourceWebsite为空字符串",
			modelInfo: &ModelInfo{
				Name:     "test-model-2",
				Category: types.ModelCategoryNLP,
				Type:     types.ModelTypeLLM,
				Specs: &ModelSpecs{
					MaxContextLength: 32768,
					ModelFamily:      "TestFamily",
				},
				Usage:         usagePtr(types.UsageTextGeneration),
				Language:      types.LanguageCNEN,
				SourceWebsite: "",
				SourceModelID: "test/model",
			},
			revisionInfo: &RevisionInfo{
				Name:         "v1.0.0",
				ImportMethod: types.ImportMethodDownload,
			},
			expectError: true,
			errorMsg:    "source_website is required for download import method",
			description: "下载方式但SourceWebsite为空字符串，应该被拦截",
		},
		{
			name: "下载方式但SourceWebsite为未指定值",
			modelInfo: &ModelInfo{
				Name:     "test-model-3",
				Category: types.ModelCategoryNLP,
				Type:     types.ModelTypeLLM,
				Specs: &ModelSpecs{
					MaxContextLength: 32768,
					ModelFamily:      "TestFamily",
				},
				Usage:         usagePtr(types.UsageTextGeneration),
				Language:      types.LanguageCNEN,
				SourceWebsite: types.SourceWebsiteUnspecified,
				SourceModelID: "test/model",
			},
			revisionInfo: &RevisionInfo{
				Name:         "v1.0.0",
				ImportMethod: types.ImportMethodDownload,
			},
			expectError: true,
			errorMsg:    "source_website is required for download import method",
			description: "下载方式但SourceWebsite为未指定值，应该被拦截",
		},
		{
			name: "非下载方式不需要SourceWebsite",
			modelInfo: &ModelInfo{
				Name:     "test-model-4",
				Category: types.ModelCategoryNLP,
				Type:     types.ModelTypeLLM,
				Specs: &ModelSpecs{
					MaxContextLength: 32768,
					ModelFamily:      "TestFamily",
				},
				Usage:         usagePtr(types.UsageTextGeneration),
				Language:      types.LanguageCNEN,
				SourceWebsite: "",
				SourceModelID: "",
			},
			revisionInfo: &RevisionInfo{
				Name:         "v1.0.0",
				ImportMethod: types.ImportMethodManualUpload,
			},
			expectError: false,
			description: "非下载方式不需要SourceWebsite，应该通过验证",
		},
		{
			name: "下载方式使用ModelScope作为来源",
			modelInfo: &ModelInfo{
				Name:     "test-model-5",
				Category: types.ModelCategoryNLP,
				Type:     types.ModelTypeLLM,
				Specs: &ModelSpecs{
					MaxContextLength: 32768,
					ModelFamily:      "TestFamily",
				},
				Usage:         usagePtr(types.UsageTextGeneration),
				Language:      types.LanguageCNEN,
				SourceWebsite: types.SourceWebsiteModelscope,
				SourceModelID: "test/model",
			},
			revisionInfo: &RevisionInfo{
				Name:         "v1.0.0",
				ImportMethod: types.ImportMethodDownload,
			},
			expectError: false,
			description: "使用ModelScope作为来源网站，应该通过验证",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateModelInfo(tt.modelInfo, tt.revisionInfo)

			if tt.expectError {
				assert.Error(t, err, tt.description)
				if tt.errorMsg != "" {
					assert.Contains(t, err.Error(), tt.errorMsg, "错误信息应该包含期望的内容")
				}
			} else {
				assert.NoError(t, err, tt.description)
			}
		})
	}
}

// TestValidateModelInfo_SourceModelID 测试SourceModelID字段的验证逻辑
func TestValidateModelInfo_SourceModelID(t *testing.T) {
	tests := []struct {
		name         string
		modelInfo    *ModelInfo
		revisionInfo *RevisionInfo
		expectError  bool
		errorMsg     string
		description  string
	}{
		{
			name: "正常的下载方式创建模型",
			modelInfo: &ModelInfo{
				Name:     "test-model",
				Category: types.ModelCategoryNLP,
				Type:     types.ModelTypeLLM,
				Specs: &ModelSpecs{
					MaxContextLength: 32768,
					ModelFamily:      "TestFamily",
				},
				Usage:         usagePtr(types.UsageTextGeneration),
				Language:      types.LanguageCNEN,
				SourceWebsite: types.SourceWebsiteHuggingface,
				SourceModelID: "test/model",
			},
			revisionInfo: &RevisionInfo{
				Name:         "v1.0.0",
				ImportMethod: types.ImportMethodDownload,
			},
			expectError: false,
			description: "设置了有效的SourceModelID，应该通过验证",
		},
		{
			name: "下载方式但SourceModelID为空字符串",
			modelInfo: &ModelInfo{
				Name:     "test-model-2",
				Category: types.ModelCategoryNLP,
				Type:     types.ModelTypeLLM,
				Specs: &ModelSpecs{
					MaxContextLength: 32768,
					ModelFamily:      "TestFamily",
				},
				Usage:         usagePtr(types.UsageTextGeneration),
				Language:      types.LanguageCNEN,
				SourceWebsite: types.SourceWebsiteHuggingface,
				SourceModelID: "",
			},
			revisionInfo: &RevisionInfo{
				Name:         "v1.0.0",
				ImportMethod: types.ImportMethodDownload,
			},
			expectError: true,
			errorMsg:    "source_model_id is required for download import method",
			description: "下载方式但SourceModelID为空字符串，应该被拦截",
		},
		{
			name: "下载方式但SourceModelID为空格",
			modelInfo: &ModelInfo{
				Name:     "test-model-3",
				Category: types.ModelCategoryNLP,
				Type:     types.ModelTypeLLM,
				Specs: &ModelSpecs{
					MaxContextLength: 32768,
					ModelFamily:      "TestFamily",
				},
				Usage:         usagePtr(types.UsageTextGeneration),
				Language:      types.LanguageCNEN,
				SourceWebsite: types.SourceWebsiteHuggingface,
				SourceModelID: "   ",
			},
			revisionInfo: &RevisionInfo{
				Name:         "v1.0.0",
				ImportMethod: types.ImportMethodDownload,
			},
			expectError: true,
			errorMsg:    "source_model_id is required for download import method",
			description: "下载方式但SourceModelID为空格，应该被拦截",
		},
		{
			name: "下载方式但SourceModelID为制表符",
			modelInfo: &ModelInfo{
				Name:     "test-model-4",
				Category: types.ModelCategoryNLP,
				Type:     types.ModelTypeLLM,
				Specs: &ModelSpecs{
					MaxContextLength: 32768,
					ModelFamily:      "TestFamily",
				},
				Usage:         usagePtr(types.UsageTextGeneration),
				Language:      types.LanguageCNEN,
				SourceWebsite: types.SourceWebsiteHuggingface,
				SourceModelID: "\t\n",
			},
			revisionInfo: &RevisionInfo{
				Name:         "v1.0.0",
				ImportMethod: types.ImportMethodDownload,
			},
			expectError: true,
			errorMsg:    "source_model_id is required for download import method",
			description: "下载方式但SourceModelID为制表符和换行符，应该被拦截",
		},
		{
			name: "非下载方式不需要SourceModelID",
			modelInfo: &ModelInfo{
				Name:     "test-model-5",
				Category: types.ModelCategoryNLP,
				Type:     types.ModelTypeLLM,
				Specs: &ModelSpecs{
					MaxContextLength: 32768,
					ModelFamily:      "TestFamily",
				},
				Usage:         usagePtr(types.UsageTextGeneration),
				Language:      types.LanguageCNEN,
				SourceWebsite: "",
				SourceModelID: "",
			},
			revisionInfo: &RevisionInfo{
				Name:         "v1.0.0",
				ImportMethod: types.ImportMethodManualUpload,
			},
			expectError: false,
			description: "非下载方式不需要SourceModelID，应该通过验证",
		},
		{
			name: "下载方式SourceModelID包含有效内容",
			modelInfo: &ModelInfo{
				Name:     "test-model-6",
				Category: types.ModelCategoryNLP,
				Type:     types.ModelTypeLLM,
				Specs: &ModelSpecs{
					MaxContextLength: 32768,
					ModelFamily:      "TestFamily",
				},
				Usage:         usagePtr(types.UsageTextGeneration),
				Language:      types.LanguageCNEN,
				SourceWebsite: types.SourceWebsiteHuggingface,
				SourceModelID: "deepseek-ai/DeepSeek-R1",
			},
			revisionInfo: &RevisionInfo{
				Name:         "v1.0.0",
				ImportMethod: types.ImportMethodDownload,
			},
			expectError: false,
			description: "SourceModelID包含有效内容，应该通过验证",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateModelInfo(tt.modelInfo, tt.revisionInfo)

			if tt.expectError {
				assert.Error(t, err, tt.description)
				if tt.errorMsg != "" {
					assert.Contains(t, err.Error(), tt.errorMsg, "错误信息应该包含期望的内容")
				}
			} else {
				assert.NoError(t, err, tt.description)
			}
		})
	}
}

// TestValidateModelInfo_CombinedValidation 测试SourceWebsite和SourceModelID的组合验证
func TestValidateModelInfo_CombinedValidation(t *testing.T) {
	tests := []struct {
		name         string
		modelInfo    *ModelInfo
		revisionInfo *RevisionInfo
		expectError  bool
		errorMsg     string
		description  string
	}{
		{
			name: "下载方式两个字段都有效",
			modelInfo: &ModelInfo{
				Name:     "test-model",
				Category: types.ModelCategoryNLP,
				Type:     types.ModelTypeLLM,
				Specs: &ModelSpecs{
					MaxContextLength: 32768,
					ModelFamily:      "TestFamily",
				},
				Usage:         usagePtr(types.UsageTextGeneration),
				Language:      types.LanguageCNEN,
				SourceWebsite: types.SourceWebsiteHuggingface,
				SourceModelID: "test/model",
			},
			revisionInfo: &RevisionInfo{
				Name:         "v1.0.0",
				ImportMethod: types.ImportMethodDownload,
			},
			expectError: false,
			description: "下载方式两个字段都有效，应该通过验证",
		},
		{
			name: "下载方式SourceWebsite无效但SourceModelID有效",
			modelInfo: &ModelInfo{
				Name:     "test-model-2",
				Category: types.ModelCategoryNLP,
				Type:     types.ModelTypeLLM,
				Specs: &ModelSpecs{
					MaxContextLength: 32768,
					ModelFamily:      "TestFamily",
				},
				Usage:         usagePtr(types.UsageTextGeneration),
				Language:      types.LanguageCNEN,
				SourceWebsite: types.SourceWebsiteUnspecified,
				SourceModelID: "test/model",
			},
			revisionInfo: &RevisionInfo{
				Name:         "v1.0.0",
				ImportMethod: types.ImportMethodDownload,
			},
			expectError: true,
			errorMsg:    "source_website is required for download import method",
			description: "SourceWebsite无效时应该被拦截，即使SourceModelID有效",
		},
		{
			name: "下载方式SourceWebsite有效但SourceModelID无效",
			modelInfo: &ModelInfo{
				Name:     "test-model-3",
				Category: types.ModelCategoryNLP,
				Type:     types.ModelTypeLLM,
				Specs: &ModelSpecs{
					MaxContextLength: 32768,
					ModelFamily:      "TestFamily",
				},
				Usage:         usagePtr(types.UsageTextGeneration),
				Language:      types.LanguageCNEN,
				SourceWebsite: types.SourceWebsiteHuggingface,
				SourceModelID: "",
			},
			revisionInfo: &RevisionInfo{
				Name:         "v1.0.0",
				ImportMethod: types.ImportMethodDownload,
			},
			expectError: true,
			errorMsg:    "source_model_id is required for download import method",
			description: "SourceModelID无效时应该被拦截，即使SourceWebsite有效",
		},
		{
			name: "下载方式两个字段都无效",
			modelInfo: &ModelInfo{
				Name:     "test-model-4",
				Category: types.ModelCategoryNLP,
				Type:     types.ModelTypeLLM,
				Specs: &ModelSpecs{
					MaxContextLength: 32768,
					ModelFamily:      "TestFamily",
				},
				Usage:         usagePtr(types.UsageTextGeneration),
				Language:      types.LanguageCNEN,
				SourceWebsite: "",
				SourceModelID: "   ",
			},
			revisionInfo: &RevisionInfo{
				Name:         "v1.0.0",
				ImportMethod: types.ImportMethodDownload,
			},
			expectError: true,
			errorMsg:    "source_website is required for download import method",
			description: "两个字段都无效时，应该报告SourceWebsite的错误（因为验证顺序）",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateModelInfo(tt.modelInfo, tt.revisionInfo)

			if tt.expectError {
				assert.Error(t, err, tt.description)
				if tt.errorMsg != "" {
					assert.Contains(t, err.Error(), tt.errorMsg, "错误信息应该包含期望的内容")
				}
			} else {
				assert.NoError(t, err, tt.description)
			}
		})
	}
}

// TestValidateModelInfo_NonDownloadMethods 测试非下载方式的验证
func TestValidateModelInfo_NonDownloadMethods(t *testing.T) {
	tests := []struct {
		name         string
		importMethod types.ImportMethod
		description  string
	}{
		{
			name:         "手动上传方式",
			importMethod: types.ImportMethodManualUpload,
			description:  "手动上传方式不需要SourceWebsite和SourceModelID",
		},
		{
			name:         "另存为方式",
			importMethod: types.ImportMethodSaveAs,
			description:  "另存为方式不需要SourceWebsite和SourceModelID",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			modelInfo := &ModelInfo{
				Name:     "test-model",
				Category: types.ModelCategoryNLP,
				Type:     types.ModelTypeLLM,
				Specs: &ModelSpecs{
					MaxContextLength: 32768,
					ModelFamily:      "TestFamily",
				},
				Usage:         usagePtr(types.UsageTextGeneration),
				Language:      types.LanguageCNEN,
				SourceWebsite: "", // 空值
				SourceModelID: "", // 空值
			}

			revisionInfo := &RevisionInfo{
				Name:         "v1.0.0",
				ImportMethod: tt.importMethod,
			}

			err := ValidateModelInfo(modelInfo, revisionInfo)
			assert.NoError(t, err, tt.description)
		})
	}
}

// TestValidateModelSpecs 测试模型规格验证逻辑
func TestValidateModelSpecs(t *testing.T) {
	tests := []struct {
		name        string
		specs       *ModelSpecs
		modelType   ModelType
		expectError bool
		errorMsg    string
		description string
	}{
		{
			name:        "nil specs对于LLM模型应该失败",
			specs:       nil,
			modelType:   types.ModelTypeLLM,
			expectError: true,
			errorMsg:    "specs is required for LLM models",
			description: "nil specs对于LLM模型应该失败验证",
		},
		{
			name:        "空specs对LLM应该失败（model_family必填）",
			specs:       &ModelSpecs{},
			modelType:   types.ModelTypeLLM,
			expectError: true,
			errorMsg:    "model_family is required for LLM models",
			description: "LLM弱校验：model_family必填",
		},
		{
			name: "LLM模型有效的specs",
			specs: &ModelSpecs{
				ModelFamily:     "Qwen",
				SupportThinking: true,
			},
			modelType:   types.ModelTypeLLM,
			expectError: false,
			description: "LLM弱校验：max_context_length可选",
		},
		{
			name: "MLLM模型有效的specs（使用LLM参数）",
			specs: &ModelSpecs{
				ModelFamily:     "GPT-4V",
				SupportThinking: false,
			},
			modelType:   types.ModelTypeMLLM,
			expectError: false,
			description: "MLLM弱校验：max_context_length可选",
		},
		{
			name: "MLLM模型包含Embedding字段（不允许）",
			specs: &ModelSpecs{
				ModelFamily:         "GPT-4V",
				EmbeddingDimensions: 1024,
				EmbeddingTokens:     8192,
			},
			modelType:   types.ModelTypeMLLM,
			expectError: true,
			errorMsg:    "embedding fields are not allowed for MLLM models",
			description: "MLLM模型不应该包含Embedding字段",
		},
		{
			name: "MLLM模型MaxContextLength为0允许（可选）",
			specs: &ModelSpecs{
				MaxContextLength: 0,
				ModelFamily:      "GPT-4V",
			},
			modelType:   types.ModelTypeMLLM,
			expectError: false,
			description: "MLLM弱校验：max_context_length可选，0视为未提供",
		},
		{
			name: "MLLM模型ModelFamily为空应失败",
			specs: &ModelSpecs{
				MaxContextLength: 16384,
				ModelFamily:      "",
			},
			modelType:   types.ModelTypeMLLM,
			expectError: true,
			errorMsg:    "model_family is required for MLLM models",
			description: "MLLM模型如果提供了字段，ModelFamily不能为空",
		},
		{
			name: "LLM模型包含Embedding字段（不允许）",
			specs: &ModelSpecs{
				ModelFamily:         "Qwen",
				EmbeddingDimensions: 1024,
				EmbeddingTokens:     8192,
			},
			modelType:   types.ModelTypeLLM,
			expectError: true,
			errorMsg:    "embedding fields are not allowed for LLM models",
			description: "LLM模型不应该包含Embedding字段",
		},
		{
			name:        "nil specs对于Embedding模型应该通过（弱校验）",
			specs:       nil,
			modelType:   types.ModelTypeEmbedding,
			expectError: false,
			description: "Embedding弱校验：specs可为空",
		},
		{
			name:        "nil specs对于MLLM模型应该失败",
			specs:       nil,
			modelType:   types.ModelTypeMLLM,
			expectError: true,
			errorMsg:    "specs is required for MLLM models",
			description: "nil specs对于MLLM模型应该失败验证",
		},
		{
			name:        "nil specs对于Rerank模型应该通过",
			specs:       nil,
			modelType:   types.ModelTypeRerank,
			expectError: false,
			description: "nil specs对于Rerank模型应该通过验证",
		},
		{
			name: "Embedding模型有效的specs",
			specs: &ModelSpecs{
				EmbeddingDimensions: 1024,
				EmbeddingTokens:     8192,
			},
			modelType:   types.ModelTypeEmbedding,
			expectError: false,
			description: "Embedding模型包含有效的Embedding字段",
		},
		{
			name: "Embedding模型包含LLM字段（不允许）",
			specs: &ModelSpecs{
				MaxContextLength:    32768,
				ModelFamily:         "Qwen",
				EmbeddingDimensions: 1024,
				EmbeddingTokens:     8192,
			},
			modelType:   types.ModelTypeEmbedding,
			expectError: true,
			errorMsg:    "llm fields are not allowed for EMBEDDING models",
			description: "Embedding模型不应该包含LLM字段",
		},
		{
			name: "Embedding模型EmbeddingDimensions为0允许（可选）",
			specs: &ModelSpecs{
				EmbeddingDimensions: 0,
				EmbeddingTokens:     8192,
			},
			modelType:   types.ModelTypeEmbedding,
			expectError: false,
			description: "Embedding弱校验：embedding_dimensions可选",
		},
		{
			name: "Embedding模型EmbeddingTokens为0允许（可选）",
			specs: &ModelSpecs{
				EmbeddingDimensions: 1024,
				EmbeddingTokens:     0,
			},
			modelType:   types.ModelTypeEmbedding,
			expectError: false,
			description: "Embedding弱校验：embedding_tokens可选",
		},
		{
			name:        "RERANK模型不需要specs验证",
			specs:       &ModelSpecs{},
			modelType:   types.ModelTypeRerank,
			expectError: false,
			description: "RERANK模型不需要特殊的specs验证",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateModelSpecs(tt.specs, tt.modelType)
			if tt.expectError {
				assert.Error(t, err)
				if tt.errorMsg != "" {
					assert.Contains(t, err.Error(), tt.errorMsg)
				}
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

// TestValidateRevisionInfoByImportMethod_SourceVersion 测试source_version字段的验证逻辑
func TestValidateRevisionInfoByImportMethod_SourceVersion(t *testing.T) {
	tests := []struct {
		name        string
		revision    *RevisionInfo
		expectError bool
		errorMsg    string
		description string
	}{
		{
			name: "DOWNLOAD方式允许设置source_version",
			revision: &RevisionInfo{
				Name:          "v1.0.0",
				ImportMethod:  types.ImportMethodDownload,
				SourceVersion: util.StringPtr("main"),
			},
			expectError: false,
			description: "DOWNLOAD方式可以设置source_version，应该通过验证",
		},
		{
			name: "DOWNLOAD方式不设置source_version也允许",
			revision: &RevisionInfo{
				Name:          "v1.0.0",
				ImportMethod:  types.ImportMethodDownload,
				SourceVersion: nil,
			},
			expectError: false,
			description: "DOWNLOAD方式不设置source_version（可选），应该通过验证",
		},
		{
			name: "DOWNLOAD方式设置空字符串source_version也允许",
			revision: &RevisionInfo{
				Name:          "v1.0.0",
				ImportMethod:  types.ImportMethodDownload,
				SourceVersion: util.StringPtr(""),
			},
			expectError: false,
			description: "DOWNLOAD方式设置空字符串source_version（可选），应该通过验证",
		},
		{
			name: "SAVE_AS方式不允许设置source_version",
			revision: &RevisionInfo{
				Name:              "v1.0.0",
				ImportMethod:      types.ImportMethodSaveAs,
				SaveAsStoragePath: "/path/to/model",
				SourceVersion:     util.StringPtr("main"),
			},
			expectError: true,
			errorMsg:    "source_version should be empty for save-as import method",
			description: "SAVE_AS方式设置了source_version，应该被拦截",
		},
		{
			name: "SAVE_AS方式不设置source_version允许",
			revision: &RevisionInfo{
				Name:              "v1.0.0",
				ImportMethod:      types.ImportMethodSaveAs,
				SaveAsStoragePath: "/path/to/model",
				SourceVersion:     nil,
			},
			expectError: false,
			description: "SAVE_AS方式不设置source_version，应该通过验证",
		},
		{
			name: "MANUAL_UPLOAD方式不允许设置source_version",
			revision: &RevisionInfo{
				Name:                "v1.0.0",
				ImportMethod:        types.ImportMethodManualUpload,
				UploadModelID:       util.StringPtr("test/model"),
				UploadEstimatedSize: util.Int64Ptr(1024),
				SourceVersion:       util.StringPtr("main"),
			},
			expectError: true,
			errorMsg:    "source_version should be empty for manual upload import method",
			description: "MANUAL_UPLOAD方式设置了source_version，应该被拦截",
		},
		{
			name: "MANUAL_UPLOAD方式不设置source_version允许",
			revision: &RevisionInfo{
				Name:                "v1.0.0",
				ImportMethod:        types.ImportMethodManualUpload,
				UploadModelID:       util.StringPtr("test/model"),
				UploadEstimatedSize: util.Int64Ptr(1024),
				SourceVersion:       nil,
			},
			expectError: false,
			description: "MANUAL_UPLOAD方式不设置source_version，应该通过验证",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateRevisionInfoByImportMethod(tt.revision)
			if tt.expectError {
				assert.Error(t, err, tt.description)
				if tt.errorMsg != "" {
					assert.Contains(t, err.Error(), tt.errorMsg, "错误信息应该包含期望的内容")
				}
			} else {
				assert.NoError(t, err, tt.description)
			}
		})
	}
}

func TestNormalizeLegacyCreateModelInfo_categoryAndUsage(t *testing.T) {
	mi := &ModelInfo{
		Name:     "legacy-model",
		Category: "",
		Type:     types.ModelTypeLLM,
		Usage:    usagePtr(Usage("USAGE_CHAT")),
		Language: types.LanguageCNEN,
		Specs:    &ModelSpecs{MaxContextLength: 4096, ModelFamily: "TestFamily"},
	}
	NormalizeLegacyCreateModelInfo(mi)
	assert.Equal(t, types.ModelCategoryNLP, mi.Category)
	assert.NotNil(t, mi.Usage)
	// 仅补全 category，不改写 usage
	assert.Equal(t, Usage("USAGE_CHAT"), *mi.Usage)
}

func TestValidateCreateModelRequest_legacyUI(t *testing.T) {
	err := ValidateCreateModelRequest(&CreateModelRequest{
		ModelInfo: &ModelInfo{
			Name:          "legacy-emb",
			Category:      "",
			Type:          types.ModelTypeEmbedding,
			Usage:         usagePtr(Usage("EMBEDDING")),
			Language:      types.LanguageEN,
			SourceWebsite: types.SourceWebsiteHuggingface,
			SourceModelID: "org/name",
		},
		RevisionInfo: &RevisionInfo{
			Name:         "v1",
			ImportMethod: types.ImportMethodDownload,
		},
	})
	assert.NoError(t, err)
}

func TestIsLegacyUsageValue(t *testing.T) {
	assert.True(t, IsLegacyUsageValue(Usage("CHAT")))
	assert.True(t, IsLegacyUsageValue(Usage("embedding")))
	assert.True(t, IsLegacyUsageValue(Usage("USAGE_RERANK")))
	assert.True(t, IsLegacyUsageValue(Usage("文本生成")))
	assert.False(t, IsLegacyUsageValue(Usage("text-generation")))
}
