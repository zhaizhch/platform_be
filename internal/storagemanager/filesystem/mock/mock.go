// Package mock  implements a mock file system.
package mock

import (
	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/storagemanager/filesystem"
	"gitlab.bjuci.io/platform-be/internal/storagemanager/filesystem/directorynode"

	"github.com/stretchr/testify/mock"
)

// Mock file system
type Mock struct {
	mock.Mock
	node     *directorynode.DirectoryNode
	hostPath string
}

// NewMock func
func NewMock(node *directorynode.DirectoryNode, hostPath string) filesystem.FileSystem {
	return &Mock{
		node:     node,
		hostPath: hostPath,
	}
}

// CreateDirectory create directory
func (mc *Mock) CreateDirectory(path string) error { //nolint // mock function
	return nil
}

// RemoveDirectory remove directory
func (mc *Mock) RemoveDirectory(path string) error { //nolint // mock function
	return nil
}

// RemoveDirectoryAsync same as RemoveDirectory for tests (no real sudo).
func (mc *Mock) RemoveDirectoryAsync(path string) error { //nolint // mock function
	return mc.RemoveDirectory(path)
}

// SetDirectoryQuota add quota
func (mc *Mock) SetDirectoryQuota(path string, quota *api.QuotaSetting) error { //nolint // mock function
	return nil
}

// UpdateDirectoryQuota update quota
func (mc *Mock) UpdateDirectoryQuota(path string, quota *api.QuotaSetting) error { //nolint // mock function
	return nil
}

func (mc *Mock) ListDirectory() (*directorynode.DirectoryNode, error) { //nolint // mock function
	return mc.node, nil
}

// GetHostRoot get host root path
func (mc *Mock) GetHostRoot() string {
	return mc.hostPath
}
