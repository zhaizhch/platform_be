package manager

import (
	"context"
	"errors"
	"os"

	"gitlab.bjuci.io/platform-be/internal/common/hierarchy"
	"gitlab.bjuci.io/platform-be/internal/common/retryhandler"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/api"
)

// createDirectory func
func (m *InternalQuotaManager) createDirectory(ctx context.Context,
	organizationID, projectID string,
	isPublic bool,
) error {
	logger := trace.GetLogger(ctx)
	// 创建开发存储
	path := getPath(organizationID, projectID, isPublic)
	err := m.fileSystem.CreateDirectory(path)
	if errors.Is(err, os.ErrExist) {
		logger.Warnf("storage directory already exists: %s", path)
		return nil
	}
	if err != nil {
		logger.Errorf("create storage directory failed, err: %+v, path: %s", err, path)
		return err
	}
	return nil
}

// deleteDirectory func
func (m *InternalQuotaManager) deleteDirectory(ctx context.Context,
	organizationID, projectID string,
	isPublic bool,
) error {
	logger := trace.GetLogger(ctx)
	// 删除开发存储
	path := getPath(organizationID, projectID, isPublic)
	err := m.fileSystem.RemoveDirectory(path)
	if errors.Is(err, os.ErrNotExist) {
		logger.Warnf("storage directory does not exist: %s", path)
		return nil
	}
	if err != nil {
		logger.Errorf("remove storage directory failed, err: %+v, path: %s", err, path)
		return err
	}
	return nil
}

// get file system path for storage directory based on organizationID, projectID and isPublic flag
func getPath(organizationID, projectID string, isPublic bool) string {
	var path string
	if isPublic {
		path = hierarchy.GenerateDirectoryPath(api.StorageQuotaTypeDevelopmentShare,
			organizationID, projectID, 0)
	} else {
		path = hierarchy.GenerateDirectoryPath(api.StorageQuotaTypeDevelopment, organizationID, projectID, 0)
	}
	return path
}

// rollbackCreateDirectory rollback create directory by deleting directory
func (m *InternalQuotaManager) rollbackCreateDirectory(
	ctx context.Context,
	organizationID, projectID string,
	isPublic bool,
) {
	logger := trace.GetLogger(ctx)
	retryKey := getPath(organizationID, projectID, isPublic)
	retryhandler.AddReq(retryhandler.Apply(func() error {
		err := m.deleteDirectory(ctx, organizationID, projectID, isPublic)
		if err != nil {
			logger.Errorf("delete directory error: %v", err)
			return err
		}
		return nil
	},
		retryhandler.Attempts(0),
		retryhandler.Type(retryhandler.StorageRetryType),
		retryhandler.Key(retryKey),
	))
}
