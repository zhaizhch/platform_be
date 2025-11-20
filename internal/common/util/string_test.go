package util

import (
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/types"

	"github.com/stretchr/testify/assert"
)

func TestParsePVCUri(t *testing.T) {
	tests := []struct {
		name          string
		uri           string
		protocolName  string
		pvcName       string
		mountPath     string
		expectedError bool
	}{
		{
			name:          "Valid PVC URI with pvc name and path",
			uri:           "pvc://mypvc:/data/models",
			protocolName:  types.StorageProtocolPVC,
			pvcName:       "mypvc",
			mountPath:     "/data/models",
			expectedError: false,
		},
		{
			name:          "Valid PVC URI with only path",
			uri:           "pvc:///data/models",
			protocolName:  types.StorageProtocolPVC,
			pvcName:       "",
			mountPath:     "/data/models",
			expectedError: false,
		},
		{
			name:          "Valid HostPath URI with pvc name and path",
			uri:           "hostpath://mypvc:/data/models",
			protocolName:  types.StorageProtocolHostPath,
			pvcName:       "mypvc",
			mountPath:     "/data/models",
			expectedError: false,
		},
		{
			name:          "Valid HostPath URI with only path",
			uri:           "hostpath:///data/models/Qwen_Qwen2.5-7B-Instruct/v1.0.0",
			protocolName:  types.StorageProtocolHostPath,
			pvcName:       "",
			mountPath:     "/data/models/Qwen_Qwen2.5-7B-Instruct/v1.0.0",
			expectedError: false,
		},
		{
			name:          "Valid HostPath URI with hostPath protocol alias",
			uri:           "hostPath:///data/models",
			protocolName:  types.StorageProtocolHostPath,
			pvcName:       "",
			mountPath:     "/data/models",
			expectedError: false,
		},
		{
			name:          "Invalid protocol",
			uri:           "invalid://mypvc:/data/models",
			protocolName:  "",
			pvcName:       "",
			mountPath:     "",
			expectedError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			protocolName, pvcName, mountPath, err := ParseStorageURI(tt.uri)

			if tt.expectedError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tt.protocolName, protocolName)
				assert.Equal(t, tt.pvcName, pvcName)
				assert.Equal(t, tt.mountPath, mountPath)
			}
		})
	}
}

func TestSanitizeK8sName(t *testing.T) {
	tests := []struct {
		name         string
		input        string
		defaultValue string
		expected     string
	}{
		// 基本功能测试
		{
			name:         "normal lowercase letters and numbers",
			input:        "model123",
			defaultValue: "default",
			expected:     "model123",
		},
		{
			name:         "with hyphens",
			input:        "my-model-v1",
			defaultValue: "default",
			expected:     "my-model-v1",
		},
		// 大写字母转换
		{
			name:         "uppercase letters",
			input:        "MyModel",
			defaultValue: "default",
			expected:     "mymodel",
		},
		{
			name:         "mixed case",
			input:        "MyModel123",
			defaultValue: "default",
			expected:     "mymodel123",
		},
		// 特殊字符替换
		{
			name:         "underscore replacement",
			input:        "my_model",
			defaultValue: "default",
			expected:     "my-model",
		},
		{
			name:         "dot replacement",
			input:        "my.model",
			defaultValue: "default",
			expected:     "my-model",
		},
		{
			name:         "multiple special characters",
			input:        "my_model.v1@test",
			defaultValue: "default",
			expected:     "my-model-v1-test",
		},
		// 连续连字符合并
		{
			name:         "multiple consecutive hyphens",
			input:        "my---model",
			defaultValue: "default",
			expected:     "my-model",
		},
		{
			name:         "multiple consecutive hyphens from special chars",
			input:        "my___model",
			defaultValue: "default",
			expected:     "my-model",
		},
		{
			name:         "mixed special chars creating multiple hyphens",
			input:        "my__model..v1",
			defaultValue: "default",
			expected:     "my-model-v1",
		},
		// 开头和结尾的连字符移除
		{
			name:         "leading hyphen",
			input:        "-mymodel",
			defaultValue: "default",
			expected:     "mymodel",
		},
		{
			name:         "trailing hyphen",
			input:        "mymodel-",
			defaultValue: "default",
			expected:     "mymodel",
		},
		{
			name:         "both leading and trailing hyphens",
			input:        "-mymodel-",
			defaultValue: "default",
			expected:     "mymodel",
		},
		{
			name:         "only hyphens",
			input:        "---",
			defaultValue: "default",
			expected:     "default",
		},
		// 空字符串处理
		{
			name:         "empty string",
			input:        "",
			defaultValue: "model",
			expected:     "model",
		},
		{
			name:         "empty string with custom default",
			input:        "",
			defaultValue: "custom-default",
			expected:     "custom-default",
		},
		// 全非法字符
		{
			name:         "all invalid characters",
			input:        "@#$%^&*()",
			defaultValue: "model",
			expected:     "model",
		},
		{
			name:         "all invalid characters with custom default",
			input:        "___...",
			defaultValue: "fallback",
			expected:     "fallback",
		},
		// 复杂场景
		{
			name:         "complex name with path separator",
			input:        "namespace/model_name.v2",
			defaultValue: "model",
			expected:     "namespace-model-name-v2",
		},
		{
			name:         "name with Chinese characters",
			input:        "模型名称123",
			defaultValue: "model",
			expected:     "123",
		},
		{
			name:         "name with spaces",
			input:        "my model name",
			defaultValue: "model",
			expected:     "my-model-name",
		},
		{
			name:         "name with mixed valid and invalid",
			input:        "a1b2_c3.d4-e5",
			defaultValue: "model",
			expected:     "a1b2-c3-d4-e5",
		},
		// 边界情况
		{
			name:         "single valid character",
			input:        "a",
			defaultValue: "model",
			expected:     "a",
		},
		{
			name:         "single number",
			input:        "1",
			defaultValue: "model",
			expected:     "1",
		},
		{
			name:         "single invalid character",
			input:        "_",
			defaultValue: "model",
			expected:     "model",
		},
		{
			name:         "numbers only",
			input:        "123456",
			defaultValue: "model",
			expected:     "123456",
		},
		{
			name:         "letters only",
			input:        "abcdef",
			defaultValue: "model",
			expected:     "abcdef",
		},
		// 实际使用场景
		{
			name:         "model name from path",
			input:        "project/model_name",
			defaultValue: "model",
			expected:     "project-model-name",
		},
		{
			name:         "versioned model name",
			input:        "bge-large-en-v1.5",
			defaultValue: "model",
			expected:     "bge-large-en-v1-5",
		},
		{
			name:         "UUID-like string",
			input:        "123e4567-e89b-12d3-a456-426614174000",
			defaultValue: "model",
			expected:     "123e4567-e89b-12d3-a456-426614174000",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := SanitizeK8sName(tt.input, tt.defaultValue)
			if result != tt.expected {
				t.Errorf("SanitizeK8sName(%q, %q) = %q, want %q",
					tt.input, tt.defaultValue, result, tt.expected)
			}
		})
	}
}
