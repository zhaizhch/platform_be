package mock

import (
	"github.com/stretchr/testify/mock"

	"gitlab.bjuci.io/platform-be/internal/api"
)

// Mock file system
type Mock struct {
	mock.Mock
}

// NewMock func
func NewMock() *Mock {
	return &Mock{}
}

// CreateDirectory create directory
func (mc *Mock) CreateDirectory(path string) error {
	return nil
}

// RemoveDirectory remove directory
func (mc *Mock) RemoveDirectory(path string) error {
	return nil
}

// SetDirectoryQuota add quota
func (mc *Mock) SetDirectoryQuota(path string, quota *api.QuotaSetting) error {
	return nil
}

// UpdateDirectoryQuota update quota
func (mc *Mock) UpdateDirectoryQuota(path string, quota *api.QuotaSetting) error {
	return nil
}
