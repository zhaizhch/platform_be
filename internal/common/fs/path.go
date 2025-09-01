// Package fs provides common functions related to files and directories
package fs

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// IsSubpath checks if the 'checkPath' is sub path of basePath
func IsSubpath(basePath, checkPath string) (bool, error) {
	absBase, err := filepath.Abs(basePath)
	if err != nil {
		return false, err
	}
	absPath, err := filepath.Abs(checkPath)
	if err != nil {
		return false, err
	}

	rel, err := filepath.Rel(absBase, absPath)
	if err != nil {
		return false, err
	}

	// If rel starts with ".." then it's outside baseAbs
	if rel == ".." || strings.HasPrefix(rel, "../") {
		return false, nil
	}

	return true, nil
}

func getCurrentDir() string {
	_, file, _, _ := runtime.Caller(1)
	return filepath.Dir(file)
}

// GetProjectRoot get root directory of platform-be code
func GetProjectRoot() string {
	dir := getCurrentDir()
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return getCurrentDir()
}
