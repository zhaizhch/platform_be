// Package business implements the business logic for dataset management.
// It provides dataset management capabilities including creation, listing, updating,
// and deletion of datasets and their versions.
package business

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/repo"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	"gorm.io/gorm"
)

// datasetManager 数据集管理业务实现
type datasetManager struct {
	db          *gorm.DB
	datasetRepo repo.DatasetRepoInterface
	versionRepo repo.DatasetVersionRepoInterface
}

// NewDatasetManager 创建数据集管理业务实例
func NewDatasetManager(db *gorm.DB) DatasetManager {
	return &datasetManager{
		db:          db,
		datasetRepo: repo.NewDatasetRepository(db),
		versionRepo: repo.NewDatasetVersionRepository(db),
	}
}

// formatTimePtr formats a time pointer to RFC3339 string, or empty string if nil
func formatTimePtr(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Format(time.RFC3339)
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
		if err == gorm.ErrRecordNotFound {
			return nil, NewErrNotFound("dataset", datasetID)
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

// UpdateDataset 更新数据集
func (dm *datasetManager) UpdateDataset(ctx context.Context, datasetID string, updateInfo *DatasetUpdateInfo) error {
	// TODO: 实现更新数据集的业务逻辑
	// 1. 权限检查
	// 2. 更新数据集记录
	_, _, _ = ctx, datasetID, updateInfo
	return nil
}

// DeleteDataset 删除数据集
func (dm *datasetManager) DeleteDataset(ctx context.Context, datasetID string, force bool) error {
	// TODO: 实现删除数据集的业务逻辑
	// 1. 权限检查
	// 2. 检查数据集是否存在
	// 2. 如果force为false，检查是否可以安全删除（如是否有依赖）
	// 3. 执行删除操作
	_, _, _ = ctx, datasetID, force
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
