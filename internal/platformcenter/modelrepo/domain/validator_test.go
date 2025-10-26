package domain

import (
	"testing"
)

func TestValidateFilesObject(t *testing.T) {
	tests := []struct {
		name    string
		files   map[string]interface{}
		wantErr bool
	}{
		{
			name: "valid files object",
			files: map[string]interface{}{
				"model.bin": map[string]interface{}{
					"path":        "model.bin",
					"size":        float64(1024),
					"hash":        "d41d8cd98f00b204e9800998ecf8427e",
					"created_at":  "2023-01-01T00:00:00Z",
					"modified_at": "2023-01-01T00:00:00Z",
				},
			},
			wantErr: false,
		},
		{
			name: "missing required field",
			files: map[string]interface{}{
				"model.bin": map[string]interface{}{
					"path":       "model.bin",
					"size":       float64(1024),
					"hash":       "d41d8cd98f00b204e9800998ecf8427e",
					"created_at": "2023-01-01T00:00:00Z",
					// missing modified_at
				},
			},
			wantErr: true,
		},
		{
			name: "invalid hash format",
			files: map[string]interface{}{
				"model.bin": map[string]interface{}{
					"path":        "model.bin",
					"size":        float64(1024),
					"hash":        "invalid_hash",
					"created_at":  "2023-01-01T00:00:00Z",
					"modified_at": "2023-01-01T00:00:00Z",
				},
			},
			wantErr: true,
		},
		{
			name: "negative size",
			files: map[string]interface{}{
				"model.bin": map[string]interface{}{
					"path":        "model.bin",
					"size":        float64(-1),
					"hash":        "d41d8cd98f00b204e9800998ecf8427e",
					"created_at":  "2023-01-01T00:00:00Z",
					"modified_at": "2023-01-01T00:00:00Z",
				},
			},
			wantErr: true,
		},
		{
			name: "empty path",
			files: map[string]interface{}{
				"model.bin": map[string]interface{}{
					"path":        "",
					"size":        float64(1024),
					"hash":        "d41d8cd98f00b204e9800998ecf8427e",
					"created_at":  "2023-01-01T00:00:00Z",
					"modified_at": "2023-01-01T00:00:00Z",
				},
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateFilesObject(tt.files)
			if (err != nil) != tt.wantErr {
				t.Errorf("ValidateFilesObject() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestValidateFileInfo(t *testing.T) {
	tests := []struct {
		name    string
		file    FileInfo
		index   int
		wantErr bool
	}{
		{
			name: "valid file info",
			file: FileInfo{
				Path:       "model.bin",
				Size:       1024,
				MD5:        "d41d8cd98f00b204e9800998ecf8427e",
				CreatedAt:  "2023-01-01T00:00:00Z",
				ModifiedAt: "2023-01-01T00:00:00Z",
			},
			index:   0,
			wantErr: false,
		},
		{
			name: "empty path",
			file: FileInfo{
				Path:       "",
				Size:       1024,
				MD5:        "d41d8cd98f00b204e9800998ecf8427e",
				CreatedAt:  "2023-01-01T00:00:00Z",
				ModifiedAt: "2023-01-01T00:00:00Z",
			},
			index:   0,
			wantErr: true,
		},
		{
			name: "invalid MD5 hash",
			file: FileInfo{
				Path:       "model.bin",
				Size:       1024,
				MD5:        "invalid_hash",
				CreatedAt:  "2023-01-01T00:00:00Z",
				ModifiedAt: "2023-01-01T00:00:00Z",
			},
			index:   0,
			wantErr: true,
		},
		{
			name: "negative size",
			file: FileInfo{
				Path:       "model.bin",
				Size:       -1,
				MD5:        "d41d8cd98f00b204e9800998ecf8427e",
				CreatedAt:  "2023-01-01T00:00:00Z",
				ModifiedAt: "2023-01-01T00:00:00Z",
			},
			index:   0,
			wantErr: true,
		},
		{
			name: "empty created_at",
			file: FileInfo{
				Path:       "model.bin",
				Size:       1024,
				MD5:        "d41d8cd98f00b204e9800998ecf8427e",
				CreatedAt:  "",
				ModifiedAt: "2023-01-01T00:00:00Z",
			},
			index:   0,
			wantErr: true,
		},
		{
			name: "empty modified_at",
			file: FileInfo{
				Path:       "model.bin",
				Size:       1024,
				MD5:        "d41d8cd98f00b204e9800998ecf8427e",
				CreatedAt:  "2023-01-01T00:00:00Z",
				ModifiedAt: "",
			},
			index:   0,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateFileInfo(tt.file, tt.index)
			if (err != nil) != tt.wantErr {
				t.Errorf("ValidateFileInfo() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestValidateFileInfoFromObject(t *testing.T) {
	tests := []struct {
		name     string
		filePath string
		fileData interface{}
		wantErr  bool
	}{
		{
			name:     "valid file data",
			filePath: "model.bin",
			fileData: map[string]interface{}{
				"path":        "model.bin",
				"size":        float64(1024),
				"hash":        "d41d8cd98f00b204e9800998ecf8427e",
				"created_at":  "2023-01-01T00:00:00Z",
				"modified_at": "2023-01-01T00:00:00Z",
			},
			wantErr: false,
		},
		{
			name:     "missing required field",
			filePath: "model.bin",
			fileData: map[string]interface{}{
				"path":       "model.bin",
				"size":       float64(1024),
				"hash":       "d41d8cd98f00b204e9800998ecf8427e",
				"created_at": "2023-01-01T00:00:00Z",
				// missing modified_at
			},
			wantErr: true,
		},
		{
			name:     "invalid data type",
			filePath: "model.bin",
			fileData: "invalid_data",
			wantErr:  true,
		},
		{
			name:     "invalid size type",
			filePath: "model.bin",
			fileData: map[string]interface{}{
				"path":        "model.bin",
				"size":        "invalid_size",
				"hash":        "d41d8cd98f00b204e9800998ecf8427e",
				"created_at":  "2023-01-01T00:00:00Z",
				"modified_at": "2023-01-01T00:00:00Z",
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateFileInfoFromObject(tt.filePath, tt.fileData)
			if (err != nil) != tt.wantErr {
				t.Errorf("ValidateFileInfoFromObject() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestValidateFilesObjectTotalSizeConsistency(t *testing.T) {
	tests := []struct {
		name      string
		files     map[string]interface{}
		totalSize int64
		wantErr   bool
	}{
		{
			name: "consistent total size",
			files: map[string]interface{}{
				"model.bin": map[string]interface{}{
					"path": "model.bin",
					"size": float64(1024),
				},
				"config.json": map[string]interface{}{
					"path": "config.json",
					"size": float64(512),
				},
			},
			totalSize: 1536,
			wantErr:   false,
		},
		{
			name: "inconsistent total size",
			files: map[string]interface{}{
				"model.bin": map[string]interface{}{
					"path": "model.bin",
					"size": float64(1024),
				},
			},
			totalSize: 4096, // 差异为 3072，超过容差 1024
			wantErr:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateFilesObjectTotalSizeConsistency(tt.files, tt.totalSize)
			if (err != nil) != tt.wantErr {
				t.Errorf("ValidateFilesObjectTotalSizeConsistency() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
