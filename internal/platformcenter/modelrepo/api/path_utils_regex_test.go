package api

import (
	"strings"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/types"

	"github.com/stretchr/testify/assert"
)

func TestValidatePathWithRegex(t *testing.T) {
	tests := []struct {
		name            string
		path            string
		expectedValid   bool
		expectedType    PathType
		expectedError   string
		expectedName    string
		expectedSubPath string
	}{
		// 有效的本地路径
		{
			name:            "valid local path",
			path:            "/data/models",
			expectedValid:   true,
			expectedType:    PathTypeLocal,
			expectedName:    "/data/models",
			expectedSubPath: "",
		},
		{
			name:            "valid local path with subdirectories",
			path:            "/tmp/model/llama-7b",
			expectedValid:   true,
			expectedType:    PathTypeLocal,
			expectedName:    "/tmp/model/llama-7b",
			expectedSubPath: "",
		},
		{
			name:            "valid local path with dots and underscores",
			path:            "/data/model_v1.0",
			expectedValid:   true,
			expectedType:    PathTypeLocal,
			expectedName:    "/data/model_v1.0",
			expectedSubPath: "",
		},
		// 有效的HostPath路径
		{
			name:            "valid hostpath without subpath",
			path:            "hostpath:///data/models",
			expectedValid:   true,
			expectedType:    PathTypeHostPath,
			expectedName:    "/data/models",
			expectedSubPath: "",
		},
		{
			name:            "valid hostpath with subpath",
			path:            "hostpath:///data/models:llama-7b",
			expectedValid:   true,
			expectedType:    PathTypeHostPath,
			expectedName:    "/data/models",
			expectedSubPath: "llama-7b",
		},
		// 有效的PVC路径
		{
			name:            "valid PVC without subpath",
			path:            "pvc://my-pvc",
			expectedValid:   true,
			expectedType:    PathTypePVC,
			expectedName:    "my-pvc",
			expectedSubPath: "",
		},
		{
			name:            "valid PVC with subpath",
			path:            "pvc://my-pvc:models/llama",
			expectedValid:   true,
			expectedType:    PathTypePVC,
			expectedName:    "my-pvc",
			expectedSubPath: "models/llama",
		},
		{
			name:            "valid PVC with complex subpath",
			path:            "pvc://model-storage:models/llama-7b_v1.0",
			expectedValid:   true,
			expectedType:    PathTypePVC,
			expectedName:    "model-storage",
			expectedSubPath: "models/llama-7b_v1.0",
		},
		// 无效的路径
		{
			name:          "empty path",
			path:          "",
			expectedValid: false,
			expectedType:  PathTypeUnknown,
			expectedError: "path cannot be empty",
		},
		{
			name:          "invalid local path - relative",
			path:          "data/models",
			expectedValid: false,
			expectedType:  PathTypeUnknown,
			expectedError: "unsupported path format",
		},
		{
			name:          "invalid local path - path traversal",
			path:          "/data/../models",
			expectedValid: false,
			expectedType:  PathTypeLocal,
			expectedError: "path cannot contain path traversal sequences",
		},
		{
			name:          "invalid local path - dangerous characters",
			path:          "/data/model<test>",
			expectedValid: false,
			expectedType:  PathTypeLocal,
			expectedError: "local path format invalid",
		},
		{
			name:          "invalid hostpath - empty path",
			path:          "hostpath://",
			expectedValid: false,
			expectedType:  PathTypeHostPath,
			expectedError: "invalid HostPath format",
		},
		{
			name:          "invalid hostpath - relative path",
			path:          "hostpath://data/models",
			expectedValid: false,
			expectedType:  PathTypeHostPath,
			expectedError: "invalid HostPath format",
		},
		{
			name:          "invalid PVC - empty name",
			path:          "pvc://",
			expectedValid: false,
			expectedType:  PathTypePVC,
			expectedError: "invalid PVC path format",
		},
		{
			name:          "invalid PVC - uppercase name",
			path:          "pvc://My-PVC",
			expectedValid: false,
			expectedType:  PathTypePVC,
			expectedError: "invalid PVC path format",
		},
		{
			name:          "invalid PVC - underscore in name",
			path:          "pvc://my_pvc",
			expectedValid: false,
			expectedType:  PathTypePVC,
			expectedError: "invalid PVC path format",
		},
		{
			name:          "invalid PVC - starts with hyphen",
			path:          "pvc://-my-pvc",
			expectedValid: false,
			expectedType:  PathTypePVC,
			expectedError: "invalid PVC path format",
		},
		{
			name:          "invalid PVC - ends with hyphen",
			path:          "pvc://my-pvc-",
			expectedValid: false,
			expectedType:  PathTypePVC,
			expectedError: "invalid PVC path format",
		},
		// 路径长度限制测试
		{
			name:          "path too long - exceeds max length",
			path:          "/" + strings.Repeat("a", types.MaxFilePathLength),
			expectedValid: false,
			expectedType:  PathTypeLocal,
			expectedError: "path too long",
		},
		{
			name:          "hostpath too long - exceeds max length",
			path:          "hostpath:///" + strings.Repeat("a", types.MaxFilePathLength),
			expectedValid: false,
			expectedType:  PathTypeHostPath,
			expectedError: "path too long",
		},
		{
			name:          "pvc with subpath too long - exceeds max subpath length",
			path:          "pvc://my-pvc:" + strings.Repeat("a", types.MaxFileSubPathLength+1),
			expectedValid: false,
			expectedType:  PathTypePVC,
			expectedError: "sub-path too long",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ValidatePathWithRegex(tt.path)

			assert.Equal(t, tt.expectedValid, result.IsValid, "Path validity mismatch")
			assert.Equal(t, tt.expectedType, result.PathType, "Path type mismatch")

			if !tt.expectedValid {
				assert.Contains(t, result.ErrorMsg, tt.expectedError, "Error message mismatch")
			} else {
				assert.Equal(t, tt.expectedName, result.Components.Name, "Component name mismatch")
				assert.Equal(t, tt.expectedSubPath, result.Components.SubPath, "Component subpath mismatch")
			}
		})
	}
}

func TestLocalPathRegex(t *testing.T) {
	tests := []struct {
		name     string
		path     string
		expected bool
	}{
		{
			name:     "valid absolute path",
			path:     "/data/models",
			expected: true,
		},
		{
			name:     "valid path with subdirectories",
			path:     "/tmp/model/llama-7b",
			expected: true,
		},
		{
			name:     "valid path with dots and underscores",
			path:     "/data/model_v1.0",
			expected: true,
		},
		{
			name:     "invalid - relative path",
			path:     "data/models",
			expected: false,
		},
		{
			name:     "invalid - empty path",
			path:     "",
			expected: false,
		},
		{
			name:     "invalid - path traversal",
			path:     "/data/../models",
			expected: true, // 正则表达式会匹配，但安全检查会拒绝
		},
		{
			name:     "invalid - dangerous characters",
			path:     "/data/model<test>",
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := localPathRegex.MatchString(tt.path)
			assert.Equal(t, tt.expected, result, "Local path regex mismatch")
		})
	}
}

func TestHostPathRegex(t *testing.T) {
	tests := []struct {
		name         string
		path         string
		expected     bool
		expectedHost string
		expectedSub  string
	}{
		{
			name:         "valid hostpath without subpath",
			path:         "hostpath:///data/models",
			expected:     true,
			expectedHost: "/data/models",
			expectedSub:  "",
		},
		{
			name:         "valid hostpath with subpath",
			path:         "hostpath:///data/models:llama-7b",
			expected:     true,
			expectedHost: "/data/models",
			expectedSub:  "llama-7b",
		},
		{
			name:         "valid hostpath with complex subpath",
			path:         "hostpath:///data/models:models/llama-7b_v1.0",
			expected:     true,
			expectedHost: "/data/models",
			expectedSub:  "models/llama-7b_v1.0",
		},
		{
			name:     "invalid - empty path",
			path:     "hostpath://",
			expected: false,
		},
		{
			name:     "invalid - relative path",
			path:     "hostpath://data/models",
			expected: false,
		},
		{
			name:     "invalid - missing protocol",
			path:     "/data/models",
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			matches := hostPathRegex.FindStringSubmatch(tt.path)
			if tt.expected {
				assert.Len(t, matches, 3, "Should have 3 capture groups")
				if len(matches) >= 3 {
					assert.Equal(t, tt.expectedHost, matches[1], "Host path mismatch")
					assert.Equal(t, tt.expectedSub, matches[2], "Sub path mismatch")
				}
			} else {
				assert.Len(t, matches, 0, "Should not match")
			}
		})
	}
}

func TestPVCPathRegex(t *testing.T) {
	tests := []struct {
		name        string
		path        string
		expected    bool
		expectedPVC string
		expectedSub string
	}{
		{
			name:        "valid PVC without subpath",
			path:        "pvc://my-pvc",
			expected:    true,
			expectedPVC: "my-pvc",
			expectedSub: "",
		},
		{
			name:        "valid PVC with subpath",
			path:        "pvc://my-pvc:models/llama",
			expected:    true,
			expectedPVC: "my-pvc",
			expectedSub: "models/llama",
		},
		{
			name:        "valid PVC with numbers",
			path:        "pvc://pvc-123:models/llama-7b",
			expected:    true,
			expectedPVC: "pvc-123",
			expectedSub: "models/llama-7b",
		},
		{
			name:        "valid single character PVC",
			path:        "pvc://a",
			expected:    true,
			expectedPVC: "a",
			expectedSub: "",
		},
		{
			name:     "invalid - empty name",
			path:     "pvc://",
			expected: false,
		},
		{
			name:     "invalid - uppercase name",
			path:     "pvc://My-PVC",
			expected: false,
		},
		{
			name:     "invalid - underscore in name",
			path:     "pvc://my_pvc",
			expected: false,
		},
		{
			name:     "invalid - starts with hyphen",
			path:     "pvc://-my-pvc",
			expected: false,
		},
		{
			name:     "invalid - ends with hyphen",
			path:     "pvc://my-pvc-",
			expected: false,
		},
		{
			name:     "invalid - double hyphen",
			path:     "pvc://my--pvc",
			expected: false, // 新的正则表达式不允许双连字符
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			matches := pvcPathRegex.FindStringSubmatch(tt.path)
			if tt.expected {
				assert.Len(t, matches, 5, "Should have 5 capture groups")
				if len(matches) >= 5 {
					assert.Equal(t, tt.expectedPVC, matches[1], "PVC name mismatch")
					assert.Equal(t, tt.expectedSub, matches[4], "Sub path mismatch")
				}
			} else {
				assert.Len(t, matches, 0, "Should not match")
			}
		})
	}
}

func TestPathLengthLimits(t *testing.T) {
	tests := []struct {
		name        string
		path        string
		expectedErr bool
		errorMsg    string
	}{
		{
			name:        "valid path at max length",
			path:        "/" + strings.Repeat("a", types.MaxFilePathLength-1),
			expectedErr: false,
		},
		{
			name:        "path exceeds max length",
			path:        "/" + strings.Repeat("a", types.MaxFilePathLength),
			expectedErr: true,
			errorMsg:    "path too long",
		},
		{
			name:        "valid hostpath at max length",
			path:        "hostpath:///" + strings.Repeat("a", types.MaxFilePathLength-1),
			expectedErr: false,
		},
		{
			name:        "hostpath exceeds max length",
			path:        "hostpath:///" + strings.Repeat("a", types.MaxFilePathLength),
			expectedErr: true,
			errorMsg:    "path too long",
		},
		{
			name:        "valid pvc with subpath at max length",
			path:        "pvc://my-pvc:" + strings.Repeat("a", types.MaxFileSubPathLength-1),
			expectedErr: false,
		},
		{
			name:        "pvc subpath exceeds max length",
			path:        "pvc://my-pvc:" + strings.Repeat("a", types.MaxFileSubPathLength+1),
			expectedErr: true,
			errorMsg:    "sub-path too long",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ValidatePathWithRegex(tt.path)

			if tt.expectedErr {
				assert.False(t, result.IsValid, "Expected path to be invalid")
				assert.Contains(t, result.ErrorMsg, tt.errorMsg, "Error message should contain expected text")
			} else {
				assert.True(t, result.IsValid, "Expected path to be valid")
			}
		})
	}
}

// 基准测试：比较正则表达式方法和原始方法的性能
func BenchmarkValidatePathWithRegex(b *testing.B) {
	paths := []string{
		"/data/models",
		"hostpath:///data/models",
		"pvc://my-pvc:models/llama",
		"/tmp/model/llama-7b",
		"pvc://my-pvc",
		"invalid-path",
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for _, path := range paths {
			ValidatePathWithRegex(path)
		}
	}
}

func BenchmarkValidatePathOriginal(b *testing.B) {
	paths := []string{
		"/data/models",
		"hostpath:///data/models",
		"pvc://my-pvc:models/llama",
		"/tmp/model/llama-7b",
		"pvc://my-pvc",
		"invalid-path",
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for _, path := range paths {
			ValidatePathWithRegex(path)
		}
	}
}
