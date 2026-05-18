// Package filesystem defines the FileSystem interface for managing directories and quotas.
package filesystem

import (
	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/storagemanager/filesystem/directorynode"
)

// FileSystem interface
type FileSystem interface {
	// CreateDirectory create directory
	CreateDirectory(path string) error
	// RemoveDirectory remove directory
	RemoveDirectory(path string) error
	// RemoveDirectoryAsync removes a directory as used by the storage-manager async worker.
	// Local implementations may run elevated (e.g. sudo) to delete root-owned content; other callers should use RemoveDirectory.
	RemoveDirectoryAsync(path string) error
	// SetDirectoryQuota set directory quota
	SetDirectoryQuota(path string, quota *api.QuotaSetting) error
	// UpdateDirectoryQuota update directory quota
	UpdateDirectoryQuota(path string, quota *api.QuotaSetting) error
	// ListDirectory list directory and quota info
	ListDirectory() (*directorynode.DirectoryNode, error)
	// GetHostRoot get host root path
	GetHostRoot() string
}
