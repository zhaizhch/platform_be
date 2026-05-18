package local

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/storagemanager/filesystem"
)

// Local struct for local file system
type Local struct {
	HostRoot string
}

// NewLocal new local function
func NewLocal(hostPath string) filesystem.FileSystem {
	return &Local{
		HostRoot: hostPath,
	}
}

// getAbsPath get absolute path
func (b *Local) getAbsPath(path string) string {
	return filepath.Join(b.HostRoot, path)
}

// CreateDirectory create directory function
func (b *Local) CreateDirectory(path string) error {
	abs := b.getAbsPath(path)
	return os.Mkdir(abs, 0o755)
}

// RemoveDirectory remove directory func
func (b *Local) RemoveDirectory(path string) error {
	abs := b.getAbsPath(path)
	return os.RemoveAll(abs)
}

// RemoveDirectoryAsync runs `sudo rm -rf` on the resolved path so async deletes can remove root-owned trees.
func (b *Local) RemoveDirectoryAsync(path string) error {
	abs := b.getAbsPath(path)
	cmd := exec.Command("sudo", "rm", "-rf", abs)
	out, runErr := cmd.CombinedOutput()
	if runErr != nil {
		return fmt.Errorf("sudo rm -rf %q: %w (%s)", abs, runErr, strings.TrimSpace(string(out)))
	}
	return nil
}

// SetDirectoryQuota set quota for directory
func (b *Local) SetDirectoryQuota(path string, quota *api.QuotaSetting) error {
	_ = path
	_ = quota
	return nil
}

// UpdateDirectoryQuota update quota for directory
func (b *Local) UpdateDirectoryQuota(path string, quota *api.QuotaSetting) error {
	_ = path
	_ = quota
	return nil
}

// GetHostRoot get host root path
func (b *Local) GetHostRoot() string {
	return b.HostRoot
}
