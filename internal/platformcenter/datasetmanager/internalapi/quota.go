// Package internalapi provides internal APIs for the dataset manager service.
package internalapi

import (
	"context"
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/repo"

	"gorm.io/gorm"
)

// DatasetVersionQuotaUsageInfo 表示数据集版本配额使用信息
type DatasetVersionQuotaUsageInfo struct {
	DatasetID      string `json:"dataset_id"`
	VersionID      string `json:"version_id"`
	OrganizationID string `json:"organization_id"`
	ProjectID      string `json:"project_id"`
	OwnerID        int64  `json:"owner_id"`
	OwnerType      string `json:"owner_type"`
	TotalSize      int64  `json:"total_size"`
	Status         string `json:"status"`
}

// DatasetVersionQuotaUsageResult 表示数据集版本配额使用情况结果
type DatasetVersionQuotaUsageResult struct {
	ActiveVersions []DatasetVersionQuotaUsageInfo `json:"active_versions"`
	Total          int                            `json:"total"`
}

// GetDatasetVersionQuotaUsage 获取所有状态为 Available 和 Deleting 的数据集版本列表
func GetDatasetVersionQuotaUsage(db *gorm.DB) (DatasetVersionQuotaUsageResult, error) {
	// Get versions with AVAILABLE and DELETING statuses along with dataset info
	// TODO: wy add more status
	statuses := []types.DatasetVersionState{
		types.DatasetVersionStateAvailable,
		types.DatasetVersionStateDeleting,
	}

	// Use the repository directly to get versions with dataset info
	versionRepo := repo.NewDatasetVersionRepository()
	versionsWithDatasetInfo, err := versionRepo.GetVersionsWithDatasetInfoByStatuses(context.Background(), db, statuses)
	if err != nil {
		return DatasetVersionQuotaUsageResult{}, fmt.Errorf(
			"failed to get versions with dataset info by statuses: %w",
			err,
		)
	}

	result := DatasetVersionQuotaUsageResult{
		ActiveVersions: make([]DatasetVersionQuotaUsageInfo, 0, len(versionsWithDatasetInfo)),
		Total:          len(versionsWithDatasetInfo),
	}

	for _, versionWithDataset := range versionsWithDatasetInfo {
		result.ActiveVersions = append(result.ActiveVersions, DatasetVersionQuotaUsageInfo{
			DatasetID:      versionWithDataset.DatasetID,
			VersionID:      versionWithDataset.VersionID,
			OrganizationID: versionWithDataset.OrganizationID,
			ProjectID:      versionWithDataset.ProjectID,
			OwnerID:        versionWithDataset.OwnerID,
			OwnerType:      versionWithDataset.OwnerType.String(),
			TotalSize:      versionWithDataset.TotalSizeBytes,
			Status:         string(versionWithDataset.Status),
		})
	}

	return result, nil
}
