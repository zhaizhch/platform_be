package node

import (
	"testing"

	api2 "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/api"

	"github.com/stretchr/testify/suite"
)

type NodeSuite struct {
	*types.DatabaseSuite
	storageNode *TreeNode[*StorageQuota, string]
}

func TestNodeSuite(t *testing.T) {
	s := &NodeSuite{
		DatabaseSuite: types.NewDatabaseSuite(
			&api.PhysicalMachine{},
			&api.QuotaComputingItem{},
			&api.QuotaOwnerBinding{},
		),
	}
	suite.Run(t, s)
}

func (suite *NodeSuite) SetupSuite() {
	suite.DatabaseSuite.SetupSuite()
}

func (suite *NodeSuite) TearDownSuite() {
	suite.DatabaseSuite.TearDownSuite()
}

func (suite *NodeSuite) TestNode() {
	// build root storage node
	storageRootNode := BuildStorageNode(api2.GetPlatformID().String(), api2.EntityIntPlatform, &StorageQuota{
		AssetStorageQuotaGiB:       1000,
		DevelopmentStorageQuotaGiB: 1000,
	})
	suite.storageNode = storageRootNode
	// add child organization node
	organizationID := "00000000-0000-0000-0000-000000000002"
	organizationStorageNode := BuildStorageNode(organizationID, api2.EntityIntOrganization, &StorageQuota{
		AssetStorageQuotaGiB:       500,
		DevelopmentStorageQuotaGiB: 500,
	})
	suite.storageNode.AddChild(organizationStorageNode)
	// get platform storage node
	currentNode := suite.storageNode.FindNodeByID(api2.GetPlatformID().String())
	suite.Equal(api2.GetPlatformID().String(), currentNode.id)
	suite.Equal(int(api2.EntityIntPlatform), currentNode.entityIntType)
	suite.Equal(&StorageQuota{
		AssetStorageQuotaGiB:       1000,
		DevelopmentStorageQuotaGiB: 1000,
	}, currentNode.quota)
	// get organization storage node
	currentNode = suite.storageNode.FindNodeByID(organizationID)
	suite.Equal(organizationID, currentNode.id)
	suite.Equal(int(api2.EntityIntOrganization), currentNode.entityIntType)
	suite.Equal(&StorageQuota{
		AssetStorageQuotaGiB:       500,
		DevelopmentStorageQuotaGiB: 500,
	}, currentNode.quota)
	// set quota
	currentNode.SetQuota(&StorageQuota{
		AssetStorageQuotaGiB:       300,
		DevelopmentStorageQuotaGiB: 200,
	})
	currentNewNode := suite.storageNode.FindNodeByID(organizationID)
	suite.Equal(&StorageQuota{
		AssetStorageQuotaGiB:       300,
		DevelopmentStorageQuotaGiB: 200,
	}, currentNewNode.quota)
	// set lock and unlock
	currentNewNode.LockNodeAndRelatives()
	success := suite.storageNode.TryLock()
	suite.Equal(false, success)
	for _, child := range suite.storageNode.children {
		success = child.TryLock()
		suite.Equal(false, success)
	}
	suite.storageNode.UnlockNodeAndRelatives()
	success = suite.storageNode.TryLock()
	suite.Equal(true, success)
	for _, child := range suite.storageNode.children {
		success = child.TryLock()
		suite.Equal(true, success)
	}
}
