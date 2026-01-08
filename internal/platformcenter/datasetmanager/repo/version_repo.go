package repo

import (
	"context"
	"fmt"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/api"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// DatasetVersionRepository GORM数据集版本仓库实现
type DatasetVersionRepository struct{}

// NewDatasetVersionRepository 创建GORM数据集版本仓库实例
func NewDatasetVersionRepository() DatasetVersionRepoInterface {
	return &DatasetVersionRepository{}
}

// Create 创建版本
func (r *DatasetVersionRepository) Create(ctx context.Context, tx *gorm.DB, version *api.DatasetVersion) error {
	return tx.WithContext(ctx).Create(version).Error
}

// GetByID 根据ID获取版本
func (r *DatasetVersionRepository) GetByID(
	ctx context.Context,
	tx *gorm.DB,
	id types.UUID,
) (*api.DatasetVersion, error) {
	var version api.DatasetVersion
	if err := tx.WithContext(ctx).Where("id = ? AND deleted_at IS NULL", id).First(&version).Error; err != nil {
		return nil, err
	}
	return &version, nil
}

// GetByIDWithLock 根据ID获取版本并加锁
func (r *DatasetVersionRepository) GetByIDWithLock(
	ctx context.Context,
	tx *gorm.DB,
	id types.UUID,
) (*api.DatasetVersion, error) {
	var version api.DatasetVersion
	if err := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND deleted_at IS NULL", id).First(&version).Error; err != nil {
		return nil, err
	}
	return &version, nil
}

// GetByDatasetID 根据数据集ID获取版本列表
func (r *DatasetVersionRepository) GetByDatasetID(
	ctx context.Context,
	tx *gorm.DB,
	datasetID types.UUID,
	paging types.Paging,
) ([]*api.DatasetVersion, int64, error) {
	var versions []*api.DatasetVersion
	var total int64

	query := tx.WithContext(ctx).Model(&api.DatasetVersion{}).
		Where("dataset_id = ? AND deleted_at IS NULL", datasetID)

	// Get total count
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	// Apply pagination if provided
	if paging.Page > 0 && paging.PageSize > 0 {
		offset := int((paging.Page - 1) * paging.PageSize)
		limit := int(paging.PageSize)
		query = query.Offset(offset).Limit(limit)
	}

	// Determine sorting
	sortField := paging.SortOrDefault(types.DefaultSortField)
	order := paging.OrderOrDefault(types.SortOrderDesc)
	query = query.Order(fmt.Sprintf("%s %s", sortField, order))

	// Execute query
	if err := query.Find(&versions).Error; err != nil {
		return nil, 0, err
	}

	return versions, total, nil
}

// Update 更新版本
func (r *DatasetVersionRepository) Update(ctx context.Context, tx *gorm.DB, version *api.DatasetVersion) error {
	return tx.WithContext(ctx).Save(version).Error
}

// Delete 删除版本
func (r *DatasetVersionRepository) Delete(ctx context.Context, tx *gorm.DB, id types.UUID) error {
	return tx.WithContext(ctx).Where("id = ?", id).Delete(&api.DatasetVersion{}).Error
}

// BatchDelete 批量删除版本
func (r *DatasetVersionRepository) BatchDelete(
	ctx context.Context,
	tx *gorm.DB,
	ids []string,
) (*api.BatchDeletionResult, error) {
	_, _, _, _ = ctx, tx, ids, r
	// TODO: 实现批量删除版本逻辑
	return nil, nil
}

// BatchGet 批量获取版本
func (r *DatasetVersionRepository) BatchGet(
	ctx context.Context,
	tx *gorm.DB,
	versionIDs []types.UUID,
) ([]*api.DatasetVersionBasic, error) {
	var versions []*api.DatasetVersionBasic

	// 构建查询，通过JOIN获取dataset表中的name字段
	query := tx.WithContext(ctx).
		Table("dataset_version").
		Select(`dataset_version.id,
			dataset_version.dataset_id,
			dataset_version.status,
			dataset_version.storage_path,
			dataset_version.name as version_name,
			dataset.name as dataset_name`).
		Joins("LEFT JOIN dataset ON dataset_version.dataset_id = dataset.id").
		Where("dataset_version.id IN ?", versionIDs).
		Where("dataset_version.status = ?", types.DatasetVersionStateAvailable).
		Where("dataset_version.deleted_at IS NULL")

	// 执行查询
	if err := query.Find(&versions).Error; err != nil {
		return nil, err
	}

	return versions, nil
}

// CountByDatasetID 根据数据集ID统计版本数量
func (r *DatasetVersionRepository) CountByDatasetID(
	ctx context.Context,
	tx *gorm.DB,
	datasetID types.UUID,
) (int64, error) {
	var count int64
	err := tx.WithContext(ctx).Model(&api.DatasetVersion{}).Where("dataset_id = ?", datasetID).Count(&count).Error
	return count, err
}

// CountBySourceID 统计引用指定源ID的版本数量
func (r *DatasetVersionRepository) CountBySourceID(
	ctx context.Context,
	tx *gorm.DB,
	sourceID types.UUID,
) (int64, error) {
	var count int64
	err := tx.WithContext(ctx).Model(&api.DatasetVersion{}).Where("source_id = ?", sourceID).Count(&count).Error
	return count, err
}

// CountBySourceIDExcludingVersions 统计引用指定源ID的版本数量，但排除指定的版本ID列表
func (r *DatasetVersionRepository) CountBySourceIDExcludingVersions(
	ctx context.Context,
	tx *gorm.DB,
	sourceID types.UUID,
	excludedVersionIDs map[types.UUID]bool,
) (int64, error) {
	var count int64

	// Build a slice of excluded IDs for the query
	excludedIDs := make([]types.UUID, 0, len(excludedVersionIDs))
	for id := range excludedVersionIDs {
		excludedIDs = append(excludedIDs, id)
	}

	// Count versions that reference this source but are not in the excluded list
	err := tx.WithContext(ctx).Model(&api.DatasetVersion{}).
		Where("source_id = ?", sourceID).
		Where("id NOT IN ?", excludedIDs).
		Count(&count).Error
	return count, err
}

// BatchCountSourceRefs 批量统计多个源ID的引用数量，排除指定的版本ID列表
func (r *DatasetVersionRepository) BatchCountSourceRefs(
	ctx context.Context,
	tx *gorm.DB,
	versions []*api.DatasetVersion,
	excludedVersionIDs map[types.UUID]bool,
) (map[types.UUID]int64, error) {
	result := make(map[types.UUID]int64)

	if len(versions) == 0 {
		return result, nil
	}

	// Build a slice of excluded IDs for the query
	excludedIDs := make([]types.UUID, 0, len(excludedVersionIDs))
	for id := range excludedVersionIDs {
		excludedIDs = append(excludedIDs, id)
	}

	// Build a slice of source IDs to check
	sourceIDs := make([]types.UUID, len(versions))
	sourceIDToVersion := make(map[types.UUID]*api.DatasetVersion)
	for i, version := range versions {
		sourceIDs[i] = version.SourceID
		sourceIDToVersion[version.SourceID] = version
	}

	// Use raw SQL to batch count references for all source IDs
	// This is more efficient than querying each source ID individually
	type SourceCount struct {
		SourceID types.UUID `gorm:"column:source_id"`
		Count    int64      `gorm:"column:count"`
	}

	var counts []SourceCount
	query := `
		SELECT source_id, COUNT(*) as count 
		FROM dataset_version
		WHERE source_id IN ? AND id NOT IN ? 
		GROUP BY source_id`

	err := tx.WithContext(ctx).Raw(query, sourceIDs, excludedIDs).Scan(&counts).Error
	if err != nil {
		return nil, err
	}

	// Populate result map
	for _, count := range counts {
		result[count.SourceID] = count.Count
	}

	// For source IDs with no references, explicitly set count to 0
	for _, version := range versions {
		if _, exists := result[version.SourceID]; !exists {
			result[version.SourceID] = 0
		}
	}

	return result, nil
}

// BatchUpdateStatusToDeleting 批量更新版本状态为删除中
func (r *DatasetVersionRepository) BatchUpdateStatusToDeleting(
	ctx context.Context,
	tx *gorm.DB,
	versionIDs []types.UUID,
) error {
	if len(versionIDs) == 0 {
		return nil
	}

	return tx.WithContext(ctx).Model(&api.DatasetVersion{}).
		Where("id IN ?", versionIDs).
		Update("status", types.DatasetVersionStateDeleting).Error
}

// GetAvailableVersionsByDatasetID 根据数据集ID获取可用版本列表
func (r *DatasetVersionRepository) GetAvailableVersionsByDatasetID(
	ctx context.Context,
	tx *gorm.DB,
	datasetID types.UUID,
	excludePreprocess bool,
) ([]*api.DatasetVersion, error) {
	var versions []*api.DatasetVersion

	// Query for available versions of the dataset, only selecting the fields we need
	query := tx.WithContext(ctx).Model(&api.DatasetVersion{}).
		Select("id", "name", "status", "import_method", "input_size_bytes", "total_size_bytes").
		Where("dataset_id = ? AND status = ? AND deleted_at IS NULL", datasetID, types.DatasetVersionStateAvailable)

	if excludePreprocess {
		query = query.Where("import_method != ?", types.DatasetImportMethodPreprocess)
	}

	// Execute query
	if err := query.Find(&versions).Error; err != nil {
		return nil, err
	}

	return versions, nil
}

// GetVersionsWithDatasetInfoByStatuses 根据状态列表获取版本列表及所属数据集信息
func (r *DatasetVersionRepository) GetVersionsWithDatasetInfoByStatuses(
	ctx context.Context,
	tx *gorm.DB,
	statuses []types.DatasetVersionState,
) ([]*api.VersionWithDatasetInfo, error) {
	var versions []*api.VersionWithDatasetInfo
	query := tx.WithContext(ctx).
		Table("dataset_version").
		Select(`dataset_version.id, 
		dataset_version.dataset_id,
		dataset_version.total_size_bytes, 
		dataset_version.input_size_bytes, 
		dataset_version.import_method, 
		dataset_version.status,
		dataset_version.extra_info,
		dataset.organization_id, 
		dataset.project_id,
		dataset.owner_id,
		dataset.owner_type`).
		Joins("LEFT JOIN dataset ON dataset_version.dataset_id = dataset.id").
		Where("dataset_version.deleted_at IS NULL")

	// Add status filter if provided
	if len(statuses) > 0 {
		query = query.Where("dataset_version.status IN ?", statuses)
	}

	// Execute query
	if err := query.Find(&versions).Error; err != nil {
		return nil, err
	}

	return versions, nil
}

// GetVersionsWithDatasetInfoByStatusesAndTime 根据状态和更新时间获取版本列表（带数据集信息）
// 只返回 updated_at 在 beforeTime 之前的版本，用于 failover 扫描过滤
func (r *DatasetVersionRepository) GetVersionsWithDatasetInfoByStatusesAndTime(
	ctx context.Context,
	tx *gorm.DB,
	statuses []types.DatasetVersionState,
	beforeTime time.Time,
) ([]*api.VersionWithDatasetInfo, error) {
	var versions []*api.VersionWithDatasetInfo
	query := tx.WithContext(ctx).
		Table("dataset_version").
		Select(`dataset_version.id, 
		dataset_version.dataset_id,
		dataset_version.total_size_bytes, 
		dataset.organization_id, 
		dataset.project_id,
		dataset.owner_id,
		dataset.owner_type`).
		Joins("LEFT JOIN dataset ON dataset_version.dataset_id = dataset.id").
		Where("dataset_version.deleted_at IS NULL").
		Where("dataset_version.updated_at < ?", beforeTime)

	// Add status filter if provided
	if len(statuses) > 0 {
		query = query.Where("dataset_version.status IN ?", statuses)
	}

	// Execute query
	if err := query.Find(&versions).Error; err != nil {
		return nil, err
	}

	return versions, nil
}

// GetVersionsByStatusesAndImportMethods 根据状态和导入方法获取版本列表
func (r *DatasetVersionRepository) GetVersionsByStatusesAndImportMethods(
	ctx context.Context,
	tx *gorm.DB,
	statuses []types.DatasetVersionState,
) ([]*api.VersionWithFormat, error) {
	var versions []*api.VersionWithFormat

	query := tx.WithContext(ctx).
		Table("dataset_version").
		Select("dataset_version.id", "dataset_version.dataset_id", "dataset_version.storage_path", "dataset_version.import_method", "dataset.format", "dataset_version.status").
		Joins("LEFT JOIN dataset ON dataset_version.dataset_id = dataset.id").
		Where("dataset_version.deleted_at IS NULL")

	// Add status filter if provided
	if len(statuses) > 0 {
		query = query.Where("dataset_version.status IN ?", statuses)
	}

	// Execute query
	if err := query.Find(&versions).Error; err != nil {
		return nil, err
	}

	return versions, nil
}

// GetVersionsByStateAndNonPersonalOwnership 获取指定状态且非个人所有权的版本列表
func (r *DatasetVersionRepository) GetVersionsByStateAndNonPersonalOwnership(
	ctx context.Context,
	db *gorm.DB,
	state types.DatasetVersionState,
) ([]*api.DatasetVersion, error) {
	var versions []*api.DatasetVersion

	err := db.WithContext(ctx).
		Joins("JOIN dataset ON dataset_version.dataset_id = dataset.id").
		Where("dataset_version.status = ? AND dataset.ownership != ?",
			state,
			types.OwnerTypeUser,
		).
		Find(&versions).Error
	if err != nil {
		return nil, err
	}

	return versions, nil
}

// GetVersionWithDatasetInfoByID 根据ID获取版本及所属数据集信息
func (r *DatasetVersionRepository) GetVersionWithDatasetInfoByID(
	ctx context.Context,
	tx *gorm.DB,
	versionID types.UUID,
) (*api.VersionWithDatasetInfo, error) {
	var versionInfo api.VersionWithDatasetInfo

	err := tx.WithContext(ctx).
		Table("dataset_version").
		Select(`dataset_version.id, 
		dataset_version.dataset_id,
		dataset_version.total_size_bytes, 
		dataset.organization_id, 
		dataset.project_id,
		dataset.owner_id,
		dataset.owner_type`).
		Joins("LEFT JOIN dataset ON dataset_version.dataset_id = dataset.id").
		Where("dataset_version.id = ?", versionID).
		Where("dataset_version.deleted_at IS NULL").
		First(&versionInfo).Error
	if err != nil {
		return nil, err
	}

	return &versionInfo, nil
}

// UpdateVersionStatusWithLock updates the version status with locking and state checking
func (r *DatasetVersionRepository) UpdateVersionStatusWithLock(
	ctx context.Context,
	tx *gorm.DB,
	versionID types.UUID,
	expectedPrevStatus types.DatasetVersionState,
	newStatus types.DatasetVersionState,
) error {
	// 1. Lock and check current status
	var currentStatus types.DatasetVersionState
	if err := tx.WithContext(ctx).Model(&api.DatasetVersion{}).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ?", versionID).
		Select("status").
		Scan(&currentStatus).Error; err != nil {
		return err
	}

	// 2. Check if already in new status
	if currentStatus == newStatus {
		trace.GetLogger(ctx).Infof("Version %s is already in state %s, skipping update", versionID.String(), newStatus)
		return nil
	}

	// 3. Check if previous status matches
	if currentStatus != expectedPrevStatus {
		return fmt.Errorf("version %s status mismatch: expected %s, got %s",
			versionID.String(), expectedPrevStatus, currentStatus)
	}

	// 4. Update status
	return tx.WithContext(ctx).Model(&api.DatasetVersion{}).
		Where("id = ?", versionID).
		Update("status", newStatus).Error
}

// CountAvailableVersionsForUpdate 统计可用版本数量并加锁
func (r *DatasetVersionRepository) CountAvailableVersionsForUpdate(
	ctx context.Context,
	tx *gorm.DB,
	datasetID types.UUID,
) (int64, error) {
	var count int64
	err := tx.WithContext(ctx).Model(&api.DatasetVersion{}).
		Set("gorm:query_option", "FOR UPDATE").
		Where("dataset_id = ? AND status = ?", datasetID, types.DatasetVersionStateAvailable).
		Count(&count).Error
	return count, err
}
