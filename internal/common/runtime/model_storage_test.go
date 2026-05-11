package runtime

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestModelStoragePathRegexp(t *testing.T) {
	tests := []struct {
		name        string
		input       string
		shouldMatch bool
		protocol    string
		nameOrPath  string
		subPath     string
	}{
		// 有效的PVC路径
		{
			name:        "valid pvc with relative subpath",
			input:       "pvc://my-pvc:models/llama",
			shouldMatch: true,
			protocol:    "pvc",
			nameOrPath:  "my-pvc",
			subPath:     "models/llama",
		},
		{
			name:        "valid pvc with absolute subpath",
			input:       "pvc://my-pvc:/models/llama",
			shouldMatch: true,
			protocol:    "pvc",
			nameOrPath:  "my-pvc",
			subPath:     "/models/llama", // 正则表达式会捕获包含 / 的完整路径
		},
		{
			name:        "valid pvc without subpath",
			input:       "pvc://my-pvc",
			shouldMatch: true,
			protocol:    "pvc",
			nameOrPath:  "my-pvc",
			subPath:     "",
		},
		{
			name:        "valid pvc with empty subpath",
			input:       "pvc://my-pvc:",
			shouldMatch: true,
			protocol:    "pvc",
			nameOrPath:  "my-pvc",
			subPath:     "",
		},
		// 有效的HostPath路径
		{
			name:        "valid hostpath",
			input:       "hostpath:///data/models",
			shouldMatch: true,
			protocol:    "hostpath",
			nameOrPath:  "/data/models",
			subPath:     "",
		},
		{
			name:        "valid hostpath with subpath",
			input:       "hostpath:///data/models:/llama",
			shouldMatch: true,
			protocol:    "hostpath",
			nameOrPath:  "/data/models",
			subPath:     "/llama",
		},
		// 大小写不敏感
		{
			name:        "uppercase protocol",
			input:       "PVC://my-pvc:/models",
			shouldMatch: true,
			protocol:    "pvc",
			nameOrPath:  "my-pvc",
			subPath:     "/models",
		},
		{
			name:        "mixed case protocol",
			input:       "HostPath:///data/models",
			shouldMatch: true,
			protocol:    "hostpath",
			nameOrPath:  "/data/models",
			subPath:     "",
		},
		// 无效的路径
		{
			name:        "empty string",
			input:       "",
			shouldMatch: false,
		},
		{
			name:        "invalid protocol",
			input:       "s3://bucket/path",
			shouldMatch: false,
		},
		{
			name:        "missing protocol",
			input:       "my-pvc:/models",
			shouldMatch: false,
		},
		{
			name:        "missing colon",
			input:       "pvc//my-pvc/models",
			shouldMatch: false,
		},
		{
			name:        "only protocol",
			input:       "pvc://",
			shouldMatch: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			match := modelStoragePathRegexp.FindStringSubmatch(tt.input)

			if tt.shouldMatch {
				require.Len(t, match, 4, "Expected 4 capture groups for input: %s", tt.input)
				assert.Equal(t, tt.protocol, strings.ToLower(match[1]))
				assert.Equal(t, tt.nameOrPath, match[2])
				assert.Equal(t, tt.subPath, match[3])
			} else {
				assert.Empty(t, match, "Expected no match for invalid input: %s", tt.input)
			}
		})
	}
}

func TestNewModelStorage(t *testing.T) {
	tests := []struct {
		name        string
		sourceName  string
		storagePath string
		mountPath   string
		expectError bool
		expected    ModelStorage
	}{
		{
			name:        "valid pvc storage with relative subpath",
			sourceName:  "test-model",
			storagePath: "pvc://my-pvc:models/llama",
			mountPath:   "/models",
			expectError: false,
			expected: ModelStorage{
				SourceName: "test-model",
				Protocol:   "pvc",
				PvcName:    "my-pvc",
				PvcSubPath: "models/llama",
				MountPath:  "/models",
			},
		},
		{
			name:        "pvc with absolute subpath should be converted to relative",
			sourceName:  "test-model",
			storagePath: "pvc://my-pvc:/models/llama",
			mountPath:   "/models",
			expectError: false,
			expected: ModelStorage{
				SourceName: "test-model",
				Protocol:   "pvc",
				PvcName:    "my-pvc",
				PvcSubPath: "models/llama", // 绝对路径被转换为相对路径
				MountPath:  "/models",
			},
		},
		{
			name:        "valid hostpath storage",
			sourceName:  "test-model",
			storagePath: "hostpath:///data/models",
			mountPath:   "/models",
			expectError: false,
			expected: ModelStorage{
				SourceName: "test-model",
				Protocol:   "hostpath",
				HostPath:   "/data/models",
				MountPath:  "/models",
			},
		},
		{
			name:        "pvc without subpath",
			sourceName:  "test-model",
			storagePath: "pvc://my-pvc",
			mountPath:   "/models",
			expectError: false,
			expected: ModelStorage{
				SourceName: "test-model",
				Protocol:   "pvc",
				PvcName:    "my-pvc",
				PvcSubPath: "",
				MountPath:  "/models",
			},
		},
		{
			name:        "pvc with empty subpath",
			sourceName:  "test-model",
			storagePath: "pvc://my-pvc:",
			mountPath:   "/models",
			expectError: false,
			expected: ModelStorage{
				SourceName: "test-model",
				Protocol:   "pvc",
				PvcName:    "my-pvc",
				PvcSubPath: "",
				MountPath:  "/models",
			},
		},
		{
			name:        "hostpath with subpath",
			sourceName:  "test-model",
			storagePath: "hostpath:///data/models:/llama",
			mountPath:   "/models",
			expectError: false,
			expected: ModelStorage{
				SourceName: "test-model",
				Protocol:   "hostpath",
				HostPath:   "/data/models",
				MountPath:  "/models",
			},
		},
		{
			name:        "invalid storage path",
			sourceName:  "test-model",
			storagePath: "invalid://path",
			mountPath:   "/models",
			expectError: true,
		},
		{
			name:        "empty storage path",
			sourceName:  "test-model",
			storagePath: "",
			mountPath:   "/models",
			expectError: true,
		},
		{
			name:        "unsupported protocol",
			sourceName:  "test-model",
			storagePath: "s3://bucket/path",
			mountPath:   "/models",
			expectError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := NewModelStorage(tt.sourceName, tt.storagePath, tt.mountPath)

			if tt.expectError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tt.expected, result)
			}
		})
	}
}

func TestModelStorage_GetVolume(t *testing.T) {
	tests := []struct {
		name     string
		storage  ModelStorage
		expected string // volume name
	}{
		{
			name: "pvc volume",
			storage: ModelStorage{
				Protocol:   "pvc",
				PvcName:    "my-pvc",
				PvcSubPath: "models",
			},
			expected: "model",
		},
		{
			name: "hostpath volume",
			storage: ModelStorage{
				Protocol: "hostpath",
				HostPath: "/data/models",
			},
			expected: "model",
		},
		{
			name: "unsupported protocol",
			storage: ModelStorage{
				Protocol: "unsupported",
			},
			expected: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			volume := tt.storage.GetVolume()
			assert.Equal(t, tt.expected, volume.Name)
		})
	}
}

func TestModelStorage_GetVolumeMount(t *testing.T) {
	tests := []struct {
		name     string
		storage  ModelStorage
		expected struct {
			name      string
			mountPath string
			subPath   string
		}
	}{
		{
			name: "pvc with subpath",
			storage: ModelStorage{
				Protocol:   "pvc",
				PvcSubPath: "models/llama",
				MountPath:  "/models",
			},
			expected: struct {
				name      string
				mountPath string
				subPath   string
			}{
				name:      "model",
				mountPath: "/models",
				subPath:   "models/llama",
			},
		},
		{
			name: "hostpath without subpath",
			storage: ModelStorage{
				Protocol:  "hostpath",
				MountPath: "/models",
			},
			expected: struct {
				name      string
				mountPath string
				subPath   string
			}{
				name:      "model",
				mountPath: "/models",
				subPath:   "",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mount := tt.storage.GetVolumeMount()
			assert.Equal(t, tt.expected.name, mount.Name)
			assert.Equal(t, tt.expected.mountPath, mount.MountPath)
			assert.Equal(t, tt.expected.subPath, mount.SubPath)
			assert.True(t, mount.ReadOnly, "model volume must be read-only")
		})
	}
}

func TestModelStorage_getSubPath(t *testing.T) {
	tests := []struct {
		name     string
		storage  ModelStorage
		expected string
	}{
		{
			name: "pvc with subpath",
			storage: ModelStorage{
				Protocol:   "pvc",
				PvcSubPath: "models/llama",
			},
			expected: "models/llama",
		},
		{
			name: "pvc without subpath",
			storage: ModelStorage{
				Protocol:   "pvc",
				PvcSubPath: "",
			},
			expected: "",
		},
		{
			name: "hostpath",
			storage: ModelStorage{
				Protocol: "hostpath",
				HostPath: "/data/models",
			},
			expected: "",
		},
		{
			name: "unsupported protocol",
			storage: ModelStorage{
				Protocol: "unsupported",
			},
			expected: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := tt.storage.getSubPath()
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestModelStorage_createPVCVolume(t *testing.T) {
	storage := ModelStorage{
		PvcName: "my-pvc",
	}

	volume := storage.createPVCVolume()

	assert.Equal(t, "model", volume.Name)
	assert.NotNil(t, volume.VolumeSource.PersistentVolumeClaim)
	assert.Equal(t, "my-pvc", volume.VolumeSource.PersistentVolumeClaim.ClaimName)
}

func TestModelStorage_createHostPathVolume(t *testing.T) {
	storage := ModelStorage{
		HostPath: "/data/models",
	}

	volume := storage.createHostPathVolume()

	assert.Equal(t, "model", volume.Name)
	assert.NotNil(t, volume.VolumeSource.HostPath)
	assert.Equal(t, "/data/models", volume.VolumeSource.HostPath.Path)
	assert.NotNil(t, volume.VolumeSource.HostPath.Type)
	assert.Equal(t, "Directory", string(*volume.VolumeSource.HostPath.Type))
}

// 基准测试
func BenchmarkModelStoragePathRegexp(b *testing.B) {
	testPath := "pvc://my-pvc:models/llama"

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		modelStoragePathRegexp.FindStringSubmatch(testPath)
	}
}

func BenchmarkNewModelStorage(b *testing.B) {
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = NewModelStorage("test-model", "pvc://my-pvc:models/llama", "/models")
	}
}
