// Package business provides the business logic for dataset management failover.
package business

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/components"
	"gitlab.bjuci.io/platform-be/internal/common/env"
	"gitlab.bjuci.io/platform-be/internal/common/redis"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/constants"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/infra/client/workerclient"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/repo"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/utils"
	ticketmanagerapi "gitlab.bjuci.io/platform-be/internal/platformcenter/ticketmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/ticketmanager/internalapi"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	goRedis "github.com/redis/go-redis/v9"
	"go.uber.org/zap"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

const (
	// DatasetFailoverLockKey 数据集服务故障转移分布式锁键
	DatasetFailoverLockKey = "dataset_service_failover_lock"
)

// FailoverManager 处理数据集服务的故障转移逻辑
type FailoverManager struct {
	components     components.PlatformComponents
	datasetManager DatasetManager
	versionManager DatasetVersionManager
	redisClient    *goRedis.Client
}

// NewFailoverManager 创建一个新的故障转移管理器
func NewFailoverManager(
	comp components.PlatformComponents,
	datasetManager DatasetManager,
	versionManager DatasetVersionManager,
) *FailoverManager {
	return &FailoverManager{
		components:     comp,
		datasetManager: datasetManager,
		versionManager: versionManager,
		redisClient:    comp.GetRedis(),
	}
}

// ProcessFailover 处理故障转移逻辑
func (fm *FailoverManager) ProcessFailover(ctx context.Context) error {
	// 获取分布式锁
	runFlag, err := redis.RequireFailover(ctx, fm.redisClient, DatasetFailoverLockKey, constants.LockExpiration())
	if err != nil {
		return fmt.Errorf("failed to require failover: %w", err)
	}
	if !runFlag {
		return nil
	}

	zap.S().Info("Starting dataset service failover process")

	// 定义所有需要处理的非终态状态
	nonTerminalStates := []types.DatasetVersionState{
		types.DatasetVersionStateQuotaPending,
		types.DatasetVersionStateEmpty,
		types.DatasetVersionStateInputQuotaPending,
		types.DatasetVersionStatePreCalculated,
		// 删除相关状态
		types.DatasetVersionStateDeleting,
	}

	// 获取版本仓库实例
	versionRepo := repo.NewDatasetVersionRepository()

	// 计算卡顿超时阈值：只处理 updated_at 在该时间之前的版本
	stuckTimeout := constants.StuckTimeout()
	beforeTime := time.Now().Add(-stuckTimeout)

	// 一次性获取所有处于非终态且超过卡顿时间的版本
	versions, err := versionRepo.GetVersionsWithDatasetInfoByStatusesAndTime(
		ctx,
		fm.components.GetDB(),
		nonTerminalStates,
		beforeTime,
	)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			zap.S().Info("No versions found in non-terminal states")
			return nil
		}
		return fmt.Errorf("failed to get versions with dataset info by statuses and time: %w", err)
	}

	if len(versions) == 0 {
		zap.S().Info("No stuck versions found in non-terminal states")
		return nil
	}

	zap.S().Infof("Found %d stuck versions (updated_at before %v, timeout=%v)",
		len(versions), beforeTime, stuckTimeout)

	// 处理每个卡住的版本，根据 import_method 和 status 执行相应操作
	for _, versionInfo := range versions {
		if err := fm.processVersion(ctx, versionInfo); err != nil {
			zap.S().Errorf("Failed to process version %s: %v", versionInfo.VersionID, err)
			return err
		}
	}

	zap.S().Info("Completed dataset service failover process")
	return nil
}

// processVersion 根据import_method和status处理单个版本
func (fm *FailoverManager) processVersion(
	ctx context.Context,
	versionInfo *api.VersionWithDatasetInfo,
) error {
	// 获取完整的版本对象
	versionRepo := repo.NewDatasetVersionRepository()
	version, err := versionRepo.GetByID(ctx, fm.components.GetDB(), types.MustParseUUID(versionInfo.VersionID))
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			zap.S().Warnf("Version %s not found, skipping failover", versionInfo.VersionID)
			return nil
		}
		return fmt.Errorf("failed to get version: %w", err)
	}

	zap.S().Infof("Processing version %s with import_method=%s, status=%s",
		versionInfo.VersionID, version.ImportMethod, version.Status)

	// 根据 import_method 和 status 路由到不同的处理逻辑
	switch version.ImportMethod {
	case types.DatasetImportMethodSaveAs:
		return fm.handleSaveAsVersion(ctx, version, versionInfo)
	case types.DatasetImportMethodManualUpload:
		return fm.handleManualUploadVersion(ctx, version, versionInfo)
	default:
		// 对于其他 import_method，根据 status 处理
		return fm.handleOtherVersion(ctx, version, versionInfo)
	}
}

// handleSaveAsVersion 处理SAVE_AS方式的版本
func (fm *FailoverManager) handleSaveAsVersion(
	ctx context.Context,
	version *api.DatasetVersion,
	versionInfo *api.VersionWithDatasetInfo,
) error {
	// 检查是否已经是终态
	if utils.IsSaveAsTaskInFinalState(version.Status) {
		zap.S().Debugf("Version %s is already in final state, skipping", versionInfo.VersionID)
		return nil
	}

	// 根据当前状态执行不同的处理逻辑
	switch version.Status {
	case types.DatasetVersionStateQuotaPending:
		return fm.handleQuotaPendingVersion(ctx, version)
	case types.DatasetVersionStateEmpty:
		return fm.handleEmptyVersion(ctx, version)
	default:
		zap.S().Debugf("Version %s is in state %s, no specific failover action defined",
			versionInfo.VersionID, version.Status)
	}
	return nil
}

// handleManualUploadVersion 处理MANUAL_UPLOAD方式的版本
func (fm *FailoverManager) handleManualUploadVersion(
	ctx context.Context,
	version *api.DatasetVersion,
	versionInfo *api.VersionWithDatasetInfo,
) error {
	// 检查是否已经是终态
	if utils.IsManualUploadTaskInFinalState(version.Status) {
		zap.S().Debugf("Version %s is already in final state, skipping", versionInfo.VersionID)
		return nil
	}

	// 根据当前状态执行不同的处理逻辑
	switch version.Status {
	case types.DatasetVersionStateInputQuotaPending:
		return fm.handleInputQuotaPendingVersion(ctx, version)
	case types.DatasetVersionStatePreCalculated:
		return fm.handlePreCalculatedVersion(ctx, version)
	case types.DatasetVersionStateQuotaPending:
		return fm.handleQuotaPendingManualUploadVersion(ctx, version)
	default:
		zap.S().Debugf("Version %s is in state %s, no specific failover action defined",
			versionInfo.VersionID, version.Status)
	}
	return nil
}

// handleOtherVersion 处理其他方式的版本（主要根据status处理）
func (fm *FailoverManager) handleOtherVersion(
	ctx context.Context,
	version *api.DatasetVersion,
	versionInfo *api.VersionWithDatasetInfo,
) error {
	// 根据 status 处理
	switch version.Status {
	case types.DatasetVersionStateDeleting:
		return fm.handleDeletingVersion(ctx, version, versionInfo)
	case types.DatasetVersionStateQuotaPending:
		// 分享版本的处理（非个人所有权）
		if versionInfo.OwnerType != types.OwnerTypeUser {
			return fm.handleSharedVersion(ctx, version, versionInfo)
		}
		// Handle normal upload version (UPLOAD)
		if version.ImportMethod == types.DatasetImportMethodUpload {
			return fm.handleQuotaPendingUploadVersion(ctx, version)
		}
	default:
		zap.S().Debugf("Version %s with import_method=%s, status=%s has no specific failover action",
			versionInfo.VersionID, version.ImportMethod, version.Status)
	}
	return nil
}

// handleDeletingVersion 处理DELETING状态的版本
func (fm *FailoverManager) handleDeletingVersion(
	ctx context.Context,
	version *api.DatasetVersion,
	versionInfo *api.VersionWithDatasetInfo,
) error {
	zap.S().Infof("Handling DELETING version %s", version.ID.String())

	// 使用版本的所有者信息创建 header
	header := &pbcommon.Header{
		User: &pbcommon.User{
			Id: versionInfo.OwnerID,
		},
		Context: &pbcommon.Context{
			OrganizationId: versionInfo.OrganizationID,
			ProjectId:      versionInfo.ProjectID,
		},
	}

	// 对单个版本进行分类
	versions := []*api.DatasetVersion{version}
	versionIDs := []types.UUID{version.ID}

	versionsToDeleteFiles, versionsToDeleteLinks, err := fm.versionManager.CategorizeVersionsByReferenceCount(
		ctx,
		versions,
		versionIDs,
	)
	if err != nil {
		return fmt.Errorf("failed to categorize version: %w", err)
	}

	// 调用 versionManager 的 HandleAsyncDeletion 方法继续执行删除操作
	if err := fm.versionManager.HandleAsyncDeletion(ctx, header, versionsToDeleteFiles, versionsToDeleteLinks); err != nil {
		return fmt.Errorf("failed to handle async deletion: %w", err)
	}

	zap.S().Infof("Successfully handled DELETING version %s", version.ID.String())
	return nil
}

// handleSharedVersion 处理分享版本（非个人所有权且QuotaPending状态）
func (fm *FailoverManager) handleSharedVersion(
	ctx context.Context,
	version *api.DatasetVersion,
	versionInfo *api.VersionWithDatasetInfo,
) error {
	zap.S().Infof("Handling shared version %s in QuotaPending state", version.ID.String())

	// 获取版本源信息以获取存储路径
	versionSourceRepo := repo.NewDatasetVersionSourceRepository()
	versionSource, err := versionSourceRepo.GetByID(ctx, fm.components.GetDB(), version.SourceID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			zap.S().Warnf("Version source not found for version %s, skipping", version.ID.String())
			return nil
		}
		return fmt.Errorf("failed to get version source: %w", err)
	}

	// 创建模拟的 createDirResp
	createDirResp := &workerclient.CreateDirectoryResult{
		StoragePath:  versionSource.FileStoragePath,
		SoftLinkPath: version.StoragePath,
	}

	// 创建包含所有者信息的 header
	header := &pbcommon.Header{
		User: &pbcommon.User{
			Id: versionInfo.OwnerID,
		},
		Context: &pbcommon.Context{
			OrganizationId: versionInfo.OrganizationID,
			ProjectId:      versionInfo.ProjectID,
		},
	}

	// 获取原始版本信息
	originalVersion, err := fm.versionManager.GetVersion(ctx, header, version.DatasetID, version.ID)
	if err != nil {
		return fmt.Errorf("failed to get original version: %w", err)
	}

	// 创建一个新的 dataset
	dataset := &api.Dataset{
		OwnerID:        versionInfo.OwnerID,
		OwnerType:      versionInfo.OwnerType,
		OrganizationID: types.MustParseUUID(versionInfo.OrganizationID),
		ProjectID:      types.MustParseUUID(versionInfo.ProjectID),
	}

	// 继续执行配额扣减
	if err := fm.versionManager.HandleShareVersionQuotaDeduction(
		ctx,
		dataset,
		version,
		originalVersion,
		header,
		createDirResp,
		false,
		false,
	); err != nil {
		return fmt.Errorf("failed to handle share version quota deduction: %w", err)
	}

	// 更新到可用状态
	if err := fm.versionManager.UpdateToAvailableState(ctx, dataset, version); err != nil {
		return fmt.Errorf("failed to update to available state: %w", err)
	}

	zap.S().Infof("Successfully handled shared version %s", version.ID.String())
	return nil
}

// ============================================================================
// SAVE_AS方式的数据集故障转移处理逻辑
// ============================================================================

// handleQuotaPendingVersion 处理处于quotaPending状态的版本
func (fm *FailoverManager) handleQuotaPendingVersion(
	ctx context.Context,
	version *api.DatasetVersion,
) error {
	zap.S().Infof("Handling quotaPending version %s", version.ID.String())

	// For quotaPending state, we need to retry quota deduction
	// This would typically involve calling the quota manager again
	// We'll try to continue the SAVE_AS process from where it left off

	// Get the complete version with dataset info
	versionWithDataset, err := fm.getVersionWithDatasetInfo(ctx, version.ID)
	if err != nil {
		return fmt.Errorf("failed to get version with dataset info: %w", err)
	}
	if versionWithDataset == nil {
		zap.S().Warnf("Version %s not found in non-terminal states, skipping", version.ID.String())
		return nil
	}

	// Try to continue the quota deduction process
	if err := fm.continueSaveAsQuotaDeduction(ctx, version, versionWithDataset); err != nil {
		zap.S().Errorf("Failed to continue quota deduction for version %s: %v", version.ID.String(), err)
		return err
	}

	zap.S().Infof("Successfully continued quota deduction for version %s", version.ID.String())
	return nil
}

// handleEmptyVersion 处理处于empty状态的版本
func (fm *FailoverManager) handleEmptyVersion(
	ctx context.Context,
	version *api.DatasetVersion,
) error {
	zap.S().Infof("Handling empty version %s", version.ID.String())

	// For empty state, we need to retry the complete process
	// This would involve calling the worker again to complete the saveas operation

	// Get the complete version with dataset info
	versionWithDataset, err := fm.getVersionWithDatasetInfo(ctx, version.ID)
	if err != nil {
		return fmt.Errorf("failed to get version with dataset info: %w", err)
	}
	if versionWithDataset == nil {
		zap.S().Warnf("Version %s not found in non-terminal states, skipping", version.ID.String())
		return nil
	}

	// Try to continue the complete process
	if err := fm.continueSaveAsCompleteProcess(ctx, version, versionWithDataset); err != nil {
		zap.S().Errorf("Failed to continue complete process for version %s: %v", version.ID.String(), err)
		return err
	}

	zap.S().Infof("Successfully continued complete process for version %s", version.ID.String())
	return nil
}

// getVersionWithDatasetInfo 获取版本及数据集信息
func (fm *FailoverManager) getVersionWithDatasetInfo(
	ctx context.Context,
	versionID types.UUID,
) (*api.VersionWithDatasetInfo, error) {
	versionRepo := repo.NewDatasetVersionRepository()
	versionInfo, err := versionRepo.GetVersionWithDatasetInfoByID(ctx, fm.components.GetDB(), versionID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get version with dataset info: %w", err)
	}

	return versionInfo, nil
}

// deleteVersionIfMissingSaveAsPath deletes a version if it's missing the SaveasStoragePath field
// Returns true if the version was deleted, false otherwise
func (fm *FailoverManager) deleteVersionIfMissingSaveAsPath(
	ctx context.Context,
	version *api.DatasetVersion,
	stateName string,
) (bool, error) {
	if version.SaveasStoragePath == "" {
		zap.S().Errorf(
			"Version %s is in %s state but missing SaveasStoragePath. Deleting version.",
			version.ID.String(),
			stateName,
		)
		// Delete the version since it's missing required data
		versionRepo := repo.NewDatasetVersionRepository()
		if err := versionRepo.Delete(ctx, fm.components.GetDB(), version.ID); err != nil {
			zap.S().Errorf("Failed to delete version %s: %v", version.ID.String(), err)
			return false, err
		}
		zap.S().Infof("Successfully deleted version %s due to missing SaveasStoragePath", version.ID.String())
		return true, nil
	}
	return false, nil
}

// continueSaveAsQuotaDeduction 继续SAVE_AS配额扣减过程
func (fm *FailoverManager) continueSaveAsQuotaDeduction(
	ctx context.Context,
	version *api.DatasetVersion,
	versionWithDataset *api.VersionWithDatasetInfo,
) error {
	zap.S().Infof("Continuing quota deduction for SAVE_AS version %s", version.ID.String())

	// Check if we have the source path, delete version if missing
	deleted, err := fm.deleteVersionIfMissingSaveAsPath(ctx, version, "quotaPending")
	if err != nil {
		return err
	}
	if deleted {
		return nil
	}

	// Get the version source to get the storage paths
	versionSourceRepo := repo.NewDatasetVersionSourceRepository()
	versionSource, err := versionSourceRepo.GetByID(ctx, fm.components.GetDB(), version.SourceID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			zap.S().Warnf("Version source not found for version %s, skipping", version.ID.String())
			return nil
		}
		zap.S().Errorf("Failed to get version source for version %s: %v", version.ID.String(), err)
		return err
	}

	// Create a header for the worker client calls
	// We'll use the dataset owner information to create the header
	header := &pbcommon.Header{
		User: &pbcommon.User{
			Id: versionWithDataset.OwnerID,
		},
		Context: &pbcommon.Context{
			OrganizationId: versionWithDataset.OrganizationID,
			ProjectId:      versionWithDataset.ProjectID,
		},
	}

	// Create dirSizeResp using TotalSizeBytes from version instead of calling workerclient
	var totalSize int64
	if version.TotalSizeBytes != nil {
		totalSize = *version.TotalSizeBytes
	}

	dirSizeResp := &workerclient.DirectorySizeResult{
		TotalSize: totalSize,
	}

	// Create data directories result using paths from version and version source
	createDirResp := &workerclient.CreateDirectoryResult{
		StoragePath:  versionSource.FileStoragePath,
		SoftLinkPath: version.StoragePath,
	}

	// Create requestVersion with only SaveasStoragePath field
	requestVersion := &api.DatasetVersion{
		SaveasStoragePath: version.SaveasStoragePath,
	}

	// Call fm.versionManager.HandleSaveAsQuota to retry quota deduction
	if err := fm.versionManager.HandleSaveAsQuota(ctx, header, version, dirSizeResp); err != nil {
		zap.S().Errorf("Failed to handle quota deduction for version %s: %v", version.ID.String(), err)
		fm.versionManager.CleanupVersionAndDirectories(
			ctx,
			header,
			version,
			versionSource.FileStoragePath,
			version.SaveasStoragePath,
		)
		return nil // 没有quota扣减说明无法saveas，清理版本和目录，不返回error
	}

	// Complete the save as process
	if err := fm.versionManager.CompleteSaveAsProcess(ctx, header, version, requestVersion, createDirResp, dirSizeResp); err != nil {
		return err
	}

	zap.S().Infof("Successfully continued quota deduction for version %s, status updated to EMPTY", version.ID.String())
	return nil
}

// continueSaveAsCompleteProcess 继续SAVE_AS完成过程
func (fm *FailoverManager) continueSaveAsCompleteProcess(
	ctx context.Context,
	version *api.DatasetVersion,
	versionWithDataset *api.VersionWithDatasetInfo,
) error {
	zap.S().Infof("Continuing complete process for SAVE_AS version %s", version.ID.String())

	// Check if we have the source path, delete version if missing
	deleted, err := fm.deleteVersionIfMissingSaveAsPath(ctx, version, "empty")
	if err != nil {
		return err
	}
	if deleted {
		return nil
	}

	// Create a header for the worker client calls
	header := &pbcommon.Header{
		User: &pbcommon.User{
			Id: versionWithDataset.OwnerID,
		},
		Context: &pbcommon.Context{
			OrganizationId: versionWithDataset.OrganizationID,
			ProjectId:      versionWithDataset.ProjectID,
		},
	}

	// Get the version source to get the storage paths
	versionSourceRepo := repo.NewDatasetVersionSourceRepository()
	versionSource, err := versionSourceRepo.GetByID(ctx, fm.components.GetDB(), version.SourceID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			zap.S().Warnf("Version source not found for version %s, skipping", version.ID.String())
			return nil
		}
		zap.S().Errorf("Failed to get version source for version %s: %v", version.ID.String(), err)
		return err
	}

	// Create data directories result using paths from version and version source
	createDirResp := &workerclient.CreateDirectoryResult{
		StoragePath:  versionSource.FileStoragePath,
		SoftLinkPath: version.StoragePath,
	}

	// Create dirSizeResp using TotalSizeBytes from version instead of calling workerclient
	var totalSize int64
	if version.TotalSizeBytes != nil {
		totalSize = *version.TotalSizeBytes
	}

	dirSizeResp := &workerclient.DirectorySizeResult{
		TotalSize: totalSize,
	}

	// Create a request version with the necessary information
	requestVersion := &api.DatasetVersion{
		BaseModel: types.BaseModel{
			ID: version.ID,
		},
		StoragePath: version.SaveasStoragePath,
	}

	// Call fm.versionManager.CompleteSaveAsProcess to complete the process
	if err := fm.versionManager.CompleteSaveAsProcess(ctx, header, version, requestVersion, createDirResp, dirSizeResp); err != nil {
		zap.S().Errorf("Failed to complete SAVE_AS process for version %s: %v", version.ID.String(), err)
		return err
	}

	zap.S().Infof("Successfully continued complete process for version %s", version.ID.String())
	return nil
}

// ============================================================================
// MANUAL_UPLOAD方式的数据集故障转移处理逻辑
// ============================================================================

// handleInputQuotaPendingVersion 处理处于InputQuotaPending状态的版本
func (fm *FailoverManager) handleInputQuotaPendingVersion(
	ctx context.Context,
	version *api.DatasetVersion,
) error {
	zap.S().Infof("Handling InputQuotaPending version %s", version.ID.String())

	// Get the complete version with dataset info
	versionWithDataset, err := fm.getVersionWithDatasetInfo(ctx, version.ID)
	if err != nil {
		return fmt.Errorf("failed to get version with dataset info: %w", err)
	}
	if versionWithDataset == nil {
		zap.S().Warnf("Version %s not found in non-terminal states, skipping", version.ID.String())
		return nil
	}

	// Try to continue the quota deduction process
	if err := fm.continueManualUploadQuotaDeduction(ctx, version, versionWithDataset); err != nil {
		zap.S().Errorf("Failed to continue quota deduction for version %s: %v", version.ID.String(), err)
		return err
	}

	zap.S().Infof("Successfully continued quota deduction for version %s", version.ID.String())
	return nil
}

// handlePreCalculatedVersion 处理处于PreCalculated状态的版本
func (fm *FailoverManager) handlePreCalculatedVersion(
	ctx context.Context,
	version *api.DatasetVersion,
) error {
	zap.S().Infof("Handling PreCalculated version %s", version.ID.String())

	// Get the complete version with dataset info
	versionWithDataset, err := fm.getVersionWithDatasetInfo(ctx, version.ID)
	if err != nil {
		return fmt.Errorf("failed to get version with dataset info: %w", err)
	}
	if versionWithDataset == nil {
		zap.S().Warnf("Version %s not found in non-terminal states, skipping", version.ID.String())
		return nil
	}

	// Try to continue the ticket processing
	if err := fm.continueManualUploadTicketProcessing(ctx, version, versionWithDataset); err != nil {
		zap.S().Errorf("Failed to continue ticket processing for version %s: %v", version.ID.String(), err)
		return err
	}

	zap.S().Infof("Successfully continued ticket processing for version %s", version.ID.String())
	return nil
}

// handleQuotaPendingManualUploadVersion 处理处于QuotaPending状态的MANUAL_UPLOAD版本
func (fm *FailoverManager) handleQuotaPendingManualUploadVersion(
	ctx context.Context,
	version *api.DatasetVersion,
) error {
	return fm.handleQuotaPendingVersionCommon(ctx, version, "MANUAL_UPLOAD")
}

// handleQuotaPendingUploadVersion 处理处于QuotaPending状态的UPLOAD版本
func (fm *FailoverManager) handleQuotaPendingUploadVersion(
	ctx context.Context,
	version *api.DatasetVersion,
) error {
	return fm.handleQuotaPendingVersionCommon(ctx, version, "UPLOAD")
}

func (fm *FailoverManager) handleQuotaPendingVersionCommon(
	ctx context.Context,
	version *api.DatasetVersion,
	logType string,
) error {
	zap.S().Infof("Handling QuotaPending %s version %s", logType, version.ID.String())

	// Get the complete version with dataset info
	versionWithDataset, err := fm.getVersionWithDatasetInfo(ctx, version.ID)
	if err != nil {
		return fmt.Errorf("failed to get version with dataset info: %w", err)
	}
	if versionWithDataset == nil {
		zap.S().Warnf("Version %s not found in non-terminal states, skipping", version.ID.String())
		return nil
	}

	var totalSize int64
	if version.TotalSizeBytes != nil {
		totalSize = *version.TotalSizeBytes
	}

	dataset := &api.Dataset{
		BaseModel:      types.BaseModel{ID: types.MustParseUUID(versionWithDataset.DatasetID)},
		ProjectID:      types.MustParseUUID(versionWithDataset.ProjectID),
		OrganizationID: types.MustParseUUID(versionWithDataset.OrganizationID),
		OwnerID:        versionWithDataset.OwnerID,
		OwnerType:      versionWithDataset.OwnerType,
	}

	// Call HandleQuotaDeductionForCallback to handle quota deduction and status update
	// This function will deduct quota and update status to Calculated (if size > 0) or CompleteFailed
	if err := fm.versionManager.HandleQuotaDeductionForCallback(ctx, dataset, version, totalSize, version.ImportMethod, true, false); err != nil {
		zap.S().
			Errorf("Failed to handle quota deduction for version %s: %v, adding to retry handler", version.ID.String(), err)
		// Create a new context with trace info for the async task to avoid context cancellation issues
		traceInfo, _ := trace.GetTraceInfo(ctx)
		asyncCtx := trace.SetTraceInfo(context.Background(), traceInfo.ID, traceInfo.User)

		// Register retry handler for quota deduction
		fm.versionManager.RegisterQuotaDeductionRetry(
			asyncCtx,
			dataset,
			version,
			totalSize,
			version.ImportMethod,
			true,
			false,
		)
		return nil
	}

	zap.S().Infof("Successfully handled QuotaPending %s version %s", logType, version.ID.String())
	return nil
}

// continueManualUploadQuotaDeduction 继续MANUAL_UPLOAD配额扣减过程
func (fm *FailoverManager) continueManualUploadQuotaDeduction(
	ctx context.Context,
	version *api.DatasetVersion,
	versionWithDataset *api.VersionWithDatasetInfo,
) error {
	zap.S().Infof("Continuing quota deduction for MANUAL_UPLOAD version %s", version.ID.String())

	// Add debug logging to understand token issues
	serviceToken := env.GetServiceToken()
	serviceTokenWithPrefix := env.GetServiceTokenWithPrefix()
	zap.S().Debugf("Service token debug - raw: '%s' (len: %d), with prefix: '%s' (len: %d)",
		serviceToken, len(serviceToken), serviceTokenWithPrefix, len(serviceTokenWithPrefix))

	// Create a header for the worker client calls
	// We'll use the dataset owner information to create the header
	header := &pbcommon.Header{
		User: &pbcommon.User{
			Id: versionWithDataset.OwnerID,
		},
		Context: &pbcommon.Context{
			OrganizationId: versionWithDataset.OrganizationID,
			ProjectId:      versionWithDataset.ProjectID,
		},
		Token: env.GetServiceTokenWithPrefix(), // Add service token for authentication
	}

	// Log the header to see if token is properly set
	zap.S().Debugf("Created header for quota deduction: %+v", header)

	// Call fm.versionManager.HandleManualCopyQuota to retry quota deduction
	if err := fm.versionManager.HandleManualCopyQuota(ctx, header, version); err != nil {
		zap.S().Errorf("Failed to handle quota deduction for version %s: %v", version.ID.String(), err)
		return err
	}

	zap.S().
		Infof("Successfully continued quota deduction for version %s, status updated to PreCalculated", version.ID.String())

	// After quota deduction, the version status should be PreCalculated
	// Now continue with ticket processing
	// Get the version source to get the storage paths
	versionSourceRepo := repo.NewDatasetVersionSourceRepository()
	versionSource, err := versionSourceRepo.GetByID(ctx, fm.components.GetDB(), version.SourceID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			zap.S().Warnf("Version source not found for version %s, skipping", version.ID.String())
			return nil
		}
		zap.S().Errorf("Failed to get version source for version %s: %v", version.ID.String(), err)
		return err
	}

	// Create data directories result using paths from version and version source
	createDirResp := &workerclient.CreateDirectoryResult{
		StoragePath:  versionSource.FileStoragePath,
		SoftLinkPath: version.StoragePath,
	}

	// Call createTicketDirect to continue ticket processing
	// We pass an empty comment since this is a failover process
	comment := ""
	ticketID, err := fm.createTicketDirect(ctx, header, version, comment, createDirResp)
	if err != nil {
		zap.S().Errorf("Failed to handle ticket processing for version %s: %v", version.ID.String(), err)
		// Update status to COMPLETE_FAILED
		if updateErr := fm.updateVersionStatusSafe(ctx, version, types.DatasetVersionStatePreCalculated, types.DatasetVersionStateCompleteFailed); updateErr != nil {
			zap.S().Errorf("Failed to update version status to complete failed: %v", updateErr)
		}
		return err
	}

	// Update status to EMPTY after successful ticket processing
	zap.S().Infof("Step 6: Updating status to EMPTY after successful ticket processing")
	if err := fm.updateVersionStatusSafe(ctx, version, types.DatasetVersionStatePreCalculated, types.DatasetVersionStateEmpty); err != nil {
		zap.S().Errorf("Failed to update version status to empty: %v", err)
		return fmt.Errorf("failed to update version status to empty: %w", err)
	}

	// Log the ticket ID if it was created
	if ticketID != nil {
		zap.S().
			Infof("Successfully completed failover for version %s with ticket ID %s", version.ID.String(), ticketID.String())
	} else {
		zap.S().Infof("Successfully completed failover for version %s", version.ID.String())
	}

	return nil
}

// continueManualUploadTicketProcessing 继续MANUAL_UPLOAD工单处理过程
func (fm *FailoverManager) continueManualUploadTicketProcessing(
	ctx context.Context,
	version *api.DatasetVersion,
	versionWithDataset *api.VersionWithDatasetInfo,
) error {
	zap.S().Infof("Continuing ticket processing for MANUAL_UPLOAD version %s", version.ID.String())

	// Add debug logging to understand token issues
	serviceToken := env.GetServiceToken()
	serviceTokenWithPrefix := env.GetServiceTokenWithPrefix()
	zap.S().Debugf("Service token debug - raw: '%s' (len: %d), with prefix: '%s' (len: %d)",
		serviceToken, len(serviceToken), serviceTokenWithPrefix, len(serviceTokenWithPrefix))

	// Create a header for the worker client calls
	header := &pbcommon.Header{
		User: &pbcommon.User{
			Id: versionWithDataset.OwnerID,
		},
		Context: &pbcommon.Context{
			OrganizationId: versionWithDataset.OrganizationID,
			ProjectId:      versionWithDataset.ProjectID,
		},
		Token: env.GetServiceTokenWithPrefix(), // Add service token for authentication
	}

	// Log the header to see if token is properly set
	zap.S().Debugf("Created header for ticket processing: %+v", header)

	// Get the version source to get the storage paths
	versionSourceRepo := repo.NewDatasetVersionSourceRepository()
	versionSource, err := versionSourceRepo.GetByID(ctx, fm.components.GetDB(), version.SourceID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			zap.S().Warnf("Version source not found for version %s, skipping", version.ID.String())
			return nil
		}
		zap.S().Errorf("Failed to get version source for version %s: %v", version.ID.String(), err)
		return err
	}

	// Create data directories result using paths from version and version source
	createDirResp := &workerclient.CreateDirectoryResult{
		StoragePath:  versionSource.FileStoragePath,
		SoftLinkPath: version.StoragePath,
	}

	// Call createTicketDirect to continue ticket processing
	// We pass an empty comment since this is a failover process
	comment := ""
	ticketID, err := fm.createTicketDirect(ctx, header, version, comment, createDirResp)
	if err != nil {
		zap.S().Errorf("Failed to handle ticket processing for version %s: %v", version.ID.String(), err)
		// Update status to COMPLETE_FAILED
		if updateErr := fm.updateVersionStatusSafe(ctx, version, types.DatasetVersionStatePreCalculated, types.DatasetVersionStateCompleteFailed); updateErr != nil {
			zap.S().Errorf("Failed to update version status to complete failed: %v", updateErr)
		}
		return err
	}

	// Update status to EMPTY after successful ticket processing
	zap.S().Infof("Step 6: Updating status to EMPTY after successful ticket processing")
	if err := fm.updateVersionStatusSafe(ctx, version, types.DatasetVersionStatePreCalculated, types.DatasetVersionStateEmpty); err != nil {
		zap.S().Errorf("Failed to update version status to empty: %v", err)
		return fmt.Errorf("failed to update version status to empty: %w", err)
	}

	// Log the ticket ID if it was created
	if ticketID != nil {
		zap.S().
			Infof("Successfully continued ticket processing for version %s with ticket ID %s", version.ID.String(), ticketID.String())
	} else {
		zap.S().Infof("Successfully continued ticket processing for version %s", version.ID.String())
	}

	return nil
}

// updateVersionStatusSafe updates the version status with locking and state checking
//
//nolint:unparam // expectedPrevStatus is kept as a parameter for future extensibility
func (fm *FailoverManager) updateVersionStatusSafe(
	ctx context.Context,
	version *api.DatasetVersion,
	expectedPrevStatus types.DatasetVersionState,
	newStatus types.DatasetVersionState,
) error {
	return fm.components.GetDB().Transaction(func(tx *gorm.DB) error {
		versionRepo := repo.NewDatasetVersionRepository()
		return versionRepo.UpdateVersionStatusWithLock(ctx, tx, version.ID, expectedPrevStatus, newStatus)
	})
}

// createTicketDirect creates a ticket directly using the internal API
func (fm *FailoverManager) createTicketDirect(
	ctx context.Context,
	header *pbcommon.Header,
	version *api.DatasetVersion,
	comment string,
	createDirResp *workerclient.CreateDirectoryResult,
) (*types.UUID, error) {
	log := zap.S().With(zap.String("version_id", version.ID.String()))

	// Get dataset to extract necessary information for ticket creation
	datasetRepo := repo.NewDatasetRepository()
	dataset, err := datasetRepo.GetByID(ctx, fm.components.GetDB(), version.DatasetID)
	if err != nil {
		log.Errorf("Failed to get dataset for ticket creation: %v", err)
		return nil, fmt.Errorf("failed to get dataset: %w", err)
	}

	// Format the current date as YYYYMMDD
	currentTime := time.Now()
	dateStr := currentTime.Format("20060102")

	// Create ticket title using the standardized format
	ticketTitle := utils.GenerateDataImportTicketTitle(dataset.Name, version.Name, dateStr)

	// Create ticket type and status
	ticketType := ticketmanagerapi.TicketTypeDataImport.String()
	ticketStatus := ticketmanagerapi.TicketStatusToBeProcessed.String() // Using the initial status

	// Prepare the ticket struct for CreateTicketDirect
	// Convert the extra info to JSON if needed (simplified for now)
	extraInfo := make(map[string]interface{})
	extraInfo["category"] = string(dataset.Category)
	extraInfo["format"] = string(dataset.Format)
	extraInfo["path"] = createDirResp.StoragePath
	extraInfo["size"] = version.InputSizeBytes

	// Convert extraInfo to JSON
	extraInfoJSON, err := json.Marshal(extraInfo)
	if err != nil {
		log.Errorf("Failed to marshal extra info: %v", err)
		return nil, fmt.Errorf("failed to marshal extra info: %w", err)
	}

	// Create the ticket object
	ticket := &ticketmanagerapi.Ticket{
		Title:          ticketTitle,
		Description:    &comment,
		Status:         ticketStatus,
		Type:           ticketType,
		CreatorID:      header.User.Id, // Use the user ID from header as creator
		OrganizationID: types.MustParseUUID(header.Context.OrganizationId),
		ProjectID:      types.MustParseUUID(header.Context.ProjectId),
		ExtraInfo:      datatypes.JSON(extraInfoJSON),
	}

	// Call CreateTicketDirect to create the ticket
	ticketID, err := internalapi.CreateTicketDirect(ctx, fm.components.GetDB(), ticket)
	if err != nil {
		log.Errorf("Failed to create ticket directly: %v", err)
		return nil, fmt.Errorf("failed to create ticket directly: %w", err)
	}

	log.Infof("Successfully created ticket with ID: %s", ticketID.String())
	return ticketID, nil
}
