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

	platformapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/common/util"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/internalapi"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/infra/client/auth"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/infra/client/qmclient"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/infra/client/workerclient"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/repo"
	projectAPI "gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/internalapi"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/datasetmanager"
	qmpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/quotamanager"

	"gorm.io/gorm"
)

// datasetManager 数据集管理业务实现
type datasetManager struct {
	db                *gorm.DB
	datasetRepo       repo.DatasetRepoInterface
	versionRepo       repo.DatasetVersionRepoInterface
	versionSourceRepo repo.DatasetVersionSourceRepoInterface
	versionManager    DatasetVersionManager
	quotaClient       qmpb.QuotaManagerServiceClient
}

// NewDatasetManager 创建数据集管理业务实例
func NewDatasetManager(
	db *gorm.DB,
	versionManager DatasetVersionManager,
	quotaClient qmpb.QuotaManagerServiceClient,
) DatasetManager {
	return &datasetManager{
		db:                db,
		datasetRepo:       repo.NewDatasetRepository(),
		versionRepo:       repo.NewDatasetVersionRepository(),
		versionSourceRepo: repo.NewDatasetVersionSourceRepository(),
		versionManager:    versionManager,
		quotaClient:       quotaClient,
	}
}
func (dm *datasetManager) GetDataset(
	ctx context.Context,
	header *pbcommon.Header,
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

	// Check dataset ownership/permissions
	if err := CheckGetDatasetPermission(ctx, dm.db, header, dataset); err != nil {
		return nil, err
	}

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
	comment string,
) (*DatasetCreationResult, error) {
	log := trace.GetLogger(ctx)
	log.Infof("Starting to create dataset: %s", dataset.Name)

	// 初始化返回结果
	result := &DatasetCreationResult{}

	// Handle different import methods
	// For SAVE_AS and MANUAL_UPLOAD, we need to handle the complex logic while keeping everything in one transaction
	if version.ImportMethod == types.DatasetImportMethodSaveAs ||
		version.ImportMethod == types.DatasetImportMethodManualUpload {

		// Handle the complex import method logic in a single transaction
		versionID, err := dm.handleComplexImportMethod(ctx, header, dataset, version, comment)
		if err != nil {
			log.Errorf("Failed to handle complex import method: %v", err)
			return nil, err
		}

		result.DatasetID = dataset.ID.String()
		result.VersionID = versionID.String()

		log.Infof(
			"Dataset created successfully with complex import method: dataset_id=%s, version_id=%s",
			result.DatasetID,
			result.VersionID,
		)
		return result, nil
	}

	// For UPLOAD and other simple import methods, use the existing simple logic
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

// handleComplexImportMethodInTransactionInternal handles complex import methods
func (dm *datasetManager) handleComplexImportMethod(
	ctx context.Context,
	header *pbcommon.Header,
	dataset *api.Dataset,
	requestVersion *api.DatasetVersion,
	comment string,
) (*types.UUID, error) {
	// TODO: wy 优化回滚逻辑
	switch requestVersion.ImportMethod {
	case types.DatasetImportMethodSaveAs:
		return dm.handleSaveAsImport(ctx, header, dataset, requestVersion)
	case types.DatasetImportMethodManualUpload:
		return dm.handleManualUploadImport(ctx, header, requestVersion, dataset, comment)
	default:
		return nil, NewErrValidation(
			"import_method",
			fmt.Sprintf("unsupported complex import method: %s", requestVersion.ImportMethod),
		)
	}
}

// handleManualCopyImport handles MANUAL_UPLOAD import method workflow
func (dm *datasetManager) handleManualUploadImport(
	ctx context.Context,
	header *pbcommon.Header,
	requestVersion *api.DatasetVersion,
	dataset *api.Dataset,
	comment string,
) (*types.UUID, error) {
	log := trace.GetLogger(ctx)
	log.Infof("Starting MANUAL_UPLOAD import workflow for dataset %s", dataset.ID.String())

	// Create data directories
	sourceID := types.NewUUID()
	createDirResp, err := dm.versionManager.CreateDataDirectories(
		ctx,
		header,
		dataset.ID,
		requestVersion.ID,
		sourceID,
		types.OwnerTypeUser,
	)
	if err != nil {
		return nil, err
	}

	// Create version and version source in database
	version, err := dm.createManualCopyVersion(
		ctx,
		requestVersion,
		createDirResp,
		sourceID,
		dataset,
	)
	if err != nil {
		dm.versionManager.CleanupDirectories(ctx, header, createDirResp.StoragePath, createDirResp.SoftLinkPath)
		return nil, err
	}

	// Handle quota deduction
	if err := dm.versionManager.HandleManualCopyQuota(ctx, header, version); err != nil {
		dm.cleanupDBAndDirectories(
			ctx,
			header,
			version,
			dataset.ID,
			createDirResp.StoragePath,
			createDirResp.SoftLinkPath,
		)
		return nil, err
	}

	// Handle ticket processing
	if err := dm.versionManager.HandleManualCopyTicket(ctx, header, version, comment, createDirResp); err != nil {
		return nil, err
	}

	log.Infof("Version %s MANUAL_UPLOAD workflow completed successfully, status: EMPTY", requestVersion.ID.String())
	return &requestVersion.ID, nil
}

// createManualCopyVersion creates version and version source in database for manual copy
func (dm *datasetManager) createManualCopyVersion(
	ctx context.Context,
	requestVersion *api.DatasetVersion,
	createDirResp *workerclient.CreateDirectoryResult,
	sourceID types.UUID,
	dataset *api.Dataset,
) (version *api.DatasetVersion, err error) {
	log := trace.GetLogger(ctx)
	targetDataPath := createDirResp.StoragePath

	// Create version and versionSource in database first
	err = dm.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := dm.datasetRepo.Create(ctx, tx, dataset); err != nil {
			// 检查是否是唯一约束冲突错误
			if errors.Is(err, gorm.ErrDuplicatedKey) {
				log.Errorf("Unique constraint violation when creating dataset: %v", err)
				return NewErrAlreadyExists("dataset")
			}

			log.Errorf("Failed to create dataset: %v", err)
			return NewErrInternal(fmt.Errorf("failed to create dataset: %w", err))
		}

		// Create a version source record
		versionSource := &api.DatasetVersionSource{
			BaseModel: types.BaseModel{
				ID:        sourceID,
				CreatedAt: time.Now(),
				UpdatedAt: time.Now(),
			},
			FileStoragePath: targetDataPath,
		}
		if err := dm.versionSourceRepo.Create(ctx, tx, versionSource); err != nil {
			log.Errorf("Failed to create version source: %v", err)
			return NewErrInternal(fmt.Errorf("failed to create version source: %w", err))
		}

		requestVersion.DatasetID = dataset.ID
		requestVersion.Status = types.DatasetVersionStateInputQuotaPending
		requestVersion.StoragePath = createDirResp.SoftLinkPath
		requestVersion.SourceID = versionSource.ID

		// Create version record
		if err := dm.versionRepo.Create(ctx, tx, requestVersion); err != nil {
			// Check for unique constraint violation
			if errors.Is(err, gorm.ErrDuplicatedKey) {
				log.Errorf("Unique constraint violation when creating dataset version: %v", err)
				return NewErrAlreadyExists("dataset version")
			}
			log.Errorf("Failed to create version: %v", err)
			return NewErrInternal(fmt.Errorf("failed to create version: %w", err))
		}

		return nil
	})
	if err != nil {
		log.Errorf("Transaction failed: %v", err)
		return nil, err
	}

	log.Infof("Version record created successfully: version_id=%s", requestVersion.ID)
	return requestVersion, nil
}

// handleSaveAsImport handles SAVE_AS import method workflow
func (dm *datasetManager) handleSaveAsImport(
	ctx context.Context,
	header *pbcommon.Header,
	dataset *api.Dataset,
	requestVersion *api.DatasetVersion,
) (*types.UUID, error) {
	log := trace.GetLogger(ctx)
	log.Infof("Starting SAVE_AS import workflow for dataset: %s", dataset.Name)

	// Validate storage path for SAVE_AS
	if requestVersion.SaveasStoragePath == "" {
		return nil, NewErrValidation("saveas_storage_path", "saveas_storage_path is required for SAVE_AS import method")
	}

	// Get directory size
	dirSizeResp, err := dm.getSaveAsDirectorySize(ctx, header, requestVersion)
	if err != nil {
		return nil, err
	}

	// Generate IDs and paths
	sourceID, versionID, datasetID, softLinkRelativePath := dm.generateSaveAsIDsAndPath(header)

	// Create data directories
	createDirResp, err := dm.createSaveAsDataDirectories(ctx, header, sourceID, softLinkRelativePath)
	if err != nil {
		return nil, err
	}

	// Create dataset and version in database
	err = dm.createSaveAsDatasetAndVersion(
		ctx,
		dataset,
		requestVersion,
		datasetID,
		versionID,
		sourceID,
		createDirResp,
		dirSizeResp,
	)
	if err != nil {
		dm.versionManager.CleanupDirectories(ctx, header, createDirResp.StoragePath, createDirResp.SoftLinkPath)
		log.Errorf("Failed to create dataset and version: %v", err)
		return nil, err
	}
	// Print IDs after successful creation
	log.Infof("Created SAVE_AS import with IDs - DatasetID: %s, VersionID: %s, SourceID: %s",
		datasetID.String(),
		versionID.String(),
		sourceID.String())
	// Handle quota deduction
	if err := dm.versionManager.HandleSaveAsQuota(ctx, header, requestVersion, dirSizeResp); err != nil {
		dm.cleanupDBAndDirectories(
			ctx,
			header,
			requestVersion,
			datasetID,
			createDirResp.StoragePath,
			createDirResp.SoftLinkPath,
		)
		return nil, err
	}

	// Complete the save as process
	if err := dm.versionManager.CompleteSaveAsProcess(ctx, requestVersion, requestVersion, createDirResp, dirSizeResp); err != nil {
		return nil, err
	}

	log.Infof("Version record created successfully for SAVE_AS method: version_id=%s", versionID)
	return &versionID, nil
}

// getSaveAsDirectorySize gets the directory size for SAVE_AS import
func (dm *datasetManager) getSaveAsDirectorySize(
	ctx context.Context,
	header *pbcommon.Header,
	requestVersion *api.DatasetVersion,
) (*workerclient.DirectorySizeResult, error) {
	log := trace.GetLogger(ctx)
	dirSizeResp, err := workerclient.GetDirectorySizeWithProvider(
		ctx,
		header,
		&workerclient.GetDirectorySizeRequest{StoragePath: requestVersion.SaveasStoragePath},
	)
	if err != nil {
		log.Errorf("Failed to get directory size: %v", err)
		return nil, NewErrInternal(fmt.Errorf("failed to get directory size: %w", err))
	}
	return dirSizeResp, nil
}

// generateSaveAsIDsAndPath generates IDs and path for SAVE_AS import
func (dm *datasetManager) generateSaveAsIDsAndPath(
	header *pbcommon.Header,
) (sourceID, versionID, datasetID types.UUID, softLinkRelativePath string) {
	sourceID = types.NewUUID()
	versionID = types.NewUUID()
	datasetID = types.NewUUID()
	userID, orgUUID, projectUUID, _ := types.GetHeaderInfo(header)

	// Convert userID to string properly
	userIDStr := strconv.FormatInt(userID, 10)
	softLinkRelativePath = fmt.Sprintf(
		"/%s/%s/%s/%s/%s",
		orgUUID.String(),
		projectUUID.String(),
		userIDStr,
		datasetID.String(),
		versionID.String(),
	)

	return sourceID, versionID, datasetID, softLinkRelativePath
}

// createSaveAsDataDirectories creates data directories for SAVE_AS import
func (dm *datasetManager) createSaveAsDataDirectories(
	ctx context.Context,
	header *pbcommon.Header,
	sourceID types.UUID,
	softLinkRelativePath string,
) (*workerclient.CreateDirectoryResult, error) {
	log := trace.GetLogger(ctx)
	log.Infof("Step 2: Creating data directory and soft link directory")
	createDirResp, err := workerclient.CreateDataDirectoriesWithProvider(ctx, header, sourceID, softLinkRelativePath)
	if err != nil {
		log.Errorf("Failed to create data directories: %v", err)
		return nil, NewErrInternal(fmt.Errorf("failed to create data directories: %w", err))
	}
	return createDirResp, nil
}

// createSaveAsDatasetAndVersion creates dataset and version records in database for SAVE_AS import
func (dm *datasetManager) createSaveAsDatasetAndVersion(
	ctx context.Context,
	dataset *api.Dataset,
	requestVersion *api.DatasetVersion,
	datasetID types.UUID,
	versionID types.UUID,
	sourceID types.UUID,
	createDirResp *workerclient.CreateDirectoryResult,
	dirSizeResp *workerclient.DirectorySizeResult,
) error {
	log := trace.GetLogger(ctx)

	return dm.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// First create the dataset within the transaction
		dataset.BaseModel = types.BaseModel{
			ID:        datasetID,
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
		}
		if err := dm.datasetRepo.Create(ctx, tx, dataset); err != nil {
			// 检查是否是唯一约束冲突错误
			if errors.Is(err, gorm.ErrDuplicatedKey) {
				log.Errorf("Unique constraint violation when creating dataset: %v", err)
				return NewErrAlreadyExists("dataset")
			}

			log.Errorf("Failed to create dataset: %v", err)
			return NewErrInternal(fmt.Errorf("failed to create dataset: %w", err))
		}

		// Create a version source record within the transaction
		versionSource := &api.DatasetVersionSource{
			BaseModel: types.BaseModel{
				ID:        sourceID,
				CreatedAt: time.Now(),
				UpdatedAt: time.Now(),
			},
			FileStoragePath: createDirResp.StoragePath, // Will be updated later by the version manager
		}
		if err := dm.versionSourceRepo.Create(ctx, tx, versionSource); err != nil {
			log.Errorf("Failed to create version source: %v", err)
			return NewErrInternal(fmt.Errorf("failed to create version source: %w", err))
		}

		// update version record
		requestVersion.BaseModel = types.BaseModel{
			ID:        versionID,
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
		}
		requestVersion.DatasetID = datasetID
		requestVersion.SourceID = sourceID
		requestVersion.TotalSizeBytes = &dirSizeResp.TotalSize
		requestVersion.StoragePath = createDirResp.SoftLinkPath
		requestVersion.Status = types.DatasetVersionStateQuotaPending

		// Create version record within the transaction
		if err := dm.versionRepo.Create(ctx, tx, requestVersion); err != nil {
			// Check for unique constraint violation
			if errors.Is(err, gorm.ErrDuplicatedKey) {
				log.Errorf("Unique constraint violation when creating dataset version: %v", err)
				return NewErrAlreadyExists("dataset version")
			}
			log.Errorf("Failed to create version: %v", err)
			return NewErrInternal(fmt.Errorf("failed to create version: %w", err))
		}

		return nil
	})
}

// 	if err != nil {
// 		dm.versionManager.CleanupDirectories(ctx, header, createDirResp.StoragePath, createDirResp.SoftLinkPath)
// 		log.Errorf("Transaction failed: %v", err)
// 		return nil, err
// 	}

// 	// Handle quota deduction
// 	if err := dm.versionManager.HandleSaveAsQuota(ctx, header, requestVersion, dirSizeResp); err != nil {
// 		dm.cleanupDBAndDirectories(ctx, header, requestVersion, datasetID, createDirResp.StoragePath, createDirResp.SoftLinkPath)
// 		return nil, err
// 	}

// 	// Complete the save as process
// 	if err := dm.versionManager.CompleteSaveAsProcess(ctx, requestVersion, requestVersion, createDirResp, dirSizeResp); err != nil {
// 		return nil, err
// 	}

// 	log.Infof("Version record created successfully for SAVE_AS method: version_id=%s", versionID)
// 	return &versionID, nil
// }

// cleanupVersionAndDirectories cleans up version record and directories when quota deduction fails
func (dm *datasetManager) cleanupDBAndDirectories(
	ctx context.Context,
	header *pbcommon.Header,
	version *api.DatasetVersion,
	datasetID types.UUID,
	dataPath string,
	softLinkPath string,
) {
	log := trace.GetLogger(ctx)

	// Execute database deletions within a single transaction to ensure atomicity
	err := dm.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Delete dataset from database
		if deleteErr := dm.datasetRepo.Delete(ctx, tx, datasetID); deleteErr != nil {
			log.Errorf("Failed to delete dataset after quota deduction failure: %v", deleteErr)
			return deleteErr
		}

		// Delete version from database
		if deleteErr := dm.versionRepo.Delete(ctx, tx, version.ID); deleteErr != nil {
			log.Errorf("Failed to delete version after quota deduction failure: %v", deleteErr)
			return deleteErr
		}

		if deleteErr := dm.versionSourceRepo.Delete(ctx, tx, version.SourceID); deleteErr != nil {
			log.Errorf("Failed to delete version source after quota deduction failure: %v", deleteErr)
			return deleteErr
		}

		// If we reach here, both deletions succeeded
		return nil
	})
	// If transaction failed, log the error but continue with directory cleanup
	if err != nil {
		log.Errorf("Failed to execute cleanup transaction: %v", err)
	}

	// Clean up directories (this is outside the transaction as it's filesystem operation)
	dm.versionManager.CleanupDirectories(ctx, header, dataPath, softLinkPath)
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
		updatedListParams, err := dm.updateDatasetListParams(ctx, header, filter)
		if err != nil {
			return nil, 0, NewErrInternal(fmt.Errorf("failed to update dataset list params: %w", err))
		}

		// Check which tab is selected
		switch filter.TabTypeFilter {
		case api.TabTypeFilterShare: // SHARE = 1
			// Workbench mode with Shared tab - list shared datasets
			datasets, total, err := dm.datasetRepo.ListSharedByScopeWithParams(ctx, dm.db, paging, updatedListParams)
			if err != nil {
				return nil, 0, NewErrInternal(fmt.Errorf("failed to list shared datasets: %w", err))
			}

			// Convert datasets to DatasetListItem with names
			items, err := dm.getDatasetListItemsWithNames(ctx, datasets)
			if err != nil {
				return nil, 0, NewErrInternal(fmt.Errorf("failed to get dataset list items with names: %w", err))
			}

			return &items, int64(total), nil
		case api.TabTypeFilterPersonal:
			// Workbench mode with Personal tab - list personal datasets
			datasets, total, err := dm.datasetRepo.ListPersonalByScopeWithParams(ctx, dm.db, paging, updatedListParams)
			if err != nil {
				return nil, 0, NewErrInternal(fmt.Errorf("failed to list personal datasets: %w", err))
			}

			// Convert datasets to DatasetListItem with names
			items, err := dm.getDatasetListItemsWithNames(ctx, datasets)
			if err != nil {
				return nil, 0, NewErrInternal(fmt.Errorf("failed to get dataset list items with names: %w", err))
			}

			return &items, int64(total), nil
		default:
			return nil, 0, NewErrValidation("tab_type_filter", "unsupported tab type filter")
		}
	case api.ListTypeFilterAsset: // 资产中心模式
		// Asset Center mode - non-management mode
		return dm.listDatasetsInAssetCenter(ctx, header, paging, filter)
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
		CreatorName:      "", // Will be filled in by caller with batch name lookup
		OrganizationID:   dataset.OrganizationID,
		OrganizationName: "", // Will be filled in by caller with batch name lookup
		ProjectID:        dataset.ProjectID,
		ProjectName:      "", // Will be filled in by caller with batch name lookup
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

// getDatasetListItemsWithNames retrieves names for datasets in batch
func (dm *datasetManager) getDatasetListItemsWithNames(
	ctx context.Context,
	datasets []*api.Dataset,
) ([]DatasetListItem, error) {
	logger := trace.GetLogger(ctx)
	// Collect unique IDs for batch lookups
	creatorIDs, orgIDs, projectIDs := dm.collectUniqueIDs(datasets)

	// Convert maps to slices
	creatorIDList := dm.convertInt64MapToSlice(creatorIDs)
	orgIDList := dm.convertUUIDMapToSlice(orgIDs)
	projectIDList := dm.convertUUIDMapToSlice(projectIDs)

	// Batch get creator names
	creatorNames, err := dm.getCreatorNames(ctx, creatorIDList)
	if err != nil {
		logger.Errorf("Failed to get creator names: %v", err)
		return nil, err
	}

	// Batch get organization and project names
	orgUnitNames, err := dm.getOrgUnitNames(ctx, orgIDList, projectIDList)
	if err != nil {
		logger.Errorf("Failed to get organization and project names: %v", err)
		return nil, err
	}

	// Convert datasets to list items with names
	items := dm.convertDatasetsToItems(ctx, datasets, creatorNames, orgUnitNames)

	return items, nil
}

// collectUniqueIDs collects unique IDs from datasets for batch lookups
func (dm *datasetManager) collectUniqueIDs(datasets []*api.Dataset) (
	map[int64]bool,
	map[types.UUID]bool,
	map[types.UUID]bool,
) {
	creatorIDs := make(map[int64]bool)
	orgIDs := make(map[types.UUID]bool)
	projectIDs := make(map[types.UUID]bool)

	for _, dataset := range datasets {
		creatorIDs[dataset.CreatorID] = true
		orgIDs[dataset.OrganizationID] = true
		projectIDs[dataset.ProjectID] = true
	}

	return creatorIDs, orgIDs, projectIDs
}

// convertInt64MapToSlice converts a map[int64]bool to a slice of its keys
func (dm *datasetManager) convertInt64MapToSlice(m map[int64]bool) []int64 {
	slice := make([]int64, 0, len(m))
	for id := range m {
		slice = append(slice, id)
	}
	return slice
}

// convertUUIDMapToSlice converts a map[types.UUID]bool to a slice of its keys
func (dm *datasetManager) convertUUIDMapToSlice(m map[types.UUID]bool) []types.UUID {
	slice := make([]types.UUID, 0, len(m))
	for id := range m {
		slice = append(slice, id)
	}
	return slice
}

// getCreatorNames retrieves creator names in batch
func (dm *datasetManager) getCreatorNames(ctx context.Context, creatorIDList []int64) (map[int64]string, error) {
	creatorNames := make(map[int64]string)
	if len(creatorIDList) > 0 {
		names, err := auth.GetNamesByUserIDs(ctx, dm.db, creatorIDList)
		if err != nil {
			return creatorNames, err
		}
		return names, nil
	}
	return creatorNames, nil
}

// getOrgUnitNames retrieves organization and project names in batch
func (dm *datasetManager) getOrgUnitNames(
	ctx context.Context,
	orgIDList []types.UUID,
	projectIDList []types.UUID,
) (map[string]*projectAPI.OrgUnitInTree, error) {
	orgUnitNames := make(map[string]*projectAPI.OrgUnitInTree)
	if len(orgIDList) > 0 || len(projectIDList) > 0 {
		orgUnits := make([]*projectAPI.OrgUnit, 0, len(orgIDList)+len(projectIDList))
		for _, id := range orgIDList {
			orgUnits = append(orgUnits, &projectAPI.OrgUnit{Type: "organization", ID: id})
		}
		for _, id := range projectIDList {
			orgUnits = append(orgUnits, &projectAPI.OrgUnit{Type: "project", ID: id})
		}

		names, err := auth.GetNamesByTypeIDs(ctx, dm.db, orgUnits)
		if err != nil {
			return orgUnitNames, err
		}
		return names, nil
	}
	return orgUnitNames, nil
}

// convertDatasetsToItems converts datasets to list items with names filled in
func (dm *datasetManager) convertDatasetsToItems(
	ctx context.Context,
	datasets []*api.Dataset,
	creatorNames map[int64]string,
	orgUnitNames map[string]*projectAPI.OrgUnitInTree,
) []DatasetListItem {
	_ = ctx
	items := make([]DatasetListItem, len(datasets))
	for i, dataset := range datasets {
		item := convertDatasetToDatasetListItem(dataset)

		// Fill in creator name
		if name, exists := creatorNames[dataset.CreatorID]; exists {
			item.CreatorName = name
		}

		// Fill in organization name
		if orgUnit, exists := orgUnitNames[dataset.OrganizationID.String()]; exists {
			item.OrganizationName = orgUnit.Name
		}

		// Fill in project name
		if orgUnit, exists := orgUnitNames[dataset.ProjectID.String()]; exists {
			item.ProjectName = orgUnit.Name
		}

		items[i] = item
	}

	return items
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

	// Check permission based on header information
	userID := header.GetUser().GetId()
	mgmtMode := false
	if header.Context != nil {
		mgmtMode = header.Context.InManagementMode
	}

	// Check if user has permission to update this dataset
	// The user must be the owner of the dataset
	if !mgmtMode && dataset.OwnerID != userID {
		return NewErrPermissionDenied("dataset", strconv.FormatInt(userID, 10))
	}
	// Check if dataset ownership matches header information
	if err := CheckDatasetOwnership(header, dataset); err != nil {
		return err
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
		dataset.Tags = tagsJSON
	}

	// Save updated dataset
	if err := dm.datasetRepo.Update(ctx, dm.db, dataset); err != nil {
		return NewErrInternal(err)
	}

	return nil
}

// DeleteDataset 删除数据集
func (dm *datasetManager) DeleteDataset(
	ctx context.Context,
	header *pbcommon.Header,
	datasetID types.UUID,
	force bool,
) error {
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

	// Check if user has permission to delete this dataset
	if err := dm.checkDeleteDatasetPermission(ctx, header, dataset); err != nil {
		return err
	}

	// TODO: wy force为false，调jm接口检查引用，有引用返回失败
	// TODO: wy 检查不同importmethod的数据集版本状态，预处理任务为终态，saveas为终态，
	// 否则目录下还有文件增加的可能，无法真正实现删除

	// Get all versions for this dataset
	versions, total, err := dm.getDatasetVersions(ctx, datasetID)
	if err != nil {
		return err
	}

	logger.Infof("Found %d versions for dataset %s", total, datasetID.String())

	// Categorize versions by reference count
	versionsToDeleteFiles, versionsToDeleteLinks, err := dm.categorizeVersionsByReferenceCount(ctx, versions)
	if err != nil {
		return err
	}

	// Log information about what will be deleted
	logger.Infof(
		"Dataset deletion initiated for dataset %s: versions to delete files for: %d, versions to delete links for: %d",
		datasetID,
		len(versionsToDeleteFiles),
		len(versionsToDeleteLinks),
	)

	// Call worker to asynchronously delete files for versions
	if len(versionsToDeleteFiles) > 0 || len(versionsToDeleteLinks) > 0 {
		if err := dm.deleteDatasetVersionsAsync(ctx, header, versionsToDeleteFiles, versionsToDeleteLinks); err != nil {
			logger.Errorf("Failed to initiate async deletion for dataset %s: %v", datasetID.String(), err)
			// Note: We don't return the error here as the dataset records have already been marked for deletion
			// The actual file cleanup will happen asynchronously
		}
	}

	logger.Infof("Completed dataset deletion process for dataset %s", datasetID.String())
	return nil
}

// checkDeleteDatasetPermission checks if user has permission to delete the dataset
func (dm *datasetManager) checkDeleteDatasetPermission(
	ctx context.Context,
	header *pbcommon.Header,
	dataset *api.Dataset,
) error {
	logger := trace.GetLogger(ctx)

	// Check permission using the shared utility function
	if err := CheckDeleteDatasetPermission(ctx, dm.db, header, dataset); err != nil {
		return err
	}

	// 检查是否私人数据集
	userID := header.GetUser().GetId()
	mgmtMode := header.GetContext().InManagementMode

	if !mgmtMode && dataset.OwnerType == types.OwnerTypeUser && dataset.OwnerID != userID {
		logger.Errorf(
			"Permission denied for user %d to delete dataset %s owned by %d",
			userID,
			dataset.ID.String(),
			dataset.OwnerID,
		)
		return NewErrPermissionDenied("dataset", strconv.FormatInt(userID, 10))
	}

	return nil
}

// getDatasetVersions retrieves all versions for a dataset
func (dm *datasetManager) getDatasetVersions(
	ctx context.Context,
	datasetID types.UUID,
) ([]*api.DatasetVersion, int, error) {
	logger := trace.GetLogger(ctx)

	// Get all versions for this dataset
	versions, total, err := dm.getDatasetVersions(ctx, datasetID)
	if err != nil {
		logger.Errorf("Failed to get dataset versions for dataset %s: %v", datasetID.String(), err)
		return nil, 0, NewErrInternal(fmt.Errorf("failed to get dataset versions: %w", err))
	}

	return versions, int(total), nil
}

// categorizeVersionsByReferenceCount categorizes versions based on reference count to determine deletion strategy
func (dm *datasetManager) categorizeVersionsByReferenceCount(
	ctx context.Context,
	versions []*api.DatasetVersion,
) ([]*api.DatasetVersion, []*api.DatasetVersion, error) {
	logger := trace.GetLogger(ctx)

	// Categorize versions by reference count
	versionsToDeleteFiles, versionsToDeleteLinks, err := dm.categorizeVersionsByReferenceCount(ctx, versions)
	if err != nil {
		return err
	}

	// Log information about what will be deleted
	logger.Infof(
		"Dataset deletion initiated for dataset %s: versions to delete files for: %d, versions to delete links for: %d",
		datasetID,
		len(versionsToDeleteFiles),
		len(versionsToDeleteLinks),
	)

	// Call worker to asynchronously delete files for versions
	if len(versionsToDeleteFiles) > 0 || len(versionsToDeleteLinks) > 0 {
		if err := dm.deleteDatasetVersionsAsync(ctx, header, versionsToDeleteFiles, versionsToDeleteLinks); err != nil {
			logger.Errorf("Failed to initiate async deletion for dataset %s: %v", datasetID.String(), err)
			// Note: We don't return the error here as the dataset records have already been marked for deletion
			// The actual file cleanup will happen asynchronously
		}
	}

	logger.Infof("Completed dataset deletion process for dataset %s", datasetID.String())
	return nil
}

// checkDeleteDatasetPermission checks if user has permission to delete the dataset
func (dm *datasetManager) checkDeleteDatasetPermission(
	ctx context.Context,
	header *pbcommon.Header,
	dataset *api.Dataset,
) error {
	logger := trace.GetLogger(ctx)

	// Check permission using the shared utility function
	if err := CheckDeleteDatasetPermission(ctx, dm.db, header, dataset); err != nil {
		return err
	}

	// 检查是否私人数据集
	userID := header.GetUser().GetId()
	mgmtMode := header.GetContext().InManagementMode

	if !mgmtMode && dataset.OwnerType == types.OwnerTypeUser && dataset.OwnerID != userID {
		logger.Errorf(
			"Permission denied for user %d to delete dataset %s owned by %d",
			userID,
			dataset.ID.String(),
			dataset.OwnerID,
		)
		return NewErrPermissionDenied("dataset", strconv.FormatInt(userID, 10))
	}

	return nil
}

// getDatasetVersions retrieves all versions for a dataset
func (dm *datasetManager) getDatasetVersions(
	ctx context.Context,
	datasetID types.UUID,
) ([]*api.DatasetVersion, int, error) {
	logger := trace.GetLogger(ctx)

	// Get all versions for this dataset
	versions, total, err := dm.versionRepo.GetByDatasetID(ctx, dm.db, datasetID, types.Paging{})
	if err != nil {
		logger.Errorf("Failed to get dataset versions for dataset %s: %v", datasetID.String(), err)
		return nil, 0, NewErrInternal(fmt.Errorf("failed to get dataset versions: %w", err))
	}

	return versions, int(total), nil
}

// categorizeVersionsByReferenceCount categorizes versions based on reference count to determine deletion strategy
func (dm *datasetManager) categorizeVersionsByReferenceCount(
	ctx context.Context,
	versions []*api.DatasetVersion,
) ([]*api.DatasetVersion, []*api.DatasetVersion, error) {
	logger := trace.GetLogger(ctx)

	// Lists to track which versions need file deletion
	versionsToDeleteFiles := make([]*api.DatasetVersion, 0)
	versionsToDeleteLinks := make([]*api.DatasetVersion, 0)

	// Use transaction to update dataset and all its versions to deleting state
	logger.Debugf("Starting transaction to update versions to deleting state for dataset")
	err := dm.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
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
		logger.Errorf("Transaction failed: %v", err)
		return nil, nil, err
	}

	return versionsToDeleteFiles, versionsToDeleteLinks, nil
}

// deleteDatasetVersionsAsync asynchronously deletes dataset versions
func (dm *datasetManager) deleteDatasetVersionsAsync(
	ctx context.Context,
	header *pbcommon.Header,
	versionsToDeleteFiles []*api.DatasetVersion,
	versionsToDeleteLinks []*api.DatasetVersion,
) error {
	logger := trace.GetLogger(ctx)

	// Prepare async delete request
	asyncDeleteParams := make(
		[]workerclient.AsyncDeleteParam,
		0,
		len(versionsToDeleteFiles)+len(versionsToDeleteLinks),
	)

	// Add versions that need file deletion
	for _, version := range versionsToDeleteFiles {
		// Get the version source to access the file storage path
		versionSource, err := dm.versionSourceRepo.GetByID(ctx, dm.db, version.SourceID)
		if err != nil {
			logger.Errorf(
				"Failed to get version source %s for version %s: %v",
				version.SourceID.String(),
				version.ID.String(),
				err,
			)
			continue // Skip this version if we can't get its source
		}

		param := workerclient.AsyncDeleteParam{
			DatasetID: version.DatasetID.String(),
			VersionID: version.ID.String(),
			FilesDir:  versionSource.FileStoragePath, // Use the file storage path from version source
		}
		// Also delete soft link if it exists
		if version.StoragePath != "" {
			param.SoftLink = version.StoragePath
		}
		asyncDeleteParams = append(asyncDeleteParams, param)
	}

	// Add versions that need link-only deletion
	for _, version := range versionsToDeleteLinks {
		if version.StoragePath != "" {
			param := workerclient.AsyncDeleteParam{
				DatasetID: version.DatasetID.String(),
				VersionID: version.ID.String(),
				SoftLink:  version.StoragePath, // Indicates we want to delete only the soft link
			}
			asyncDeleteParams = append(asyncDeleteParams, param)
		}
	}

	// Create the async delete request
	// TODO: wy 修改成worker的grpc调用
	asyncDeleteRequest := &workerclient.AsyncDeleteRequest{
		DeleteParams: asyncDeleteParams,
		CallbackPath: "/api/v2/dataset/delete/callback", // Standard callback path
	}

	// Call the worker to asynchronously delete the dataset versions
	return workerclient.DeleteDatasetAsyncWithProvider(ctx, header, asyncDeleteRequest)
}

// CountDatasets 统计数据集
func (dm *datasetManager) CountDatasets(
	ctx context.Context,
	header *pbcommon.Header,
	params *api.DatasetCountParams,
) (*api.DatasetCountResult, error) {
	// Update params with visible organizations and projects based on scope type
	updatedParams, err := dm.updateDatasetCountParams(ctx, header, params)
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

// updateDatasetCountParams updates the params with visible organizations and projects based on scope type
func (dm *datasetManager) updateDatasetCountParams(
	ctx context.Context,
	header *pbcommon.Header,
	params *api.DatasetCountParams,
) (*api.DatasetCountParams, error) {
	updatedVisibleOrgs, updatedVisibleProjects, err := dm.updateDatasetParamsWithHeader(
		ctx,
		header,
		params.ScopeType,
		params.OwnerID,
		params.VisibleOrgs,
		params.VisibleProjects,
		params.ProjectID,
		params.OrganizationID,
	)
	if err != nil {
		return nil, err
	}

	// Update the params with the new visible organizations and projects
	params.VisibleOrgs = updatedVisibleOrgs
	params.VisibleProjects = updatedVisibleProjects

	return params, nil
}

// updateDatasetListParams updates the params with visible organizations and projects based on scope type
func (dm *datasetManager) updateDatasetListParams(
	ctx context.Context,
	header *pbcommon.Header,
	params *api.DatasetFilter,
) (*api.DatasetFilter, error) {
	updatedVisibleOrgs, updatedVisibleProjects, err := dm.updateDatasetParamsWithHeader(
		ctx,
		header,
		params.ScopeType,
		params.OwnerID,
		params.VisibleOrgs,
		params.VisibleProjects,
		params.ProjectID,
		params.OrganizationID,
	)
	if err != nil {
		return nil, err
	}

	params.VisibleOrgs = updatedVisibleOrgs
	params.VisibleProjects = updatedVisibleProjects

	return params, nil
}

// updateDatasetParamsWithHeader updates the params with visible organizations and projects based on scope type
func (dm *datasetManager) updateDatasetParamsWithHeader(
	ctx context.Context,
	header *pbcommon.Header,
	scopeType types.OwnerType,
	userID int64,
	visibleOrgs []types.UUID,
	visibleProjects []types.UUID,
	projectID types.UUID,
	organizationID types.UUID,
) (updatedVisibleOrgs []types.UUID, updatedVisibleProjects []types.UUID, err error) {
	updatedVisibleOrgs = make([]types.UUID, 0)
	updatedVisibleProjects = make([]types.UUID, 0)

	// Get management mode from header
	mgmtMode := header.GetContext().GetInManagementMode()

	// Log function entry and parameters
	logger := trace.GetLogger(ctx)
	logger.Debugf(
		"updateDatasetParamsWithHeader called with: scopeType=%v, userID=%d, mgmtMode=%t, projectID=%s, organizationID=%s, visibleOrgsCount=%d, visibleProjectsCount=%d",
		scopeType,
		userID,
		mgmtMode,
		projectID.String(),
		organizationID.String(),
		len(visibleOrgs),
		len(visibleProjects),
	)

	switch scopeType {
	case types.OwnerTypePlatform:
		return dm.handlePlatformScope(ctx, userID, mgmtMode)
	case types.OwnerTypeOrganization:
		return dm.handleOrganizationScope(ctx, userID, mgmtMode, organizationID, visibleOrgs)
	case types.OwnerTypeProject:
		return dm.handleProjectScope(ctx, userID, projectID, visibleProjects)
	default:
		// For unsupported scope types, return empty params
		logger.Debugf("Unsupported scope type: %v, returning empty params", scopeType)
		return updatedVisibleOrgs, updatedVisibleProjects, nil
	}
}

// handlePlatformScope handles the platform scope type
func (dm *datasetManager) handlePlatformScope(
	ctx context.Context,
	userID int64,
	mgmtMode bool,
) (updatedVisibleOrgs []types.UUID, updatedVisibleProjects []types.UUID, err error) {
	logger := trace.GetLogger(ctx)
	logger.Debugf("Processing platform scope type")

	// For platform scope, get all accessible organizations and projects for the user
	visibleOrgs, err := auth.GetUserVisibleOrganizations(ctx, dm.db, userID, mgmtMode)
	if err != nil {
		logger.Errorf("Failed to get visible organizations for user %d: %v", userID, err)
		return nil, nil, fmt.Errorf("failed to get visible organizations: %w", err)
	}

	updatedVisibleOrgs = append(updatedVisibleOrgs, visibleOrgs...)
	logger.Debugf("Found %d visible organizations for user %d", len(visibleOrgs), userID)

	visibleProjects, err := auth.GetUserVisibleProjects(
		ctx,
		dm.db,
		userID,
		platformapi.PermissionViewProjectMeta,
		mgmtMode,
	)
	if err != nil {
		logger.Errorf("Failed to get visible projects for user %d: %v", userID, err)
		return nil, nil, fmt.Errorf("failed to get visible projects: %w", err)
	}

	updatedVisibleProjects = append(updatedVisibleProjects, visibleProjects...)
	logger.Debugf("Found %d visible projects for user %d", len(visibleProjects), userID)

	return updatedVisibleOrgs, updatedVisibleProjects, nil
}

// handleOrganizationScope handles the organization scope type
func (dm *datasetManager) handleOrganizationScope(
	ctx context.Context,
	userID int64,
	mgmtMode bool,
	organizationID types.UUID,
	visibleOrgs []types.UUID,
) (updatedVisibleOrgs []types.UUID, updatedVisibleProjects []types.UUID, err error) {
	logger := trace.GetLogger(ctx)
	logger.Debugf("Processing organization scope type with organizationID=%s", organizationID.String())

	// For organization scope, use the provided visible orgs and get all accessible projects within those orgs
	if organizationID.IsEmpty() {
		updatedVisibleOrgs = append(updatedVisibleOrgs, visibleOrgs...)
		logger.Debugf("Using provided visibleOrgs, count=%d", len(visibleOrgs))
	} else {
		updatedVisibleOrgs = []types.UUID{organizationID}
		// Check if filter.OrganizationID is contained in visibleOrgs
		if !isIDInVisibleList(organizationID, visibleOrgs) {
			logger.Warnf("User %d does not have access to organization %s", userID, organizationID.String())
			return nil, nil, platformapi.ErrPermissionDenied
		}
		logger.Debugf("User has access to organization %s", organizationID.String())
	}

	// Get visible projects for the user in the specified organizations
	visibleProjects, err := auth.GetUserVisibleProjects(
		ctx,
		dm.db,
		userID,
		platformapi.PermissionViewProjectMeta,
		mgmtMode,
	)
	if err != nil {
		logger.Errorf("Failed to get visible projects for user %d: %v", userID, err)
		return nil, nil, fmt.Errorf("failed to get visible projects: %w", err)
	}
	logger.Debugf("Found %d visible projects for user %d", len(visibleProjects), userID)

	// Filter projects to only include those in the specified organizations
	filteredProjects := make([]types.UUID, 0)
	for _, project := range visibleProjects {
		filteredProjects = append(filteredProjects, project)
	}
	updatedVisibleProjects = append(updatedVisibleProjects, filteredProjects...)
	logger.Debugf("Added %d filtered projects to visible projects", len(filteredProjects))

	return updatedVisibleOrgs, updatedVisibleProjects, nil
}

// handleProjectScope handles the project scope type
func (dm *datasetManager) handleProjectScope(
	ctx context.Context,
	userID int64,
	projectID types.UUID,
	visibleProjects []types.UUID,
) (updatedVisibleOrgs []types.UUID, updatedVisibleProjects []types.UUID, err error) {
	logger := trace.GetLogger(ctx)
	logger.Debugf("Processing project scope type with projectID=%s", projectID.String())

	// For project scope, use the provided visible projects
	if projectID.IsEmpty() {
		updatedVisibleProjects = append(updatedVisibleProjects, visibleProjects...)
		logger.Debugf("Using provided visibleProjects, count=%d", len(visibleProjects))
	} else {
		updatedVisibleProjects = []types.UUID{projectID}
		// Check if filter.ProjectID is contained in visibleProjects
		if !isIDInVisibleList(projectID, visibleProjects) {
			logger.Warnf("User %d does not have access to project %s", userID, projectID.String())
			return nil, nil, platformapi.ErrPermissionDenied
		}
		logger.Debugf("User has access to project %s", projectID.String())
	}

	return updatedVisibleOrgs, updatedVisibleProjects, nil
}

// listDatasetsInAssetCenter lists datasets in asset center mode
func (dm *datasetManager) listDatasetsInAssetCenter(
	ctx context.Context,
	header *pbcommon.Header,
	paging types.Paging,
	filter *api.DatasetFilter,
) (*[]DatasetListItem, int64, error) {
	log := trace.GetLogger(ctx)
	log.Debugf("listDatasetsInAssetCenter called with filter: %+v", filter)

	// 基于项目id和组织id，更新filter字段
	assetParams := filter
	assetParams.ScopeType = types.OwnerTypePlatform              // 资产中心，需要展示平台共享+组织共享+项目共享，类似工作台的平台级别的展示，只是项目和组织范围不同
	assetParams.VisibleProjects = []types.UUID{filter.ProjectID} // Only this project
	if filter.ProjectID.IsEmpty() {
		return nil, 0, NewErrValidation("project_id", "project_id is required")
	}
	// Check project view permission
	err := auth.CheckProjectViewPermission(
		ctx,
		dm.db,
		header.GetUser().GetId(),
		filter.ProjectID,
		header.GetContext().GetInManagementMode(),
		false,
	)
	if err != nil {
		return nil, 0, NewErrInternal(fmt.Errorf("failed to check project view permission: %w", err))
	}
	// Get organization ID for this project
	orgUnits := []*projectAPI.OrgUnit{
		{Type: "project", ID: filter.ProjectID},
	}
	orgUnitMap, err := auth.GetParentInfoByIDs(ctx, dm.db, orgUnits)
	if err != nil {
		return nil, 0, NewErrInternal(fmt.Errorf("failed to get organization ID for project: %w", err))
	}

	// Extract the organization ID from the returned map
	var orgID types.UUID
	if len(orgUnitMap) > 0 {
		// Get the first (and should be only) entry from the map
		for _, orgUnit := range orgUnitMap {
			if orgUnit != nil && orgUnit.Parent != nil {
				orgID = orgUnit.Parent.ID
				break
			}
		}
	}

	if !orgID.IsEmpty() {
		filter.VisibleOrgs = []types.UUID{orgID}
		filter.VisibleOrgs = []types.UUID{orgID}
	}
	filter.ScopeType = types.OwnerTypePlatform // 资产中心，需要展示平台共享+组织共享+项目共享，类似工作台的平台级别的展示，只是项目和组织范围不同

	// Check which tab is selected
	switch filter.TabTypeFilter {
	case api.TabTypeFilterShare: // SHARE = 1
		// Asset Center mode with Shared tab - list all shared datasets
		// This includes platform shared, organization shared, and project shared datasets
		datasets, total, err := dm.datasetRepo.ListSharedByScopeWithParams(ctx, dm.db, paging, filter)
		if err != nil {
			return nil, 0, NewErrInternal(fmt.Errorf("failed to list shared datasets for asset center: %w", err))
		}

		// Convert datasets to DatasetListItem with names
		items, err := dm.getDatasetListItemsWithNames(ctx, datasets)
		if err != nil {
			return nil, 0, NewErrInternal(fmt.Errorf("failed to get dataset list items with names: %w", err))
		}

		return &items, int64(total), nil
	case api.TabTypeFilterPersonal: // PERSONAL = 2
		// Asset Center mode with Personal tab - list personal datasets for this project only
		datasets, total, err := dm.datasetRepo.ListPersonalByScopeWithParams(ctx, dm.db, paging, filter)
		if err != nil {
			return nil, 0, NewErrInternal(fmt.Errorf("failed to list personal datasets for asset center: %w", err))
		}

		// Convert datasets to DatasetListItem with names
		items, err := dm.getDatasetListItemsWithNames(ctx, datasets)
		if err != nil {
			return nil, 0, NewErrInternal(fmt.Errorf("failed to get dataset list items with names: %w", err))
		}

		return &items, int64(total), nil
	default:
		return nil, 0, NewErrValidation("tab_type_filter", "unsupported tab type filter")
	}
}

// isIDInVisibleList checks if a specific ID is contained in the list of visible IDs
func isIDInVisibleList(targetID types.UUID, visibleIDs []types.UUID) bool {
	for _, id := range visibleIDs {
		if id == targetID {
			return true
		}
	}
	return false
}

// listDatasetsInManagementMode lists datasets in management mode
func (dm *datasetManager) listDatasetsInManagementMode(
	ctx context.Context,
	paging types.Paging,
	filter *api.DatasetFilter,
) (*[]DatasetListItem, int64, error) {
	log := trace.GetLogger(ctx)
	log.Debugf("listDatasetsInManagementMode called with filter: %+v", filter)

	// 根据项目还是组织管理员，获取用户有权限访问的相关组织/项目
	if err := dm.handleProjectScopeFilter(ctx, filter); err != nil {
		return nil, 0, err
	}

	if err := dm.handleOrganizationScopeFilter(ctx, filter); err != nil {
		return nil, 0, err
	}

	// Management mode filtering based on scope type
	if err := dm.applyManagementModeFiltering(filter); err != nil {
		return nil, 0, err
	}

	// Use the general List method with our management filter
	datasets, total, err := dm.datasetRepo.List(ctx, dm.db, paging, filter)
	if err != nil {
		return nil, 0, NewErrInternal(fmt.Errorf("failed to list datasets in management mode: %w", err))
	}

	// Convert datasets to DatasetListItem with names
	items, err := dm.getDatasetListItemsWithNames(ctx, datasets)
	if err != nil {
		return nil, 0, NewErrInternal(fmt.Errorf("failed to get dataset list items with names: %w", err))
	}

	return &items, int64(total), nil
}

// handleProjectScopeFilter handles filtering for project scope in management mode
func (dm *datasetManager) handleProjectScopeFilter(ctx context.Context, filter *api.DatasetFilter) error {
	if filter.ScopeType != types.OwnerTypeProject {
		return nil
	}

	// 获取用户有权限访问的相关组织/项目
	visibleProjects, err := auth.GetUserVisibleProjects(
		ctx,
		dm.db,
		filter.OwnerID,
		platformapi.PermissionViewProjectMeta,
		true,
	)
	if err != nil {
		return NewErrInternal(fmt.Errorf("failed to get visible orgs and projects for user: %w", err))
	}

	if filter.ProjectID.IsEmpty() {
		filter.VisibleProjects = visibleProjects
		return nil
	}

	filter.VisibleProjects = []types.UUID{filter.ProjectID}
	// Check if filter.ProjectID is contained in visibleProjects
	if !isIDInVisibleList(filter.ProjectID, visibleProjects) {
		return platformapi.ErrPermissionDenied
	}

	return nil
}

// handleOrganizationScopeFilter handles filtering for organization scope in management mode
func (dm *datasetManager) handleOrganizationScopeFilter(ctx context.Context, filter *api.DatasetFilter) error {
	if filter.ScopeType != types.OwnerTypeOrganization {
		return nil
	}

	// 获取用户有权限访问的相关组织/项目
	visibleOrgs, err := auth.GetUserVisibleOrganizations(ctx, dm.db, filter.OwnerID, true)
	if err != nil {
		return NewErrInternal(fmt.Errorf("failed to get visible orgs and projects for user: %w", err))
	}

	if filter.OrganizationID.IsEmpty() {
		filter.VisibleOrgs = visibleOrgs
		return nil
	}

	filter.VisibleOrgs = []types.UUID{filter.OrganizationID}
	// Check if filter.OrganizationID is contained in visibleOrgs
	if !isIDInVisibleList(filter.OrganizationID, visibleOrgs) {
		return platformapi.ErrPermissionDenied
	}

	return nil
}

// applyManagementModeFiltering applies the appropriate filtering based on scope type in management mode
func (dm *datasetManager) applyManagementModeFiltering(filter *api.DatasetFilter) error {
	switch filter.ScopeType {
	case types.OwnerTypePlatform:
		// Platform level - only list platform shared datasets (owner_type = 4)
		filter.Ownerships = []string{"PLATFORM"}
	case types.OwnerTypeOrganization:
		// Organization level - only list project datasets for the passed organization
		// Filter by the organization and project ID passed in
		filter.Ownerships = []string{"ORGANIZATION"}
	case types.OwnerTypeProject:
		// Project level
		filter.Ownerships = []string{"PROJECT", "PERSONAL"}
	default:
		return NewErrValidation("scope_type", "unsupported scope type")
	}
	return nil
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

	// Get the dataset to determine ownership type
	dataset, err := dm.datasetRepo.GetByID(ctx, dm.db, version.DatasetID)
	if err != nil {
		return fmt.Errorf("failed to get dataset: %w", err)
	}
	// TODO: wy 调用qm释放存储quota，失败重试，直到成功
	if err := qmclient.DeductStorageQuota(ctx, dataset, version, 0, dm.quotaClient); err != nil {
		logger.Errorf("Failed to release storage quota for version %s: %v", versionID, err)
		return NewErrInternal(fmt.Errorf("failed to release storage quota: %w", err))
	}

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

	_, orgID, projectID, _ := types.GetHeaderInfo(header)
	// Build filter parameters similar to listDatasetsInAssetCenter
	available := true
	filter := &api.DatasetFilter{
		OwnerID:         header.User.Id,
		ProjectID:       projectID,
		VisibleProjects: []types.UUID{types.MustParseUUID(header.Context.ProjectId)},
		ScopeType:       types.OwnerTypePlatform, // Asset center mode
		TabTypeFilter:   api.TabTypeFilter(tabType),
		Available:       &available, // 选择数据集使用，只筛选available的数据集
		OrganizationID:  orgID,
	}

	if !projectID.IsEmpty() {

		// Check project view permission
		err := auth.CheckProjectViewPermission(
			ctx,
			dm.db,
			header.GetUser().GetId(),
			filter.ProjectID,
			header.GetContext().GetInManagementMode(),
			false,
		)
		if err != nil {
			return nil, 0, NewErrInternal(fmt.Errorf("failed to check project view permission: %w", err))
		}
	}

	// Get organization ID for this project
	if !projectID.IsEmpty() {
		filter.VisibleProjects = []types.UUID{projectID}
	}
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

// BatchCheckDatasetPermissions checks permissions for multiple dataset versions in batch
// It extracts dataset IDs from version IDs, retrieves the datasets, and checks permissions based on ownership type

func (dm *datasetManager) BatchCheckDatasetPermissions(
	ctx context.Context,
	header *pbcommon.Header,
	versionIDs []types.UUID,
) error {
	if len(versionIDs) == 0 {
		return nil
	}

	// Get user ID from context
	traceInfo, ok := trace.GetTraceInfo(ctx)
	if !ok {
		return NewErrInternal(fmt.Errorf("failed to get trace info from context"))
	}
	userID := traceInfo.User

	// Batch get versions to extract dataset IDs
	versions, err := dm.versionRepo.BatchGet(ctx, dm.db, versionIDs)
	if err != nil {
		return NewErrInternal(fmt.Errorf("failed to batch get versions: %w", err))
	}

	// Extract unique dataset IDs
	datasetIDs, err := dm.extractDatasetIDs(versions)
	if err != nil {
		return err
	}

	// Get datasets
	datasets, err := dm.getDatasets(ctx, datasetIDs)
	if err != nil {
		return err
	}

	// Group datasets by ownership type for batch permission checking
	orgPermissions, projectPermissions, personalDatasets := dm.groupDatasetsByOwnership(datasets)

	inManagementMode := header.GetContext().GetInManagementMode()

	// Check organization permissions in batch
	if err := dm.checkOrganizationPermissions(ctx, userID, orgPermissions, inManagementMode); err != nil {
		return err
	}

	// Check project permissions in batch
	if err := dm.checkProjectPermissions(ctx, userID, projectPermissions, inManagementMode); err != nil {
		return err
	}

	// Check personal dataset permissions individually
	return dm.checkPersonalDatasetPermissions(ctx, userID, personalDatasets, inManagementMode)
}

// extractDatasetIDs extracts unique dataset IDs from versions
func (dm *datasetManager) extractDatasetIDs(versions []*api.DatasetVersionBasic) ([]types.UUID, error) {
	datasetIDMap := make(map[types.UUID]bool)
	for _, version := range versions {
		// Convert string DatasetID to types.UUID
		datasetID, err := types.ParseUUID(version.DatasetID)
		if err != nil {
			return nil, NewErrInternal(fmt.Errorf("failed to parse dataset ID %s: %w", version.DatasetID, err))
		}
		datasetIDMap[datasetID] = true
	}

	// Convert map to slice
	datasetIDs := make([]types.UUID, 0, len(datasetIDMap))
	for id := range datasetIDMap {
		datasetIDs = append(datasetIDs, id)
	}

	return datasetIDs, nil
}

// getDatasets retrieves datasets by their IDs
func (dm *datasetManager) getDatasets(ctx context.Context, datasetIDs []types.UUID) ([]*api.Dataset, error) {
	// Get datasets individually since there's no batch get method in the repo
	datasets := make([]*api.Dataset, 0, len(datasetIDs))
	for _, datasetID := range datasetIDs {
		dataset, err := dm.datasetRepo.GetByID(ctx, dm.db, datasetID)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, NewErrNotFound("dataset", datasetID.String())
			}
			return nil, NewErrInternal(fmt.Errorf("failed to get dataset %s: %w", datasetID.String(), err))
		}
		datasets = append(datasets, dataset)
	}
	return datasets, nil
}

// groupDatasetsByOwnership groups datasets by their ownership type
func (dm *datasetManager) groupDatasetsByOwnership(datasets []*api.Dataset) (
	[]internalapi.VerifyPermissionItem,
	[]internalapi.VerifyPermissionItem,
	[]*api.Dataset,
) {
	orgPermissions := make([]internalapi.VerifyPermissionItem, 0)
	projectPermissions := make([]internalapi.VerifyPermissionItem, 0)
	personalDatasets := make([]*api.Dataset, 0)

	// Process each dataset based on its ownership type
	for _, dataset := range datasets {
		switch dataset.OwnerType {
		case types.OwnerTypeOrganization:
			// For organization shared datasets, check ViewSharedModel permission
			orgPermissions = append(orgPermissions, internalapi.VerifyPermissionItem{
				OrgUnit: projectAPI.OrgUnit{
					Type: "organization",
					ID:   dataset.OrganizationID,
				},
				PermissionIDs: []int64{
					platformapi.PermissionIDMap[platformapi.PermissionViewSharedModel],
				},
			})
		case types.OwnerTypeProject:
			// For project shared datasets, check ViewSharedModel permission
			projectPermissions = append(projectPermissions, internalapi.VerifyPermissionItem{
				OrgUnit: projectAPI.OrgUnit{
					Type: "project",
					ID:   dataset.ProjectID,
				},
				PermissionIDs: []int64{
					platformapi.PermissionIDMap[platformapi.PermissionViewSharedModel],
				},
			})
		case types.OwnerTypeUser:
			// For personal datasets, add to personal check list
			personalDatasets = append(personalDatasets, dataset)
			// OwnerTypePlatform doesn't need permission checking
		}
	}

	return orgPermissions, projectPermissions, personalDatasets
}

// checkOrganizationPermissions checks permissions for organization-owned datasets
func (dm *datasetManager) checkOrganizationPermissions(
	ctx context.Context,
	userID int64,
	orgPermissions []internalapi.VerifyPermissionItem,
	inManagementMode bool,
) error {
	_ = ctx
	if len(orgPermissions) > 0 {
		hasPermission, lackedItems, err := internalapi.VerifyPermissions(
			dm.db,
			userID,
			orgPermissions,
			inManagementMode,
			false,
		)
		if err != nil {
			return NewErrInternal(fmt.Errorf("failed to verify organization permissions: %w", err))
		}
		if !hasPermission {
			// Return the first permission error
			if len(lackedItems) > 0 {
				_ = lackedItems[0] // Just to show we're accessing the first item
				return platformapi.ErrPermissionDenied
			}
			return platformapi.ErrPermissionDenied
		}
	}
	return nil
}

// checkProjectPermissions checks permissions for project-owned datasets
func (dm *datasetManager) checkProjectPermissions(
	ctx context.Context,
	userID int64,
	projectPermissions []internalapi.VerifyPermissionItem,
	inManagementMode bool,
) error {
	_ = ctx
	if len(projectPermissions) > 0 {
		hasPermission, lackedItems, err := internalapi.VerifyPermissions(
			dm.db,
			userID,
			projectPermissions,
			inManagementMode,
			false,
		)
		if err != nil {
			return NewErrInternal(fmt.Errorf("failed to verify project permissions: %w", err))
		}
		if !hasPermission {
			// Return the first permission error
			if len(lackedItems) > 0 {
				_ = lackedItems[0] // Just to show we're accessing the first item
				return platformapi.ErrPermissionDenied
			}
			return platformapi.ErrPermissionDenied
		}
	}
	return nil
}

// checkPersonalDatasetPermissions checks permissions for user-owned datasets
func (dm *datasetManager) checkPersonalDatasetPermissions(
	ctx context.Context,
	userID int64,
	personalDatasets []*api.Dataset,
	inManagementMode bool,
) error {
	// Check personal dataset permissions individually
	for _, dataset := range personalDatasets {
		// First check if user is the owner
		if dataset.OwnerID != userID {
			return NewErrPermissionDenied("dataset", strconv.FormatInt(userID, 10))
		}

		// Then check ViewProjectMeta permission on the project
		err := auth.CheckProjectViewPermission(ctx, dm.db, userID, dataset.ProjectID, inManagementMode, false)
		if err != nil {
			return err
		}
	}
	return nil
}
