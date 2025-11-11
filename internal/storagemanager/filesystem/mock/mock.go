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
	Node *directorynode.DirectoryNode
}

// NewMock func
func NewMock(node *directorynode.DirectoryNode) filesystem.FileSystem {
	return &Mock{
		Node: node,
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

// SetDirectoryQuota add quota
func (mc *Mock) SetDirectoryQuota(path string, quota *api.QuotaSetting) error { //nolint // mock function
	return nil
}

// UpdateDirectoryQuota update quota
func (mc *Mock) UpdateDirectoryQuota(path string, quota *api.QuotaSetting) error { //nolint // mock function
	return nil
}

func (mc *Mock) ListDirectory() (*directorynode.DirectoryNode, error) { //nolint // mock function
	return mc.Node, nil
}
