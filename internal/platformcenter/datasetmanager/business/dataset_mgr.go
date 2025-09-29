// Package business implements the business logic for dataset management.
// It provides dataset management capabilities including creation, listing, updating,
// and deletion of datasets and their versions.
package business

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"

	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/repo"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// datasetManager 数据集管理业务实现
type datasetManager struct {
	db                *gorm.DB
	datasetRepo       repo.DatasetRepoInterface
	versionRepo       repo.DatasetVersionRepoInterface
	versionSourceRepo repo.DatasetVersionSourceRepoInterface
}

// NewDatasetManager 创建数据集管理业务实例
func NewDatasetManager(db *gorm.DB) DatasetManager {
	return &datasetManager{
		db:                db,
		datasetRepo:       repo.NewDatasetRepository(),
		versionRepo:       repo.NewDatasetVersionRepository(),
		versionSourceRepo: repo.NewDatasetVersionSourceRepository(),
	}
}

// GetDataset 获取数据集详情
func (dm *datasetManager) GetDataset(
	ctx context.Context,
	datasetID types.UUID,
	includeVersions bool,
) (*DatasetDetailResult, error) {
	// Get dataset from repository
	dataset, err := dm.datasetRepo.GetByID(ctx, dm.db, datasetID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, NewErrNotFound("dataset", datasetID.String())
		}
		return nil, NewErrInternal(err)
	}

	// TODO: wy Check dataset ownership/permissions (私有、共享)

	result := &DatasetDetailResult{
		Dataset: dataset,
	}

	// If includeVersions is true, get associated versions
	if includeVersions {
		// Get versions from repository
		versions, _, err := dm.versionRepo.GetByDatasetID(ctx, dm.db, datasetID, types.Paging{})
		if err != nil {
			return nil, NewErrInternal(err)
		}

		result.Versions = versions
	}

	return result, nil
}

// CreateDataset 创建数据集
func (dm *datasetManager) CreateDataset(
	ctx context.Context,
	header *pbcommon.Header,
	dataset *api.Dataset,
	version *api.DatasetVersion,
) (*DatasetCreationResult, error) {
	log := trace.GetLogger(ctx)
	log.Infof("Starting to create dataset: %s", dataset.Name)

	// 初始化返回结果
	result := &DatasetCreationResult{}

	// 在事务中创建数据集、版本和版本源
	err := dm.db.Transaction(func(tx *gorm.DB) error {
		if err := dm.datasetRepo.Create(ctx, tx, dataset); err != nil {
			// 检查是否是唯一约束冲突错误
			if errors.Is(err, gorm.ErrDuplicatedKey) {
				log.Errorf("Unique constraint violation when creating dataset: %v", err)
				return NewErrAlreadyExists("dataset")
			}

			log.Errorf("Failed to create dataset: %v", err)
			return NewErrInternal(fmt.Errorf("failed to create dataset: %w", err))
		}

		// 创建数据存储源记录（此时FileStoragePath为空）
		source := &api.DatasetVersionSource{
			FileStoragePath: "",
		}
		if err := dm.versionSourceRepo.Create(ctx, tx, source); err != nil {

			log.Errorf("Failed to create version source: %v", err)
			return NewErrInternal(fmt.Errorf("failed to create version source: %w", err))
		}

		// 补充版本的其他字段
		version.DatasetID = dataset.ID
		version.SourceID = source.ID
		version.Status = types.DatasetVersionStateEmpty // 设置为空状态

		// 创建版本记录
		if err := dm.versionRepo.Create(ctx, tx, version); err != nil {
			if errors.Is(err, gorm.ErrDuplicatedKey) {
				log.Errorf("Unique constraint violation when creating dataset version: %v", err)
				return NewErrAlreadyExists("dataset version")
			}
			log.Errorf("Failed to create version: %v", err)
			return NewErrInternal(fmt.Errorf("failed to create version: %w", err))
		}

		// TODO:wy 处理不同的导入方法
		_ = header

		result.DatasetID = dataset.ID.String()
		result.VersionID = version.ID.String()
		return nil
	})
	if err != nil {
		log.Errorf("Transaction failed: %v", err)
		return nil, err
	}

	log.Infof("Dataset created successfully: dataset_id=%s, version_id=%s", result.DatasetID, result.VersionID)
	return result, nil
}

// ListDatasets 列出数据集
func (dm *datasetManager) ListDatasets(
	ctx context.Context,
	paging types.Paging,
	filter *api.DatasetFilter,
) (*[]DatasetListItem, int64, error) {
	// TODO: 实现列出数据集的业务逻辑
	// 1. 权限检查
	// 2. 根据过滤条件查询数据集
	// 3. 处理分页
	// 4. 返回结果
	_, _, _ = ctx, paging, filter
	return nil, 0, nil
}

func (dm *datasetManager) UpdateDataset(
	ctx context.Context,
	header *pbcommon.Header,
	datasetID types.UUID,
	updateInfo *DatasetUpdateInfo,
) error {
	// Get dataset to check ownership
	dataset, err := dm.datasetRepo.GetByID(ctx, dm.db, datasetID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return NewErrNotFound("dataset", datasetID.String())
		}
		return NewErrInternal(err)
	}

	// Check if user has permission to update this dataset
	// The user must be the owner of the dataset
	// TODO: wy 添加更多权限检查
	userID := header.GetUser().GetId()
	if dataset.OwnerID != userID {
		return NewErrPermissionDenied("dataset", strconv.FormatInt(userID, 10))
	}

	// Update dataset fields if provided
	if updateInfo.Name != "" {
		dataset.Name = updateInfo.Name
	}

	if updateInfo.Description != nil {
		dataset.Description = updateInfo.Description
	}

	if updateInfo.Tags != nil {
		// Convert map[string]string to JSON
		tagsJSON, err := json.Marshal(updateInfo.Tags)
		if err != nil {
			return NewErrInternal(fmt.Errorf("failed to marshal tags: %w", err))
		}
		dataset.Tags = datatypes.JSON(tagsJSON)
	}

	// Save updated dataset
	if err := dm.datasetRepo.Update(ctx, dm.db, dataset); err != nil {
		return NewErrInternal(err)
	}

	return nil
}

// DeleteDataset 删除数据集
func (dm *datasetManager) DeleteDataset(ctx context.Context, datasetID types.UUID, force bool) error {
	logger := trace.GetLogger(ctx)
	logger.Infof("Starting to delete dataset: %s, force: %t", datasetID.String(), force)

	// Get dataset to check ownership
	dataset, err := dm.datasetRepo.GetByID(ctx, dm.db, datasetID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return NewErrNotFound("dataset", datasetID.String())
		}
		logger.Errorf("Failed to get dataset %s: %v", datasetID.String(), err)
		return NewErrInternal(err)
	}
	_ = dataset
	_ = force

	// TODO: wy 权限检查 - 检查用户是否有权限删除此数据集
	// For now, we'll assume the user has permission

	// TODO: wy force为false，调jm接口检查引用，有引用返回失败
	// TODO: wy 检查不同importmethod的数据集版本状态，预处理任务为终态，saveas为终态，
	// 否则目录下还有文件增加的可能，无法真正实现删除

	// Get all versions for this dataset
	versions, total, err := dm.versionRepo.GetByDatasetID(ctx, dm.db, datasetID, types.Paging{})
	if err != nil {
		logger.Errorf("Failed to get dataset versions for dataset %s: %v", datasetID.String(), err)
		return NewErrInternal(fmt.Errorf("failed to get dataset versions: %w", err))
	}

	logger.Infof("Found %d versions for dataset %s", total, datasetID.String())

	// Lists to track which versions need file deletion
	versionsToDeleteFiles := make([]*api.DatasetVersion, 0)
	versionsToDeleteLinks := make([]*api.DatasetVersion, 0)

	// Use transaction to update dataset and all its versions to deleting state
	logger.Debugf("Starting transaction to update versions to deleting state for dataset %s", datasetID.String())
	err = dm.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Update all versions to deleting state
		for _, version := range versions {
			logger.Debugf("Updating version %s to deleting state", version.ID.String())
			version.Status = types.DatasetVersionStateDeleting
			if err := dm.versionRepo.Update(ctx, tx, version); err != nil {
				logger.Errorf("Failed to update version %s status: %v", version.ID.String(), err)
				return NewErrInternal(fmt.Errorf("failed to update version status: %w", err))
			}
		}

		// After updating all versions to deleting state, check which ones need file deletion
		for _, version := range versions {
			// Count how many versions reference this source
			count, err := dm.versionRepo.CountBySourceID(ctx, tx, version.SourceID)
			if err != nil {
				logger.Errorf("Failed to count source references for version %s: %v", version.ID.String(), err)
				return NewErrInternal(fmt.Errorf("failed to count source references: %w", err))
			}

			// If this is the only version referencing this source, we need to delete the files
			// Note: The count includes the current version, so if count is 1, it's the last reference
			if count == 1 {
				logger.Debugf(
					"Version %s is the last reference to source %s, will delete files",
					version.ID.String(),
					version.SourceID.String(),
				)
				versionsToDeleteFiles = append(versionsToDeleteFiles, version)
			} else {
				logger.Debugf("Version %s shares source %s with %d other versions, will delete links only", version.ID.String(), version.SourceID.String(), count-1)
				versionsToDeleteLinks = append(versionsToDeleteLinks, version)
			}
		}

		return nil
	})
	if err != nil {
		logger.Errorf("Transaction failed for dataset %s: %v", datasetID.String(), err)
		return err
	}

	// Log information about what will be deleted
	logger.Infof(
		"Dataset deletion initiated for dataset %s: versions to delete files for: %d, versions to delete links for: %d",
		datasetID,
		len(versionsToDeleteFiles),
		len(versionsToDeleteLinks),
	)

	// TODO: wy Call worker to asynchronously delete files for versions

	logger.Infof("Completed dataset deletion process for dataset %s", datasetID.String())
	return nil
}

// CountDatasets 统计数据集
func (dm *datasetManager) CountDatasets(
	ctx context.Context,
	scopeType string,
	scopeID string,
) (*api.DatasetCountResult, error) {
	// TODO: 实现统计数据集的业务逻辑
	// 1. 权限检查
	// 2. 根据scopeType和scopeID统计数据集
	// 3. 返回统计结果
	_, _, _ = ctx, scopeType, scopeID
	return nil, nil
}

// DeleteScopedDataset 删除指定范围内的数据集
func (dm *datasetManager) DeleteScopedDataset(
	ctx context.Context,
	scopeType string,
	scopeID string,
) (*api.ScopedDeletionResult, error) {
	// TODO: 实现删除指定范围内数据集的业务逻辑
	// 1. 权限检查
	// 2. 根据scopeType和scopeID查找所有相关数据集
	// 3. 执行删除操作(内部调用接口，清空数据集和预处理任务)
	// 4. 返回删除结果
	_, _, _ = ctx, scopeType, scopeID
	return nil, nil
}

// DeleteDatasetCallback 删除数据集回调处理
// 接收到回调请求后，说明worker已经完成异步文件删除，apiserver查询db状态，如果是Deleting状态，更新成FilesDeleted状态，
// 然后调用qmmanager，释放存储配额，并软删除version。当所有version都软删除成功后，软删除dataset
func (dm *datasetManager) DeleteDatasetCallback(ctx context.Context, datasetID types.UUID, versionID types.UUID) error {
	logger := trace.GetLogger(ctx)
	logger.Infof("Handling delete dataset callback for dataset: %s, version: %s", datasetID, versionID)

	// Check if version exists and handle different states
	version, err := dm.versionRepo.GetByID(ctx, dm.db, versionID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			// Version doesn't exist, which means it was already successfully deleted
			// Proceed directly to checking if the dataset should be deleted
			logger.Infof("Version %s not found, treating as already deleted", versionID)
			return dm.cleanupDatasetIfEmpty(ctx, datasetID)
		}
		return NewErrInternal(fmt.Errorf("failed to get version: %w", err))
	}

	// Verify version belongs to the specified dataset
	if version.DatasetID != datasetID {
		return NewErrValidation("version", "version does not belong to the specified dataset")
	}

	// Handle different version states
	switch version.Status {
	case types.DatasetVersionStateDeleting:
		// Version is in deleting state, update to filesdeleted state
		logger.Infof("Version %s is in deleting state, updating to filesdeleted", versionID)

		version.Status = types.DatasetVersionStateFilesDeleted
		if err := dm.versionRepo.Update(ctx, dm.db, version); err != nil {
			return NewErrInternal(fmt.Errorf("failed to update version status to filesdeleted: %w", err))
		}

		// Fall through to quota release and deletion
	case types.DatasetVersionStateFilesDeleted:
		// Version is already in filesdeleted state, skip update
		logger.Infof("Version %s is already in filesdeleted state, skipping update", versionID)
		// Fall through to quota release and deletion
	default:
		// Version is in an unexpected state
		return NewErrValidation("version", fmt.Sprintf("version is in unexpected state: %s", version.Status))
	}

	// TODO: wy 调用qm释放存储quota，失败重试，直到成功

	// soft delete the version
	if err := dm.versionRepo.Delete(ctx, dm.db, versionID); err != nil {
		return NewErrInternal(fmt.Errorf("failed to delete version: %w", err))
	}

	// Check if dataset should be deleted
	return dm.cleanupDatasetIfEmpty(ctx, datasetID)
}

// cleanupDatasetIfEmpty checks if a dataset has any remaining versions and deletes it if empty
// If the dataset doesn't exist, it's not treated as an error (as per user requirement)
func (dm *datasetManager) cleanupDatasetIfEmpty(ctx context.Context, datasetID types.UUID) error {
	logger := trace.GetLogger(ctx)

	// Check if there are any remaining versions for this dataset
	count, err := dm.versionRepo.CountByDatasetID(ctx, dm.db, datasetID)
	if err != nil {
		// If dataset doesn't exist, it's not an error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			logger.Infof("Dataset %s not found, treating as already deleted", datasetID)
			return nil
		}
		return NewErrInternal(fmt.Errorf("failed to count remaining versions: %w", err))
	}

	// If no versions remain, delete the dataset
	if count == 0 {
		logger.Infof("No versions remaining for dataset %s, deleting dataset", datasetID)

		if err := dm.datasetRepo.Delete(ctx, dm.db, datasetID); err != nil {
			// If dataset doesn't exist, it's not an error
			if errors.Is(err, gorm.ErrRecordNotFound) {
				logger.Infof("Dataset %s not found during deletion, treating as already deleted", datasetID)
				return nil
			}
			return NewErrInternal(fmt.Errorf("failed to delete dataset: %w", err))
		}
		logger.Infof("Dataset %s successfully deleted", datasetID)
	} else {
		logger.Infof("Dataset %s still has %d versions remaining", datasetID, count)
	}

	return nil
}
