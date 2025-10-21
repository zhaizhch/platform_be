package node

import (
	"fmt"
	"strconv"
	"strings"

	commonapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/hierarchy"
	"gitlab.bjuci.io/platform-be/internal/common/types"
)

// StorageQuota represents storage quota details for different categories.
type StorageQuota struct {
	AssetStorageQuotaGiB       int64
	DevelopmentStorageQuotaGiB int64
}

// BuildStorageNode creates a new tree node for storage quota management.
func BuildStorageNode(
	id string,
	entityType commonapi.EntityIntType,
	quota *StorageQuota,
) *TreeNode[*StorageQuota, string] {
	storageNode := &TreeNode[*StorageQuota, string]{}
	storageNode.SetID(id)
	storageNode.SetEntityIntType(entityType)
	storageNode.SetQuota(quota)
	return storageNode
}

// AssetType defines the type of asset for storage quota categorization.
type AssetType = string

const (
	// AssetTypeData represents data assets.
	AssetTypeData AssetType = "data"
	// AssetTypeImage represents image assets.
	AssetTypeImage AssetType = "image"
	// AssetTypeModel represents model assets.
	AssetTypeModel AssetType = "model"
)

// UsedStorageQuota represents the used storage quota details.
// only has asset storage used, don't care about development storage used
type UsedStorageQuota struct {
	AssetStorageUsedBytes int64                              // the total used storage for asset, (bytes)
	AssetStorageDetail    map[AssetType]map[types.UUID]int64 // the detail used storage for asset by type and id
}

// BuildUsedStorageQuotaNode creates a new instance of UsedStorageQuotaNode with quota is zero.
func BuildUsedStorageQuotaNode(id string) *TreeNode[*UsedStorageQuota, string] {
	usedStorageNode := &TreeNode[*UsedStorageQuota, string]{}
	usedStorageNode.SetID(id)
	usedStorageNode.SetQuota(&UsedStorageQuota{
		AssetStorageUsedBytes: 0,
		AssetStorageDetail:    make(map[AssetType]map[types.UUID]int64),
	})
	return usedStorageNode
}

// GetPublicStorageID generates a unique identifier for public storage associated with a given entity by appending a predefined suffix.
func GetPublicStorageID(entityID string) string {
	return fmt.Sprintf("%s_%s", entityID, hierarchy.PUBLIC)
}

// GetUserStorageID generates a unique identifier for a user within a specific queue by combining the projectID's UUID and the user's id.
func GetUserStorageID(projectID types.UUID, userID int64) string {
	return fmt.Sprintf("%s_%s", projectID.String(), strconv.FormatInt(userID, 10))
}

// IsPublicStorageID checks if the given entityID corresponds
func IsPublicStorageID(entityID string) bool {
	parts := strings.Split(entityID, "_")
	return len(parts) > 1 && parts[len(parts)-1] == hierarchy.PUBLIC
}

// IsUserStorageID checks if the given entityID follows the
func IsUserStorageID(entityID string) bool {
	parts := strings.Split(entityID, "_")
	if len(parts) != 2 {
		return false
	}
	_, err := strconv.ParseInt(parts[1], 10, 64)
	return err == nil
}
