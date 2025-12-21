// Package mapper provides comprehensive unit tests for path utility functionality
// Tests cover path formatting, parsing, and conversion between relative and absolute paths
// Includes validation of different path types (mount, storage, saveas) and protocols (hostpath, pvc, local)
package mapper

import (
	"strings"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	commonutil "gitlab.bjuci.io/platform-be/internal/common/util"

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

// TestFormAbsoluteFromRelativePath_SaveAsDevelopmentPrefix tests the fix for duplicate development/ prefix
// This test verifies that when saveas_storage_path already contains development/ prefix,
// it won't be duplicated when formatting the path for API response
func TestFormAbsoluteFromRelativePath_SaveAsDevelopmentPrefix(t *testing.T) {
	setupTestConfig(t)
	sharefsRoot := types.GetSharefsRoot()
	developmentMountPoint := types.GetPlatformDevelopmentMountPoint()

	tests := []struct {
		name         string
		relativePath string
		pathType     ModelPathType
		expected     string // Expected absolute path (without protocol prefix)
	}{
		{
			name:         "saveas path with development prefix - should remove duplicate",
			relativePath: types.PlatformDevelopmentDir + "/deepseek-ai_DeepSeek-OCR/master",
			pathType:     ModelPathTypeSaveAs,
			expected:     developmentMountPoint + "/deepseek-ai_DeepSeek-OCR/master",
		},
		{
			name:         "saveas path without development prefix - should work normally",
			relativePath: "deepseek-ai_DeepSeek-OCR/master",
			pathType:     ModelPathTypeSaveAs,
			expected:     developmentMountPoint + "/deepseek-ai_DeepSeek-OCR/master",
		},
		{
			name:         "saveas path is just development - should handle correctly",
			relativePath: types.PlatformDevelopmentDir,
			pathType:     ModelPathTypeSaveAs,
			expected:     developmentMountPoint,
		},
		{
			name:         "saveas path with nested development - should only remove first occurrence",
			relativePath: types.PlatformDevelopmentDir + "/test-project/development/model",
			pathType:     ModelPathTypeSaveAs,
			expected:     developmentMountPoint + "/test-project/development/model",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := FormAbsoluteFromRelativePath(tt.relativePath, tt.pathType)

			// Normalize both expected and result for comparison
			expectedNormalized := commonutil.NormalizePath(tt.expected)
			resultNormalized := commonutil.NormalizePath(result)

			assert.Equal(t, expectedNormalized, resultNormalized,
				"FormAbsoluteFromRelativePath(%q, %q) = %q, want %q",
				tt.relativePath, tt.pathType, resultNormalized, expectedNormalized)

			// Verify no duplicate development/ prefix in the result
			// Only check the prefix part, not nested directories
			// The path should start with sharefsRoot + "/" + development + "/"
			expectedPrefix := sharefsRoot + "/" + types.PlatformDevelopmentDir + "/"
			if !strings.HasPrefix(resultNormalized, expectedPrefix) {
				// If path doesn't start with expected prefix, check if it's just the mount point
				if resultNormalized != developmentMountPoint {
					t.Errorf("Result should start with %q or be equal to %q, got %q",
						expectedPrefix, developmentMountPoint, resultNormalized)
				}
			} else {
				// Check that there's no duplicate development/ right after the mount point
				pathAfterMountPoint := strings.TrimPrefix(resultNormalized, developmentMountPoint+"/")
				if strings.HasPrefix(pathAfterMountPoint, types.PlatformDevelopmentDir+"/") {
					t.Errorf("Result should not have duplicate 'development/' prefix right after mount point, got %q",
						resultNormalized)
				}
			}

			// Verify the result contains the development mount point
			assert.Contains(t, resultNormalized, sharefsRoot,
				"Result should contain sharefsRoot: %q", sharefsRoot)
		})
	}
}

// TestFormatProtocolPathForAPI_SaveAsDevelopmentPrefix tests FormatProtocolPathForAPI with saveas paths
// that already contain development/ prefix to ensure no duplication
func TestFormatProtocolPathForAPI_SaveAsDevelopmentPrefix(t *testing.T) {
	setupTestConfig(t)
	sharefsRoot := types.GetSharefsRoot()
	sharefsMethod := types.GetSharefsMethod()

	tests := []struct {
		name         string
		relativePath string
		pathType     ModelPathType
		checkFunc    func(t *testing.T, result string)
	}{
		{
			name:         "saveas path with development prefix - hostpath protocol",
			relativePath: types.PlatformDevelopmentDir + "/deepseek-ai_DeepSeek-OCR/master",
			pathType:     ModelPathTypeSaveAs,
			checkFunc: func(t *testing.T, result string) {
				if sharefsMethod == "hostpath" {
					assert.True(t, strings.HasPrefix(result, "hostpath://"),
						"Result should start with hostpath://, got: %q", result)
					// Remove protocol prefix for path checking
					pathWithoutProtocol := strings.TrimPrefix(result, "hostpath://")
					// Verify no duplicate development/ prefix (only check prefix, not nested directories)
					developmentMountPoint := types.GetPlatformDevelopmentMountPoint()
					if strings.HasPrefix(pathWithoutProtocol, developmentMountPoint+"/") {
						pathAfterMountPoint := strings.TrimPrefix(pathWithoutProtocol, developmentMountPoint+"/")
						if strings.HasPrefix(pathAfterMountPoint, types.PlatformDevelopmentDir+"/") {
							t.Errorf("Path should not have duplicate 'development/' prefix right after mount point, got %q",
								pathWithoutProtocol)
						}
					}
					// Verify the path structure
					expectedPath := sharefsRoot + "/" + types.PlatformDevelopmentDir + "/deepseek-ai_DeepSeek-OCR/master"
					assert.Contains(t, pathWithoutProtocol, expectedPath,
						"Path should contain expected structure")
				}
			},
		},
		{
			name:         "saveas path without development prefix - should still work",
			relativePath: "test-project/model",
			pathType:     ModelPathTypeSaveAs,
			checkFunc: func(t *testing.T, result string) {
				assert.NotEmpty(t, result)
				// Remove protocol prefix if exists
				pathWithoutProtocol := result
				if strings.HasPrefix(result, "hostpath://") {
					pathWithoutProtocol = strings.TrimPrefix(result, "hostpath://")
				}
				// Should contain development directory
				assert.Contains(t, pathWithoutProtocol, types.PlatformDevelopmentDir,
					"Path should contain development directory")
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := FormatProtocolPathForAPI(tt.relativePath, tt.pathType)

			assert.NotEmpty(t, result, "Result should not be empty")

			if tt.checkFunc != nil {
				tt.checkFunc(t, result)
			}

			// Common verification: no duplicate development/ prefix in the result
			// Only check the prefix part, not nested directories
			resultForCheck := result
			if strings.HasPrefix(result, "hostpath://") {
				resultForCheck = strings.TrimPrefix(result, "hostpath://")
			}
			// Check that the path starts with sharefsRoot + "/" + development + "/"
			expectedPrefix := sharefsRoot + "/" + types.PlatformDevelopmentDir + "/"
			if strings.HasPrefix(resultForCheck, expectedPrefix) {
				// Check that there's no duplicate development/ right after the mount point
				developmentMountPoint := types.GetPlatformDevelopmentMountPoint()
				pathAfterMountPoint := strings.TrimPrefix(resultForCheck, developmentMountPoint+"/")
				if strings.HasPrefix(pathAfterMountPoint, types.PlatformDevelopmentDir+"/") {
					t.Errorf("Result should not have duplicate 'development/' prefix right after mount point, got %q",
						result)
				}
			}
		})
	}
}
