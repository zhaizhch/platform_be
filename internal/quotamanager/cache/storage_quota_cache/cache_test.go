package storagequotacache

import (
	"testing"

	api2 "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/api"
	"gitlab.bjuci.io/platform-be/internal/quotamanager/cache/node"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	"github.com/stretchr/testify/suite"
)

var (
	organizationID = types.NewUUID().String()
	projectID      = types.NewUUID().String()
	userStorageID  = node.GetUserStorageID(types.MustParseUUID(projectID), 1001)
)

type CacheSuite struct {
	*types.DatabaseSuite
	cache *StorageQuotaCache
}

func TestCacheSuite(t *testing.T) {
	s := &CacheSuite{
		DatabaseSuite: types.NewDatabaseSuite(
			&api.QuotaStorageItem{},
		),
	}
	suite.Run(t, s)
}

func (suite *CacheSuite) SetupSuite() {
	suite.DatabaseSuite.SetupSuite()
	suite.cache = &StorageQuotaCache{}
}

func (suite *CacheSuite) TearDownSuite() {
	suite.DatabaseSuite.TearDownSuite()
}

func (suite *CacheSuite) TestStorageQuotaCache() {
	// test sum used storage quota
	usedNode := node.BuildUsedStorageQuotaNode(api2.PlatformEntityID)
	// empty used storage detail, should be 0
	SumUsedStorageQuota(usedNode)
	suite.Equal(int64(0), usedNode.GetQuota().AssetStorageUsed)
	// image type used storage detail, should be 100
	usedNode.GetQuota().AssetStorageDetail["image"] = make(map[types.UUID]int64)
	usedNode.GetQuota().AssetStorageDetail["image"][types.NewUUID()] = 100
	SumUsedStorageQuota(usedNode)
	// image 200 and model 100, should be 300
	suite.Equal(int64(100), usedNode.GetQuota().AssetStorageUsed)
	usedNode.GetQuota().AssetStorageDetail["image"][types.NewUUID()] = 100
	usedNode.GetQuota().AssetStorageDetail["model"] = make(map[types.UUID]int64)
	usedNode.GetQuota().AssetStorageDetail["model"][types.NewUUID()] = 100
	SumUsedStorageQuota(usedNode)
	suite.Equal(int64(300), usedNode.GetQuota().AssetStorageUsed)
}

func (suite *CacheSuite) prepareCapabilityTree() {
	suite.cache = &StorageQuotaCache{}
	suite.cache.SetCapabilityRootNode(node.BuildStorageNode(api2.PlatformEntityID, api2.EntityIntPlatform, &node.StorageQuota{
		AssetStorageQuota:       100,
		DevelopmentStorageQuota: 100,
	}))
	suite.cache.GetCapabilityRootNode().AddChild(node.BuildStorageNode(node.GetPublicStorageID(api2.PlatformEntityID), api2.EntityIntOrganization, &node.StorageQuota{
		AssetStorageQuota:       80,
		DevelopmentStorageQuota: 80,
	}))

	suite.cache.GetCapabilityRootNode().AddChild(node.BuildStorageNode(organizationID, api2.EntityIntOrganization, &node.StorageQuota{
		AssetStorageQuota:       80,
		DevelopmentStorageQuota: 80,
	}))
	suite.cache.GetCapabilityRootNode().FindNodeByID(organizationID).AddChild(node.BuildStorageNode(node.GetPublicStorageID(organizationID), api2.EntityIntOrganization, &node.StorageQuota{
		AssetStorageQuota:       50,
		DevelopmentStorageQuota: 50,
	}))

	suite.cache.GetCapabilityRootNode().FindNodeByID(organizationID).AddChild(node.BuildStorageNode(projectID, api2.EntityIntProject, &node.StorageQuota{
		AssetStorageQuota:       30,
		DevelopmentStorageQuota: 30,
	}))
	suite.cache.GetCapabilityRootNode().FindNodeByID(projectID).AddChild(node.BuildStorageNode(node.GetPublicStorageID(projectID), api2.EntityIntUser, &node.StorageQuota{
		AssetStorageQuota:       10,
		DevelopmentStorageQuota: 10,
	}))

	suite.cache.GetCapabilityRootNode().FindNodeByID(projectID).AddChild(node.BuildStorageNode(userStorageID, api2.EntityIntProject, &node.StorageQuota{
		AssetStorageQuota:       10,
		DevelopmentStorageQuota: 10,
	}))
}

func (suite *CacheSuite) TestBuildUsedStorageParentNode() {
	suite.prepareCapabilityTree()
	userNode := suite.cache.GetCapabilityRootNode().FindNodeByID(userStorageID)
	suite.NotNil(userNode)
	suite.cache.buildUsedNodeByCapabilityNode(userNode)
	usedRootNode := suite.cache.GetUsedRootNode()
	suite.NotNil(usedRootNode)
	suite.Equal(api2.PlatformEntityID, usedRootNode.GetID())
	suite.Equal(1, len(usedRootNode.GetChildren()))
	organizationUsedNode := usedRootNode.FindNodeByID(organizationID)
	suite.Equal(organizationID, organizationUsedNode.GetID())
	suite.Equal(1, len(organizationUsedNode.GetChildren()))
	projectUsedNode := organizationUsedNode.FindNodeByID(projectID)
	suite.Equal(projectID, projectUsedNode.GetID())
	suite.Equal(1, len(projectUsedNode.GetChildren()))
	suite.Equal(node.GetUserStorageID(types.MustParseUUID(projectID), 1001), projectUsedNode.GetChildren()[0].GetID())
	userUsedNode := projectUsedNode.GetChildren()[0]
	suite.Equal(userStorageID, userUsedNode.GetID())
	suite.Equal(int64(0), userUsedNode.GetQuota().AssetStorageUsed)
	userUsedNode.GetQuota().AssetStorageDetail["image"] = make(map[types.UUID]int64)
	userUsedNode.GetQuota().AssetStorageDetail["image"][types.NewUUID()] = 100
	SumUsedStorageQuota(userUsedNode)
	suite.Equal(int64(100), userUsedNode.GetQuota().AssetStorageUsed)
	// don't do anything if the user node already exists in the used node tree
	suite.cache.buildUsedNodeByCapabilityNode(userNode)
	userUsedNodeNew := suite.cache.usedNode.FindNodeByID(userStorageID)
	suite.Equal(int64(100), userUsedNodeNew.GetQuota().AssetStorageUsed)
}

func (suite *CacheSuite) TestPutStorageUsage() {
	suite.prepareCapabilityTree()
	dataID := types.NewUUID()
	// put used storage quota for user 1001 in projectID
	// case 1, the user's quota is 10 GiB, used 8 GiB, should be ok
	err := suite.cache.PutUsedStorageQuota(&pbcommon.StorageQuotaUsage{
		EntityOrUserInfo: &pbcommon.StorageQuotaUsage_UserInfo{
			UserInfo: &pbcommon.UserStorageInfo{
				UserId:    1001,
				ProjectId: projectID,
			},
		},
		AssetType: "data",
		AssetId:   dataID.String(),
		UsageGib:  8,
		Enforce:   false,
	})
	suite.Nil(err)
	// case 2, scale to used 10 GiB, should be ok
	err = suite.cache.PutUsedStorageQuota(&pbcommon.StorageQuotaUsage{
		EntityOrUserInfo: &pbcommon.StorageQuotaUsage_UserInfo{
			UserInfo: &pbcommon.UserStorageInfo{
				UserId:    1001,
				ProjectId: projectID,
			},
		},
		AssetType: "data",
		AssetId:   dataID.String(),
		UsageGib:  10,
		Enforce:   false,
	})
	suite.Nil(err)
	// case 3, used 12 GiB, should be rejected
	err = suite.cache.PutUsedStorageQuota(&pbcommon.StorageQuotaUsage{
		EntityOrUserInfo: &pbcommon.StorageQuotaUsage_UserInfo{
			UserInfo: &pbcommon.UserStorageInfo{
				UserId:    1001,
				ProjectId: projectID,
			},
		},
		AssetType: "data",
		AssetId:   dataID.String(),
		UsageGib:  12,
		Enforce:   false,
	})
	suite.NotNil(err)
	suite.Contains(err.Error(), "insufficient asset storage quota for node")
	// case 4, used 15 GiB, should be rejected, but enforce, so should be ok. commit scenario
	err = suite.cache.PutUsedStorageQuota(&pbcommon.StorageQuotaUsage{
		EntityOrUserInfo: &pbcommon.StorageQuotaUsage_UserInfo{
			UserInfo: &pbcommon.UserStorageInfo{
				UserId:    1001,
				ProjectId: projectID,
			},
		},
		AssetType: "data",
		AssetId:   dataID.String(),
		UsageGib:  15,
		Enforce:   true,
	})
	suite.Nil(err)
	usedNode := suite.cache.GetUsedRootNode().FindNodeByID(userStorageID)
	suite.NotNil(usedNode)
	suite.Equal(int64(15), usedNode.GetQuota().AssetStorageUsed)
	// case 5, used 0 Gib, should be ok and the data in cache should be deleted. usage is 0, the quota is released
	err = suite.cache.PutUsedStorageQuota(&pbcommon.StorageQuotaUsage{
		EntityOrUserInfo: &pbcommon.StorageQuotaUsage_UserInfo{
			UserInfo: &pbcommon.UserStorageInfo{
				UserId:    1001,
				ProjectId: projectID,
			},
		},
		AssetType: "data",
		AssetId:   dataID.String(),
		UsageGib:  0,
		Enforce:   false,
	})
	suite.Nil(err)
	usedNode = suite.cache.GetUsedRootNode().FindNodeByID(userStorageID)
	suite.NotNil(usedNode)
	suite.T().Logf("usedNode: %v", usedNode.GetQuota().AssetStorageDetail["data"])
	suite.Equal(0, len(usedNode.GetQuota().AssetStorageDetail["data"]))
	// case 6, used data and image type, should be ok. 多种资产，多个资产类型的存储配额使用情况
	err = suite.cache.PutUsedStorageQuota(&pbcommon.StorageQuotaUsage{
		EntityOrUserInfo: &pbcommon.StorageQuotaUsage_UserInfo{
			UserInfo: &pbcommon.UserStorageInfo{
				UserId:    1001,
				ProjectId: projectID,
			},
		},
		AssetType: "data",
		AssetId:   dataID.String(),
		UsageGib:  2,
		Enforce:   false,
	})
	suite.Nil(err)
	imageID1 := types.NewUUID().String()
	err = suite.cache.PutUsedStorageQuota(&pbcommon.StorageQuotaUsage{
		EntityOrUserInfo: &pbcommon.StorageQuotaUsage_UserInfo{
			UserInfo: &pbcommon.UserStorageInfo{
				UserId:    1001,
				ProjectId: projectID,
			},
		},
		AssetType: "image",
		AssetId:   imageID1,
		UsageGib:  1,
		Enforce:   false,
	})
	suite.Nil(err)
	imageID2 := types.NewUUID().String()
	err = suite.cache.PutUsedStorageQuota(&pbcommon.StorageQuotaUsage{
		EntityOrUserInfo: &pbcommon.StorageQuotaUsage_UserInfo{
			UserInfo: &pbcommon.UserStorageInfo{
				UserId:    1001,
				ProjectId: projectID,
			},
		},
		AssetType: "image",
		AssetId:   imageID2,
		UsageGib:  5,
		Enforce:   false,
	})
	suite.Nil(err)
	usedNode = suite.cache.GetUsedRootNode().FindNodeByID(userStorageID)
	suite.NotNil(usedNode)
	suite.Equal(int64(8), usedNode.GetQuota().AssetStorageUsed)
	// case 7: 如果归还后所占用的存储配额仍然大于他所拥有的存储配额，也允许归还成功。归还不做配额检测
	err = suite.cache.PutUsedStorageQuota(&pbcommon.StorageQuotaUsage{
		EntityOrUserInfo: &pbcommon.StorageQuotaUsage_UserInfo{
			UserInfo: &pbcommon.UserStorageInfo{
				UserId:    1001,
				ProjectId: projectID,
			},
		},
		AssetType: "data",
		AssetId:   dataID.String(),
		UsageGib:  2,
		Enforce:   false,
	})
	suite.Nil(err)
	err = suite.cache.PutUsedStorageQuota(&pbcommon.StorageQuotaUsage{
		EntityOrUserInfo: &pbcommon.StorageQuotaUsage_UserInfo{
			UserInfo: &pbcommon.UserStorageInfo{
				UserId:    1001,
				ProjectId: projectID,
			},
		},
		AssetType: "image",
		AssetId:   imageID1,
		UsageGib:  11,
		Enforce:   true,
	})
	suite.Nil(err)
	err = suite.cache.PutUsedStorageQuota(&pbcommon.StorageQuotaUsage{
		EntityOrUserInfo: &pbcommon.StorageQuotaUsage_UserInfo{
			UserInfo: &pbcommon.UserStorageInfo{
				UserId:    1001,
				ProjectId: projectID,
			},
		},
		AssetType: "data",
		AssetId:   dataID.String(),
		UsageGib:  0,
		Enforce:   false,
	})
	suite.Nil(err)
	// case 8. public scenario
	err = suite.cache.PutUsedStorageQuota(&pbcommon.StorageQuotaUsage{
		EntityOrUserInfo: &pbcommon.StorageQuotaUsage_EntityId{
			EntityId: projectID,
		},
		AssetType: "data",
		AssetId:   dataID.String(),
		UsageGib:  5,
		Enforce:   false,
	})
	suite.Nil(err)
	// case 9. public scenario, release the data asset storage quota exceed the capability, should be failed
	err = suite.cache.PutUsedStorageQuota(&pbcommon.StorageQuotaUsage{
		EntityOrUserInfo: &pbcommon.StorageQuotaUsage_EntityId{
			EntityId: projectID,
		},
		AssetType: "data",
		AssetId:   types.NewUUID().String(),
		UsageGib:  6,
		Enforce:   false,
	})
	suite.NotNil(err)
	suite.Contains(err.Error(), "insufficient asset storage quota for node")
	// case 10. public scenario, release the data asset storage quota to zero, should be ok
	err = suite.cache.PutUsedStorageQuota(&pbcommon.StorageQuotaUsage{
		EntityOrUserInfo: &pbcommon.StorageQuotaUsage_EntityId{
			EntityId: projectID,
		},
		AssetType: "data",
		AssetId:   dataID.String(),
		UsageGib:  0,
		Enforce:   false,
	})
	suite.Nil(err)
	// case 11. public scenario, release the data asset storage quota to zero again, should be ok
	err = suite.cache.PutUsedStorageQuota(&pbcommon.StorageQuotaUsage{
		EntityOrUserInfo: &pbcommon.StorageQuotaUsage_EntityId{
			EntityId: projectID,
		},
		AssetType: "data",
		AssetId:   dataID.String(),
		UsageGib:  0,
		Enforce:   false,
	})
	suite.Nil(err)
	// case 12. precheck scenario, used 7 GiB, should be rejected
	err = suite.cache.PutUsedStorageQuota(&pbcommon.StorageQuotaUsage{
		EntityOrUserInfo: &pbcommon.StorageQuotaUsage_UserInfo{
			UserInfo: &pbcommon.UserStorageInfo{
				UserId:    1001,
				ProjectId: projectID,
			},
		},
		AssetType: "image",
		AssetId:   imageID1,
		UsageGib:  5,
		Enforce:   false,
		Precheck:  true,
	})
	suite.Nil(err)
	// case 13. precheck scenario, used 11 GiB, should be rejected
	err = suite.cache.PutUsedStorageQuota(&pbcommon.StorageQuotaUsage{
		EntityOrUserInfo: &pbcommon.StorageQuotaUsage_UserInfo{
			UserInfo: &pbcommon.UserStorageInfo{
				UserId:    1001,
				ProjectId: projectID,
			},
		},
		AssetType: "image",
		AssetId:   imageID1,
		UsageGib:  9,
		Enforce:   false,
		Precheck:  true,
	})
	suite.NotNil(err)
	usedStorageQuota := suite.cache.GetUsedRootNode().FindNodeByID(userStorageID)
	suite.NotNil(usedStorageQuota)
	// image1 = 11 image2 = 5, total 16
	suite.Equal(int64(16), usedStorageQuota.GetQuota().AssetStorageUsed)
}
