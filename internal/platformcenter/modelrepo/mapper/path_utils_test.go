// Package mapper provides comprehensive unit tests for path utility functionality
// Tests cover path formatting, parsing, and conversion between relative and absolute paths
// Includes validation of different path types (mount, storage, saveas) and protocols (hostpath, pvc, local)
package mapper

import (
	"strings"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/common/types"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// setupTestConfig 设置测试配置
func setupTestConfig(t *testing.T) {
	t.Helper()
	// 直接设置配置，避免依赖配置文件
	cfg := config.GetConfig()
	// 如果配置为空，设置默认值
	if cfg.Common.SharefsRoot == "" {
		cfg.Common.SharefsRoot = "/public"
	}
	cfg.Common.SharefsMethod = "hostpath"
}

// TestFormAbsoluteFromRelativePath tests the conversion from relative path to absolute path
// Validates different path types (mount, storage, saveas) and path normalization
func TestFormAbsoluteFromRelativePath(t *testing.T) {
	setupTestConfig(t)
	tests := []struct {
		name         string
		relativePath string
		pathType     ModelPathType
		wantErr      bool
		expected     string
	}{
		{
			name:         "mount path with relative path",
			relativePath: types.ModelTargetsDir + "/test-model/v1.0.0",
			pathType:     ModelPathTypeMount,
			wantErr:      false,
			// expected will be checked based on GetAssetsMountPoint() + ModelTargetsDir + relativePath
		},
		{
			name:         "storage path with relative path",
			relativePath: types.ModelSourcesDir + "/test-model/v1.0.0",
			pathType:     ModelPathTypeStorage,
			wantErr:      false,
		},
		{
			name:         "saveas path with relative path",
			relativePath: types.PlatformDevelopmentDir + "/test-project/model",
			pathType:     ModelPathTypeSaveAs,
			wantErr:      false,
		},
		{
			name:         "empty relative path",
			relativePath: "",
			pathType:     ModelPathTypeMount,
			wantErr:      false,
			expected:     "",
		},
		{
			name:         "relative path with leading slash",
			relativePath: "/" + types.ModelTargetsDir + "/test-model",
			pathType:     ModelPathTypeMount,
			wantErr:      false,
			// leading slash should be removed
		},
		{
			name:         "relative path with trailing slash",
			relativePath: types.ModelTargetsDir + "/test-model/",
			pathType:     ModelPathTypeMount,
			wantErr:      false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := FormAbsoluteFromRelativePath(tt.relativePath, tt.pathType)

			if tt.wantErr {
				assert.Empty(t, result)
			} else {
				if tt.relativePath == "" {
					assert.Empty(t, result)
				} else {
					// Verify the result contains the expected components
					switch tt.pathType {
					case ModelPathTypeMount:
						assert.Contains(t, result, types.ModelTargetsDir)
					case ModelPathTypeStorage:
						assert.Contains(t, result, types.ModelSourcesDir)
					case ModelPathTypeSaveAs:
						assert.Contains(t, result, types.PlatformDevelopmentDir)
					}
					// Verify no leading double slashes
					assert.NotContains(t, result, "//")
					// Verify uses forward slashes
					assert.NotContains(t, result, "\\")
				}
			}
		})
	}
}

// TestFormatProtocolPathForAPI tests the formatting of relative paths for API responses
// Validates different protocols (hostpath, local) and path types
func TestFormatProtocolPathForAPI(t *testing.T) {
	setupTestConfig(t)
	tests := []struct {
		name         string
		relativePath string
		pathType     ModelPathType
		wantErr      bool
		checkFunc    func(t *testing.T, result string)
	}{
		{
			name:         "mount path with hostpath protocol",
			relativePath: types.ModelTargetsDir + "/test-model/v1.0.0",
			pathType:     ModelPathTypeMount,
			wantErr:      false,
			checkFunc: func(t *testing.T, result string) {
				sharefsMethod := types.GetSharefsMethod()
				if sharefsMethod == "hostpath" {
					assert.True(t, strings.HasPrefix(result, "hostpath://"), "result should start with hostpath://")
				} else {
					assert.False(t, strings.HasPrefix(result, "hostpath://"), "result should not start with hostpath://")
				}
			},
		},
		{
			name:         "storage path with local protocol",
			relativePath: types.ModelSourcesDir + "/test-model/v1.0.0",
			pathType:     ModelPathTypeStorage,
			wantErr:      false,
			checkFunc: func(t *testing.T, result string) {
				sharefsMethod := types.GetSharefsMethod()
				if sharefsMethod == "local" {
					assert.False(
						t,
						strings.HasPrefix(result, "hostpath://"),
						"result should not start with hostpath://",
					)
					assert.False(t, strings.HasPrefix(result, "pvc://"), "result should not start with pvc://")
				}
			},
		},
		{
			name:         "saveas path",
			relativePath: types.PlatformDevelopmentDir + "/test-project/model",
			pathType:     ModelPathTypeSaveAs,
			wantErr:      false,
			checkFunc: func(t *testing.T, result string) {
				assert.NotEmpty(t, result)
			},
		},
		{
			name:         "empty relative path",
			relativePath: "",
			pathType:     ModelPathTypeMount,
			wantErr:      false,
			checkFunc: func(t *testing.T, result string) {
				assert.Empty(t, result)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := FormatProtocolPathForAPI(tt.relativePath, tt.pathType)

			if tt.wantErr {
				assert.Empty(t, result)
			} else if tt.checkFunc != nil {
				tt.checkFunc(t, result)
			}
		})
	}
}

// TestParsePathFromAPI tests parsing full paths to relative paths
// Validates different protocols (hostpath, pvc, local) and path types
func TestParsePathFromAPI(t *testing.T) {
	setupTestConfig(t)
	tests := []struct {
		name      string
		fullPath  string
		pathType  ModelPathType
		wantErr   bool
		errMsg    string
		expected  string
		checkFunc func(t *testing.T, result string)
	}{
		{
			name: "hostpath mount path",
			fullPath: func() string {
				return "hostpath://" + types.GetAssetsMountPoint() + "/" + types.ModelTargetsDir + "/test-model/v1.0.0"
			}(),
			pathType: ModelPathTypeMount,
			wantErr:  false,
			checkFunc: func(t *testing.T, result string) {
				assert.Contains(t, result, types.ModelTargetsDir)
				assert.Contains(t, result, "test-model")
			},
		},
		{
			name: "hostpath storage path",
			fullPath: func() string {
				return "hostpath://" + types.GetAssetsMountPoint() + "/" + types.ModelSourcesDir + "/test-model/v1.0.0"
			}(),
			pathType: ModelPathTypeStorage,
			wantErr:  false,
			checkFunc: func(t *testing.T, result string) {
				assert.Contains(t, result, types.ModelSourcesDir)
				assert.Contains(t, result, "test-model")
			},
		},
		{
			name: "hostpath saveas path",
			fullPath: func() string {
				return "hostpath://" + types.GetSharefsRoot() + "/" + types.PlatformDevelopmentDir + "/test-project/model"
			}(),
			pathType: ModelPathTypeSaveAs,
			wantErr:  false,
			checkFunc: func(t *testing.T, result string) {
				assert.Contains(t, result, types.PlatformDevelopmentDir)
				assert.Contains(t, result, "test-project")
			},
		},
		{
			name:     "pvc mount path",
			fullPath: "pvc://my-pvc:" + types.PlatformAssetsDir + "/" + types.ModelTargetsDir + "/test-model/v1.0.0",
			pathType: ModelPathTypeMount,
			wantErr:  false,
			checkFunc: func(t *testing.T, result string) {
				assert.Contains(t, result, types.ModelTargetsDir)
				assert.Contains(t, result, "test-model")
			},
		},
		{
			name:     "pvc storage path",
			fullPath: "pvc://my-pvc:" + types.PlatformAssetsDir + "/" + types.ModelSourcesDir + "/test-model/v1.0.0",
			pathType: ModelPathTypeStorage,
			wantErr:  false,
			checkFunc: func(t *testing.T, result string) {
				assert.Contains(t, result, types.ModelSourcesDir)
				assert.Contains(t, result, "test-model")
			},
		},
		{
			name:     "pvc saveas path",
			fullPath: "pvc://my-pvc:" + types.PlatformDevelopmentDir + "/test-project/model",
			pathType: ModelPathTypeSaveAs,
			wantErr:  false,
			checkFunc: func(t *testing.T, result string) {
				assert.Contains(t, result, types.PlatformDevelopmentDir)
				assert.Contains(t, result, "test-project")
			},
		},
		{
			name: "local mount path",
			fullPath: func() string {
				return types.GetAssetsMountPoint() + "/" + types.ModelTargetsDir + "/test-model/v1.0.0"
			}(),
			pathType: ModelPathTypeMount,
			wantErr:  false,
			checkFunc: func(t *testing.T, result string) {
				assert.Contains(t, result, types.ModelTargetsDir)
				assert.Contains(t, result, "test-model")
			},
		},
		{
			name: "local storage path",
			fullPath: func() string {
				return types.GetAssetsMountPoint() + "/" + types.ModelSourcesDir + "/test-model/v1.0.0"
			}(),
			pathType: ModelPathTypeStorage,
			wantErr:  false,
			checkFunc: func(t *testing.T, result string) {
				assert.Contains(t, result, types.ModelSourcesDir)
				assert.Contains(t, result, "test-model")
			},
		},
		{
			name: "local saveas path",
			fullPath: func() string {
				return types.GetSharefsRoot() + "/" + types.PlatformDevelopmentDir + "/test-project/model"
			}(),
			pathType: ModelPathTypeSaveAs,
			wantErr:  false,
			checkFunc: func(t *testing.T, result string) {
				assert.Contains(t, result, types.PlatformDevelopmentDir)
				assert.Contains(t, result, "test-project")
			},
		},
		{
			name:     "empty path",
			fullPath: "",
			pathType: ModelPathTypeMount,
			wantErr:  true,
			errMsg:   "path cannot be empty",
		},
		{
			name:     "invalid pvc path format - missing colon",
			fullPath: "pvc://my-pvc",
			pathType: ModelPathTypeMount,
			wantErr:  true,
			errMsg:   "invalid pvc path format",
		},
		{
			name:     "invalid pvc path format - missing path",
			fullPath: "pvc://my-pvc:",
			pathType: ModelPathTypeMount,
			wantErr:  true,
			errMsg:   "unable to parse path",
		},
		{
			name: "path with wrong type - mount path parsed as storage",
			fullPath: func() string {
				return "hostpath://" + types.GetAssetsMountPoint() + "/" + types.ModelTargetsDir + "/test-model/v1.0.0"
			}(),
			pathType: ModelPathTypeStorage,
			wantErr:  true,
			errMsg:   "path does not match storage path type",
		},
		{
			name: "path with wrong type - storage path parsed as mount",
			fullPath: func() string {
				return "hostpath://" + types.GetAssetsMountPoint() + "/" + types.ModelSourcesDir + "/test-model/v1.0.0"
			}(),
			pathType: ModelPathTypeMount,
			wantErr:  true,
			errMsg:   "path does not match mount path type",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := ParsePathFromAPI(tt.fullPath, tt.pathType)

			if tt.wantErr {
				require.Error(t, err)
				if tt.errMsg != "" {
					assert.Contains(t, err.Error(), tt.errMsg)
				}
				assert.Empty(t, result)
			} else {
				require.NoError(t, err)
				if tt.expected != "" {
					assert.Equal(t, tt.expected, result)
				}
				if tt.checkFunc != nil {
					tt.checkFunc(t, result)
				}
			}
		})
	}
}

// TestParsePathFromAPI_RoundTrip tests round-trip conversion
// Verifies that FormatProtocolPathForAPI and ParsePathFromAPI are inverse operations
func TestParsePathFromAPI_RoundTrip(t *testing.T) {
	setupTestConfig(t)
	tests := []struct {
		name         string
		relativePath string
		pathType     ModelPathType
	}{
		{
			name:         "mount path round trip",
			relativePath: types.ModelTargetsDir + "/test-model/v1.0.0",
			pathType:     ModelPathTypeMount,
		},
		{
			name:         "storage path round trip",
			relativePath: types.ModelSourcesDir + "/test-model/v1.0.0",
			pathType:     ModelPathTypeStorage,
		},
		{
			name:         "saveas path round trip",
			relativePath: types.PlatformDevelopmentDir + "/test-project/model",
			pathType:     ModelPathTypeSaveAs,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Format relative path to full path
			fullPath := FormatProtocolPathForAPI(tt.relativePath, tt.pathType)
			require.NotEmpty(t, fullPath)

			// Parse full path back to relative path
			parsedPath, err := ParsePathFromAPI(fullPath, tt.pathType)
			require.NoError(t, err)
			require.NotEmpty(t, parsedPath)

			// Verify round-trip: parsed path should match original relative path
			// Note: The parsed path includes the prefix (models/, model_storage/, development/)
			// So we need to check that it contains the original path components
			assert.Contains(t, parsedPath, tt.relativePath)
		})
	}
}

// TestFormAbsoluteFromRelativePath_EdgeCases tests edge cases and boundary conditions
// Includes empty paths, paths with special characters, and various path formats
func TestFormAbsoluteFromRelativePath_EdgeCases(t *testing.T) {
	setupTestConfig(t)
	tests := []struct {
		name         string
		relativePath string
		pathType     ModelPathType
		expected     string
	}{
		{
			name:         "path with spaces",
			relativePath: types.ModelTargetsDir + "/test model/v1.0.0",
			pathType:     ModelPathTypeMount,
		},
		{
			name:         "path with dots",
			relativePath: types.ModelTargetsDir + "/test.model/v1.0.0",
			pathType:     ModelPathTypeMount,
		},
		{
			name:         "path with underscores",
			relativePath: types.ModelTargetsDir + "/test_model/v1.0.0",
			pathType:     ModelPathTypeMount,
		},
		{
			name:         "path with hyphens",
			relativePath: types.ModelTargetsDir + "/test-model/v1.0.0",
			pathType:     ModelPathTypeMount,
		},
		{
			name:         "deep nested path",
			relativePath: types.ModelTargetsDir + "/org/project/user/model/version",
			pathType:     ModelPathTypeMount,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := FormAbsoluteFromRelativePath(tt.relativePath, tt.pathType)
			assert.NotEmpty(t, result)
			// Verify the result contains the original path components
			assert.Contains(t, result, tt.relativePath)
		})
	}
}

// TestParsePathFromAPI_EdgeCases tests edge cases for path parsing
// Includes paths with various formats and special characters
func TestParsePathFromAPI_EdgeCases(t *testing.T) {
	setupTestConfig(t)
	tests := []struct {
		name      string
		fullPath  string
		pathType  ModelPathType
		wantErr   bool
		checkFunc func(t *testing.T, result string)
	}{
		{
			name: "path with multiple slashes",
			fullPath: func() string {
				return "hostpath://" + types.GetAssetsMountPoint() + "/" + types.ModelTargetsDir + "//test-model//v1.0.0"
			}(),
			pathType: ModelPathTypeMount,
			wantErr:  false,
		},
		{
			name: "path ending with slash",
			fullPath: func() string {
				return "hostpath://" + types.GetAssetsMountPoint() + "/" + types.ModelTargetsDir + "/test-model/v1.0.0/"
			}(),
			pathType: ModelPathTypeMount,
			wantErr:  false,
		},
		{
			name: "path with only prefix",
			fullPath: func() string {
				return "hostpath://" + types.GetAssetsMountPoint()
			}(),
			pathType: ModelPathTypeMount,
			wantErr:  false,
			checkFunc: func(t *testing.T, result string) {
				// 路径正好等于前缀时，应该返回空字符串
				assert.Empty(t, result)
			},
		},
		{
			name:     "pvc path with complex name",
			fullPath: "pvc://my-pvc-123:" + types.PlatformAssetsDir + "/" + types.ModelTargetsDir + "/test-model/v1.0.0",
			pathType: ModelPathTypeMount,
			wantErr:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := ParsePathFromAPI(tt.fullPath, tt.pathType)

			if tt.wantErr {
				require.Error(t, err)
				assert.Empty(t, result)
			} else {
				require.NoError(t, err)
				if tt.checkFunc != nil {
					tt.checkFunc(t, result)
				} else {
					// For most cases, result should not be empty
					assert.NotEmpty(t, result)
				}
			}
		})
	}
}
