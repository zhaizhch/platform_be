// Package internalapi provides internal APIs for the dataset manager service.
package internalapi

import (
	"context"
	"encoding/json"
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/repo"

	"go.uber.org/zap"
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
	// Query all versions to check extra_info and other statuses
	statuses := []types.DatasetVersionState{}

	// Use the repository directly to get versions with dataset info
	versionRepo := repo.NewDatasetVersionRepository()
	versionsWithDatasetInfo, err := versionRepo.GetVersionsWithDatasetInfoByStatuses(context.Background(), db, statuses)
	if err != nil {
		zap.S().Errorf("GetDatasetVersionQuotaUsage: failed to get versions: %v", err)
		return DatasetVersionQuotaUsageResult{}, fmt.Errorf(
			"failed to get versions with dataset info by statuses: %w",
			err,
		)
	}

	zap.S().Infof("GetDatasetVersionQuotaUsage: found %d versions to check", len(versionsWithDatasetInfo))

	result := DatasetVersionQuotaUsageResult{
		ActiveVersions: make([]DatasetVersionQuotaUsageInfo, 0, len(versionsWithDatasetInfo)),
	}

	for _, versionWithDataset := range versionsWithDatasetInfo {
		totalSizeStr := "nil"
		if versionWithDataset.TotalSizeBytes != nil {
			totalSizeStr = fmt.Sprintf("%d", *versionWithDataset.TotalSizeBytes)
		}
		zap.S().Debugf(
			"GetDatasetVersionQuotaUsage Detail: VerID=%s, Status=%s, Method=%s, Input=%d, Total=%s, Extra=%s",
			versionWithDataset.VersionID,
			versionWithDataset.Status,
			versionWithDataset.ImportMethod,
			versionWithDataset.InputSizeBytes,
			totalSizeStr,
			string(versionWithDataset.ExtraInfo),
		)

		var size int64

		//nolint:nestif // The logic is verified and clear, although nested.
		if versionWithDataset.ImportMethod == types.DatasetImportMethodPreprocess {
			// Check quota_allocated flag in extra_info
			var calculateQuota bool
			if len(versionWithDataset.ExtraInfo) > 0 {
				var extraInfo map[string]interface{}
				if err := json.Unmarshal(versionWithDataset.ExtraInfo, &extraInfo); err == nil {
					if val, ok := extraInfo["quota_allocated"]; ok {
						if allocated, ok := val.(bool); ok && allocated {
							calculateQuota = true
						}
					}
				}
			}

			if calculateQuota {
				if versionWithDataset.TotalSizeBytes != nil {
					size = *versionWithDataset.TotalSizeBytes
				} else {
					size = versionWithDataset.InputSizeBytes
				}
			} else {
				size = 0
			}
		} else {
			// For other import methods
			if versionWithDataset.TotalSizeBytes != nil {
				size = *versionWithDataset.TotalSizeBytes
			} else {
				size = versionWithDataset.InputSizeBytes
			}
		}

		// Only add to result if size > 0 to avoid sending zero usage records
		if size > 0 {
			result.ActiveVersions = append(result.ActiveVersions, DatasetVersionQuotaUsageInfo{
				DatasetID:      versionWithDataset.DatasetID,
				VersionID:      versionWithDataset.VersionID,
				OrganizationID: versionWithDataset.OrganizationID,
				ProjectID:      versionWithDataset.ProjectID,
				OwnerID:        versionWithDataset.OwnerID,
				OwnerType:      versionWithDataset.OwnerType.String(),
				TotalSize:      size,
				Status:         string(versionWithDataset.Status),
			})
		}
	}

	result.Total = len(result.ActiveVersions)
	zap.S().Infof("GetDatasetVersionQuotaUsage: completed. Total active versions with quota: %d", result.Total)
	return result, nil
}
