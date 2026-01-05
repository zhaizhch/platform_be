// Package utils provides utility functions for generating paths
// used in dataset management operations.
//
//revive:disable:var-naming package-naming
package utils

import (
	"fmt"
	"path"

	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/constants"
)

// GenerateTargetStoragePath generates a target storage path
func GenerateTargetStoragePath(targetSourceID types.UUID) string {
	return fmt.Sprintf("%s/%s", constants.DatasetsPath, targetSourceID)
}

// GenerateSoftLinkPath generates a soft link path
func GenerateSoftLinkPath(
	orgID types.UUID,
	projectID types.UUID,
	userID int64,
	datasetID types.UUID,
	versionID types.UUID,
) string {
	var orgIDStr, projectIDStr string
	if orgID != (types.UUID{}) {
		orgIDStr = orgID.String()
	}
	if projectID != (types.UUID{}) {
		projectIDStr = projectID.String()
	}

	return path.Join(
		constants.DatasetsTargetsPath,
		orgIDStr,
		projectIDStr,
		fmt.Sprintf("%d", userID),
		datasetID.String(),
		versionID.String(),
	)
}

// ConstructFullStoragePath formats storage path with sharefs prefix
func ConstructFullStoragePath(path string, cfg *config.CommonConfig) string {
	if cfg != nil && cfg.SharefsMethod != "" && cfg.SharefsRoot != "" && path != "" {
		// 拼接完整路径
		return fmt.Sprintf("%s://%s%s/%s",
			cfg.SharefsMethod,
			cfg.SharefsRoot,
			constants.PlatformAssetsRoot,
			path)
	}
	return path
}

// ExtractBasePath extracts the base path from a full storage path
// Example: if fullPath is "s3:///bucket/platform-assets/datasets/123",
// sharefsMethod is "s3", sharefsRoot is "bucket", and platformAssetsRoot is "/platform-assets",
// then it returns "datasets/123"
func ExtractBasePath(fullPath string, cfg *config.CommonConfig) string {
	if cfg == nil || cfg.SharefsMethod == "" || cfg.SharefsRoot == "" {
		return fullPath
	}

	// 构建前缀
	prefix := fmt.Sprintf("%s://%s/",
		cfg.SharefsMethod,
		cfg.SharefsRoot)

	// 如果路径以该前缀开头，移除前缀
	if len(fullPath) > len(prefix) && fullPath[:len(prefix)] == prefix {
		return fullPath[len(prefix):]
	}

	return fullPath
}

// RestoreFullStoragePath restores the full storage path from a base path
// This is the reverse operation of ExtractBasePath
// Example: if basePath is "datasets/123", sharefsMethod is "s3", sharefsRoot is "bucket",
// then it returns "s3://bucket/datasets/123"
func RestoreFullStoragePath(basePath string, cfg *config.CommonConfig) string {
	if cfg == nil || cfg.SharefsMethod == "" || cfg.SharefsRoot == "" {
		return basePath
	}

	// 如果路径已经是完整路径（包含前缀），直接返回
	prefix := fmt.Sprintf("%s://%s/",
		cfg.SharefsMethod,
		cfg.SharefsRoot)
	if len(basePath) > len(prefix) && basePath[:len(prefix)] == prefix {
		return basePath
	}

	// 否则，添加前缀还原完整路径
	return fmt.Sprintf("%s://%s/%s",
		cfg.SharefsMethod,
		cfg.SharefsRoot,
		basePath)
}

// GenerateDataImportTicketTitle generates a standardized ticket title for data import operations
// Format: 数据导入工单-{数据集名称}-{版本名称}-{日期}
func GenerateDataImportTicketTitle(datasetName, versionName, dateStr string) string {
	return fmt.Sprintf("数据导入工单-%s-%s-%s", datasetName, versionName, dateStr)
}
