package business

import (
	"context"
	"errors"
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/infra/client/workerclient"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/repo"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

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
	header *common.Header,
	uploadCtx *UploadRequest,
) error {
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
) (*api.DatasetVersion, error) {
	// Get version from repository
	version, err := vm.versionRepo.GetByID(ctx, vm.db, versionID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, NewErrNotFound("version", versionID)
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
func (vm *versionManager) VersionComplete(
	ctx context.Context,
	header *common.Header,
	datasetID types.UUID,
	versionID types.UUID,
) error {
	// TODO: 实现版本完成的业务逻辑
	// 1. 权限检查
	// 2. 验证版本状态
	// 3. 更新版本状态为完成
	_, _, _, _ = ctx, header, datasetID, versionID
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
