// Package utils provides utility functions for generating paths
// used in dataset management operations.
//
//revive:disable:var-naming package-naming
package utils

import (
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/constants"
)

// GenerateTargetStoragePath generates a target storage path
func GenerateTargetStoragePath(targetSourceID types.UUID) string {
	return fmt.Sprintf("%s/%s/%s", constants.PlatformAssetsRoot, constants.DatasetsPath, targetSourceID)
}

// GenerateSoftLinkPath generates a soft link path
func GenerateSoftLinkPath(
	orgID types.UUID,
	projectID types.UUID,
	userID int64,
	datasetID types.UUID,
	versionID types.UUID,
) string {
	return fmt.Sprintf("%s/%s/%s/%s/%d/%s/%s",
		constants.PlatformAssetsRoot, constants.DatasetsTargetsPath,
		orgID, projectID, userID, datasetID, versionID)
}
