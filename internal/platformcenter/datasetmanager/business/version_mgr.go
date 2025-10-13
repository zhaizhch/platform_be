package business

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/infra/client/qmclient"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/infra/client/workerclient"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/repo"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// versionManager 数据集版本管理业务实现
type versionManager struct {
	db                *gorm.DB
	datasetRepo       repo.DatasetRepoInterface
	versionRepo       repo.DatasetVersionRepoInterface
	versionSourceRepo repo.DatasetVersionSourceRepoInterface
}

// NewVersionManager 创建数据集版本管理业务实例
func NewVersionManager(db *gorm.DB) DatasetVersionManager {
	return &versionManager{
		db:                db,
		datasetRepo:       repo.NewDatasetRepository(),
		versionRepo:       repo.NewDatasetVersionRepository(),
		versionSourceRepo: repo.NewDatasetVersionSourceRepository(),
	}
}

// UploadVersionFile 上传版本文件
func (vm *versionManager) UploadVersionFile(
	ctx context.Context,
	header *pbcommon.Header,
	uploadCtx *UploadRequest,
) error {
	logger := trace.GetLogger(ctx)

	// Get dataset to check ownership and permissions
	dataset, err := vm.datasetRepo.GetByID(ctx, vm.db, uploadCtx.DatasetID)
	if err != nil {
		return NewErrNotFound("dataset", uploadCtx.DatasetID.String())
	}

	// Check ownership - user must be the owner of the dataset
	if dataset.OwnerID != uploadCtx.UserID {
		return NewErrPermissionDenied("dataset", strconv.FormatInt(uploadCtx.UserID, 10))
	}

	// Get version to check status
	version, err := vm.versionRepo.GetByID(ctx, vm.db, uploadCtx.VersionID)
	if err != nil {
		return NewErrNotFound("version", uploadCtx.VersionID.String())
	}

	// Check version status - must be Empty or Uploading
	if version.Status != types.DatasetVersionStateEmpty && version.Status != types.DatasetVersionStateUploading {
		return NewErrValidation("version_status",
			"version status must be EMPTY or UPLOADING, current status: "+string(version.Status))
	}

	// TODO: wy nginx的服务需要mount pvc路径，保证nginx上传路径与worker移动路径在同一文件系统
	// Prepare the request for the worker client with all required parameters
	workerReq := workerclient.UploadFilesRequest{
		SourceID:         version.SourceID,           // 最终存储路径ID
		Category:         dataset.Category,           // 数据集分类
		Format:           dataset.Format,             // 数据集格式
		OriginalFileName: uploadCtx.OriginalFileName, // nginx存储文件路径名称
		FileName:         uploadCtx.FileName,         // 原始文件名称
		FileSizeBytes:    uploadCtx.FileSizeBytes,    // 前端传的文件大小
	}

	logger.Infof("worker req OriginalFileName: %s, FileName: %s", workerReq.OriginalFileName, workerReq.FileName)

	// Call worker to handle file moving
	// worker工作：文件大小校验(不超过1g）、前端传的size合理性校验（不超过配置阈值）、当前目录下文件总数量校验（一个version不超过100个）、文件格式校验
	result, err := workerclient.UploadFiles(ctx, header, dataset.ID, version.ID, &workerReq)
	if err != nil {
		return NewErrInternal(err)
	}
	// TODO: wy fake的worker返回结果
	if result == nil {
		return nil
	}

	// Check if the operation was successful
	if result.Status == "failed" {
		// Log the failure details
		logger.Errorf("File upload failed. Status: %s, Summary: %+v", result.Status, result.Summary)
		if len(result.FailedFiles) > 0 {
			logger.Errorf("Failed files details:")
			for _, failedFile := range result.FailedFiles {
				logger.Errorf("  File: %s, Error: %s", failedFile.Name, failedFile.Error)
			}
		}

		return NewErrInternalWithMessage("failed to upload this file")
	}

	// 文件上传成功，更新版本状态和存储路径
	// TODO: wy add retry handler for db update error
	if version.Status == types.DatasetVersionStateEmpty {
		// Use transaction to ensure data consistency
		if err := vm.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			// Update version status
			version.Status = types.DatasetVersionStateUploading
			if err := vm.versionRepo.Update(ctx, tx, version); err != nil {
				return err
			}

			// Get version source and update storage path
			versionSource, err := vm.versionSourceRepo.GetByID(ctx, tx, version.SourceID)
			if err != nil {
				return err
			}
			versionSource.FileStoragePath = result.StoragePath
			return vm.versionSourceRepo.Update(ctx, tx, versionSource)
		}); err != nil {
			logger.Errorf(
				"Transaction failed after successful file upload. StoragePath was: %s, Error: %v",
				result.StoragePath,
				err,
			)
			return NewErrInternal(err)
		}
	}

	return nil
}

// AddVersion 添加版本
func (vm *versionManager) AddVersion(
	ctx context.Context,
	datasetID types.UUID,
	version *api.DatasetVersion,
) (id *types.UUID, err error) {
	log := trace.GetLogger(ctx)
	log.Infof("Starting to add version to dataset: %s", datasetID)

	// Get dataset to verify ownership and permissions
	dataset, err := vm.datasetRepo.GetByID(ctx, vm.db, datasetID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, NewErrNotFound("dataset", datasetID.String())
		}
		log.Errorf("Failed to get dataset: %v", err)
		return nil, NewErrInternal(err)
	}

	// TODO: wy Add permission check - verify user has permission to add versions to this dataset
	// For now, we at least verify the dataset exists by using the dataset variable
	_ = dataset

	// Use transaction to ensure data consistency
	var versionID types.UUID
	err = vm.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Create a version source record
		versionSource := &api.DatasetVersionSource{
			FileStoragePath: "",
		}
		if err := vm.versionSourceRepo.Create(ctx, tx, versionSource); err != nil {
			log.Errorf("Failed to create version source: %v", err)
			return NewErrInternal(fmt.Errorf("failed to create version source: %w", err))
		}

		// Create a new version record
		newVersion := &api.DatasetVersion{
			DatasetID:      datasetID,
			Name:           version.Name,
			Description:    version.Description,
			InputSizeBytes: version.InputSizeBytes,
			Status:         types.DatasetVersionStateEmpty, // Set to empty state
			ImportMethod:   version.ImportMethod,
			StoragePath:    version.StoragePath,
			SourceID:       versionSource.ID,
		}

		// Create version record
		if err := vm.versionRepo.Create(ctx, tx, newVersion); err != nil {
			// Check for unique constraint violation
			if errors.Is(err, gorm.ErrDuplicatedKey) {
				log.Errorf("Unique constraint violation when creating dataset version: %v", err)
				return NewErrAlreadyExists("dataset version")
			}
			log.Errorf("Failed to create version: %v", err)
			return NewErrInternal(fmt.Errorf("failed to create version: %w", err))
		}

		// TODO:wy 处理不同的导入方法

		versionID = newVersion.ID
		return nil
	})
	if err != nil {
		log.Errorf("Transaction failed: %v", err)
		return nil, err
	}

	log.Infof("Version added successfully: version_id=%s", versionID)
	return &versionID, nil
}

// GetVersion 获取版本详情
func (vm *versionManager) GetVersion(
	ctx context.Context,
	datasetID types.UUID,
	versionID types.UUID,
) (*api.DatasetVersion, error) {
	// Get version from repository
	version, err := vm.versionRepo.GetByID(ctx, vm.db, versionID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, NewErrNotFound("version", versionID.String())
		}
		return nil, NewErrInternal(err)
	}

	// TODO: wy Check version ownership/permissions (私有、共享)

	// Verify that the version belongs to the dataset
	if version.DatasetID != datasetID {
		return nil, NewErrValidation(
			"version",
			fmt.Sprintf(
				"version %s does not belong to the specified dataset %s",
				versionID.String(),
				datasetID.String(),
			),
		)
	}

	return version, nil
}

func (vm *versionManager) ListVersionFiles(
	ctx context.Context,
	header *pbcommon.Header,
	datasetID types.UUID,
	versionID types.UUID,
	paging types.Paging,
	path string,
) (*[]api.FileInfo, int, error) {
	log := trace.GetLogger(ctx)
	// Get dataset to check ownership
	dataset, err := vm.datasetRepo.GetByID(ctx, vm.db, datasetID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, 0, NewErrNotFound("dataset", datasetID.String())
		}
		return nil, 0, NewErrInternal(err)
	}

	// 权限检查
	mgmtMode := header.GetContext().InManagementMode
	if !mgmtMode && dataset.OwnerID != header.GetUser().Id {
		log.Errorf("you are not allowed to get version files owned by others, management mode: %v", mgmtMode)
		return nil, 0, NewErrPermissionDenied("dataset", datasetID.String())
	}

	// Get version to get path
	version, err := vm.versionRepo.GetByID(ctx, vm.db, versionID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, 0, NewErrNotFound("version", versionID.String())
		}
		return nil, 0, NewErrInternal(err)
	}

	files := make([]api.FileInfo, 0)
	total := 0
	if version.StoragePath != "" {
		// TODO: wy call worker to get file list
		_ = paging
		_ = path
	}

	// Convert []*api.FileInfo to *[]api.FileInfo
	fileList := make([]api.FileInfo, len(files))
	copy(fileList, files)

	return &fileList, total, nil
}

// UpdateVersion 更新版本
func (vm *versionManager) UpdateVersion(
	ctx context.Context,
	header *pbcommon.Header,
	datasetID types.UUID,
	versionID types.UUID,
	description *string,
) error {
	// Get dataset to check ownership
	dataset, err := vm.datasetRepo.GetByID(ctx, vm.db, datasetID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return NewErrNotFound("dataset", datasetID.String())
		}
		return NewErrInternal(err)
	}

	// Check if user has permission to update this version
	// The user must be the owner of the dataset
	// TODO: wy 添加更多权限检查
	userID := header.GetUser().GetId()
	if dataset.OwnerID != userID {
		return NewErrPermissionDenied("dataset", strconv.FormatInt(userID, 10))
	}

	// Get version from repository
	version, err := vm.versionRepo.GetByID(ctx, vm.db, versionID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return NewErrNotFound("version", versionID.String())
		}
		return NewErrInternal(err)
	}

	// Verify that the version belongs to the dataset
	if version.DatasetID != datasetID {
		return NewErrValidation("version", "version does not belong to the specified dataset")
	}

	// Update version description only if it's provided (not empty)
	log := trace.GetLogger(ctx)
	if description != nil {
		log.Infof("Starting to update description: %s", *description)
		version.Description = description
	}

	// Save updated version
	if err := vm.versionRepo.Update(ctx, vm.db, version); err != nil {
		return NewErrInternal(err)
	}

	return nil
}

// BatchDeleteVersions 批量删除版本
func (vm *versionManager) BatchDeleteVersions(
	ctx context.Context,
	header *pbcommon.Header,
	datasetID types.UUID,
	versionIDs []types.UUID,
	force bool,
) (*api.BatchDeletionResult, error) {
	logger := trace.GetLogger(ctx)
	logger.Infof(
		"Starting batch deletion for dataset %s with %d versions, force=%t",
		datasetID.String(),
		len(versionIDs),
		force,
	)

	// Get dataset to check ownership
	dataset, err := vm.datasetRepo.GetByID(ctx, vm.db, datasetID)
	if err != nil {
		return vm.handleDatasetError(logger, datasetID, err)
	}

	// Check user permissions
	if err := vm.checkUserPermissions(logger, header, dataset, datasetID); err != nil {
		return nil, err
	}

	logger.Debugf("User %d has permission to delete dataset %s", header.GetUser().GetId(), datasetID.String())

	// Get all versions to verify they belong to the dataset and check their status
	versions, failures := vm.getAndValidateVersions(ctx, logger, versionIDs, datasetID)

	// If there are failures, return them
	if len(failures) > 0 {
		logger.Warnf("Batch deletion encountered %d failures", len(failures))
		return &api.BatchDeletionResult{
			AllSuccess: false,
			Failures:   failures,
		}, nil
	}

	// Update all versions to deleting state in a batch
	if err := vm.UpdateVersionsToDeletingState(ctx, versionIDs); err != nil {
		return nil, err
	}

	// Categorize versions based on source reference counts
	versionsToDeleteFiles, versionsToDeleteLinks, err := vm.CategorizeVersionsByReferenceCount(
		ctx,
		versions,
		versionIDs,
	)
	if err != nil {
		return nil, err
	}

	// Log information about what will be deleted
	logger.Infof("Batch deletion initiated for dataset %s: %d versions to delete files, %d versions to delete links",
		datasetID, len(versionsToDeleteFiles), len(versionsToDeleteLinks))

	// TODO: wy Call worker to asynchronously delete files for versions in versionsToDeleteFiles

	logger.Infof("Batch deletion preparation completed successfully for dataset %s", datasetID.String())
	return &api.BatchDeletionResult{
		AllSuccess: true,
		Failures:   []*api.DeleteFailureItem{},
	}, nil
}

// handleDatasetError handles errors when getting dataset
func (vm *versionManager) handleDatasetError(
	logger *zap.SugaredLogger,
	datasetID types.UUID,
	err error,
) (*api.BatchDeletionResult, error) {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		logger.Warnf("Dataset %s not found during batch deletion", datasetID.String())
		return nil, NewErrNotFound("dataset", datasetID.String())
	}
	logger.Errorf("Failed to get dataset %s: %v", datasetID.String(), err)
	return nil, NewErrInternal(err)
}

// checkUserPermissions checks if the user has permission to delete the dataset
func (vm *versionManager) checkUserPermissions(
	logger *zap.SugaredLogger,
	header *pbcommon.Header,
	dataset *api.Dataset,
	datasetID types.UUID,
) error {
	// TODO: wy 权限检查 - 检查用户是否有权限删除此数据集
	// For now, we'll assume the user has permission

	// TODO: wy force为false，调jm接口检查引用，有引用返回失败
	// TODO: wy 检查不同importmethod的数据集版本状态，预处理任务为终态，saveas为终态，
	// 否则目录下还有文件增加的可能，无法真正实现删除
	userID := header.GetUser().GetId()
	if dataset.OwnerID != userID {
		logger.Errorf(
			"Permission denied for user %d to delete dataset %s owned by %d",
			userID,
			datasetID.String(),
			dataset.OwnerID,
		)
		return NewErrPermissionDenied("dataset", strconv.FormatInt(userID, 10))
	}
	return nil
}

// getAndValidateVersions gets and validates versions
func (vm *versionManager) getAndValidateVersions(
	ctx context.Context,
	logger *zap.SugaredLogger,
	versionIDs []types.UUID,
	datasetID types.UUID,
) ([]*api.DatasetVersion, []*api.DeleteFailureItem) {
	versions := make([]*api.DatasetVersion, len(versionIDs))
	failures := make([]*api.DeleteFailureItem, 0)

	for i, versionID := range versionIDs {
		version, err := vm.versionRepo.GetByID(ctx, vm.db, versionID)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				logger.Warnf("Version %s not found during batch deletion", versionID.String())
				failures = append(failures, &api.DeleteFailureItem{
					ID:      versionID.String(),
					Message: "version not found",
				})
				continue
			}
			logger.Errorf("Failed to get version %s: %v", versionID.String(), err)
			failures = append(failures, &api.DeleteFailureItem{
				ID:      versionID.String(),
				Message: fmt.Sprintf("failed to get version: %v", err),
			})
			continue
		}

		// Verify that the version belongs to the dataset
		if version.DatasetID != datasetID {
			logger.Errorf("Version %s does not belong to dataset %s", versionID.String(), datasetID.String())
			failures = append(failures, &api.DeleteFailureItem{
				ID:      versionID.String(),
				Message: "version does not belong to the specified dataset",
			})
			continue
		}

		versions[i] = version
	}

	return versions, failures
}

// UpdateVersionsToDeletingState updates all versions to deleting state in a batch
func (vm *versionManager) UpdateVersionsToDeletingState(
	ctx context.Context,
	versionIDs []types.UUID,
) error {
	logger := trace.GetLogger(ctx)
	logger.Debugf("Updating %d versions to deleting state", len(versionIDs))
	// First, update all versions to deleting state in a batch
	err := vm.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Update all versions status to deleting in a single query using the repository method
		if err := vm.versionRepo.BatchUpdateStatusToDeleting(ctx, tx, versionIDs); err != nil {
			logger.Errorf("Failed to update versions status to deleting: %v", err)
			return NewErrInternal(fmt.Errorf("failed to update versions status: %w", err))
		}
		logger.Debugf("Successfully updated %d versions to deleting state", len(versionIDs))
		return nil
	})
	if err != nil {
		logger.Errorf("Transaction failed during version status update: %v", err)
		return err
	}
	return nil
}

// CategorizeVersionsByReferenceCount categorizes versions based on source reference counts
func (vm *versionManager) CategorizeVersionsByReferenceCount(
	ctx context.Context,
	versions []*api.DatasetVersion,
	versionIDs []types.UUID,
) (versionsToDeleteFiles []*api.DatasetVersion, versionsToDeleteLinks []*api.DatasetVersion, err error) {
	logger := trace.GetLogger(ctx)
	// Also check which versions need file deletion and which only need link deletion
	versionsToDeleteFiles = make([]*api.DatasetVersion, 0)
	versionsToDeleteLinks = make([]*api.DatasetVersion, 0)

	// Create a map of version IDs being deleted for quick lookup
	versionIDsToDelete := make(map[types.UUID]bool)
	for _, versionID := range versionIDs {
		versionIDsToDelete[versionID] = true
	}

	logger.Debugf("Counting source references for %d versions", len(versions))
	// Now batch count source references for all versions being deleted
	sourceReferences, err := vm.versionRepo.BatchCountSourceRefs(ctx, vm.db, versions, versionIDsToDelete)
	if err != nil {
		logger.Errorf("Failed to count source references: %v", err)
		return nil, nil, NewErrInternal(fmt.Errorf("failed to count source references: %w", err))
	}
	logger.Debugf("Found source references for %d versions", len(sourceReferences))

	// Categorize versions based on source reference counts
	for _, version := range versions {
		count, exists := sourceReferences[version.SourceID]
		if !exists {
			count = 0
		}

		// If no other versions reference this source (count is 0), we need to delete the files
		// If other versions reference this source (count > 0), we only need to delete the link
		if count == 0 {
			versionsToDeleteFiles = append(versionsToDeleteFiles, version)
			logger.Debugf("Version %s will have files deleted (no other references)", version.ID.String())
		} else {
			versionsToDeleteLinks = append(versionsToDeleteLinks, version)
			logger.Debugf("Version %s will have only links deleted (%d other references)", version.ID.String(), count)
		}
	}

	return versionsToDeleteFiles, versionsToDeleteLinks, nil
}

// ListVersions 列出版本
func (vm *versionManager) ListVersions(
	ctx context.Context,
	datasetID types.UUID,
	paging types.Paging,
) (*[]DatasetVersionListItem, int, error) {
	// 调用仓库层获取版本列表
	versions, total, err := vm.versionRepo.GetByDatasetID(ctx, vm.db, datasetID, paging)
	if err != nil {
		return nil, 0, NewErrInternal(fmt.Errorf("failed to list versions: %w", err))
	}

	// TODO: wy 权限检查

	// 转换为业务层响应格式
	versionList := make([]DatasetVersionListItem, len(versions))
	for i, version := range versions {
		// 处理可空字段
		availableAt := ""
		if version.AvailableAt != nil {
			availableAt = version.AvailableAt.Format(time.RFC3339)
		}

		versionList[i] = DatasetVersionListItem{
			ID:             version.ID,
			DatasetID:      version.DatasetID,
			Name:           version.Name,
			InputSizeBytes: version.InputSizeBytes,
			TotalSizeBytes: version.TotalSizeBytes,
			CreatedAt:      version.CreatedAt.Format(time.RFC3339),
			AvailableAt:    availableAt,
			UpdatedAt:      version.UpdatedAt.Format(time.RFC3339),
			Status:         version.Status,
			ImportMethod:   version.ImportMethod,
			StoragePath:    version.StoragePath,
		}
	}

	return &versionList, int(total), nil
}

// BatchGetVersions 批量获取版本
func (vm *versionManager) BatchGetVersions(
	ctx context.Context,
	versionIDs []types.UUID,
) ([]*api.DatasetVersionBasic, error) {
	versions, err := vm.versionRepo.BatchGet(ctx, vm.db, versionIDs)
	if err != nil {
		return nil, NewErrInternal(fmt.Errorf("failed to batch get versions: %w", err))
	}

	// 检查是否所有请求的版本都被找到
	if len(versions) != len(versionIDs) {
		return nil, NewErrNotFound("version", "one or more versions not found or not available")
	}

	// TODO: wy 权限检查，检查是否owner

	return versions, nil
}

func (vm *versionManager) VersionComplete(
	ctx context.Context,
	header *pbcommon.Header,
	datasetID types.UUID,
	versionID types.UUID,
) error {
	logger := trace.GetLogger(ctx)
	logger.Infof("Starting version complete for dataset %s with version %s", datasetID.String(), versionID.String())

	// Get dataset and version with ownership validation
	_, version, err := vm.getDatasetAndVersion(ctx, header, datasetID, versionID)
	if err != nil {
		return err
	}

	// Check if version is already in final state
	if vm.isVersionInFinalState(version) {
		return nil
	}

	// Set version status to completing
	if err := vm.setVersionStatusToCompleting(ctx, version); err != nil {
		return err
	}

	// Call worker to handle completion
	result, err := workerclient.CompleteUpload(ctx, header, datasetID, versionID, version.SourceID)
	if err != nil {
		return vm.handleWorkerCompletionFailure(ctx, logger, version, err)
	}

	// Update version information in a transaction
	if err := vm.updateVersionInfoInTransaction(ctx, version, result); err != nil {
		return err
	}

	// Handle quota deduction
	if err := vm.handleQuotaDeduction(ctx, header, versionID, result); err != nil {
		return err
	}

	// Update version status to Available
	version.Status = types.DatasetVersionStateAvailable
	if err := vm.versionRepo.Update(ctx, vm.db, version); err != nil {
		return NewErrInternal(err)
	}

	return nil
}

// getDatasetAndVersion retrieves dataset and version with ownership validation
func (vm *versionManager) getDatasetAndVersion(
	ctx context.Context,
	header *pbcommon.Header,
	datasetID types.UUID,
	versionID types.UUID,
) (*api.Dataset, *api.DatasetVersion, error) {
	// Get dataset to check ownership and permissions
	dataset, err := vm.datasetRepo.GetByID(ctx, vm.db, datasetID)
	if err != nil {
		return nil, nil, NewErrNotFound("dataset", datasetID.String())
	}

	// Check ownership - user must be the owner of the dataset
	if dataset.OwnerID != header.User.Id {
		return nil, nil, NewErrPermissionDenied(
			"user is not the owner of this dataset",
			fmt.Sprintf("%d", header.User.Id),
		)
	}

	// Get version to check status
	version, err := vm.versionRepo.GetByID(ctx, vm.db, versionID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil, NewErrNotFound("version", versionID.String())
		}
		return nil, nil, NewErrInternal(fmt.Errorf("failed to get version: %w", err))
	}

	// Verify that the version belongs to the dataset
	if version.DatasetID != datasetID {
		return nil, nil, NewErrValidation("version", "version does not belong to the specified dataset")
	}

	return dataset, version, nil
}

// isVersionInFinalState checks if a version is already in a final state
func (vm *versionManager) isVersionInFinalState(version *api.DatasetVersion) bool {
	return version.Status == types.DatasetVersionStateAvailable ||
		version.Status == types.DatasetVersionStateCompleteFailed
}

// setVersionStatusToCompleting updates the version status to completing
func (vm *versionManager) setVersionStatusToCompleting(ctx context.Context, version *api.DatasetVersion) error {
	// Set version status to completing
	// TODO: wy 卡在completing状态，依靠failover恢复
	version.Status = types.DatasetVersionStateCompleting
	if err := vm.versionRepo.Update(ctx, vm.db, version); err != nil {
		return NewErrInternal(fmt.Errorf("failed to update version status to completing: %w", err))
	}
	return nil
}

// handleWorkerCompletionFailure handles failures during worker completion
func (vm *versionManager) handleWorkerCompletionFailure(
	ctx context.Context,
	logger *zap.SugaredLogger,
	version *api.DatasetVersion,
	err error,
) error {
	// Update version status on failure without transaction since we're only updating one table
	version.Status = types.DatasetVersionStateCompleteFailed
	if updateErr := vm.versionRepo.Update(ctx, vm.db, version); updateErr != nil {
		logger.Warnf("Failed to update version status after complete failure: %v", updateErr)
		return NewErrInternal(fmt.Errorf("failed to update version status: %w", updateErr))
	}

	return NewErrInternal(fmt.Errorf("failed to call worker complete version upload: %w", err))
}

// updateVersionInfoInTransaction updates version information in a transaction
func (vm *versionManager) updateVersionInfoInTransaction(
	ctx context.Context,
	version *api.DatasetVersion,
	result *workerclient.CompleteUploadResponse,
) error {
	// TODO: wy 系统卡在DatasetVersionStateQuotaPending状态依靠failover处理
	// Update version information (including size) and status in a transaction
	if txErr := vm.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Update version size and status to QuotaPending
		version.TotalSizeBytes = &result.TotalSize
		version.Status = types.DatasetVersionStateQuotaPending
		version.StoragePath = result.SoftLink
		if err := vm.versionRepo.Update(ctx, tx, version); err != nil {
			return err
		}

		// Get version source and update storage path
		versionSource, err := vm.versionSourceRepo.GetByID(ctx, tx, version.SourceID)
		if err != nil {
			return err
		}
		versionSource.FileStoragePath = result.StoragePath
		return vm.versionSourceRepo.Update(ctx, tx, versionSource)
	}); txErr != nil {
		return NewErrInternal(txErr)
	}
	return nil
}

// handleQuotaDeduction handles quota deduction after version completion
func (vm *versionManager) handleQuotaDeduction(
	ctx context.Context,
	header *pbcommon.Header,
	versionID types.UUID,
	result *workerclient.CompleteUploadResponse,
) error {
	// TODO: wy 调用quotamanager进行配额校正，retryhandler中一直retry直到成功，并更新数据库为available
	if res, err := qmclient.QuotaDeduction(ctx, header, versionID, result.TotalSize, true); err != nil {
		_ = res

		return NewErrInternal(err)
	}
	return nil
}

// DeleteTempFiles 删除临时文件
func (vm *versionManager) DeleteTempFiles(
	ctx context.Context,
	datasetID types.UUID,
	versionID types.UUID,
	fileNames []string,
	deleteAllFiles bool,
) (*TempFileDeletionResult, error) {
	// Check dataset to verify ownership
	dataset, err := vm.datasetRepo.GetByID(ctx, vm.db, datasetID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, NewErrNotFound("dataset", datasetID.String())
		}
		return nil, NewErrInternal(err)
	}

	// TODO: wy check permission
	_ = dataset // Mark as used to avoid compiler error

	// Check version to get source
	version, err := vm.versionRepo.GetByID(ctx, vm.db, versionID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, NewErrNotFound("version", versionID.String())
		}
		return nil, NewErrInternal(err)
	}

	// Verify that the version belongs to the dataset
	if version.DatasetID != datasetID {
		return nil, NewErrValidation("version", "version does not belong to the specified dataset")
	}

	// TODO: wy Call worker to delete files (fake function for now)
	_ = fileNames
	_ = deleteAllFiles

	result := &TempFileDeletionResult{
		AllSuccess: true,
		Failures:   []*DeleteFailedFile{},
	}

	return result, nil
}

// CheckUploadPrerequisites check upload auth and storage quota
// 上传文件之前，检查用户权限和存储配额
func (vm *versionManager) CheckUploadPrerequisites(
	ctx context.Context,
	header *pbcommon.Header,
	datasetID types.UUID,
	versionID types.UUID,
	fileSize int64,
) (bool, error) {
	// Check dataset to verify ownership
	dataset, err := vm.datasetRepo.GetByID(ctx, vm.db, datasetID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return false, NewErrNotFound("dataset", datasetID.String())
		}
		return false, NewErrInternal(err)
	}

	// Verify ownership - check if the current user has permission to upload files to this dataset
	userID := header.GetUser().GetId()
	if dataset.OwnerID != userID {
		return false, NewErrPermissionDenied("dataset", datasetID.String())
	}

	// Check version to get source
	version, err := vm.versionRepo.GetByID(ctx, vm.db, versionID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return false, NewErrNotFound("version", versionID.String())
		}
		return false, NewErrInternal(err)
	}

	// Verify that the version belongs to the dataset
	if version.DatasetID != datasetID {
		return false, NewErrValidation("version", "version does not belong to the specified dataset")
	}

	// TODO: wy call worker to get current size
	currentSize := int64(0)
	totalSize := currentSize + fileSize
	quotaCheckSuccess, err := qmclient.QuotaCheck(ctx, header, version.ID, totalSize)
	if err != nil {
		return false, fmt.Errorf("quota check failed: %w", err)
	}
	if !quotaCheckSuccess {
		return false, NewErrQuotaNotEnough("insufficient storage quota")
	}

	return true, nil
}

// ShareVersion 分享版本
func (vm *versionManager) ShareVersion(
	ctx context.Context,
	header *pbcommon.Header,
	datasetID types.UUID,
	versionID types.UUID,
	options *ShareVersionOptions,
) (*ShareVersionResult, error) {
	log := trace.GetLogger(ctx)
	log.Infof("Starting to share version: dataset_id=%s, version_id=%s", datasetID.String(), versionID.String())

	// Get original dataset and version
	originalDataset, originalVersion, err := vm.getOriginalDatasetAndVersion(ctx, datasetID, versionID)
	if err != nil {
		return nil, err
	}

	// TODO: wy check auth, 目标project的status
	_ = header

	// 非可用状态版本不允许分享
	if originalVersion.Status != types.DatasetVersionStateAvailable {
		return nil, NewErrValidation("version", "version status is not available")
	}

	// Create new dataset based on the original one
	newDataset := vm.createSharedDataset(originalDataset, options)

	// Create new version based on the original one
	newVersion := vm.createSharedVersion(originalVersion, options)

	// Use transaction to ensure data consistency, status to be QuotaPending
	err = vm.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Create new dataset
		if err := vm.datasetRepo.Create(ctx, tx, newDataset); err != nil {
			if errors.Is(err, gorm.ErrDuplicatedKey) {
				log.Errorf("Unique constraint violation when creating shared dataset: %v", err)
				return NewErrAlreadyExists("dataset")
			}
			log.Errorf("Failed to create shared dataset: %v", err)
			return NewErrInternal(fmt.Errorf("failed to create shared dataset: %w", err))
		}

		// Create new version
		newVersion.DatasetID = newDataset.ID
		if err := vm.versionRepo.Create(ctx, tx, newVersion); err != nil {
			if errors.Is(err, gorm.ErrDuplicatedKey) {
				log.Errorf("Unique constraint violation when creating shared version: %v", err)
				return NewErrAlreadyExists("dataset version")
			}
			log.Errorf("Failed to create shared version: %v", err)
			return NewErrInternal(fmt.Errorf("failed to create shared version: %w", err))
		}

		return nil
	})
	if err != nil {
		log.Errorf("Transaction failed when sharing version: %v", err)
		return nil, err
	}

	// TODO: wy call qm to check quota,and update version status

	return &ShareVersionResult{
		NewDatasetID: newDataset.ID,
		NewVersionID: newVersion.ID,
	}, nil
}

// getOriginalDatasetAndVersion retrieves the original dataset and version
func (vm *versionManager) getOriginalDatasetAndVersion(
	ctx context.Context,
	datasetID, versionID types.UUID,
) (*api.Dataset, *api.DatasetVersion, error) {
	// Get original dataset
	originalDataset, err := vm.datasetRepo.GetByID(ctx, vm.db, datasetID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil, NewErrNotFound("dataset", datasetID.String())
		}
		return nil, nil, NewErrInternal(err)
	}

	// Get original version
	originalVersion, err := vm.versionRepo.GetByID(ctx, vm.db, versionID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil, NewErrNotFound("version", versionID.String())
		}
		return nil, nil, NewErrInternal(err)
	}

	// Verify that the version belongs to the dataset
	if originalVersion.DatasetID != datasetID {
		return nil, nil, NewErrValidation("version", "version does not belong to the specified dataset")
	}

	return originalDataset, originalVersion, nil
}

// createSharedDataset creates a new dataset for sharing based on the original dataset and options
func (vm *versionManager) createSharedDataset(
	originalDataset *api.Dataset,
	options *ShareVersionOptions,
) *api.Dataset {
	newDataset := &api.Dataset{
		Name:           options.Name,
		Description:    originalDataset.Description,
		CreatorID:      originalDataset.CreatorID,
		ClusterID:      originalDataset.ClusterID,
		OrganizationID: originalDataset.OrganizationID,
		ProjectID:      originalDataset.ProjectID,
		OwnerID:        originalDataset.OwnerID,
		Category:       originalDataset.Category,
		Format:         originalDataset.Format,
		Purpose:        originalDataset.Purpose,
		SourceName:     originalDataset.SourceName,
	}

	// Set organization and project IDs based on scope type
	vm.setDatasetOwnership(newDataset, originalDataset, options)

	// Set description if provided
	if options.Description != nil {
		newDataset.Description = options.Description
	}

	return newDataset
}

// setDatasetOwnership sets the organization and project IDs based on the scope type
func (vm *versionManager) setDatasetOwnership(newDataset, originalDataset *api.Dataset, options *ShareVersionOptions) {
	// 根据scope_type设置新数据集的组织ID和项目ID
	switch options.ScopeType {
	case types.OwnerTypeProject:
		// 如果scope_type是project，需要复制项目ID和组织ID
		newDataset.OwnerType = types.OwnerTypeProject
		// scope_id应该是项目ID
		if options.ScopeID != "" {
			newDataset.ProjectID = types.MustParseUUID(options.ScopeID)
		}
		// 组织ID保持原数据集的组织ID
		newDataset.OrganizationID = originalDataset.OrganizationID
	case types.OwnerTypeOrganization:
		// 如果scope_type是organization，需要复制组织ID
		newDataset.OwnerType = types.OwnerTypeOrganization
		// scope_id应该是组织ID
		if options.ScopeID != "" {
			newDataset.OrganizationID = types.MustParseUUID(options.ScopeID)
		}
		// 项目ID设置为空UUID，表示不属于任何项目
		newDataset.ProjectID = types.UUID{}
	case types.OwnerTypePlatform:
		// 如果scope_type是platform，需要复制平台ID
		// 对于平台范围，组织ID和项目ID都设置为空
		newDataset.OwnerType = types.OwnerTypePlatform
		newDataset.OrganizationID = types.UUID{}
		newDataset.ProjectID = types.UUID{}
	default:
		// 默认情况下，保持原数据集的组织ID和项目ID
		newDataset.OwnerType = originalDataset.OwnerType
		newDataset.OrganizationID = originalDataset.OrganizationID
		newDataset.ProjectID = originalDataset.ProjectID
	}
}

// createSharedVersion creates a new version for sharing based on the original version and options
func (vm *versionManager) createSharedVersion(
	originalVersion *api.DatasetVersion,
	options *ShareVersionOptions,
) *api.DatasetVersion {
	newVersion := &api.DatasetVersion{
		Name:           options.VersionName,
		Description:    originalVersion.Description,
		InputSizeBytes: originalVersion.InputSizeBytes,
		Status:         types.DatasetVersionStateQuotaPending,
		ImportMethod:   originalVersion.ImportMethod,
		StoragePath:    originalVersion.StoragePath,
		SourceID:       originalVersion.SourceID,
	}

	// Set version description if provided
	if options.VersionDescription != nil {
		newVersion.Description = options.VersionDescription
	}

	return newVersion
}

// GetDatasetVersionQuotaUsage 获取数据集版本配额使用情况
func (vm *versionManager) GetDatasetVersionQuotaUsage(
	ctx context.Context,
	header *pbcommon.Header,
) ([]*DatasetVersionQuotaUsage, error) {
	_ = header
	// Get versions with AVAILABLE and DELETING statuses along with dataset info
	// TODO: wy 添加更多状态
	statuses := []types.DatasetVersionState{
		types.DatasetVersionStateAvailable,
		types.DatasetVersionStateDeleting,
	}

	versionsWithDatasetInfo, err := vm.versionRepo.GetVersionsWithDatasetInfoByStatuses(ctx, vm.db, statuses)
	if err != nil {
		return nil, NewErrInternal(fmt.Errorf("failed to get versions with dataset info by statuses: %w", err))
	}

	// Convert to quota usage items
	quotaUsages := make([]*DatasetVersionQuotaUsage, len(versionsWithDatasetInfo))
	for i, versionWithDataset := range versionsWithDatasetInfo {
		quotaUsages[i] = &DatasetVersionQuotaUsage{
			DatasetID:      versionWithDataset.DatasetID,
			VersionID:      versionWithDataset.VersionID,
			OrganizationID: versionWithDataset.OrganizationID,
			ProjectID:      versionWithDataset.ProjectID,
			OwnerID:        versionWithDataset.OwnerID,
			OwnerType:      versionWithDataset.OwnerType,
			TotalSize:      versionWithDataset.TotalSizeBytes,
			Status:         versionWithDataset.Status,
		}
	}

	return quotaUsages, nil
}
