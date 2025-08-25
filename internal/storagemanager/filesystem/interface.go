package filesystem

import "gitlab.bjuci.io/platform-be/internal/api"

type FileSystem interface {
	// CreateDirectory create directory
	CreateDirectory(path string) error
	// RemoveDirectory remove directory
	RemoveDirectory(path string) error
	// SetDirectoryQuota set directory quota
	SetDirectoryQuota(path string, quota *api.QuotaSetting) error
	// UpdateDirectoryQuota update directory quota
	UpdateDirectoryQuota(path string, quota *api.QuotaSetting) error
}
