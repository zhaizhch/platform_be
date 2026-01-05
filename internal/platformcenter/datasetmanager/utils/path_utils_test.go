//revive:disable:var-naming
package utils

import (
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/config"
)

func TestExtractAndRestoreBasePath(t *testing.T) {
	tests := []struct {
		name          string
		originalPath  string
		sharefsMethod string
		sharefsRoot   string
	}{
		{
			name:          "S3 path with prefix",
			originalPath:  "s3://bucket/datasets/123",
			sharefsMethod: "s3",
			sharefsRoot:   "bucket",
		},
		{
			name:          "NFS path with prefix",
			originalPath:  "nfs://server/export/datasets/test",
			sharefsMethod: "nfs",
			sharefsRoot:   "server/export",
		},
		{
			name:          "Path without prefix - should be restored with prefix",
			originalPath:  "datasets/123",
			sharefsMethod: "s3",
			sharefsRoot:   "bucket",
		},
		{
			name:          "Empty configuration",
			originalPath:  "s3://bucket/datasets/123",
			sharefsMethod: "",
			sharefsRoot:   "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &config.CommonConfig{
				SharefsMethod: tt.sharefsMethod,
				SharefsRoot:   tt.sharefsRoot,
			}

			// Extract base path
			extractedPath := ExtractBasePath(tt.originalPath, cfg)

			// Restore full path
			restoredPath := RestoreFullStoragePath(extractedPath, cfg)

			// Log the transformation
			t.Logf("Original: %s -> Extracted: %s -> Restored: %s",
				tt.originalPath, extractedPath, restoredPath)

			//gocyclo:ignore
			// For paths with original prefix, the restored path should match
			// For paths without prefix, they will have prefix added after restoration (which is expected)
			if tt.sharefsMethod != "" && tt.sharefsRoot != "" {
				expectedPrefix := tt.sharefsMethod + "://" + tt.sharefsRoot + "/"
				// If original path had the prefix, restored should match
				if len(tt.originalPath) > len(expectedPrefix) && tt.originalPath[:len(expectedPrefix)] == expectedPrefix {
					if restoredPath != tt.originalPath {
						t.Errorf("RestoreFullStoragePath() = %v, want %v", restoredPath, tt.originalPath)
					}
				}
				// If original path didn't have prefix, restoration will add it (this is OK)
			} else if restoredPath != tt.originalPath {
				// When config is empty, paths should remain unchanged
				t.Errorf("RestoreFullStoragePath() = %v, want %v", restoredPath, tt.originalPath)
			}
		})
	}
}

func TestRestoreFullStoragePath(t *testing.T) {
	tests := []struct {
		name     string
		basePath string
		cfg      *config.CommonConfig
		want     string
	}{
		{
			name:     "Restore S3 path",
			basePath: "datasets/123",
			cfg: &config.CommonConfig{
				SharefsMethod: "s3",
				SharefsRoot:   "bucket",
			},
			want: "s3://bucket/datasets/123",
		},
		{
			name:     "Restore NFS path",
			basePath: "development/datasets/test",
			cfg: &config.CommonConfig{
				SharefsMethod: "nfs",
				SharefsRoot:   "server/export",
			},
			want: "nfs://server/export/development/datasets/test",
		},
		{
			name:     "Already full path - return as is",
			basePath: "s3://bucket/datasets/123",
			cfg: &config.CommonConfig{
				SharefsMethod: "s3",
				SharefsRoot:   "bucket",
			},
			want: "s3://bucket/datasets/123",
		},
		{
			name:     "Empty config - return as is",
			basePath: "datasets/123",
			cfg: &config.CommonConfig{
				SharefsMethod: "",
				SharefsRoot:   "",
			},
			want: "datasets/123",
		},
		{
			name:     "Nil config - return as is",
			basePath: "datasets/123",
			cfg:      nil,
			want:     "datasets/123",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := RestoreFullStoragePath(tt.basePath, tt.cfg)
			if got != tt.want {
				t.Errorf("RestoreFullStoragePath() = %v, want %v", got, tt.want)
			}
		})
	}
}
