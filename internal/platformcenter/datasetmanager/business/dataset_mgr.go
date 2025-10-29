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
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/common/util"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/infra/client/iamclient"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/repo"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/datasetmanager"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// datasetManager 数据集管理业务实现
type datasetManager struct {
	db                *gorm.DB
	datasetRepo       repo.DatasetRepoInterface
	versionRepo       repo.DatasetVersionRepoInterface
	versionSourceRepo repo.DatasetVersionSourceRepoInterface
	versionManager    DatasetVersionManager
}

// NewDatasetManager 创建数据集管理业务实例
func NewDatasetManager(db *gorm.DB, versionManager DatasetVersionManager) DatasetManager {
	return &datasetManager{
		db:                db,
		datasetRepo:       repo.NewDatasetRepository(),
		versionRepo:       repo.NewDatasetVersionRepository(),
		versionSourceRepo: repo.NewDatasetVersionSourceRepository(),
		versionManager:    versionManager,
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
	header *pbcommon.Header,
	paging types.Paging,
	filter *api.DatasetFilter,
) (*[]DatasetListItem, int64, error) {
	log := trace.GetLogger(ctx)
	log.Infof("ListDatasets called with paging: %+v, filter: %+v", paging, filter)
	mgmtMode := header.GetContext().InManagementMode

	// 管理员模式列表
	if mgmtMode {
		return dm.listDatasetsInManagementMode(ctx, paging, filter)
	}

	// Check if we're in Workbench mode
	switch filter.ListTypeFilter {
	case api.ListTypeFilterWork: // 工作台模式
		// Update params with visible organizations and projects based on scope type
		updatedListParams, err := dm.updateDatasetListParams(ctx, filter)
		if err != nil {
			return nil, 0, NewErrInternal(fmt.Errorf("failed to update dataset count params: %w", err))
		}

		// Check which tab is selected
		switch filter.TabTypeFilter {
		case api.TabTypeFilterShare: // SHARE = 1
			// Workbench mode with Shared tab - list shared datasets
			datasets, total, err := dm.datasetRepo.ListSharedByScopeWithParams(ctx, dm.db, paging, updatedListParams)
			if err != nil {
				return nil, 0, NewErrInternal(fmt.Errorf("failed to list shared datasets: %w", err))
			}

			// Convert datasets to DatasetListItem
			items := make([]DatasetListItem, len(datasets))
			for i, dataset := range datasets {
				items[i] = convertDatasetToDatasetListItem(dataset)
			}

			return &items, int64(total), nil
		case api.TabTypeFilterPersonal:
			// Workbench mode with Personal tab - list personal datasets
			datasets, total, err := dm.datasetRepo.ListPersonalByScopeWithParams(ctx, dm.db, paging, updatedListParams)
			if err != nil {
				return nil, 0, NewErrInternal(fmt.Errorf("failed to list personal datasets: %w", err))
			}

			// Convert datasets to DatasetListItem
			items := make([]DatasetListItem, len(datasets))
			for i, dataset := range datasets {
				items[i] = convertDatasetToDatasetListItem(dataset)
			}

			return &items, int64(total), nil
		default:
			return nil, 0, NewErrValidation("tab_type_filter", "unsupported tab type filter")
		}
	case api.ListTypeFilterAsset: // 资产中心模式
		// Asset Center mode - non-management mode
		return dm.listDatasetsInAssetCenter(ctx, paging, filter)
	default:
		return nil, 0, NewErrValidation("list_type_filter", "unsupported list type filter")
	}
}

// convertDatasetToDatasetListItem converts an api.Dataset to a DatasetListItem
func convertDatasetToDatasetListItem(dataset *api.Dataset) DatasetListItem {
	// Convert tags from JSON to map
	tags := make(map[string]string)
	if len(dataset.Tags) > 0 {
		_ = json.Unmarshal(dataset.Tags, &tags)
	}

	item := DatasetListItem{
		ID:               dataset.ID,
		Name:             dataset.Name,
		CreatorID:        dataset.CreatorID,
		CreatorName:      "", // TODO: Get creator name from user service
		OrganizationID:   dataset.OrganizationID,
		OrganizationName: "", // TODO: Get organization name from org service
		ProjectID:        dataset.ProjectID,
		ProjectName:      "", // TODO: Get project name from project service
		Category:         string(dataset.Category),
		Format:           string(dataset.Format),
		Purpose:          string(dataset.Purpose),
		CreatedAt:        dataset.CreatedAt.Format(time.RFC3339),
		UpdatedAt:        dataset.UpdatedAt.Format(time.RFC3339),
		AvailableAt:      getTimeString(dataset.AvailableAt),
		Available:        dataset.AvailableAt != nil,
		Ownership:        types.OwnerTypeStringMap[dataset.OwnerType],
		SourceName:       dataset.SourceName,
		Description:      util.DerefString(dataset.Description),
		Tags:             tags,
	}

	return item
}

// getTimeString converts a time pointer to a string, returning empty string if nil
func getTimeString(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Format(time.RFC3339)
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
	params *api.DatasetCountParams,
) (*api.DatasetCountResult, error) {
	// Update params with visible organizations and projects based on scope type
	updatedParams, err := dm.updateDatasetCountParams(ctx, params)
	if err != nil {
		return nil, NewErrInternal(fmt.Errorf("failed to update dataset count params: %w", err))
	}

	result := &api.DatasetCountResult{
		Stats: make(map[string]int64),
	}

	// Count shared datasets based on scope type
	sharedCount, err := dm.datasetRepo.CountSharedByScopeWithParams(ctx, dm.db, updatedParams)
	if err != nil {
		return nil, NewErrInternal(fmt.Errorf("failed to count shared datasets: %w", err))
	}

	// Count personal datasets
	personalCount, err := dm.datasetRepo.CountPersonalByScopeWithParams(ctx, dm.db, updatedParams)
	if err != nil {
		return nil, NewErrInternal(fmt.Errorf("failed to count personal datasets: %w", err))
	}

	result.Stats["shared"] = sharedCount
	result.Stats["personal"] = personalCount
	result.Total = sharedCount + personalCount

	return result, nil
}

// updateDatasetParams updates the params with visible organizations and projects based on scope type
func (dm *datasetManager) updateDatasetParams(
	ctx context.Context,
	scopeType types.OwnerType,
	ownerID int64,
	visibleOrgs []types.UUID,
	visibleProjects []types.UUID,
) (updatedVisibleOrgs []types.UUID, updatedVisibleProjects []types.UUID, err error) {
	updatedVisibleOrgs = make([]types.UUID, 0)
	updatedVisibleProjects = make([]types.UUID, 0)

	switch scopeType {
	case types.OwnerTypePlatform:
		// For platform scope, get all accessible organizations and projects for the user
		visibleOrgs, err := iamclient.GetVisibleOrganizationsForUser(ctx, ownerID)
		if err != nil {
			return nil, nil, fmt.Errorf("failed to get visible organizations: %w", err)
		}
		updatedVisibleOrgs = append(updatedVisibleOrgs, visibleOrgs...)

		visibleProjects, err := iamclient.GetVisibleProjectsForUser(ctx, ownerID)
		if err != nil {
			return nil, nil, fmt.Errorf("failed to get visible projects: %w", err)
		}
		updatedVisibleProjects = append(updatedVisibleProjects, visibleProjects...)

	case types.OwnerTypeOrganization:
		// For organization scope, use the provided visible orgs and get all accessible projects within those orgs
		updatedVisibleOrgs = append(updatedVisibleOrgs, visibleOrgs...)

		visibleProjects, err := iamclient.GetVisibleProjectsForUserInOrgs(ctx, ownerID, visibleOrgs)
		if err != nil {
			return nil, nil, fmt.Errorf("failed to get visible projects in organizations: %w", err)
		}
		updatedVisibleProjects = append(updatedVisibleProjects, visibleProjects...)

	case types.OwnerTypeProject:
		// For project scope, use the provided visible projects
		updatedVisibleProjects = append(updatedVisibleProjects, visibleProjects...)

	default:
		// For unsupported scope types, return empty params
		return updatedVisibleOrgs, updatedVisibleProjects, nil
	}

	return updatedVisibleOrgs, updatedVisibleProjects, nil
}

// updateDatasetCountParams updates the params with visible organizations and projects based on scope type
func (dm *datasetManager) updateDatasetCountParams(
	ctx context.Context,
	params *api.DatasetCountParams,
) (*api.DatasetCountParams, error) {
	updatedVisibleOrgs, updatedVisibleProjects, err := dm.updateDatasetParams(
		ctx,
		params.ScopeType,
		params.OwnerID,
		params.VisibleOrgs,
		params.VisibleProjects,
	)
	if err != nil {
		return nil, err
	}

	updatedParams := &api.DatasetCountParams{
		ScopeType:       params.ScopeType,
		OwnerID:         params.OwnerID,
		VisibleOrgs:     updatedVisibleOrgs,
		VisibleProjects: updatedVisibleProjects,
	}

	return updatedParams, nil
}

// updateDatasetListParams updates the params with visible organizations and projects based on scope type
func (dm *datasetManager) updateDatasetListParams(
	ctx context.Context,
	params *api.DatasetFilter,
) (*api.DatasetFilter, error) {
	updatedVisibleOrgs, updatedVisibleProjects, err := dm.updateDatasetParams(
		ctx,
		params.ScopeType,
		params.OwnerID,
		params.VisibleOrgs,
		params.VisibleProjects,
	)
	if err != nil {
		return nil, err
	}

	updatedParams := &api.DatasetFilter{
		ScopeType:       params.ScopeType,
		OwnerID:         params.OwnerID,
		VisibleOrgs:     updatedVisibleOrgs,
		VisibleProjects: updatedVisibleProjects,
	}

	return updatedParams, nil
}

// listDatasetsInAssetCenter lists datasets in asset center mode
func (dm *datasetManager) listDatasetsInAssetCenter(
	ctx context.Context,
	paging types.Paging,
	filter *api.DatasetFilter,
) (*[]DatasetListItem, int64, error) {
	log := trace.GetLogger(ctx)
	log.Debugf("listDatasetsInAssetCenter called with filter: %+v", filter)

	// Get organization ID for this project (fake implementation for now)
	orgID := iamclient.GetOrganizationIDForProject(ctx, filter.ProjectID)

	// 基于项目id和组织id，更新filter字段
	assetParams := filter
	assetParams.ScopeType = types.OwnerTypePlatform              // 资产中心，需要展示平台共享+组织共享+项目共享，类似工作台的平台级别的展示，只是项目和组织范围不同
	assetParams.VisibleProjects = []types.UUID{filter.ProjectID} // Only this project
	if !orgID.IsEmpty() {
		filter.VisibleOrgs = []types.UUID{orgID}
	}

	// Check which tab is selected
	switch filter.TabTypeFilter {
	case api.TabTypeFilterShare: // SHARE = 1
		// Asset Center mode with Shared tab - list all shared datasets
		// This includes platform shared, organization shared, and project shared datasets
		datasets, total, err := dm.datasetRepo.ListSharedByScopeWithParams(ctx, dm.db, paging, assetParams)
		if err != nil {
			return nil, 0, NewErrInternal(fmt.Errorf("failed to list shared datasets for asset center: %w", err))
		}

		// Convert datasets to DatasetListItem
		items := make([]DatasetListItem, len(datasets))
		for i, dataset := range datasets {
			items[i] = convertDatasetToDatasetListItem(dataset)
		}

		return &items, int64(total), nil
	case api.TabTypeFilterPersonal: // PERSONAL = 2
		// Asset Center mode with Personal tab - list personal datasets for this project only
		datasets, total, err := dm.datasetRepo.ListPersonalByScopeWithParams(ctx, dm.db, paging, assetParams)
		if err != nil {
			return nil, 0, NewErrInternal(fmt.Errorf("failed to list personal datasets for asset center: %w", err))
		}

		// Convert datasets to DatasetListItem
		items := make([]DatasetListItem, len(datasets))
		for i, dataset := range datasets {
			items[i] = convertDatasetToDatasetListItem(dataset)
		}

		return &items, int64(total), nil
	default:
		return nil, 0, NewErrValidation("tab_type_filter", "unsupported tab type filter")
	}
}

// listDatasetsInManagementMode lists datasets in management mode
func (dm *datasetManager) listDatasetsInManagementMode(
	ctx context.Context,
	paging types.Paging,
	filter *api.DatasetFilter,
) (*[]DatasetListItem, int64, error) {
	log := trace.GetLogger(ctx)
	log.Debugf("listDatasetsInManagementMode called with filter: %+v", filter)

	// Create filter for management mode
	mgmtFilter := &api.DatasetFilter{
		OwnerID:         filter.OwnerID,
		ScopeType:       filter.ScopeType,
		OrganizationID:  filter.OrganizationID,
		ProjectID:       filter.ProjectID,
		VisibleOrgs:     filter.VisibleOrgs,
		VisibleProjects: filter.VisibleProjects,
	}

	// Management mode filtering based on scope type
	switch filter.ScopeType {
	case types.OwnerTypePlatform:
		// Platform level - only list platform shared datasets (owner_type = 4)
		mgmtFilter.Ownerships = []string{"PLATFORM"}
	case types.OwnerTypeOrganization:
		// Organization level - only list project datasets for the passed organization
		// Filter by the organization and project ID passed in
		mgmtFilter.Ownerships = []string{"ORGANIZATION"}
		mgmtFilter.OrganizationID = filter.OrganizationID
	case types.OwnerTypeProject:
		// Project level - differentiate between shared and personal
		mgmtFilter.ProjectID = filter.ProjectID
		switch filter.TabTypeFilter {
		case api.TabTypeFilterShare: // SHARE = 1
			// Show shared datasets for this project
			mgmtFilter.Ownerships = []string{"PROJECT"}
		case api.TabTypeFilterPersonal: // PERSONAL = 2
			// Show personal datasets for this project
			mgmtFilter.Ownerships = []string{"PERSONAL"}
		default:
			return nil, 0, NewErrValidation("tab_type_filter", "unsupported tab type filter")
		}
	default:
		return nil, 0, NewErrValidation("scope_type", "unsupported scope type")
	}

	// Use the general List method with our management filter
	datasets, total, err := dm.datasetRepo.List(ctx, dm.db, paging, mgmtFilter)
	if err != nil {
		return nil, 0, NewErrInternal(fmt.Errorf("failed to list datasets in management mode: %w", err))
	}

	// Convert datasets to DatasetListItem
	items := make([]DatasetListItem, len(datasets))
	for i, dataset := range datasets {
		items[i] = convertDatasetToDatasetListItem(dataset)
	}

	return &items, int64(total), nil
}

// DeleteScopedDataset 删除指定范围内的数据集
// 用于处理三种清理场景：
// 1. 彻底删除用户 - 删除指定用户的所有数据集
// 2. 从组织单元删除用户成员 - 删除用户在指定组织/项目中的数据集
// 3. 彻底删除组织单元 - 删除指定组织/项目中的所有数据集
func (dm *datasetManager) DeleteScopedDataset(
	ctx context.Context,
	scopeType types.OwnerType,
	scopeID types.UUID,
	isRemoveMember bool,
	userID int64,
) error {
	logger := trace.GetLogger(ctx)
	logger.Infof(
		"delete scoped datasets: scopeType=%d, scopeID=%s, isRemoveMember=%v, userID=%d",
		scopeType, scopeID, isRemoveMember, userID,
	)

	// Get all datasets in the scope
	datasets, err := dm.datasetRepo.GetByScope(ctx, dm.db, scopeType, scopeID, isRemoveMember, userID)
	if err != nil {
		logger.Errorf("Failed to get datasets by scope: %v", err)
		return NewErrInternal(fmt.Errorf("failed to get datasets by scope: %w", err))
	}

	logger.Infof("Found %d datasets to process in scope", len(datasets))

	// Define versionIDs outside the loop
	var versionIDs []types.UUID
	var versionsArray []*api.DatasetVersion

	// For each dataset, collect all version IDs and delete them using the version manager
	for _, dataset := range datasets {
		// Get all versions for this dataset
		versions, _, err := dm.versionRepo.GetByDatasetID(ctx, dm.db, dataset.ID, types.Paging{})
		if err != nil {
			logger.Errorf("Failed to get versions for dataset %s: %v", dataset.ID, err)
			continue // Continue with other datasets
		}

		// Collect version IDs
		for _, version := range versions {
			versionIDs = append(versionIDs, version.ID)
			versionsArray = append(versionsArray, version)
		}
	}

	// If there are versions, delete them using the version manager
	if len(versionIDs) > 0 {
		logger.Infof("Deleting %d versions", len(versionIDs))

		// Update all versions to deleting state in a batch
		if err := dm.versionManager.UpdateVersionsToDeletingState(ctx, versionIDs); err != nil {
			return err
		}

		// Categorize versions based on source reference counts
		versionsToDeleteFiles, versionsToDeleteLinks, err := dm.versionManager.CategorizeVersionsByReferenceCount(
			ctx,
			versionsArray,
			versionIDs,
		)
		if err != nil {
			return err
		}

		// Log information about what will be deleted
		logger.Infof("DeleteScopedDataset initiated: %d versions to delete files, %d versions to delete links",
			len(versionsToDeleteFiles), len(versionsToDeleteLinks))

	}

	logger.Infof("Successfully deleted datasets by scope")
	return nil
}

// GetScopedDatasets 获取指定范围内的数据集
// 用于处理三种场景：
// 1. 获取指定用户的所有数据集
// 2. 获取用户在指定组织/项目中的数据集
// 3. 获取指定组织/项目中的所有数据集
func (dm *datasetManager) GetScopedDatasets(
	ctx context.Context,
	scopeType types.OwnerType,
	scopeID types.UUID,
	isRemoveMember bool,
	userID int64,
) ([]*api.Dataset, error) {
	logger := trace.GetLogger(ctx)
	logger.Infof(
		"get scoped datasets: scopeType=%d, scopeID=%s, isRemoveMember=%v, userID=%d",
		scopeType, scopeID, isRemoveMember, userID,
	)

	// Call repository to get datasets by scope
	datasets, err := dm.datasetRepo.GetByScope(ctx, dm.db, scopeType, scopeID, isRemoveMember, userID)
	if err != nil {
		logger.Errorf("Failed to get datasets by scope: %v", err)
		return nil, NewErrInternal(fmt.Errorf("failed to get datasets by scope: %w", err))
	}

	logger.Infof("Found %d datasets in scope", len(datasets))
	return datasets, nil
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

// ListBriefDatasetsWithVersions 列出简化版数据集（带全量版本信息，训练时UI选择数据集用）
func (dm *datasetManager) ListBriefDatasetsWithVersions(
	ctx context.Context,
	header *pbcommon.Header,
	tabType pb.TabTypeFilter,
	category pb.DatasetCategory,
) (*[]BriefDatasetListItem, int64, error) {
	log := trace.GetLogger(ctx)
	log.Debugf("ListBriefDatasetsWithVersions called with tabType: %v, category: %v", tabType, category)

	// Build filter parameters similar to listDatasetsInAssetCenter
	available := true
	filter := &api.DatasetFilter{
		OwnerID:         header.User.Id,
		ProjectID:       types.MustParseUUID(header.Context.ProjectId),
		VisibleProjects: []types.UUID{types.MustParseUUID(header.Context.ProjectId)},
		ScopeType:       types.OwnerTypePlatform, // Asset center mode
		TabTypeFilter:   api.TabTypeFilter(tabType),
		Available:       &available, // 选择数据集使用，只筛选available的数据集
	}

	// Get organization ID for this project
	orgID := iamclient.GetOrganizationIDForProject(ctx, filter.ProjectID)
	if !orgID.IsEmpty() {
		filter.VisibleOrgs = []types.UUID{orgID}
	}

	// Add category filter if specified
	if category != pb.DatasetCategory_DATASET_CATEGORY_UNSPECIFIED {
		categoryStr := category.String()
		filter.Category = []string{categoryStr}
	}

	// Use a default paging to get all datasets (we'll adjust this if needed)
	paging := types.Paging{}

	// Get datasets based on tab type
	var datasets []*api.Dataset
	var total int
	var err error

	switch tabType {
	case pb.TabTypeFilter_SHARE: // Shared tab
		// List all shared datasets (platform, organization, project shared)
		datasets, total, err = dm.datasetRepo.ListSharedByScopeWithParams(ctx, dm.db, paging, filter)
		if err != nil {
			return nil, 0, NewErrInternal(fmt.Errorf("failed to list shared datasets: %w", err))
		}
	case pb.TabTypeFilter_PERSONAL: // Personal tab
		// List personal datasets for this project only
		datasets, total, err = dm.datasetRepo.ListPersonalByScopeWithParams(ctx, dm.db, paging, filter)
		if err != nil {
			return nil, 0, NewErrInternal(fmt.Errorf("failed to list personal datasets: %w", err))
		}
	default:
		return nil, 0, NewErrValidation("tab_type", "unsupported tab type")
	}

	// Convert datasets to brief dataset list items with available versions
	items := make([]BriefDatasetListItem, len(datasets))
	for i, dataset := range datasets {
		// Get all available versions for this dataset
		versions, err := dm.versionRepo.GetAvailableVersionsByDatasetID(ctx, dm.db, dataset.ID)
		if err != nil {
			return nil, 0, NewErrInternal(
				fmt.Errorf("failed to get available versions for dataset %s: %w", dataset.ID.String(), err),
			)
		}

		// Convert versions to brief version items
		versionItems := make([]BriefDatasetVersionListItem, len(versions))
		for j, version := range versions {
			versionItems[j] = BriefDatasetVersionListItem{
				ID:     version.ID.String(),
				Name:   version.Name,
				Status: version.Status,
			}
		}

		items[i] = BriefDatasetListItem{
			ID:             dataset.ID.String(),
			Name:           dataset.Name,
			ProjectID:      dataset.ProjectID.String(),
			OrganizationID: dataset.OrganizationID.String(),
			Category:       string(dataset.Category),
			Format:         string(dataset.Format),
			Purpose:        string(dataset.Purpose),
			ScopeType:      types.OwnerTypeStringMap[dataset.OwnerType],
			VersionItems:   versionItems,
		}
	}

	return &items, int64(total), nil
}
