package business

import (
	"context"
	"fmt"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/infra/client/workerclient"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/repo"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	"go.uber.org/zap"

	"gorm.io/gorm"
)

// versionManager 数据集版本管理业务实现
type versionManager struct {
	db                *gorm.DB
	datasetRepo       repo.DatasetRepoInterface
	versionRepo       repo.DatasetVersionRepoInterface
	versionSourceRepo repo.DatasetVersionSourceRepoInterface
	versionFileRepo   repo.DatasetVersionFileRepoInterface
}

// NewVersionManager 创建数据集版本管理业务实例
func NewVersionManager(db *gorm.DB) DatasetVersionManager {
	return &versionManager{
		db:                db,
		datasetRepo:       repo.NewDatasetRepository(db),
		versionRepo:       repo.NewDatasetVersionRepository(db),
		versionSourceRepo: repo.NewDatasetVersionSourceRepository(db),
		versionFileRepo:   repo.NewDatasetVersionFileRepository(db),
	}
}

// UploadVersionFile 上传版本文件
func (vm *versionManager) UploadVersionFile(ctx context.Context, header *common.Header, uploadCtx *UploadRequest) error {
	logger := trace.GetLogger(ctx)

	// Get dataset to check ownership and permissions
	dataset, err := vm.datasetRepo.GetByID(ctx, vm.db, uploadCtx.DatasetID)
	if err != nil {
		return NewErrNotFound("dataset", uploadCtx.DatasetID)
	}

	// Check ownership - user must be the owner of the dataset
	if dataset.OwnerID != uploadCtx.UserID {
		return NewErrPermissionDenied("user is not the owner of this dataset")
	}

	// Get version to check status
	version, err := vm.versionRepo.GetByID(ctx, vm.db, uploadCtx.VersionID)
	if err != nil {
		return NewErrNotFound("version", uploadCtx.VersionID)
	}

	// Check version status - must be Empty or Uploading
	if version.Status != "EMPTY" && version.Status != "Uploading" {
		return NewErrValidation("version_status",
			"version status must be Empty or Uploading, current status: "+version.Status)
	}

	// Prepare the request for the worker client with all required parameters
	workerReq := workerclient.UploadFilesRequest{
		SourceID:         version.SourceID,           // 最终存储路径ID
		Category:         dataset.Category,           // 数据集分类
		Format:           dataset.Format,             // 数据集格式
		OriginalFileName: uploadCtx.OriginalFileName, // nginx存储文件路径名称
		FileName:         uploadCtx.FileName,         // 保存文件名称
		FileSizeBytes:    uploadCtx.FileSizeBytes,    // 前端传的文件大小
	}

	logger.Infof("worker req OriginalFileName: %s, FileName: %s", workerReq.OriginalFileName, workerReq.FileName)

	// Call worker to handle file moving
	// worker工作：文件大小校验(不超过1g）、前端传的size合理性校验（不超过配置阈值）、当前目录下文件总数量校验（一个version不超过100个）、文件格式校验
	result, err := workerclient.UploadFiles(ctx, header, dataset.ID, version.ID, workerReq)
	if err != nil {
		return NewErrInternal(err)
	}

	// Check if the operation was successful
	if result.Status == "failed" {
		return NewErrInternalWithMessage("failed to move files from nginx temporary location")
	}

	// Always start a transaction to ensure data consistency
	if err := vm.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// If version status is EMPTY, update status and storage path
		// 说明是第一次上传
		if version.Status == "EMPTY" {
			// Update version status
			version.Status = "Uploading"
			if err := vm.versionRepo.Update(ctx, tx, version); err != nil {
				return err
			}

			// Get version source and update storage path
			versionSource, err := vm.versionSourceRepo.GetByID(ctx, tx, version.SourceID)
			if err != nil {
				return err
			}
			versionSource.FileStoragePath = result.StoragePath
			if err := vm.versionSourceRepo.Update(ctx, tx, versionSource); err != nil {
				return err
			}
		}

		// Insert file information into the new table, updating existing records for files with the same name
		for _, file := range result.SuccessFiles {
			// Parse the modified time from string to time.Time
			modifiedAt, parseErr := time.Parse(time.RFC3339, file.ModifiedAt)
			if parseErr != nil {
				// If parsing fails, use current time
				modifiedAt = time.Now()
				logger.Warnf("Failed to parse modified time for file %s: %v, using current time", file.Name, parseErr)
			}

			versionFile := &api.DatasetVersionFile{
				DatasetID:  dataset.ID,
				VersionID:  version.ID,
				Name:       file.Name,
				Size:       file.Size,
				ModifiedAt: modifiedAt,
			}

			// Use upsert to insert new files or update existing ones with the same name
			if err := vm.versionFileRepo.Upsert(ctx, tx, versionFile); err != nil {
				return fmt.Errorf("failed to upsert file info for %s: %w", file.Name, err)
			}
		}

		return nil
	}); err != nil {
		return NewErrInternal(err)
	}

	return nil
}

// AddVersion 添加版本
func (vm *versionManager) AddVersion(
	ctx context.Context,
	datasetID string,
	version *api.DatasetVersion,
) (id types.UUID, err error) {
	// TODO: 实现添加版本的业务逻辑
	// 1. 权限检查
	// 2. 创建版本记录
	// 3. 返回结果
	_, _, _ = ctx, datasetID, version
	return types.NewUUID(), nil
}

// GetVersion 获取版本详情
func (vm *versionManager) GetVersion(
	ctx context.Context,
	datasetID types.UUID,
	versionID types.UUID,
	paging types.Paging,
	path string,
) (*api.DatasetVersion, error) {
	// Get version from repository
	version, err := vm.versionRepo.GetByID(ctx, vm.db, versionID)
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, NewErrNotFound("version", versionID)
		}
		return nil, NewErrInternal(err)
	}

	// Verify that the version belongs to the dataset
	if version.DatasetID != datasetID {
		return nil, NewErrValidation("version", "version does not belong to the specified dataset")
	}

	// TODO: wy Check version ownership/permissions (私有、共享)

	return version, nil
}

func (vm *versionManager) ListVersionFiles(
	ctx context.Context,
	datasetID string,
	versionID string,
	paging types.Paging,
	path string,
) (*[]api.FileInfo, int, error) {
	// TODO: 实现获取版本文件的业务逻辑
	// 1. 权限检查
	// 2. 处理分页和路径参数
	// 3. 获取文件列表
	// 4. 返回结果
	_, _, _, _, _ = ctx, datasetID, versionID, paging, path
	return nil, 0, nil
}

// UpdateVersion 更新版本
func (vm *versionManager) UpdateVersion(
	ctx context.Context,
	datasetID string,
	versionID string,
	description string,
) error {
	// TODO: 实现更新版本的业务逻辑
	// 1. 权限检查
	// 2. 更新版本记录
	_, _, _, _ = ctx, datasetID, versionID, description
	return nil
}

// BatchDeleteVersions 批量删除版本
func (vm *versionManager) BatchDeleteVersions(
	ctx context.Context,
	datasetID string,
	versionIDs []string,
	force bool,
) (*api.BatchDeletionResult, error) {
	// TODO: 实现批量删除版本的业务逻辑
	// 1. 权限检查
	// 2. 检查是否可以安全删除
	// 3. 执行批量删除操作
	// 4. 返回结果
	_, _, _, _ = ctx, datasetID, versionIDs, force
	return nil, nil
}

// ListVersions 列出版本
func (vm *versionManager) ListVersions(
	ctx context.Context,
	datasetID string,
	paging types.Paging,
) (*[]DatasetVersionListItem, int, error) {
	// TODO: 实现列出版本的业务逻辑
	// 1. 权限检查
	// 2. 根据数据集ID查询版本列表
	// 3. 处理分页
	// 4. 返回结果
	_, _, _ = ctx, datasetID, paging
	return nil, 0, nil
}

// BatchGetVersions 批量获取版本
func (vm *versionManager) BatchGetVersions(
	ctx context.Context,
	versionIDs []*string,
) ([]*api.DatasetVersionBasic, error) {
	// TODO: 实现批量获取版本的业务逻辑
	// 1. 权限检查
	// 2. 根据版本引用列表查询版本信息
	// 3. 返回结果
	_, _ = ctx, versionIDs
	return nil, nil
}

// VersionComplete 版本完成
func (vm *versionManager) VersionComplete(ctx context.Context, header *common.Header, datasetID types.UUID, versionID types.UUID) error {
	// Get dataset to check ownership and permissions
	dataset, err := vm.datasetRepo.GetByID(ctx, vm.db, datasetID)
	if err != nil {
		return NewErrNotFound("dataset", datasetID)
	}

	// Check ownership - user must be the owner of the dataset
	if dataset.OwnerID != header.User.Id {
		return NewErrPermissionDenied("user is not the owner of this dataset")
	}

	// Get version to check status
	version, err := vm.versionRepo.GetByID(ctx, vm.db, versionID)
	if err != nil {
		return NewErrNotFound("version", versionID)
	}

	// Verify that the version belongs to the dataset
	if version.DatasetID != datasetID {
		return NewErrValidation("version", "version does not belong to the specified dataset")
	}

	// Check version status - if already available, return directly
	if version.Status == "Available" {
		return nil
	}

	// Validate version status - must be Uploading to be completed
	// TODO: wy 待添加其他状态（其他import method）
	if version.Status != "Uploading" {
		return NewErrValidation("version_status",
			"version status must be Uploading to complete, current status: "+version.Status)
	}

	// Call worker to handle completion (fake implementation)
	result, err := workerclient.CompleteUpload(ctx, header, datasetID, versionID)
	if err != nil {
		// Update version status on failure without transaction since we're only updating one table
		version.Status = "Complete_failed"
		if updateErr := vm.versionRepo.Update(ctx, vm.db, version); updateErr != nil {
			zap.L().Warn("Failed to update version status after complete failure",
				zap.Error(updateErr))
			return fmt.Errorf("%w: failed to update version status: %v", errors.NewRPCError(codes.FailOnDBOperations, "database operation failed"), updateErr)
		}

		return fmt.Errorf("failed to call worker complete version upload: %v", err)
	}

	// Update version information (including size) and status in a transaction
	if txErr := vm.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Update version size and status to Quota_pending
		version.TotalSizeBytes = result.TotalSize
		version.Status = "quota_pending"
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

	// TODO: wy 调用quotamanager进行配额校正，如果是网络问题，retryhandler中一直retry直到成功，并更新数据库为available
	// For now, we'll skip quota management as it requires additional setup
	/*
		if err := vm.quotaManager.ReduceQuota(ctx, dataset.OwnerID, result.TotalSize); err != nil {
			// Use transaction to update version status on quota failure
			if txErr := vm.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
				version.Status = "Quota_Failed"
				return vm.versionRepo.Update(ctx, tx, version)
			}); txErr != nil {
				zap.L().Error("Failed to update version status after quota failure",
					zap.Error(txErr), zap.String("version_id", versionID.String()))
			}
			return fmt.Errorf("quota adjustment failed: %w", err)
		}
	*/

	// Update version status to Available without transaction since we're only updating one table
	version.Status = "Available"
	if err := vm.versionRepo.Update(ctx, vm.db, version); err != nil {
		return NewErrInternal(err)
	}

	return nil
}

// DeleteTempFiles 删除临时文件
func (vm *versionManager) DeleteTempFiles(
	ctx context.Context,
	datasetID string,
	versionID string,
	fileNames []string,
	deleteAllFiles bool,
) (*TempFileDeletionResult, error) {
	// TODO: 实现删除临时文件的业务逻辑
	// 1. 权限检查
	// 2. 根据参数确定要删除的文件
	// 3. 执行删除操作
	// 4. 返回结果
	_, _, _, _, _ = ctx, datasetID, versionID, fileNames, deleteAllFiles
	return nil, nil
}

// ShareVersion 分享版本
func (vm *versionManager) ShareVersion(
	ctx context.Context,
	datasetID string,
	versionID string,
	options *ShareVersionOptions,
) error {
	// TODO: 实现分享版本的业务逻辑
	// 1. 权限检查
	// 2. 创建新数据集和版本
	// 3. 复制版本数据
	_, _, _, _ = ctx, datasetID, versionID, options
	return nil
}
