package node

import (
	api2 "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
)

func (suite *NodeSuite) TestUtil() {
	// test GetPublicStorageID
	entityID := "00000000-0000-0000-0000-000000000002"
	publicStorageID := GetPublicStorageID(entityID)
	suite.Equal("00000000-0000-0000-0000-000000000002_public", publicStorageID)
	suite.True(IsPublicStorageID(publicStorageID))
	suite.False(IsPublicStorageID(entityID))

	// test GetUserStorageID
	queueID := types.NewUUID()
	userID := int64(12345)
	userStorageID := GetUserStorageID(queueID, userID)
	expectedUserStorageID := queueID.String() + "_12345"
	suite.Equal(expectedUserStorageID, userStorageID)
	suite.True(IsUserStorageID(userStorageID))
	suite.False(IsUserStorageID(queueID.String()))

	// test BuildStorageNode
	originalQuota := &StorageQuota{
		AssetStorageQuotaGiB:       500,
		DevelopmentStorageQuotaGiB: 300,
	}
	storageNode := BuildStorageNode(entityID, api2.EntityIntOrganization, originalQuota)
	suite.Equal(entityID, storageNode.id)
	suite.Equal(int(api2.EntityIntOrganization), storageNode.entityIntType)
	suite.Equal(originalQuota, storageNode.quota)
}
