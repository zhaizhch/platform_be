package api

import (
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/types"

	"github.com/stretchr/testify/assert"
)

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
				Name:          "test-model",
				Type:          types.ModelTypeLLM,
				Usage:         types.UsageTextGeneration,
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
				Name:          "test-model-2",
				Type:          types.ModelTypeLLM,
				Usage:         types.UsageTextGeneration,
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
				Name:          "test-model-3",
				Type:          types.ModelTypeLLM,
				Usage:         types.UsageTextGeneration,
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
				Name:          "test-model-4",
				Type:          types.ModelTypeLLM,
				Usage:         types.UsageTextGeneration,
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
				Name:          "test-model-5",
				Type:          types.ModelTypeLLM,
				Usage:         types.UsageTextGeneration,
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
				Name:          "test-model",
				Type:          types.ModelTypeLLM,
				Usage:         types.UsageTextGeneration,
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
				Name:          "test-model-2",
				Type:          types.ModelTypeLLM,
				Usage:         types.UsageTextGeneration,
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
				Name:          "test-model-3",
				Type:          types.ModelTypeLLM,
				Usage:         types.UsageTextGeneration,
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
				Name:          "test-model-4",
				Type:          types.ModelTypeLLM,
				Usage:         types.UsageTextGeneration,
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
				Name:          "test-model-5",
				Type:          types.ModelTypeLLM,
				Usage:         types.UsageTextGeneration,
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
				Name:          "test-model-6",
				Type:          types.ModelTypeLLM,
				Usage:         types.UsageTextGeneration,
				Language:      types.LanguageCNEN,
				SourceWebsite: types.SourceWebsiteHuggingface,
				SourceModelID: "deepseek/deepseek-r1",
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
				Name:          "test-model",
				Type:          types.ModelTypeLLM,
				Usage:         types.UsageTextGeneration,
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
				Name:          "test-model-2",
				Type:          types.ModelTypeLLM,
				Usage:         types.UsageTextGeneration,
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
				Name:          "test-model-3",
				Type:          types.ModelTypeLLM,
				Usage:         types.UsageTextGeneration,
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
				Name:          "test-model-4",
				Type:          types.ModelTypeLLM,
				Usage:         types.UsageTextGeneration,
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
				Name:          "test-model",
				Type:          types.ModelTypeLLM,
				Usage:         types.UsageTextGeneration,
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
