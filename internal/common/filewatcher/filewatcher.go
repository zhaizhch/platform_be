package filewatcher

import (
	"os"

	"github.com/fsnotify/fsnotify"
	"path/filepath"
)

// FileWatcher is an interface watching the underlying OS file path.
type FileWatcher interface {
	Events() chan fsnotify.Event
	Errors() chan error
	Close()
}

type fileWatcher struct {
	watcher *fsnotify.Watcher
}

// NewFileWatcher creates a FileWatcher.
func NewFileWatcher(path string) (FileWatcher, error) {
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}

	err = filepath.WalkDir(path, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			// 忽略无法访问的目录（如权限问题），继续遍历其他内容
			return nil
		}
		err = watcher.Add(path)

		return err
	})
	if err != nil {
		return nil, err
	}

	return &fileWatcher{
		watcher: watcher,
	}, nil
}

// Events returns the event channel.
func (w *fileWatcher) Events() chan fsnotify.Event {
	if w == nil || w.watcher == nil {
		return nil
	}
	return w.watcher.Events
}

// Errors returns the error channel.
func (w *fileWatcher) Errors() chan error {
	if w == nil || w.watcher == nil {
		return nil
	}
	return w.watcher.Errors
}

// Close closed the file watcher.
func (w *fileWatcher) Close() {
	if w == nil || w.watcher == nil {
		return
	}
	_ = w.watcher.Close()
}
