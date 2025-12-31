package business

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	commonapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/retryhandler"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/constants"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/infra/client/job"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/infra/client/qmclient"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/infra/client/ticketclient"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/infra/client/workerclient"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/repo"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/utils"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/internalapi"
	"gitlab.bjuci.io/platform-be/internal/quotamanager/cache/node"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbjob "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/jobmanager"
	pbtm "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/ticketmanager"
	pbqm "gitlab.bjuci.io/platform-be/proto/aipilot/v2/quotamanager"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// versionManager 数据集版本管理业务实现
type versionManager struct {
	db                *gorm.DB
	datasetRepo       repo.DatasetRepoInterface
	versionRepo       repo.DatasetVersionRepoInterface
	versionSourceRepo repo.DatasetVersionSourceRepoInterface
	preprocessRepo    repo.PreprocessJobRepoInterface
	quotaClient       pbqm.QuotaManagerServiceClient
	ticketClient      pbtm.TicketManagerServiceClient
	jobManagerClient  pbjob.JobManagerServiceClient
}

// NewVersionManager 创建数据集版本管理业务实例
func NewVersionManager(
	db *gorm.DB,
	quotaClient pbqm.QuotaManagerServiceClient,
	ticketClient pbtm.TicketManagerServiceClient,
	jobManagerClient pbjob.JobManagerServiceClient,
) DatasetVersionManager {
	return &versionManager{
		db:                db,
		quotaClient:       quotaClient,
		ticketClient:      ticketClient,
		jobManagerClient:  jobManagerClient,
		datasetRepo:       repo.NewDatasetRepository(),
		versionRepo:       repo.NewDatasetVersionRepository(),
		versionSourceRepo: repo.NewDatasetVersionSourceRepository(),
		preprocessRepo:    repo.NewPreprocessJobRepository(),
	}
}

// UploadVersionFile 上传版本文件
func (vm *versionManager) UploadVersionFile(
	ctx context.Context,
	header *pbcommon.Header,
	uploadCtx *UploadRequest,
) (*workerclient.UploadFilesResult, error) {
	logger := trace.GetLogger(ctx)

	// Get dataset to check ownership and permissions
	dataset, err := vm.datasetRepo.GetByID(ctx, vm.db, uploadCtx.DatasetID)
	if err != nil {
		return nil, NewErrNotFound("dataset", uploadCtx.DatasetID.String())
	}

	// Check ownership - user must be the owner of the dataset
	if dataset.OwnerID != uploadCtx.UserID {
		return nil, NewErrPermissionDenied("dataset", strconv.FormatInt(uploadCtx.UserID, 10))
	}

	// Get a version to check status
	version, err := vm.versionRepo.GetByID(ctx, vm.db, uploadCtx.VersionID)
	if err != nil {
		return nil, NewErrNotFound("version", uploadCtx.VersionID.String())
	}

	// Check version status - must be Empty or Uploading
	if version.Status != types.DatasetVersionStateEmpty && version.Status != types.DatasetVersionStateUploading {
		return nil, NewErrValidation("version_status",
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
	}

	logger.Infof("worker req OriginalFileName: %s, FileName: %s", workerReq.OriginalFileName, workerReq.FileName)

	// Call worker to handle file moving
	result, err := vm.callWorkerToUploadFiles(ctx, header, dataset, version, &workerReq)
	if err != nil {
		return nil, NewErrInternal(err)
	}

	// Check if the operation was successful
	if result.Status != workerclient.StatusSuccess {
		return result, vm.handleWorkerUploadFailure(ctx, result)
	}

	// 文件上传成功，更新版本状态和存储路径
	if version.Status == types.DatasetVersionStateEmpty {
		if err := vm.updateVersionAfterSuccessfulUpload(ctx, version, result); err != nil {
			return result, err
		}
	}

	return result, nil
}

// callWorkerToUploadFiles calls the worker client to handle file moving
func (vm *versionManager) callWorkerToUploadFiles(
	ctx context.Context,
	header *pbcommon.Header,
	dataset *api.Dataset,
	version *api.DatasetVersion,
	workerReq *workerclient.UploadFilesRequest,
) (*workerclient.UploadFilesResult, error) {
	// worker工作：文件大小校验(不超过1g）、前端传的size合理性校验（不超过配置阈值）、当前目录下文件总数量校验（一个version不超过100个）、文件格式校验
	result, err := workerclient.UploadFilesWithProvider(
		ctx,
		header,
		dataset.ID.String(),
		version.ID.String(),
		workerReq,
	)
	return result, err
}

// handleWorkerUploadFailure handles failed worker upload responses
func (vm *versionManager) handleWorkerUploadFailure(
	ctx context.Context,
	result *workerclient.UploadFilesResult,
) error {
	logger := trace.GetLogger(ctx)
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

// updateVersionAfterSuccessfulUpload updates version status and storage path after successful upload
func (vm *versionManager) updateVersionAfterSuccessfulUpload(
	ctx context.Context,
	version *api.DatasetVersion,
	result *workerclient.UploadFilesResult,
) error {
	logger := trace.GetLogger(ctx)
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
	return nil
}

// AddVersion 添加版本
func (vm *versionManager) AddVersion(
	ctx context.Context,
	header *pbcommon.Header,
	datasetID types.UUID,
	version *api.DatasetVersion,
	comment string,
) (versionID *types.UUID, ticketID *types.UUID, err error) {
	log := trace.GetLogger(ctx)
	log.Infof("Starting to add version to dataset: %s", datasetID)

	// Get dataset to verify ownership and permissions
	dataset, err := vm.datasetRepo.GetByID(ctx, vm.db, datasetID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil, NewErrNotFound("dataset", datasetID.String())
		}
		log.Errorf("Failed to get dataset: %v", err)
		return nil, nil, NewErrInternal(err)
	}

	// 权限检查
	if dataset.OwnerID != header.GetUser().Id {
		log.Errorf("you are not allowed to get version files owned by others")
		return nil, nil, NewErrPermissionDenied("dataset", datasetID.String())
	}

	// Handle different import methods (includes database creation for each method)
	versionID, ticketID, err = vm.handleImportMethod(ctx, header, datasetID, version, comment)
	if err != nil {
		log.Errorf("Failed to handle import method: %v", err)
		return nil, nil, err
	}
	// Log the ticket ID for debugging if it exists
	if ticketID != nil {
		log.Debugf("Created ticket with ID: %s", ticketID.String())
	}

	log.Infof("Version added successfully: version_id=%s", versionID)
	return versionID, ticketID, nil
}

// GetVersion 获取版本详情
func (vm *versionManager) GetVersion(
	ctx context.Context,
	header *pbcommon.Header,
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

	// Get dataset from repository to check permissions
	dataset, err := vm.datasetRepo.GetByID(ctx, vm.db, datasetID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, NewErrNotFound("dataset", datasetID.String())
		}
		return nil, NewErrInternal(err)
	}

	// Check dataset ownership/permissions
	if err := CheckGetDatasetPermission(ctx, vm.db, header, dataset); err != nil {
		return nil, err
	}

	return version, nil
}

// getListFilesRequest creates a ListFilesRequest based on version and paging information
func (vm *versionManager) getListFilesRequest(
	version *api.DatasetVersion,
	path string,
	paging types.Paging,
) *workerclient.ListFilesRequest {
	return &workerclient.ListFilesRequest{
		StoragePath:  version.StoragePath,
		RelativePath: path,
		Page:         int(paging.Page),
		PageSize:     int(paging.PageSize),
		IsCache:      vm.shouldUseCache(version),
	}
}

// shouldUseCache determines if the request should use cache based on import method and status
func (vm *versionManager) shouldUseCache(version *api.DatasetVersion) bool {
	return version.ImportMethod == types.DatasetImportMethodUpload &&
		version.Status != types.DatasetVersionStateCompleteFailed &&
		version.Status != types.DatasetVersionStateAvailable
}

// handleUploadImportMethod handles the upload import method logic
func (vm *versionManager) handleUploadImportMethod(
	ctx context.Context,
	version *api.DatasetVersion,
) error {
	logger := trace.GetLogger(ctx)
	// For upload import method, check version state and get storage path from version source
	if version.ImportMethod == types.DatasetImportMethodUpload &&
		version.Status != types.DatasetVersionStateCompleteFailed &&
		version.Status != types.DatasetVersionStateAvailable {
		// Get version source to get storage path
		versionSource, err := vm.versionSourceRepo.GetByID(ctx, vm.db, version.SourceID)
		if err != nil {
			logger.Errorf("Failed to get version source: %v", err)
			return NewErrInternal(fmt.Errorf("failed to get version source: %w", err))
		}
		version.StoragePath = versionSource.FileStoragePath
	}
	return nil
}

func (vm *versionManager) ListVersionFiles(
	ctx context.Context,
	header *pbcommon.Header,
	datasetID types.UUID,
	versionID types.UUID,
	paging types.Paging,
	path string,
) (*[]api.FileInfo, int, error) {
	logger := trace.GetLogger(ctx)
	// Get dataset to check ownership
	dataset, err := vm.datasetRepo.GetByID(ctx, vm.db, datasetID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, 0, NewErrNotFound("dataset", datasetID.String())
		}
		return nil, 0, NewErrInternal(err)
	}

	// 权限检查
	// Check dataset ownership/permissions
	if err := CheckGetDatasetPermission(ctx, vm.db, header, dataset); err != nil {
		return nil, 0, err
	}

	// Get version to get path
	version, err := vm.versionRepo.GetByID(ctx, vm.db, versionID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, 0, NewErrNotFound("version", versionID.String())
		}
		return nil, 0, NewErrInternal(err)
	}
	logger.Debugf("ListVersionFiles called with datasetID=%s, versionID=%s, path=%s",
		datasetID.String(), versionID.String(), path)

	// Handle upload import method logic
	if err := vm.handleUploadImportMethod(ctx, version); err != nil {
		return nil, 0, err
	}

	files := make([]api.FileInfo, 0)
	total := 0

	if version.StoragePath != "" {
		// Call worker client to list files
		listFilesReq := vm.getListFilesRequest(version, path, paging)

		listFilesResp, err := workerclient.ListFilesWithProvider(
			ctx,
			header,
			datasetID.String(),
			versionID.String(),
			listFilesReq,
		)
		if err != nil {
			logger.Errorf("Failed to list files from worker: %v", err)
			return nil, 0, NewErrInternal(fmt.Errorf("failed to list files: %w", err))
		}

		// Convert worker client response to api.FileInfo format
		files = make([]api.FileInfo, len(listFilesResp.Files))
		for i, workerFile := range listFilesResp.Files {
			// Parse timestamps
			createdAt, err := time.Parse(time.RFC3339, workerFile.CreatedAt)
			if err != nil {
				createdAt = time.Now()
			}

			modifiedAt, err := time.Parse(time.RFC3339, workerFile.ModifiedAt)
			if err != nil {
				modifiedAt = time.Now()
			}

			files[i] = api.FileInfo{
				Name:       workerFile.Name,
				Size:       workerFile.Size,
				CreatedAt:  createdAt,
				ModifiedAt: modifiedAt,
				IsDir:      workerFile.Type == workerclient.FileTypeDirectory,
			}
		}

		total = listFilesResp.Total

		// Log the files we're returning for debugging
		logger.Debugf("Returning %d files from worker client, total count: %d", len(files), total)
		for i, file := range files {
			logger.Debugf("File[%d]: Name=%s, Size=%d, IsDir=%t", i, file.Name, file.Size, file.IsDir)
		}
	} else {
		logger.Debugf("Version %s has empty storage path, returning empty file list", versionID.String())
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
	userID := header.GetUser().GetId()
	mgmtMode := false
	if header.Context != nil {
		mgmtMode = header.Context.InManagementMode
	}
	if !mgmtMode && dataset.OwnerID != userID {
		return NewErrPermissionDenied("dataset", strconv.FormatInt(userID, 10))
	}
	// Check if dataset ownership matches header information
	if err := CheckDatasetOwnership(header, dataset); err != nil {
		return err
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
		return vm.handleDatasetError(ctx, datasetID, err)
	}

	// 检查版本是否被任务引用
	if !force {
		// 检查版本是否被任务引用
		for _, versionID := range versionIDs {
			hasReference, err := job.CheckVersionReference(
				ctx,
				header,
				datasetID.String(),
				versionID.String(),
				vm.jobManagerClient,
			)
			if err != nil {
				return nil, NewErrInternal(fmt.Errorf("failed to check version reference: %w", err))
			}
			if hasReference {
				return nil, NewErrVersionInUse(
					fmt.Sprintf("version %s is referenced by jobs and cannot be deleted", versionID.String()))
			}
		}
	}

	// Check if user has permission to delete this dataset
	if err := CheckDeleteDatasetPermission(ctx, vm.db, header, dataset); err != nil {
		return nil, err
	}

	if err := vm.checkUserPermissions(ctx, header, dataset, datasetID); err != nil {
		return nil, err
	}

	logger.Debugf("User %d has permission to delete dataset %s", header.GetUser().GetId(), datasetID.String())

	// Get all versions to verify they belong to the dataset and check their status
	versions, failures := vm.getAndValidateVersions(ctx, versionIDs, datasetID)

	// If there are failures, return them
	if len(failures) > 0 {
		logger.Warnf("Batch deletion encountered %d failures", len(failures))
		return &api.BatchDeletionResult{
			AllSuccess: false,
			Failures:   failures,
		}, nil
	}

	// Update all versions to deleting state in a batch
	if err := vm.UpdateVersionsToDeletingState(ctx, datasetID, versionIDs); err != nil {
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

	// Call the common function to handle async deletion
	if err := vm.HandleAsyncDeletion(ctx, header, versionsToDeleteFiles, versionsToDeleteLinks); err != nil {
		return nil, err
	}

	logger.Infof("Batch deletion preparation completed successfully for dataset %s", datasetID.String())
	return &api.BatchDeletionResult{
		AllSuccess: true,
		Failures:   []*api.DeleteFailureItem{},
	}, nil
}

// HandleAsyncDeletion handles asynchronous deletion of versions
func (vm *versionManager) HandleAsyncDeletion(
	ctx context.Context,
	header *pbcommon.Header,
	versionsToDeleteFiles []*api.DatasetVersion,
	versionsToDeleteLinks []*api.DatasetVersion,
) error {
	logger := trace.GetLogger(ctx)
	logger.Infof("Starting async deletion for %d versions (files: %d, links: %d)",
		len(versionsToDeleteFiles)+len(versionsToDeleteLinks),
		len(versionsToDeleteFiles),
		len(versionsToDeleteLinks))

	// Calculate total capacity for the params slice
	totalCapacity := len(versionsToDeleteFiles) + len(versionsToDeleteLinks)
	deleteParams := make([]workerclient.AsyncDeleteParam, 0, totalCapacity)

	// Handle versions that need file deletion (both files and soft links)
	for _, version := range versionsToDeleteFiles {
		// Get version source to get storage path
		var fileStoragePath string
		versionSource, err := vm.versionSourceRepo.GetByID(ctx, vm.db, version.SourceID)
		if err != nil {
			// If version source is not found, set empty path (not an error)
			if errors.Is(err, gorm.ErrRecordNotFound) {
				logger.Warnf("Version source not found for version %s, will use empty FilesDir", version.ID.String())
				fileStoragePath = ""
			} else {
				logger.Errorf("Failed to get version source for version %s: %v", version.ID.String(), err)
				return NewErrInternal(fmt.Errorf("failed to get version source: %w", err))
			}
		} else {
			fileStoragePath = versionSource.FileStoragePath
		}

		// Determine if this is a cached version
		isCache := version.ImportMethod == types.DatasetImportMethodUpload &&
			version.Status != types.DatasetVersionStateCompleteFailed &&
			version.Status != types.DatasetVersionStateAvailable

		// Create deletion parameter for file and soft link deletion
		param := workerclient.AsyncDeleteParam{
			DatasetID: version.DatasetID.String(),
			VersionID: version.ID.String(),
			FilesDir:  fileStoragePath,     // Include file storage path for versions that need file deletion
			SoftLink:  version.StoragePath, // Include soft link path if it exists
			IsCache:   isCache,             // Set cache flag based on version state
		}
		deleteParams = append(deleteParams, param)

		logger.Debugf("Added full deletion parameter for version %s: filesDir=%s, softLink=%s, isCache=%t",
			version.ID.String(), fileStoragePath, version.StoragePath, isCache)
	}

	// Handle versions that only need soft link deletion
	for _, version := range versionsToDeleteLinks {
		// Create deletion parameter for soft link only
		param := workerclient.AsyncDeleteParam{
			DatasetID: version.DatasetID.String(),
			VersionID: version.ID.String(),
			FilesDir:  "",                  // No file deletion needed
			SoftLink:  version.StoragePath, // Only delete the soft link
			IsCache:   false,               // Never a cache for link-only deletion
		}
		deleteParams = append(deleteParams, param)

		logger.Debugf("Added soft link deletion parameter for version %s: softLink=%s",
			version.ID.String(), version.StoragePath)
	}

	// Call worker to asynchronously delete files and links if there are any to delete
	if len(deleteParams) > 0 {
		logger.Infof("Initiating async deletion request with %d parameters", len(deleteParams))
		deleteReq := &workerclient.AsyncDeleteRequest{
			DeleteParams: deleteParams,
			CallbackPath: "/api/v2/dataset/delete/callback", // Set callback path for deletion notification
		}

		// Call worker service to delete files
		if err := workerclient.DeleteDatasetAsyncWithProvider(ctx, header, deleteReq); err != nil {
			logger.Errorf("Failed to initiate async deletion: %v", err)
			return NewErrInternal(fmt.Errorf("failed to initiate async deletion: %w", err))
		}
		logger.Debugf("Successfully initiated async deletion request")
	} else {
		logger.Infof("No versions require deletion")
	}

	return nil
}

// handleDatasetError handles errors when getting dataset
func (vm *versionManager) handleDatasetError(
	ctx context.Context,
	datasetID types.UUID,
	err error,
) (*api.BatchDeletionResult, error) {
	logger := trace.GetLogger(ctx)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		logger.Warnf("Dataset %s not found during batch deletion", datasetID.String())
		return nil, NewErrNotFound("dataset", datasetID.String())
	}
	logger.Errorf("Failed to get dataset %s: %v", datasetID.String(), err)
	return nil, NewErrInternal(err)
}

// checkUserPermissions checks if the user has permission to delete the dataset
func (vm *versionManager) checkUserPermissions(
	ctx context.Context,
	header *pbcommon.Header,
	dataset *api.Dataset,
	datasetID types.UUID,
) error {
	logger := trace.GetLogger(ctx)
	// 检查是否私人数据集
	userID := header.GetUser().GetId()
	mgmtMode := header.GetContext().InManagementMode

	if !mgmtMode && dataset.OwnerType == types.OwnerTypeUser && dataset.OwnerID != userID {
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
	versionIDs []types.UUID,
	datasetID types.UUID,
) ([]*api.DatasetVersion, []*api.DeleteFailureItem) {
	logger := trace.GetLogger(ctx)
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

		// Check if version is in quota pending state
		if version.Status == types.DatasetVersionStateInputQuotaPending ||
			version.Status == types.DatasetVersionStateQuotaPending {
			failures = append(failures, &api.DeleteFailureItem{
				ID:      versionID.String(),
				Message: fmt.Sprintf("version %s is in quota pending state, cannot delete", version.ID.String()),
			})
			logger.Warnf("version %s is in quota pending state, cannot delete", version.ID.String())
			continue
		}

		// For SAVE_AS import method, check if they are in final state
		if version.ImportMethod == types.DatasetImportMethodSaveAs {
			// SAVE_AS tasks should be in final state
			if !utils.IsSaveAsTaskInFinalState(version.Status) {
				failures = append(failures, &api.DeleteFailureItem{
					ID:      versionID.String(),
					Message: fmt.Sprintf("version %s SAVE_AS task is not in final state", version.ID.String()),
				})
				logger.Warnf("version %s SAVE_AS task is not in final state", version.ID.String())
				continue
			}
		}

		versions[i] = version
	}

	return versions, failures
}

// UpdateVersionsToDeletingState updates all versions to deleting state in a batch
func (vm *versionManager) UpdateVersionsToDeletingState(
	ctx context.Context,
	datasetID types.UUID,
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

		// Check and update dataset status
		if err := vm.checkAndUpdateDatasetStatus(ctx, tx, datasetID); err != nil {
			return err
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
	header *pbcommon.Header,
	datasetID types.UUID,
	paging types.Paging,
) (*[]DatasetVersionListItem, int, error) {
	// Get dataset from repository
	dataset, err := vm.datasetRepo.GetByID(ctx, vm.db, datasetID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, 0, NewErrNotFound("dataset", datasetID.String())
		}
		return nil, 0, NewErrInternal(err)
	}

	// 权限检查
	// Check dataset ownership/permissions
	if err := CheckGetDatasetPermission(ctx, vm.db, header, dataset); err != nil {
		return nil, 0, err
	}

	// 调用仓库层获取版本列表
	versions, total, err := vm.versionRepo.GetByDatasetID(
		ctx,
		vm.db,
		datasetID,
		paging,
	)
	if err != nil {
		return nil, 0, NewErrInternal(fmt.Errorf("failed to list versions: %w", err))
	}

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
	header *pbcommon.Header,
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

	// Extract unique dataset IDs from versions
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

	// Get datasets using batch get method for better performance
	datasets, err := vm.datasetRepo.BatchGet(ctx, vm.db, datasetIDs)
	if err != nil {
		// Check if any dataset was not found
		if errors.Is(err, gorm.ErrRecordNotFound) {
			// In batch get, we might not know which specific dataset was not found
			// We'll return a generic not found error
			return nil, NewErrNotFound("dataset", "one or more datasets not found")
		}
		return nil, NewErrInternal(fmt.Errorf("failed to batch get datasets: %w", err))
	}

	err = CheckBatchGetDatasetsPermissions(
		ctx,
		vm.db,
		header,
		datasets,
	)
	if err != nil {
		return nil, err
	}
	return versions, nil
}

// handleManualUploadImportMethod handles the manual upload import method logic
func (vm *versionManager) handleManualUploadImportMethod(version *api.DatasetVersion) error {
	// For manual_upload import method, apply special logic
	if version.ImportMethod == types.DatasetImportMethodManualUpload {
		switch version.Status {
		case types.DatasetVersionStateCalculating, types.DatasetVersionStateQuotaPending:
			// If version status is calculating or quota pending, do not allow completion
			return NewErrValidation(
				"version_status",
				"version is in calculating or quota pending state, cannot complete",
			)
		case types.DatasetVersionStateCalculated:
			// If version status is calculated, mark as available
			return nil // We'll handle this in the main function
		default:
			// For other statuses, return early as no worker processing is needed
			return NewErrValidation("version_status", "version does not require completion")
		}
	}
	return nil
}

// updateVersionAndDatasetToAvailable updates both a version and its associated dataset to available status
// using a transaction to ensure consistency
func (vm *versionManager) updateVersionAndDatasetToAvailable(ctx context.Context, version *api.DatasetVersion) error {
	// Use a transaction to ensure consistency between version and dataset updates
	return vm.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return vm.updateVersionAndDatasetToAvailableWithTx(ctx, tx, version)
	})
}

// updateVersionAndDatasetToAvailableWithTx updates both a version and its associated dataset to available status
// using an existing transaction
func (vm *versionManager) updateVersionAndDatasetToAvailableWithTx(
	ctx context.Context,
	tx *gorm.DB,
	version *api.DatasetVersion,
) error {
	// Update version to available status
	version.Status = types.DatasetVersionStateAvailable
	availableAt := time.Now()
	version.AvailableAt = &availableAt
	if err := vm.versionRepo.Update(ctx, tx, version); err != nil {
		return NewErrInternal(fmt.Errorf("failed to update version status to available: %w", err))
	}

	// Get the dataset associated with this version
	dataset, err := vm.datasetRepo.GetByID(ctx, tx, version.DatasetID)
	if err != nil {
		// If we can't get the dataset, return an error
		return NewErrInternal(fmt.Errorf(
			"failed to get dataset %s for version %s when updating to available: %w",
			version.DatasetID.String(), version.ID.String(), err,
		))
	}

	// Check if dataset is already available
	if dataset.AvailableAt != nil {
		// Dataset is already available, no need to update
		return nil
	}

	// Update dataset to available status
	dataset.AvailableAt = &availableAt
	dataset.Status = types.DatasetStateAvailable
	if err := vm.datasetRepo.Update(ctx, tx, dataset); err != nil {
		return NewErrInternal(fmt.Errorf("failed to update dataset %s to available status: %w",
			version.DatasetID.String(), err))
	}

	return nil
}

// checkVersionOwnershipAndFinalState validates ownership and checks if version is in final state
func (vm *versionManager) checkVersionOwnershipAndFinalState(
	ctx context.Context,
	header *pbcommon.Header,
	dataset *api.Dataset,
	version *api.DatasetVersion,
	datasetID types.UUID,
) error {
	logger := trace.GetLogger(ctx)

	// 权限检查
	if dataset.OwnerID != header.GetUser().Id {
		logger.Errorf("you are not allowed to get version files owned by others")
		return NewErrPermissionDenied("dataset", datasetID.String())
	}

	// Check if version is deleting
	if version.Status == types.DatasetVersionStateDeleting {
		return NewErrValidation("version_status", fmt.Sprintf("version is deleting: %s", version.Status))
	}

	// Check if version is already in final state
	if vm.isVersionInFinalState(version) {
		return nil
	}

	return nil
}

// handleManualUploadVersion handles manual upload versions and returns true if processing is complete
func (vm *versionManager) handleManualUploadVersion(
	ctx context.Context,
	version *api.DatasetVersion,
	versionID types.UUID,
) (bool, error) {
	logger := trace.GetLogger(ctx)

	// Handle manual upload import method
	if err := vm.handleManualUploadImportMethod(version); err != nil {
		return false, err
	}

	// Special case for calculated status with manual upload
	if version.ImportMethod == types.DatasetImportMethodManualUpload &&
		version.Status == types.DatasetVersionStateCalculated {
		if err := vm.updateVersionAndDatasetToAvailable(ctx, version); err != nil {
			return false, err
		}
		logger.Infof("Successfully updated version %s status from calculated to available", versionID.String())
		return true, nil
	}

	// For manual upload that doesn't need processing
	if version.ImportMethod == types.DatasetImportMethodManualUpload {
		logger.Infof("Version %s uses manual_upload import method, skipping worker processing", versionID.String())
		return true, nil
	}

	return false, nil
}

// completeVersionWithWorker handles the worker-based version completion process
func (vm *versionManager) completeVersionWithWorker(
	ctx context.Context,
	header *pbcommon.Header,
	dataset *api.Dataset,
	version *api.DatasetVersion,
	datasetID, versionID types.UUID,
) error {
	// Set version status to completing
	if err := vm.setVersionStatusToCompleting(ctx, version); err != nil {
		return err
	}

	// Get the version source to get the source storage path
	versionSource, err := vm.versionSourceRepo.GetByID(ctx, vm.db, version.SourceID)
	if err != nil {
		return NewErrInternal(fmt.Errorf("failed to get version source: %w", err))
	}

	// If version.StoragePath is empty, generate a soft link path
	if version.StoragePath == "" {
		userID := header.GetUser().GetId()
		softLinkPath := utils.GenerateSoftLinkPath(
			dataset.OrganizationID,
			dataset.ProjectID,
			userID,
			datasetID,
			versionID,
		)
		version.StoragePath = softLinkPath
	}

	// Create the complete upload request
	completeUploadReq := &workerclient.CompleteUploadRequest{
		SourceStoragePath: versionSource.FileStoragePath,
		SourceID:          version.SourceID.String(),
		SoftLinkPath:      version.StoragePath,
		// 根据importmethod，worker决定拼接路径的前缀
		ImportMethod: string(version.ImportMethod),
	}

	// Call worker to handle completion
	result, err := workerclient.CompleteUploadWithProvider(
		ctx,
		header,
		datasetID.String(),
		versionID.String(),
		completeUploadReq,
	)
	if err != nil {
		return vm.handleWorkerCompletionFailure(ctx, version, err)
	}

	// Update version information in a transaction
	if err := vm.updateVersionInfoInTransaction(ctx, version, result); err != nil {
		return err
	}

	// Try to execute quota deduction and status update first
	logger := trace.GetLogger(ctx)
	logger.Infof("Attempting quota deduction and status update for version %s", version.ID.String())
	syncErr := vm.handleQuotaDeduction(ctx, dataset, version, result.TotalSize, true, false)

	if syncErr == nil {
		logger.Infof("Quota deduction and status update completed successfully for version %s", version.ID.String())
		return nil
	}

	logger.Warnf(
		"Quota deduction failed for version %s, falling back to retry handler: %v",
		version.ID.String(),
		syncErr,
	)

	// Create a new context with trace info for the async task to avoid context cancellation issues
	traceInfo, _ := trace.GetTraceInfo(ctx)
	asyncCtx := trace.SetTraceInfo(context.Background(), traceInfo.ID, traceInfo.User)

	retryhandler.AddReq(retryhandler.Apply(
		func() error {
			return vm.handleAsyncQuotaDeduction(asyncCtx, dataset, version, result.TotalSize, true, false)
		},
		retryhandler.Key(fmt.Sprintf("complete-version-quota-%s", version.ID.String())),
		retryhandler.Type(retryhandler.StorageRetryType),
		retryhandler.Attempts(0),
	))

	// Return error indicating that quota processing is in progress
	return NewErrInternalWithMessage(
		"service unavailable temporarily, background retry in progress, please check back later",
	)
}

// handleQuotaDeduction handles quota deduction and status update
func (vm *versionManager) handleQuotaDeduction(
	ctx context.Context,
	dataset *api.Dataset,
	version *api.DatasetVersion,
	totalSize int64,
	enforce bool,
	precheck bool,
) error {
	// Deduct storage quota
	if err := qmclient.DeductStorageQuota(ctx, dataset, version, totalSize, vm.quotaClient, enforce, precheck); err != nil {
		return fmt.Errorf("failed to deduct storage quota: %w", err)
	}

	// Update version status based on result size
	if totalSize > 0 {
		if err := vm.updateVersionAndDatasetToAvailable(ctx, version); err != nil {
			return fmt.Errorf("failed to update version to available: %w", err)
		}
	} else {
		version.Status = types.DatasetVersionStateCompleteFailed
		if err := vm.versionRepo.Update(ctx, vm.db, version); err != nil {
			return fmt.Errorf("failed to update version to complete failed: %w", err)
		}
	}
	return nil
}

// handleAsyncQuotaDeduction handles the asynchronous quota deduction and status update
func (vm *versionManager) handleAsyncQuotaDeduction(
	ctx context.Context,
	dataset *api.Dataset,
	version *api.DatasetVersion,
	totalSize int64,
	enforce bool,
	precheck bool,
) error {
	logger := trace.GetLogger(ctx)
	logger.Infof("Attempting quota deduction and status update for version %s", version.ID.String())

	// Deduct storage quota
	if err := qmclient.DeductStorageQuota(ctx, dataset, version, totalSize, vm.quotaClient, enforce, precheck); err != nil {
		logger.Errorf("Quota deduction failed for version %s: %v", version.ID.String(), err)
		return err
	}

	// Update version status based on result size
	//nolint:nestif // Complexity is acceptable here
	if totalSize > 0 {
		// Update both version and dataset to available status using a common function
		if err := vm.updateVersionAndDatasetToAvailable(ctx, version); err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				logger.Warnf(
					"Version %s or dataset not found when updating to available, stopping retry",
					version.ID.String(),
				)
				return nil
			}
			logger.Errorf("Failed to update version %s to available: %v", version.ID.String(), err)
			return err
		}
	} else {
		version.Status = types.DatasetVersionStateCompleteFailed
		if err := vm.versionRepo.Update(ctx, vm.db, version); err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				logger.Warnf("Version %s not found when updating to failed, stopping retry", version.ID.String())
				return nil
			}
			logger.Errorf("Failed to update version %s to complete failed: %v", version.ID.String(), err)
			return err
		}
	}

	logger.Infof("Quota deduction and status update completed successfully for version %s", version.ID.String())
	return nil
}

// VersionComplete completes the version upload process
func (vm *versionManager) VersionComplete(
	ctx context.Context,
	header *pbcommon.Header,
	datasetID types.UUID,
	versionID types.UUID,
) error {
	logger := trace.GetLogger(ctx)
	logger.Infof("Starting version complete for dataset %s with version %s", datasetID.String(), versionID.String())

	// Get dataset and version with ownership validation
	dataset, version, err := vm.getDatasetAndVersion(ctx, header, datasetID, versionID)
	if err != nil {
		return err
	}

	// Check ownership and final state
	if err := vm.checkVersionOwnershipAndFinalState(ctx, header, dataset, version, datasetID); err != nil {
		return err
	}

	// Handle manual upload versions
	complete, err := vm.handleManualUploadVersion(ctx, version, versionID)
	if complete {
		return err
	}

	// Check file size before completion
	currentSize, err := vm.getVersionSourceFileSize(ctx, header, version.SourceID)
	if err != nil {
		return fmt.Errorf("failed to get version source file size: %w", err)
	}
	if currentSize == 0 {
		return NewErrValidation("file_size", "file size is 0, cannot complete version")
	}

	// Complete version with worker
	return vm.completeVersionWithWorker(ctx, header, dataset, version, datasetID, versionID)
}

// VersionUpdateStatus updates the version status to calculating
func (vm *versionManager) VersionUpdateStatus(
	ctx context.Context,
	_ *pbcommon.Header,
	datasetID types.UUID,
	versionID types.UUID,
) error {
	logger := trace.GetLogger(ctx)
	logger.Infof(
		"Updating version status to calculating for dataset %s with version %s",
		datasetID.String(),
		versionID.String(),
	)

	return vm.db.Transaction(func(tx *gorm.DB) error {
		// Get dataset to check ownership and permissions
		_, err := vm.datasetRepo.GetByID(ctx, tx, datasetID)
		if err != nil {
			return NewErrNotFound("dataset", datasetID.String())
		}

		// Get version with lock
		txWithLock := tx.Clauses(clause.Locking{Strength: "UPDATE"})
		version, err := vm.versionRepo.GetByID(ctx, txWithLock, versionID)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return NewErrNotFound("version", versionID.String())
			}
			return NewErrInternal(fmt.Errorf("failed to get version: %w", err))
		}

		// Verify that the version belongs to the dataset
		if version.DatasetID != datasetID {
			return NewErrValidation("version", "version does not belong to the specified dataset")
		}

		// Check status - if AVAILABLE or DELETING, return immediately
		if version.Status == types.DatasetVersionStateAvailable || version.Status == types.DatasetVersionStateDeleting {
			logger.Infof("Version status is %s, skipping update", version.Status)
			return nil
		}

		// Update version status
		// If status is PRE_CALCULATED, update to EMPTY (for failover/retry)
		// Otherwise update to CALCULATING (normal flow)
		if version.Status == types.DatasetVersionStatePreCalculated {
			version.Status = types.DatasetVersionStateEmpty
		} else {
			version.Status = types.DatasetVersionStateCalculating
		}

		if err := vm.versionRepo.Update(ctx, tx, version); err != nil {
			return NewErrInternal(fmt.Errorf("failed to update version status: %w", err))
		}

		logger.Infof("Successfully updated version %s status to %s", versionID.String(), version.Status)
		return nil
	})
}

// GetVersionsByStatus 根据状态获取版本列表（内部接口，worker调用）
func (vm *versionManager) GetVersionsByStatus(
	ctx context.Context,
	statuses []types.DatasetVersionState,
) ([]*api.VersionWithFormat, error) {
	logger := trace.GetLogger(ctx)
	logger.Infof("Getting versions by statuses: %v", statuses)

	// Query versions from repository
	versions, err := vm.versionRepo.GetVersionsByStatusesAndImportMethods(ctx, vm.db, statuses)
	if err != nil {
		return nil, NewErrInternal(fmt.Errorf("failed to get versions by status: %w", err))
	}

	logger.Infof("Found %d versions matching the statuses", len(versions))
	return versions, nil
}

// BatchGetDatasetVersionInfo 批量获取数据集版本信息（内部接口）
func (vm *versionManager) BatchGetDatasetVersionInfo(
	ctx context.Context,
	header *pbcommon.Header,
	datasetIDs []types.UUID,
	versionIDs []types.UUID,
	userID int64,
	mgmtMode bool,
) ([]*DatasetVersionInfoItem, error) {
	logger := trace.GetLogger(ctx)
	logger.Infof(
		"BatchGetDatasetVersionInfo: processing %d items for user %d, mgmtMode=%v",
		len(datasetIDs),
		userID,
		mgmtMode,
	)

	results := make([]*DatasetVersionInfoItem, 0, len(datasetIDs))

	for i := range datasetIDs {
		datasetID := datasetIDs[i]
		versionID := versionIDs[i]

		// Get dataset
		dataset, err := vm.datasetRepo.GetByID(ctx, vm.db, datasetID)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, NewErrNotFound("dataset", datasetID.String())
			}
			return nil, NewErrInternal(fmt.Errorf("failed to get dataset: %w", err))
		}

		// Check ownership in normal mode
		serviceUserID := commonapi.BuildInUserIDMap[commonapi.ServiceTokenUserName]

		if !mgmtMode && userID != serviceUserID {
			if dataset.OwnerType == types.OwnerTypeUser && dataset.OwnerID != userID {
				return nil, NewErrPermissionDenied("user is not the owner of dataset", datasetID.String())
			}

			// Check project view permission
			if err := CheckGetDatasetPermission(ctx, vm.db, header, dataset); err != nil {
				return nil, err
			}
		}

		// Get version
		version, err := vm.versionRepo.GetByID(ctx, vm.db, versionID)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, NewErrNotFound("version", versionID.String())
			}
			return nil, NewErrInternal(fmt.Errorf("failed to get version: %w", err))
		}

		// Verify version belongs to dataset
		if version.DatasetID != datasetID {
			return nil, NewErrValidation("version", "version does not belong to the specified dataset")
		}

		// Add to results
		results = append(results, &DatasetVersionInfoItem{
			DatasetID:      datasetID,
			DatasetName:    dataset.Name,
			VersionID:      versionID,
			VersionName:    version.Name,
			Status:         version.Status,
			CreatorID:      dataset.CreatorID,
			OrganizationID: dataset.OrganizationID,
			ProjectID:      dataset.ProjectID,
		})
	}

	logger.Infof("Successfully retrieved %d dataset version info items", len(results))
	return results, nil
}

// getDatasetAndVersion retrieves dataset and version with ownership validation
func (vm *versionManager) getDatasetAndVersion(
	ctx context.Context,
	_ *pbcommon.Header,
	datasetID types.UUID,
	versionID types.UUID,
) (*api.Dataset, *api.DatasetVersion, error) {
	// Get dataset to check ownership and permissions
	dataset, err := vm.datasetRepo.GetByID(ctx, vm.db, datasetID)
	if err != nil {
		return nil, nil, NewErrNotFound("dataset", datasetID.String())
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

// isVersionInFinalState checks if the version is already in a final state
func (vm *versionManager) isVersionInFinalState(version *api.DatasetVersion) bool {
	return version.Status == types.DatasetVersionStateAvailable ||
		version.Status == types.DatasetVersionStateCompleteFailed
}

// setVersionStatusToCompleting sets the version status to completing
func (vm *versionManager) setVersionStatusToCompleting(
	ctx context.Context,
	version *api.DatasetVersion,
) error {
	version.Status = types.DatasetVersionStateCompleting
	if err := vm.versionRepo.Update(ctx, vm.db, version); err != nil {
		return NewErrInternal(fmt.Errorf("failed to update version status to completing: %w", err))
	}

	return nil
}

// handleWorkerCompletionFailure handles failures during worker completion
func (vm *versionManager) handleWorkerCompletionFailure(
	ctx context.Context,
	version *api.DatasetVersion,
	err error,
) error {
	logger := trace.GetLogger(ctx)
	logger.Errorf("Worker completion failed for version %s: %v", version.ID.String(), err)

	// Update version status to complete failed
	version.Status = types.DatasetVersionStateCompleteFailed
	if err := vm.versionRepo.Update(ctx, vm.db, version); err != nil {
		return NewErrInternal(fmt.Errorf("failed to update version status to complete failed: %w", err))
	}

	return NewErrInternal(err)
}

// updateVersionInfoInTransaction updates version information in a transaction
func (vm *versionManager) updateVersionInfoInTransaction(
	ctx context.Context,
	version *api.DatasetVersion,
	result *workerclient.CompleteUploadResponse,
) error {
	logger := trace.GetLogger(ctx)

	// Use transaction to ensure data consistency
	if err := vm.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Update version information
		version.TotalSizeBytes = &result.TotalSize
		version.Status = types.DatasetVersionStateQuotaPending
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
			"Transaction failed after successful worker completion. StoragePath was: %s, Error: %v",
			result.StoragePath,
			err,
		)
		return NewErrInternal(err)
	}

	return nil
}

// DeleteTempFiles 删除临时文件
func (vm *versionManager) DeleteTempFiles(
	ctx context.Context,
	header *pbcommon.Header,
	datasetID types.UUID,
	versionID types.UUID,
	fileNames []string,
	deleteAllFiles bool,
) (*TempFileDeletionResult, error) {
	logger := trace.GetLogger(ctx)
	_ = deleteAllFiles
	// Check dataset to verify ownership
	dataset, err := vm.datasetRepo.GetByID(ctx, vm.db, datasetID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, NewErrNotFound("dataset", datasetID.String())
		}
		return nil, NewErrInternal(err)
	}

	// Check user permissions
	// Check if user has permission to delete this dataset
	if err := CheckDeleteDatasetPermission(ctx, vm.db, header, dataset); err != nil {
		return nil, err
	}

	if err := vm.checkUserPermissions(ctx, header, dataset, datasetID); err != nil {
		return nil, err
	}

	logger.Debugf("User %d has permission to delete dataset %s", header.GetUser().GetId(), datasetID.String())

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

	// Get version source to get the storage path
	versionSource, err := vm.versionSourceRepo.GetByID(ctx, vm.db, version.SourceID)
	if err != nil {
		return nil, NewErrInternal(fmt.Errorf("failed to get version source: %w", err))
	}

	// Prepare the request for the worker client
	workerReq := &workerclient.DeleteFilesRequest{
		FileNames:   fileNames,
		StoragePath: versionSource.FileStoragePath,
	}

	// Call worker to delete files
	workerResult, err := workerclient.DeleteFilesWithProvider(
		ctx,
		header,
		datasetID.String(),
		versionID.String(),
		workerReq,
	)
	if err != nil {
		return nil, NewErrInternal(err)
	}

	// Convert worker result to our expected format
	failures := make([]*DeleteFailedFile, len(workerResult.Failures))
	for i, failure := range workerResult.Failures {
		failures[i] = &DeleteFailedFile{
			FileName: failure.Name,
			Message:  failure.Error,
		}
	}

	result := &TempFileDeletionResult{
		AllSuccess: workerResult.Status == workerclient.StatusSuccess,
		Failures:   failures,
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
	logger := trace.GetLogger(ctx)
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

	// Check version status
	if version.Status == types.DatasetVersionStateDeleting ||
		version.Status == types.DatasetVersionStateAvailable ||
		version.Status == types.DatasetVersionStateCompleteFailed {
		return false, NewErrValidation("version_status",
			fmt.Sprintf("cannot upload files to version in %s status", version.Status))
	}

	currentSize, err := vm.getVersionSourceFileSize(ctx, header, version.SourceID)
	if err != nil {
		return false, fmt.Errorf("failed to get version source file size: %w", err)
	}
	totalSize := currentSize + fileSize
	logger.Infof(
		"Calculated sizes - currentSize: %d bytes, fileSize: %d bytes, totalSize: %d bytes",
		currentSize,
		fileSize,
		totalSize,
	)
	quotaCheckSuccess, err := qmclient.QuotaCheck(
		ctx,
		header,
		version.ID,
		totalSize,
		userID,
		dataset.ProjectID.String(),
		vm.quotaClient,
	)
	if err != nil {
		return false, fmt.Errorf("quota check failed: %w", err)
	}
	if !quotaCheckSuccess {
		return false, NewErrValidation(
			"quota",
			fmt.Sprintf("insufficient storage quota: required %d bytes, current size %d bytes, new file size %d bytes",
				totalSize, currentSize, fileSize),
		)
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

	// Check permissions
	if err := vm.checkShareVersionPermissions(ctx, header, originalDataset); err != nil {
		return nil, err
	}

	// Validate version status
	if err := vm.validateVersionStatusForSharing(originalVersion); err != nil {
		return nil, err
	}

	// Create new dataset and version
	newDataset := vm.createSharedDataset(originalDataset, options)
	newVersion := vm.createSharedVersion(originalVersion, options)

	// Create data directories
	sourceID := originalVersion.SourceID
	createDirResp, err := vm.CreateDataDirectories(
		ctx,
		header,
		newDataset.ID,
		newVersion.ID,
		sourceID,
		options.ScopeType,
	)
	if err != nil {
		return nil, err
	}

	// Create dataset and version in database
	if err := vm.createDatasetAndVersionInDB(ctx, newDataset, newVersion, createDirResp, sourceID); err != nil {
		log.Errorf("Transaction failed when sharing version: %v", err)
		vm.CleanupDirectories(ctx, header, "", createDirResp.SoftLinkPath)
		return nil, err
	}

	// Handle quota deduction
	if err := vm.HandleShareVersionQuotaDeduction(
		ctx, newDataset, newVersion, originalVersion, header, createDirResp, false, false,
	); err != nil {
		return nil, err
	}

	// Update to available state
	if err := vm.UpdateToAvailableState(ctx, newDataset, newVersion); err != nil {
		log.Errorf("Transaction failed when updating dataset and version to AVAILABLE: %v", err)
		return nil, err
	}

	return &ShareVersionResult{
		NewDatasetID: newDataset.ID,
		NewVersionID: newVersion.ID,
	}, nil
}

// checkShareVersionPermissions checks if the user has permission to share the version
func (vm *versionManager) checkShareVersionPermissions(
	ctx context.Context,
	header *pbcommon.Header,
	originalDataset *api.Dataset,
) error {
	// Check permission based on header information
	userID := header.GetUser().GetId()
	_ = ctx
	mgmtMode := false
	if header.Context != nil {
		mgmtMode = header.Context.InManagementMode
	}

	// Check if user has permission to update this dataset
	// The user must be the owner of the dataset
	if !mgmtMode && originalDataset.OwnerID != userID {
		return NewErrPermissionDenied("dataset", strconv.FormatInt(userID, 10))
	}
	// Check if dataset ownership matches header information
	if err := CheckDatasetOwnership(header, originalDataset); err != nil {
		return err
	}

	return nil
}

// validateVersionStatusForSharing validates that the version is in a state that allows sharing
func (vm *versionManager) validateVersionStatusForSharing(originalVersion *api.DatasetVersion) error {
	// 非可用状态版本不允许分享
	if originalVersion.Status != types.DatasetVersionStateAvailable {
		return NewErrValidation("version", "version status is not available")
	}
	return nil
}

// createDatasetAndVersionInDB creates the dataset and version records in the database
func (vm *versionManager) createDatasetAndVersionInDB(
	ctx context.Context,
	newDataset *api.Dataset,
	newVersion *api.DatasetVersion,
	createDirResp *workerclient.CreateDirectoryResult,
	sourceID types.UUID,
) error {
	log := trace.GetLogger(ctx)
	// Use transaction to ensure data consistency, status to be QuotaPending
	err := vm.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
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
		newVersion.StoragePath = createDirResp.SoftLinkPath
		newVersion.SourceID = sourceID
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
	return err
}

// HandleShareVersionQuotaDeduction handles quota deduction for the shared version
func (vm *versionManager) HandleShareVersionQuotaDeduction(
	ctx context.Context,
	newDataset *api.Dataset,
	newVersion *api.DatasetVersion,
	originalVersion *api.DatasetVersion,
	header *pbcommon.Header,
	createDirResp *workerclient.CreateDirectoryResult,
	enforce bool,
	precheck bool,
) error {
	log := trace.GetLogger(ctx)
	// Call quotamanager to deduct quota for the shared version
	if err := qmclient.DeductStorageQuota(
		ctx, newDataset, newVersion, *originalVersion.TotalSizeBytes, vm.quotaClient, enforce, precheck,
	); err != nil {
		log.Errorf("Failed to deduct storage quota for shared version: %v", err)
		vm.cleanupDBAndDirectories(
			ctx,
			header,
			newVersion,
			newDataset.ID,
			"",
			createDirResp.SoftLinkPath,
		)
		return err
	}
	return nil
}

// UpdateToAvailableState updates the dataset and version to available state
func (vm *versionManager) UpdateToAvailableState(
	ctx context.Context,
	newDataset *api.Dataset,
	newVersion *api.DatasetVersion,
) error {
	log := trace.GetLogger(ctx)
	// TODO: wy add retry
	// Update dataset and version to available state after successful quota deduction in a transaction
	err := vm.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Update version status with lock checking for QuotaPending
		if err := vm.versionRepo.UpdateVersionStatusWithLock(ctx, tx, newVersion.ID, types.DatasetVersionStateQuotaPending, types.DatasetVersionStateAvailable); err != nil {
			log.Errorf("Failed to update version status to AVAILABLE with lock: %v", err)
			return NewErrInternal(fmt.Errorf("failed to update version status with lock: %w", err))
		}

		// Update dataset  to available state
		availableAt := time.Now()
		newDataset.AvailableAt = &availableAt
		newDataset.Status = types.DatasetStateAvailable
		newVersion.AvailableAt = &availableAt
		newVersion.Status = types.DatasetVersionStateAvailable

		// Update dataset in database
		if err := vm.datasetRepo.Update(ctx, tx, newDataset); err != nil {
			log.Errorf("Failed to update dataset status to AVAILABLE: %v", err)
			return NewErrInternal(fmt.Errorf("failed to update dataset status: %w", err))
		}

		return nil
	})
	return err
}

// cleanupVersionAndDirectories cleans up version record and directories when quota deduction fails
func (vm *versionManager) cleanupDBAndDirectories(
	ctx context.Context,
	header *pbcommon.Header,
	version *api.DatasetVersion,
	datasetID types.UUID,
	dataPath string,
	softLinkPath string,
) {
	log := trace.GetLogger(ctx)

	// Execute database deletions within a single transaction to ensure atomicity
	err := vm.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Delete dataset from database
		if deleteErr := vm.datasetRepo.Delete(ctx, tx, datasetID); deleteErr != nil {
			log.Errorf("Failed to delete dataset after quota deduction failure: %v", deleteErr)
			return deleteErr
		}

		// Delete version from database
		if deleteErr := vm.versionRepo.Delete(ctx, tx, version.ID); deleteErr != nil {
			log.Errorf("Failed to delete version after quota deduction failure: %v", deleteErr)
			return deleteErr
		}

		if deleteErr := vm.versionSourceRepo.Delete(ctx, tx, version.SourceID); deleteErr != nil {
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
	vm.CleanupDirectories(ctx, header, dataPath, softLinkPath)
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
		BaseModel: types.BaseModel{
			ID:        types.NewUUID(),
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
		},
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
		Tags:           options.Tags,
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
		// 获取作用域的祖先组织单元，组织ID是新的项目的上级组织ID
		org, _ := internalapi.GetAncestorOrgUnits(vm.db, &internalapi.OrgUnit{
			ID:   types.MustParseUUID(options.ScopeID),
			Type: types.OwnerTypeStringMap[options.ScopeType],
		})
		newDataset.OrganizationID = org[0].ID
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
		BaseModel: types.BaseModel{
			ID:        types.NewUUID(),
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
		},
		Name:           options.VersionName,
		Description:    originalVersion.Description,
		InputSizeBytes: originalVersion.InputSizeBytes,
		TotalSizeBytes: originalVersion.TotalSizeBytes,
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

// FileSizeCallback handles the file size statistics callback from worker
// Updates version status to QuotaPending, then calls quotamanager to deduct quota
func (vm *versionManager) FileSizeCallback(
	ctx context.Context,
	request *FileSizeCallbackRequest,
) error {
	logger := trace.GetLogger(ctx)

	datasetID := request.DatasetID
	versionID := request.VersionID
	importMethod := request.Type

	logger.Infof("Handling file size callback for dataset %s, version %s, type %s, total size %d",
		datasetID.String(), versionID.String(), importMethod, request.TotalSize)

	// Check if the request status indicates an error
	if request.Status == workerclient.StatusError {
		return vm.handleFileSizeCallbackError(ctx, request)
	}

	return vm.handleFileSizeCallbackSuccess(ctx, request)
}

// handleFileSizeCallbackError handles the error case for file size callback
func (vm *versionManager) handleFileSizeCallbackError(
	ctx context.Context,
	request *FileSizeCallbackRequest,
) error {
	logger := trace.GetLogger(ctx)
	logger.Errorf("File size callback received error status for dataset %s, version %s: %s",
		request.DatasetID.String(), request.VersionID.String(), request.Error)

	// Get version to update status
	version, err := vm.versionRepo.GetByID(ctx, vm.db, request.VersionID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return NewErrNotFound("version", request.VersionID.String())
		}
		return NewErrInternal(fmt.Errorf("failed to get version: %w", err))
	}

	// Update version status to CalculateFailed
	version.Status = types.DatasetVersionStateCalculateFailed
	if err := vm.versionRepo.Update(ctx, vm.db, version); err != nil {
		return NewErrInternal(err)
	}

	logger.Infof(
		"Updated version %s status to CalculateFailed due to error in file size callback",
		request.VersionID.String(),
	)
	return nil
}

// handleFileSizeCallbackSuccess handles the success case for file size callback
func (vm *versionManager) handleFileSizeCallbackSuccess(
	ctx context.Context,
	request *FileSizeCallbackRequest,
) error {
	logger := trace.GetLogger(ctx)

	// Get version to update status
	version, err := vm.versionRepo.GetByID(ctx, vm.db, request.VersionID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return NewErrNotFound("version", request.VersionID.String())
		}
		return NewErrInternal(fmt.Errorf("failed to get version: %w", err))
	}

	// Verify that the version belongs to the dataset
	if version.DatasetID != request.DatasetID {
		return NewErrValidation("version", "version does not belong to the specified dataset")
	}

	// Update version size and status to QuotaPending
	version.TotalSizeBytes = &request.TotalSize
	version.Status = types.DatasetVersionStateQuotaPending
	version.StoragePath = request.StoragePath
	if err := vm.versionRepo.Update(ctx, vm.db, version); err != nil {
		return NewErrInternal(err)
	}

	// Get the dataset to determine ownership type for quota deduction
	dataset, err := vm.datasetRepo.GetByID(ctx, vm.db, request.DatasetID)
	if err != nil {
		return NewErrInternal(fmt.Errorf("failed to get dataset: %w", err))
	}

	// Try to execute quota deduction and status update synchronously first
	logger.Infof("Attempting quota deduction and status update for version %s", version.ID.String())
	syncErr := vm.HandleQuotaDeductionForCallback(ctx, dataset, version, request.TotalSize, request.Type, true, false)

	if syncErr == nil {
		logger.Infof(
			"Quota deduction and status update completed successfully for version %s",
			version.ID.String(),
		)
		return nil
	}

	logger.Warnf(
		"Quota deduction failed for version %s, falling back to retry handler: %v",
		version.ID.String(),
		syncErr,
	)

	// Create a new context with trace info for the async task to avoid context cancellation issues
	traceInfo, _ := trace.GetTraceInfo(ctx)
	asyncCtx := trace.SetTraceInfo(context.Background(), traceInfo.ID, traceInfo.User)

	// Register retry handler for quota deduction
	vm.RegisterQuotaDeductionRetry(asyncCtx, dataset, version, request.TotalSize, request.Type, true, false)

	logger.Infof("File size callback processed (quota deduction scheduled) for dataset %s, version %s",
		request.DatasetID.String(), request.VersionID.String())

	return nil
}

// HandleQuotaDeductionForCallback handles quota deduction and status update for callback
func (vm *versionManager) HandleQuotaDeductionForCallback(
	ctx context.Context,
	dataset *api.Dataset,
	version *api.DatasetVersion,
	totalSize int64,
	importMethod types.DatasetImportMethod,
	enforce bool,
	precheck bool,
) error {
	// Deduct storage quota
	if err := qmclient.DeductStorageQuota(ctx, dataset, version, totalSize, vm.quotaClient, enforce, precheck); err != nil {
		return fmt.Errorf("failed to deduct storage quota: %w", err)
	}

	finalStatus := determineFinalStatus(importMethod, totalSize)

	// Use transaction to ensure data consistency and handle concurrency
	err := vm.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Lock the row to check current status
		var currentStatus types.DatasetVersionState
		if err := tx.Model(&api.DatasetVersion{}).
			Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ?", version.ID).
			Select("status").
			Scan(&currentStatus).Error; err != nil {
			return err
		}

		// Check if status allows update
		if currentStatus == types.DatasetVersionStateDeleting ||
			currentStatus == types.DatasetVersionStateAvailable {
			trace.GetLogger(ctx).Warnf("Version %s is in state %s, skipping update to %s",
				version.ID.String(), currentStatus, finalStatus)
			return nil
		}

		// Update status
		version.Status = finalStatus
		return vm.versionRepo.Update(ctx, tx, version)
	})
	if err != nil {
		return fmt.Errorf("failed to update version status to %s: %w", finalStatus, err)
	}
	return nil
}

func (vm *versionManager) RegisterQuotaDeductionRetry(
	ctx context.Context,
	dataset *api.Dataset,
	version *api.DatasetVersion,
	totalSize int64,
	importMethod types.DatasetImportMethod,
	enforce bool,
	precheck bool,
) {
	logger := trace.GetLogger(ctx)
	logger.Infof("Registering retry handler for quota deduction for version %s", version.ID.String())

	retryhandler.AddReq(retryhandler.Apply(
		func() error {
			logger.Infof("Attempting quota deduction retry for version %s", version.ID.String())
			if err := qmclient.DeductStorageQuota(ctx, dataset, version, totalSize, vm.quotaClient, enforce, precheck); err != nil {
				logger.Errorf("Quota deduction retry failed for version %s: %v", version.ID.String(), err)
				return err
			}

			finalStatus := determineFinalStatus(importMethod, totalSize)
			version.Status = finalStatus
			if err := vm.versionRepo.Update(ctx, vm.db, version); err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					logger.Warnf(
						"Version %s not found when updating status to %s, stopping retry: %v",
						version.ID.String(), finalStatus, err,
					)
					return nil
				}
				logger.Errorf("Failed to update version status to %s after quota deduction: %v", finalStatus, err)
				return err
			}
			logger.Infof(
				"Quota deduction retry succeeded for version %s. Final status: %s",
				version.ID.String(), finalStatus,
			)
			return nil
		},
		retryhandler.Key(fmt.Sprintf("filesize-callback-quota-%s", version.ID.String())),
		retryhandler.Type(retryhandler.StorageRetryType),
		retryhandler.Attempts(0),
	))
}

func determineFinalStatus(importMethod types.DatasetImportMethod, totalSize int64) types.DatasetVersionState {
	switch importMethod {
	case types.DatasetImportMethodManualUpload:
		// For manual_copy type: if size > 0, update status to Available
		if totalSize > 0 {
			return types.DatasetVersionStateCalculated
		}
		return types.DatasetVersionStateCompleteFailed
	case types.DatasetImportMethodPreprocess:
		//  For preprocess type: always update status to CompleteFailed, since only failed job version go this way
		return types.DatasetVersionStateCompleteFailed
	case types.DatasetImportMethodUpload:
		if totalSize > 0 {
			return types.DatasetVersionStateAvailable
		}
		return types.DatasetVersionStateCompleteFailed
	default:
		return types.DatasetVersionStateCompleteFailed
	}
}

// handleImportMethod handles different import methods and returns the created version ID
func (vm *versionManager) handleImportMethod(
	ctx context.Context,
	header *pbcommon.Header,
	datasetID types.UUID,
	requestVersion *api.DatasetVersion,
	comment string,
) (*types.UUID, *types.UUID, error) {
	switch requestVersion.ImportMethod {
	case types.DatasetImportMethodSaveAs:
		versionID, err := vm.handleSaveAsImport(ctx, header, datasetID, requestVersion)
		return versionID, nil, err
	case types.DatasetImportMethodManualUpload:
		// Handle manual copy import method
		versionID, ticketID, err := vm.handleManualCopyImport(ctx, header, datasetID, requestVersion, comment)
		return versionID, ticketID, err
	case types.DatasetImportMethodUpload:
		// These methods create database records directly
		versionID, err := vm.createVersionRecord(ctx, datasetID, requestVersion)
		return versionID, nil, err
	default:
		return nil, nil, NewErrValidation(
			"import_method",
			fmt.Sprintf("unsupported import method: %s", requestVersion.ImportMethod),
		)
	}
}

// createVersionRecord creates version record in database for UPLOAD import methods
func (vm *versionManager) createVersionRecord(
	ctx context.Context,
	datasetID types.UUID,
	requestVersion *api.DatasetVersion,
) (*types.UUID, error) {
	logger := trace.GetLogger(ctx)

	var versionID types.UUID
	err := vm.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Create a version source record
		versionSource := &api.DatasetVersionSource{
			FileStoragePath: "",
		}
		if err := vm.versionSourceRepo.Create(ctx, tx, versionSource); err != nil {
			logger.Errorf("Failed to create version source: %v", err)
			return NewErrInternal(fmt.Errorf("failed to create version source: %w", err))
		}

		// Create a new version record
		newVersion := &api.DatasetVersion{
			DatasetID:      datasetID,
			Name:           requestVersion.Name,
			Description:    requestVersion.Description,
			InputSizeBytes: requestVersion.InputSizeBytes,
			Status:         types.DatasetVersionStateEmpty, // Set to empty state
			ImportMethod:   requestVersion.ImportMethod,
			StoragePath:    requestVersion.StoragePath,
			SourceID:       versionSource.ID,
		}
		if err := vm.versionRepo.Create(ctx, tx, newVersion); err != nil {
			logger.Errorf("Failed to create version record: %v", err)
			return NewErrInternal(fmt.Errorf("failed to create version record: %w", err))
		}

		versionID = newVersion.ID
		return nil
	})
	if err != nil {
		return nil, err
	}

	logger.Infof(
		"Successfully created version record for dataset %s, version %s",
		datasetID.String(),
		versionID.String(),
	)
	return &versionID, nil
}

// handleSaveAsImport handles SAVE_AS import method workflow
func (vm *versionManager) handleSaveAsImport(
	ctx context.Context,
	header *pbcommon.Header,
	datasetID types.UUID,
	requestVersion *api.DatasetVersion,
) (*types.UUID, error) {
	log := trace.GetLogger(ctx)
	log.Infof("Starting SAVE_AS import workflow for dataset %s", datasetID.String())

	// Validate storage path for SAVE_AS
	if requestVersion.SaveasStoragePath == "" {
		return nil, NewErrValidation("saveas_storage_path", "saveas_storage_path is required for SAVE_AS import method")
	}

	// Get directory size from source path
	dirSizeResp, err := vm.getDirectorySize(ctx, header, requestVersion.SaveasStoragePath)
	if err != nil {
		return nil, err
	}

	// Create data directories
	sourceID := types.NewUUID()
	createDirResp, err := vm.CreateDataDirectories(
		ctx,
		header,
		datasetID,
		requestVersion.ID,
		sourceID,
		types.OwnerTypeUser,
	)
	if err != nil {
		return nil, err
	}

	// Create version and version source in database
	version, err := vm.createSaveAsVersion(
		ctx,
		datasetID,
		requestVersion,
		dirSizeResp,
		createDirResp,
		sourceID,
	)
	if err != nil {
		vm.CleanupDirectories(ctx, header, createDirResp.StoragePath, createDirResp.SoftLinkPath)
		return nil, err
	}

	// Handle quota deduction
	if err := vm.HandleSaveAsQuota(ctx, header, version, dirSizeResp); err != nil {
		vm.CleanupVersionAndDirectories(ctx, header, version, createDirResp.StoragePath, createDirResp.SoftLinkPath)
		return nil, err
	}

	// Complete the save as process
	if err := vm.CompleteSaveAsProcess(ctx, header, version, requestVersion, createDirResp, dirSizeResp); err != nil {
		return nil, err
	}

	log.Infof("Version %s SAVE_AS workflow completed successfully, status: AVAILABLE", version.ID.String())
	return &version.ID, nil
}

// getDirectorySize gets the directory size from the source path
func (vm *versionManager) getDirectorySize(
	ctx context.Context,
	header *pbcommon.Header,
	storagePath string,
) (*workerclient.DirectorySizeResult, error) {
	log := trace.GetLogger(ctx)
	log.Infof("Step 1: Getting directory size from source path: %s", storagePath)
	dirSizeResp, err := workerclient.GetDirectorySizeWithProvider(
		ctx,
		header,
		&workerclient.GetDirectorySizeRequest{StoragePath: storagePath},
	)
	if err != nil {
		log.Errorf("Failed to get directory size: %v", err)
		return nil, NewErrValidation(
			"storagePath",
			fmt.Sprintf("directory does not exist or is not accessible: %v", err),
		)
	}

	if dirSizeResp.TotalSize == 0 {
		log.Warnf("Directory size is 0 bytes for path: %s", storagePath)
		return nil, NewErrValidation("storagePath", "directory is empty (size is 0 bytes)")
	}

	log.Infof("Directory size obtained: %d bytes, %d files", dirSizeResp.TotalSize, dirSizeResp.FileCount)
	return dirSizeResp, nil
}

// CreateDataDirectories creates data directories for dataset storage.
// It returns the storage path and soft link path.
func (vm *versionManager) CreateDataDirectories(
	ctx context.Context,
	header *pbcommon.Header,
	datasetID types.UUID,
	versionID types.UUID,
	sourceID types.UUID,
	ownerType types.OwnerType,
) (*workerclient.CreateDirectoryResult, error) {
	log := trace.GetLogger(ctx)

	userID, orgUUID, projectUUID, _ := types.GetHeaderInfo(header)
	userIDStr := strconv.FormatInt(userID, 10)

	// Build softLinkRelativePath based on ownerType
	var softLinkRelativePath string
	switch ownerType {
	case types.OwnerTypePlatform:
		// For platform scope, no orgUUID, projectUUID, or userID
		softLinkRelativePath = fmt.Sprintf(
			"/%s/%s",
			datasetID.String(),
			versionID.String(),
		)
	case types.OwnerTypeOrganization:
		// For organization scope, no projectUUID or userID
		softLinkRelativePath = fmt.Sprintf(
			"/%s/%s/%s",
			orgUUID.String(),
			datasetID.String(),
			versionID.String(),
		)
	case types.OwnerTypeProject:
		// For project scope, no userID
		softLinkRelativePath = fmt.Sprintf(
			"/%s/%s/%s/%s",
			orgUUID.String(),
			projectUUID.String(),
			datasetID.String(),
			versionID.String(),
		)
	default:
		// For user scope (default), use the full path
		softLinkRelativePath = fmt.Sprintf(
			"/%s/%s/%s/%s/%s",
			orgUUID.String(),
			projectUUID.String(),
			userIDStr,
			datasetID.String(),
			versionID.String(),
		)
	}

	log.Infof("Step 2: Creating data directory and soft link directory with path: %s", softLinkRelativePath)
	createDirResp, err := workerclient.CreateDataDirectoriesWithProvider(ctx, header, sourceID, softLinkRelativePath)
	if err != nil {
		log.Errorf("Failed to create data directories: %v", err)
		return nil, NewErrInternal(fmt.Errorf("failed to create data directories: %w", err))
	}

	log.Infof(
		"Data directories created successfully: data_path=%s, softlink_path=%s",
		createDirResp.StoragePath,
		createDirResp.SoftLinkPath,
	)

	return createDirResp, nil
}

// createSaveAsVersion creates version and version source in database
func (vm *versionManager) createSaveAsVersion(
	ctx context.Context,
	datasetID types.UUID,
	requestVersion *api.DatasetVersion,
	dirSizeResp *workerclient.DirectorySizeResult,
	createDirResp *workerclient.CreateDirectoryResult,
	sourceID types.UUID,
) (version *api.DatasetVersion, err error) {
	log := trace.GetLogger(ctx)
	targetDataPath := createDirResp.StoragePath

	// Create version and versionSource in database first
	err = vm.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Create a version source record
		versionSource := &api.DatasetVersionSource{
			BaseModel: types.BaseModel{
				ID:        sourceID,
				CreatedAt: time.Now(),
				UpdatedAt: time.Now(),
			},
			FileStoragePath: targetDataPath,
		}
		if err := vm.versionSourceRepo.Create(ctx, tx, versionSource); err != nil {
			log.Errorf("Failed to create version source: %v", err)
			return NewErrInternal(fmt.Errorf("failed to create version source: %w", err))
		}

		// Create a new version record
		newVersion := &api.DatasetVersion{
			BaseModel: types.BaseModel{
				ID:        requestVersion.ID,
				CreatedAt: time.Now(),
				UpdatedAt: time.Now(),
			},
			DatasetID:         datasetID,
			Name:              requestVersion.Name,
			Description:       requestVersion.Description,
			TotalSizeBytes:    &dirSizeResp.TotalSize,
			Status:            types.DatasetVersionStateQuotaPending,
			ImportMethod:      requestVersion.ImportMethod,
			StoragePath:       createDirResp.SoftLinkPath,
			SourceID:          versionSource.ID,
			SaveasStoragePath: requestVersion.SaveasStoragePath,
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

		// Set the return value to the created version
		version = newVersion
		return nil
	})
	if err != nil {
		log.Errorf("Transaction failed: %v", err)
		return nil, err
	}

	log.Infof("Version record created successfully: version_id=%s", requestVersion.ID)

	return version, nil
}

// HandleSaveAsQuota handles quota deduction for SAVE_AS import
func (vm *versionManager) HandleSaveAsQuota(
	ctx context.Context,
	header *pbcommon.Header,
	version *api.DatasetVersion,
	dirSizeResp *workerclient.DirectorySizeResult,
) error {
	log := trace.GetLogger(ctx)
	// Call quota manager to deduct quota using PutStorageQuotaUsage
	log.Infof("Step 4: Calling quota manager to deduct quota")

	// Extract project ID from header for quota usage
	userID, _, projectID, _ := types.GetHeaderInfo(header)

	// Prepare storage quota usage list with UserStorageInfo
	storageQuotaUsageList := []*pbcommon.StorageQuotaUsage{
		{
			EntityOrUserInfo: &pbcommon.StorageQuotaUsage_UserInfo{
				UserInfo: &pbcommon.UserStorageInfo{
					UserId:    userID,
					ProjectId: projectID.String(),
				},
			},
			AssetType:  "data",
			AssetId:    version.ID.String(),
			UsageBytes: dirSizeResp.TotalSize, // Use bytes as required by the field
			Enforce:    false,
			Precheck:   false,
		},
	}

	// Call quota manager to update storage quota usage
	response, err := qmclient.PutStorageQuotaUsage(ctx, header, storageQuotaUsageList, vm.quotaClient)
	if err != nil {
		log.Errorf("Storage quota usage update failed: %v", err)
		return NewErrInternal(fmt.Errorf("storage quota usage update failed: %w", err))
	}

	// Check if the quota update was successful
	quotaSuccess := true
	if len(response.Items) > 0 {
		for _, item := range response.Items {
			if !item.Pass {
				quotaSuccess = false
				log.Errorf("Quota check failed for asset %s: %s", item.AssetId, item.Message)
				break
			}
		}
	}

	if !quotaSuccess {
		log.Errorf("Quota deduction failed for version %s", version.ID.String())
		return NewErrQuotaNotEnough("insufficient storage quota")
	}

	// Update status to EMPTY after successful quota deduction
	log.Infof("Step 5: Updating status to EMPTY after successful quota deduction")
	if err := vm.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return vm.versionRepo.UpdateVersionStatusWithLock(ctx, tx, version.ID, types.DatasetVersionStateQuotaPending, types.DatasetVersionStateEmpty)
	}); err != nil {
		log.Errorf("Failed to update version status to empty: %v", err)
		return NewErrInternal(fmt.Errorf("failed to update version status to empty: %w", err))
	}
	version.Status = types.DatasetVersionStateEmpty

	log.Infof("Version %s quota deduction successful, status updated to EMPTY", version.ID.String())
	return nil
}

// CompleteSaveAsProcess completes the save as process
func (vm *versionManager) CompleteSaveAsProcess(
	ctx context.Context,
	header *pbcommon.Header,
	version *api.DatasetVersion,
	requestVersion *api.DatasetVersion,
	createDirResp *workerclient.CreateDirectoryResult,
	dirSizeResp *workerclient.DirectorySizeResult,
) error {
	log := trace.GetLogger(ctx)
	_ = dirSizeResp
	targetDataPath := createDirResp.StoragePath

	// Call worker to save as data
	log.Infof("Calling worker to saveas data from %s to %s", requestVersion.SaveasStoragePath, targetDataPath)

	// Create the complete upload request
	completeUploadReq := &workerclient.CompleteUploadRequest{
		SourceStoragePath: requestVersion.SaveasStoragePath,    // source storage path
		SourceID:          version.SourceID.String(),           // source ID
		SoftLinkPath:      createDirResp.SoftLinkPath,          // soft link path
		ImportMethod:      string(requestVersion.ImportMethod), // import method
	}

	// Call the worker client to complete the upload
	saveAsResp, err := workerclient.CompleteUploadWithProvider(
		ctx,
		header,
		version.DatasetID.String(),
		version.ID.String(),
		completeUploadReq,
	)
	if err != nil {
		log.Errorf("Worker saveas operation failed: %v", err)
		// Update status to COMPLETE_FAILED
		if updateErr := vm.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			return vm.versionRepo.UpdateVersionStatusWithLock(ctx, tx, version.ID, types.DatasetVersionStateEmpty, types.DatasetVersionStateCompleteFailed)
		}); updateErr != nil {
			log.Errorf("Failed to update version status to complete failed: %v", updateErr)
		}
		version.Status = types.DatasetVersionStateCompleteFailed
		return NewErrInternal(fmt.Errorf("worker saveas operation failed: %w", err))
	}

	// Log the saveAsResp object for debugging
	log.Infof("Get worker saveAsResp: %+v", saveAsResp)

	if saveAsResp.Status != workerclient.StatusSuccess {
		log.Errorf("Worker returned error status for saveas: %s", saveAsResp.Status)
		// Update status to COMPLETE_FAILED
		if updateErr := vm.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			return vm.versionRepo.UpdateVersionStatusWithLock(ctx, tx, version.ID, types.DatasetVersionStateEmpty, types.DatasetVersionStateCompleteFailed)
		}); updateErr != nil {
			log.Errorf("Failed to update version status to complete failed: %v", updateErr)
		}
		version.Status = types.DatasetVersionStateCompleteFailed
		return NewErrInternal(fmt.Errorf("worker saveas operation failed with status: %s", saveAsResp.Status))
	}

	log.Infof("Step 7: Updating status based on result size after successful saveas")
	// Update version status to final state within a transaction
	// Then select dataset and check if available_at is null, if so, set it to current time
	err = vm.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Update version status based on result size
		var newStatus types.DatasetVersionState
		if saveAsResp.TotalSize > 0 {
			newStatus = types.DatasetVersionStateAvailable
		} else {
			newStatus = types.DatasetVersionStateCompleteFailed
		}

		if err := vm.versionRepo.UpdateVersionStatusWithLock(ctx, tx, version.ID, types.DatasetVersionStateEmpty, newStatus); err != nil {
			return NewErrInternal(err)
		}
		version.Status = newStatus

		// Select dataset and check if available_at is null, if so, set it to current time
		dataset, err := vm.datasetRepo.GetByID(ctx, tx, version.DatasetID)
		if err != nil {
			return NewErrInternal(fmt.Errorf("failed to get dataset: %w", err))
		}

		if dataset.AvailableAt == nil {
			now := time.Now()
			dataset.AvailableAt = &now
			dataset.Status = types.DatasetStateAvailable
			if err := vm.datasetRepo.Update(ctx, tx, dataset); err != nil {
				return NewErrInternal(fmt.Errorf("failed to update dataset to available: %w", err))
			}
		}

		return nil
	})
	if err != nil {
		log.Errorf("Transaction failed: %v", err)
		return NewErrInternal(fmt.Errorf("transaction failed: %w", err))
	}
	log.Infof("Transaction completed successfully")
	return nil
}

// handleManualCopyImport handles MANUAL_UPLOAD import method workflow
func (vm *versionManager) handleManualCopyImport(
	ctx context.Context,
	header *pbcommon.Header,
	datasetID types.UUID,
	requestVersion *api.DatasetVersion,
	comment string,
) (*types.UUID, *types.UUID, error) {
	log := trace.GetLogger(ctx)
	log.Infof("Starting MANUAL_UPLOAD import workflow for dataset %s", datasetID.String())

	// Create data directories
	sourceID := types.NewUUID()
	createDirResp, err := vm.CreateDataDirectories(
		ctx,
		header,
		datasetID,
		requestVersion.ID,
		sourceID,
		types.OwnerTypeUser,
	)
	if err != nil {
		return nil, nil, err
	}

	// Create version and version source in database
	createdVersionID, version, err := vm.createManualCopyVersion(
		ctx,
		datasetID,
		requestVersion,
		createDirResp,
		sourceID,
	)
	if err != nil {
		vm.CleanupDirectories(ctx, header, createDirResp.StoragePath, createDirResp.SoftLinkPath)
		return nil, nil, err
	}

	// Handle quota deduction
	if err := vm.HandleManualCopyQuota(ctx, header, version); err != nil {
		vm.CleanupVersionAndDirectories(ctx, header, version, createDirResp.StoragePath, createDirResp.SoftLinkPath)
		return nil, nil, err
	}

	// Handle ticket processing
	ticketID, err := vm.HandleManualCopyTicket(ctx, header, version, comment, createDirResp)
	if err != nil {
		return nil, nil, err
	}
	// Since HandleManualCopyTicket doesn't return the ticket ID, we can't log it here
	log.Infof("Version %s MANUAL_UPLOAD workflow completed successfully with ticket %s, status: EMPTY",
		createdVersionID.String(), ticketID.String())
	return &createdVersionID, ticketID, nil
}

// createManualCopyVersion creates version and version source in database for manual copy
func (vm *versionManager) createManualCopyVersion(
	ctx context.Context,
	datasetID types.UUID,
	requestVersion *api.DatasetVersion,
	createDirResp *workerclient.CreateDirectoryResult,
	sourceID types.UUID,
) (createdVersionID types.UUID, version *api.DatasetVersion, err error) {
	log := trace.GetLogger(ctx)
	targetDataPath := createDirResp.StoragePath

	// Create version and versionSource in database first
	var versionID types.UUID
	err = vm.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Create a version source record
		versionSource := &api.DatasetVersionSource{
			BaseModel: types.BaseModel{
				ID:        sourceID,
				CreatedAt: time.Now(),
				UpdatedAt: time.Now(),
			},
			FileStoragePath: targetDataPath,
		}
		if err := vm.versionSourceRepo.Create(ctx, tx, versionSource); err != nil {
			log.Errorf("Failed to create version source: %v", err)
			return NewErrInternal(fmt.Errorf("failed to create version source: %w", err))
		}

		// Create a new version record
		newVersion := &api.DatasetVersion{
			BaseModel: types.BaseModel{
				ID:        versionID,
				CreatedAt: time.Now(),
				UpdatedAt: time.Now(),
			},
			DatasetID:      datasetID,
			Name:           requestVersion.Name,
			Description:    requestVersion.Description,
			InputSizeBytes: requestVersion.InputSizeBytes,
			Status:         types.DatasetVersionStateInputQuotaPending,
			ImportMethod:   requestVersion.ImportMethod,
			StoragePath:    createDirResp.SoftLinkPath,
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

		// Update the versionID variable with the created version's ID
		versionID = newVersion.ID
		return nil
	})
	if err != nil {
		log.Errorf("Transaction failed: %v", err)
		return types.UUID{}, nil, err
	}

	log.Infof("Version record created successfully: version_id=%s", versionID)

	// Get the created version for further processing
	version, err = vm.versionRepo.GetByID(ctx, vm.db, versionID)
	if err != nil {
		log.Errorf("Failed to get created version: %v", err)
		return types.UUID{}, nil, NewErrInternal(fmt.Errorf("failed to get created version: %w", err))
	}

	createdVersionID = versionID
	return createdVersionID, version, nil
}

// HandleManualCopyQuota handles quota deduction for manual copy import
func (vm *versionManager) HandleManualCopyQuota(
	ctx context.Context,
	header *pbcommon.Header,
	version *api.DatasetVersion,
) error {
	log := trace.GetLogger(ctx)

	// Extract project ID from header for quota usage
	userID, _, projectID, _ := types.GetHeaderInfo(header)

	// Prepare storage quota usage list with UserStorageInfo
	storageQuotaUsageList := []*pbcommon.StorageQuotaUsage{
		{
			EntityOrUserInfo: &pbcommon.StorageQuotaUsage_UserInfo{
				UserInfo: &pbcommon.UserStorageInfo{
					UserId:    userID,
					ProjectId: projectID.String(),
				},
			},
			AssetType:  "data",
			AssetId:    version.ID.String(),
			UsageBytes: version.InputSizeBytes, // Use bytes as required by the field
			Enforce:    false,
			Precheck:   false,
		},
	}

	// Call quota manager to update storage quota usage
	log.Infof("Calling quota manager to update storage quota usage")
	response, err := qmclient.PutStorageQuotaUsage(ctx, header, storageQuotaUsageList, vm.quotaClient)
	if err != nil {
		log.Errorf("Storage quota usage update failed: %v", err)
		return NewErrInternal(fmt.Errorf("storage quota usage update failed: %w", err))
	}

	// Check if the quota update was successful
	quotaSuccess := true
	if len(response.Items) > 0 {
		for _, item := range response.Items {
			if !item.Pass {
				quotaSuccess = false
				log.Errorf("Quota check failed for asset %s: %s", item.AssetId, item.Message)
				break
			}
		}
	}

	if !quotaSuccess {
		log.Errorf("Quota deduction failed for version %s", version.ID.String())
		return NewErrQuotaNotEnough("insufficient storage quota")
	}

	log.Infof("Updating status to PreCalculated after successful quota deduction")
	if err := vm.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return vm.versionRepo.UpdateVersionStatusWithLock(ctx, tx, version.ID, types.DatasetVersionStateInputQuotaPending, types.DatasetVersionStatePreCalculated)
	}); err != nil {
		log.Errorf("Failed to update version status to ticket pending: %v", err)
		return NewErrInternal(fmt.Errorf("failed to update version status to quota pending: %w", err))
	}
	version.Status = types.DatasetVersionStatePreCalculated

	log.Infof("Version %s quota deduction successful, status updated to QUOTA_PENDING", version.ID.String())
	return nil
}

// HandleManualCopyTicket handles ticket processing for manual copy import
func (vm *versionManager) HandleManualCopyTicket(
	ctx context.Context,
	header *pbcommon.Header,
	version *api.DatasetVersion,
	comment string,
	createDirResp *workerclient.CreateDirectoryResult,
) (*types.UUID, error) {
	log := trace.GetLogger(ctx)

	// Get dataset to extract necessary information for ticket creation
	dataset, err := vm.datasetRepo.GetByID(ctx, vm.db, version.DatasetID)
	if err != nil {
		log.Errorf("Failed to get dataset for ticket creation: %v", err)
		return nil, NewErrInternal(fmt.Errorf("failed to get dataset: %w", err))
	}

	// Format the current date as YYYYMMDD
	currentTime := time.Now()
	dateStr := currentTime.Format("20060102")

	// Create ticket title using the standardized format
	ticketTitle := utils.GenerateDataImportTicketTitle(dataset.Name, version.Name, dateStr)

	// Prepare the request struct for CreateDataImportTicket
	req := &ticketclient.DataImportTicketRequest{
		Header:      header,
		Title:       ticketTitle,
		Description: comment,
		DatasetID:   dataset.ID,
		VersionID:   version.ID,
		Category:    string(dataset.Category),
		Format:      string(dataset.Format),
		Path:        createDirResp.StoragePath, // Use the storage path from createDirResp
		Size:        version.InputSizeBytes,
		Comment:     nil, // No additional comment for now
	}

	// Call ticket manager to create data import ticket
	ticketID, err := ticketclient.CreateDataImportTicket(
		ctx,
		req,
		vm.ticketClient,
	)
	// TODO: wy add retry for create ticket
	if err != nil {
		log.Errorf("Ticket processing failed for version %s: %v", version.ID.String(), err)
		// Update status to COMPLETE_FAILED
		if updateErr := vm.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			return vm.versionRepo.UpdateVersionStatusWithLock(ctx, tx, version.ID, types.DatasetVersionStatePreCalculated, types.DatasetVersionStateCompleteFailed)
		}); updateErr != nil {
			log.Errorf("Failed to update version status to complete failed: %v", updateErr)
		}
		version.Status = types.DatasetVersionStateCompleteFailed
		return nil, NewErrInternal(fmt.Errorf("ticket processing failed for version %s: %w", version.ID.String(), err))
	}

	// Update status to EMPTY after successful ticket processing
	log.Infof("Step 6: Updating status to EMPTY after successful ticket processing")
	if err := vm.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return vm.versionRepo.UpdateVersionStatusWithLock(ctx, tx, version.ID, types.DatasetVersionStatePreCalculated, types.DatasetVersionStateEmpty)
	}); err != nil {
		log.Errorf("Failed to update version status to empty: %v", err)
		return nil, NewErrInternal(fmt.Errorf("failed to update version status to empty: %w", err))
	}
	version.Status = types.DatasetVersionStateEmpty

	// Convert string ticket ID to UUID
	ticketUUID, err := types.ParseUUID(ticketID)
	if err != nil {
		log.Errorf("Failed to parse ticket ID as UUID: %v", err)
		return nil, NewErrInternal(fmt.Errorf("failed to parse ticket ID as UUID: %w", err))
	}

	return &ticketUUID, nil
}

// CleanupVersionAndDirectories cleans up version record and directories when quota deduction fails
func (vm *versionManager) CleanupVersionAndDirectories(
	ctx context.Context,
	header *pbcommon.Header,
	version *api.DatasetVersion,
	dataPath string,
	softLinkPath string,
) {
	log := trace.GetLogger(ctx)

	// Delete version from database
	if deleteErr := vm.versionRepo.Delete(ctx, vm.db, version.ID); deleteErr != nil {
		log.Errorf("Failed to delete version after quota deduction failure: %v", deleteErr)
	}

	// Clean up directories
	vm.CleanupDirectories(ctx, header, dataPath, softLinkPath)
}

// CleanupDirectories cleans up created directories
func (vm *versionManager) CleanupDirectories(
	ctx context.Context,
	header *pbcommon.Header,
	dataPath string,
	softLinkPath string,
) {
	log := trace.GetLogger(ctx)
	log.Infof("Cleaning up directories: data_path=%s, softlink_path=%s", dataPath, softLinkPath)

	// Call the worker client to cleanup directories
	if err := workerclient.CleanUpDirectoriesWithProvider(ctx, header, dataPath, softLinkPath); err != nil {
		log.Errorf("Failed to cleanup directories: %v", err)
		// We log the error but don't return it as this is a cleanup operation
		// and we don't want to fail the main operation because of cleanup failure
	}
}

// HandlePreprocessJobStatusUpdate handles preprocessing job status updates and version state transitions
func (vm *versionManager) HandlePreprocessJobStatusUpdate(
	ctx context.Context,
	header *pbcommon.Header,
	version *api.DatasetVersion,
	jobStatus types.State,
) error {
	log := trace.GetLogger(ctx)

	// Only process if version is in EMPTY state
	if version.Status != types.DatasetVersionStateEmpty {
		log.Debugf("Version %s is not in EMPTY state, current status: %s, skipping preprocess status update",
			version.ID.String(), version.Status)
		return nil
	}

	// Handle failed or canceled job states
	if jobStatus == types.Failed || jobStatus == types.Cancelled {
		return vm.handlePreprocessJobFailure(ctx, version)
	}

	// Handle successful job state
	if jobStatus == types.Succeed {
		return vm.handlePreprocessJobSuccess(ctx, header, version)
	}

	return nil
}

// handlePreprocessJobFailure handles failed or canceled preprocessing jobs
func (vm *versionManager) handlePreprocessJobFailure(
	ctx context.Context,
	version *api.DatasetVersion,
) error {
	log := trace.GetLogger(ctx)
	log.Infof("Preprocess job %s failed or canceled, updating version %s status to PREPROCESS_FAILED",
		version.ID.String(), version.ID.String())
	version.Status = types.DatasetVersionStatePreprocessFailed
	if err := vm.versionRepo.Update(ctx, vm.db, version); err != nil {
		log.Errorf("Failed to update version status to preprocess failed: %v", err)
		return NewErrInternal(fmt.Errorf("failed to update version status to preprocess failed: %w", err))
	}
	return nil
}

// handlePreprocessJobSuccess handles successful preprocessing jobs
func (vm *versionManager) handlePreprocessJobSuccess(
	ctx context.Context,
	header *pbcommon.Header,
	version *api.DatasetVersion,
) error {
	log := trace.GetLogger(ctx)
	log.Infof("Preprocess job %s succeeded, updating version %s status to PREPROCESS_COMPLETE",
		version.ID.String(), version.ID.String())
	version.Status = types.DatasetVersionStatePreprocessComplete
	if err := vm.versionRepo.Update(ctx, vm.db, version); err != nil {
		log.Errorf("Failed to update version status to preprocess complete: %v", err)
		return NewErrInternal(fmt.Errorf("failed to update version status to preprocess complete: %w", err))
	}

	// Fake call worker to get directory size
	fullStoragePath := fmt.Sprintf("%s/%s", constants.PlatformAssetsRoot, version.StoragePath)
	log.Infof("Calling getDirectorySize with path: %s", fullStoragePath)
	dirSizeResp, err := vm.getDirectorySize(ctx, header, fullStoragePath)
	if err != nil {
		return vm.handleDirectorySizeError(ctx, version, err)
	}

	// Try to execute quota deduction and status update synchronously first
	// If either fails, we fall back to retry handler
	err = func() error {
		// Handle quota deduction
		if err := vm.handlePreprocessQuota(ctx, header, version, dirSizeResp); err != nil {
			return err
		}
		// Complete the preprocess process
		return vm.completePreprocessJobAndVersion(ctx, header, version, dirSizeResp)
	}()
	if err != nil {
		log.Warnf(
			"Preprocess completion failed for version %s, falling back to retry handler: %v",
			version.ID.String(),
			err,
		)

		// Create a new context with trace info for the async task to avoid context cancellation issues
		traceInfo, _ := trace.GetTraceInfo(ctx)
		asyncCtx := trace.SetTraceInfo(context.Background(), traceInfo.ID, traceInfo.User)

		retryhandler.AddReq(retryhandler.Apply(
			func() error {
				// Retry quota deduction
				if err := vm.handlePreprocessQuota(asyncCtx, header, version, dirSizeResp); err != nil {
					return err
				}
				// Complete the preprocess process
				return vm.completePreprocessJobAndVersion(asyncCtx, header, version, dirSizeResp)
			},
			retryhandler.Key(fmt.Sprintf("preprocess-version-quota-%s", version.ID.String())),
			retryhandler.Type(retryhandler.StorageRetryType),
			retryhandler.Attempts(0),
		))

		return nil
	}

	return nil
}

// handleDirectorySizeError handles errors when getting directory size
func (vm *versionManager) handleDirectorySizeError(
	ctx context.Context,
	version *api.DatasetVersion,
	err error,
) error {
	log := trace.GetLogger(ctx)
	log.Errorf("Failed to get directory size for version %s: %v", version.ID.String(), err)
	// Update status to PREPROCESS_FAILED if we can't get directory size
	version.Status = types.DatasetVersionStatePreprocessFailed
	if updateErr := vm.versionRepo.Update(ctx, vm.db, version); updateErr != nil {
		log.Errorf("Failed to update version status to preprocess failed: %v", updateErr)
	}
	return err
}

// handlePreprocessQuota handles quota deduction for preprocessing jobs
func (vm *versionManager) handlePreprocessQuota(
	ctx context.Context,
	header *pbcommon.Header,
	version *api.DatasetVersion,
	dirSizeResp *workerclient.DirectorySizeResult,
) error {
	log := trace.GetLogger(ctx)
	// Call quota manager to deduct quota using PutStorageQuotaUsage
	log.Infof("Calling quota manager to deduct quota for preprocess job")

	// Extract project ID from header for quota usage
	userID, _, projectID, _ := types.GetHeaderInfo(header)

	// Prepare storage quota usage list with UserStorageInfo
	storageQuotaUsageList := []*pbcommon.StorageQuotaUsage{
		{
			EntityOrUserInfo: &pbcommon.StorageQuotaUsage_UserInfo{
				UserInfo: &pbcommon.UserStorageInfo{
					UserId:    userID,
					ProjectId: projectID.String(),
				},
			},
			AssetType:  node.AssetTypeData,
			AssetId:    version.ID.String(),
			UsageBytes: dirSizeResp.TotalSize, // Use bytes as required by the field
			Enforce:    true,
			Precheck:   false,
		},
	}

	log.Infof("Storage quota usage list: %+v", storageQuotaUsageList)

	// Call quota manager to update storage quota usage
	response, err := qmclient.PutStorageQuotaUsage(ctx, header, storageQuotaUsageList, vm.quotaClient)
	if err != nil {
		log.Errorf("Storage quota usage update failed: %v", err)
		// Update status to COMPLETE_FAILED
		version.Status = types.DatasetVersionStateCompleteFailed
		if updateErr := vm.versionRepo.Update(ctx, vm.db, version); updateErr != nil {
			log.Errorf("Failed to update version status to preprocess failed: %v", updateErr)
		}
		return NewErrInternal(fmt.Errorf("storage quota usage update failed: %w", err))
	}

	// Check if the quota update was successful
	quotaSuccess := true
	if len(response.Items) > 0 {
		for _, item := range response.Items {
			if !item.Pass {
				quotaSuccess = false
				log.Errorf("Quota check failed for asset %s: %s", item.AssetId, item.Message)
				break
			}
		}
	}

	if !quotaSuccess {
		log.Errorf("Quota deduction failed for version %s", version.ID.String())
		// Update status to COMPLETE_FAILED
		version.Status = types.DatasetVersionStateCompleteFailed
		if updateErr := vm.versionRepo.Update(ctx, vm.db, version); updateErr != nil {
			log.Errorf("Failed to update version status to preprocess failed: %v", updateErr)
		}
		return NewErrQuotaNotEnough("insufficient storage quota")
	}

	return nil
}

// completePreprocessJobAndVersion completes the preprocess process and updates job size
func (vm *versionManager) completePreprocessJobAndVersion(
	ctx context.Context,
	header *pbcommon.Header,
	version *api.DatasetVersion,
	dirSizeResp *workerclient.DirectorySizeResult,
) error {
	log := trace.GetLogger(ctx)
	_ = header

	return vm.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Lock the version record to ensure status consistency
		currentVersion, err := vm.versionRepo.GetByIDWithLock(ctx, tx, version.ID)
		if err != nil {
			log.Errorf("Failed to lock version record %s: %v", version.ID.String(), err)
			return err
		}

		// Check if status is PREPROCESS_COMPLETE
		if currentVersion.Status != types.DatasetVersionStatePreprocessComplete {
			log.Warnf("Version %s is not in PREPROCESS_COMPLETE state (current: %s), skipping completion",
				version.ID.String(), currentVersion.Status)
			return nil
		}

		// Update version with actual size
		version.TotalSizeBytes = &dirSizeResp.TotalSize

		// Update job size
		// Find job by target version ID
		job, err := vm.preprocessRepo.GetByTargetVersionID(ctx, tx, version.ID)
		if err != nil {
			log.Errorf("Failed to get preprocess job by target version ID %s: %v", version.ID.String(), err)
			return err
		}

		job.TotalSizeBytes = &dirSizeResp.TotalSize
		if err := vm.preprocessRepo.Update(ctx, tx, job); err != nil {
			log.Errorf("Failed to update preprocess job size: %v", err)
			return err
		}

		// Check if size is 0
		if dirSizeResp.TotalSize == 0 {
			log.Warnf("Preprocess result size is 0 for version %s, marking as COMPLETE_FAILED", version.ID.String())
			return vm.handlePreprocessZeroSize(ctx, tx, version)
		}

		// Update status to AVAILABLE after successful quota deduction and size update
		log.Infof("Updating status to AVAILABLE after successful preprocess")
		if err := vm.updateVersionAndDatasetToAvailableWithTx(ctx, tx, version); err != nil {
			log.Errorf("Failed to update version and dataset status to available: %v", err)
			return err
		}

		return nil
	})
}

// handlePreprocessZeroSize updates version status to COMPLETE_FAILED when preprocess result size is 0
func (vm *versionManager) handlePreprocessZeroSize(
	ctx context.Context,
	tx *gorm.DB,
	version *api.DatasetVersion,
) error {
	version.Status = types.DatasetVersionStateCompleteFailed
	if err := vm.versionRepo.Update(ctx, tx, version); err != nil {
		return NewErrInternal(fmt.Errorf("failed to update version status to complete failed: %w", err))
	}
	return nil
}

// getVersionSourceFileSize gets the file size from version source storage path
// If the storage path doesn't exist (404), it returns 0 as the file hasn't been uploaded yet
func (vm *versionManager) getVersionSourceFileSize(
	ctx context.Context,
	header *pbcommon.Header,
	sourceID types.UUID,
) (int64, error) {
	log := trace.GetLogger(ctx)

	// Get version source from database
	versionSource, err := vm.versionSourceRepo.GetByID(ctx, vm.db, sourceID)
	if err != nil {
		log.Errorf(
			"Version source not found for source_id %s, treating as 0 size: %v",
			sourceID.String(),
			err,
		)
		return 0, err
	}

	// If storage path is empty, file hasn't been uploaded yet
	if versionSource.FileStoragePath == "" {
		log.Debugf(
			"Version source %s has no storage path, file not uploaded yet",
			sourceID.String(),
		)
		return 0, nil
	}

	// Call worker to get the actual size from the storage path
	tempStoragePath := fmt.Sprintf(
		"%s/%s",
		constants.TempAssetsRoot,
		versionSource.FileStoragePath,
	)
	dirSizeResp, err := workerclient.GetDirectorySizeWithProvider(
		ctx,
		header,
		&workerclient.GetDirectorySizeRequest{
			StoragePath: tempStoragePath,
		},
	)

	// If file not found (404), return 0 - file hasn't been uploaded yet
	if err != nil && isHTTP404Error(err) {
		log.Warnf(
			"Storage path not found for source_id %s at %s, treating as 0 size",
			sourceID.String(),
			versionSource.FileStoragePath,
		)
		return 0, nil
	}

	if err != nil {
		log.Errorf(
			"Failed to get directory size for storage path %s: %v",
			versionSource.FileStoragePath,
			err,
		)
		return 0, fmt.Errorf(
			"failed to get directory size: %w",
			err,
		)
	}

	return dirSizeResp.TotalSize, nil
}

// isHTTP404Error checks if the error is an HTTP 404 status code error
// The workerclient returns errors with format: "request failed with status 404: ..."
func isHTTP404Error(err error) bool {
	if err == nil {
		return false
	}
	errMsg := err.Error()
	// Check if the error message contains "status 404"
	return strings.Contains(errMsg, "status 404")
}

// checkAndUpdateDatasetStatus checks if there are any available versions for the dataset
// If not, it updates the dataset status to unavailable
func (vm *versionManager) checkAndUpdateDatasetStatus(
	ctx context.Context,
	tx *gorm.DB,
	datasetID types.UUID,
) error {
	logger := trace.GetLogger(ctx)

	// Check if there are any available versions left
	// Lock the rows to prevent concurrent updates
	count, err := vm.versionRepo.CountAvailableVersionsForUpdate(ctx, tx, datasetID)
	if err != nil {
		logger.Errorf("Failed to count available versions: %v", err)
		return err
	}

	if count == 0 {
		logger.Infof("No available versions left for dataset %s, marking as unavailable", datasetID.String())
		// No available versions left, mark dataset as unavailable
		status := types.DatasetStateUnavailable
		if err := vm.datasetRepo.UpdateStatusAndAvailability(ctx, tx, datasetID, &status, nil, true); err != nil {
			logger.Errorf("Failed to update dataset status to unavailable: %v", err)
			return err
		}
	}
	return nil
}
