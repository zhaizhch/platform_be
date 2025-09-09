// Package manager storage quota main logic code
package manager

import (
	"context"

	api2 "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/dbmodel"
	"gitlab.bjuci.io/platform-be/internal/quotamanager/cache/node"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/quotamanager"
)

func (suite *QuotaManagerSuite) TestUpdateStorageQuota() {
	// build root storage node
	storageRootNode := node.BuildStorageNode(api2.PlatformEntityID, api2.EntityIntPlatform, &node.StorageQuota{
		AssetStorageQuota:       1000,
		DevelopmentStorageQuota: 1000,
	})
	suite.manager.storageQuotaCache.SetCapabilityRootNode(storageRootNode)
	storageItems := []*api.QuotaStorageItem{
		{
			StorageQuotaGiB:  1000,
			OwnerType:        "platform",
			OwnerID:          api2.PlatformEntityID,
			StorageQuotaType: string(api.StorageQuotaTypeAsset),
		},
		{
			StorageQuotaGiB:  1000,
			OwnerType:        "platform",
			OwnerID:          api2.PlatformEntityID,
			StorageQuotaType: string(api.StorageQuotaTypeDevelopment),
		},
	}
	err := suite.manager.accessor.SaveStorageQuotas(suite.DB(), storageItems)
	suite.Nil(err)
	// add platform public node
	publicStorageNode := node.BuildStorageNode(node.GetPublicStorageID(api2.PlatformEntityID), api2.EntityIntOrganization, &node.StorageQuota{
		AssetStorageQuota:       200,
		DevelopmentStorageQuota: 200,
	})
	suite.manager.storageQuotaCache.GetCapabilityRootNode().AddChild(publicStorageNode)
	storageItems = []*api.QuotaStorageItem{
		{
			StorageQuotaGiB:  200,
			OwnerType:        "platform",
			OwnerID:          api2.PlatformEntityID,
			StorageQuotaType: string(api.StorageQuotaTypeAssetShare),
		},
		{
			StorageQuotaGiB:  200,
			OwnerType:        "platform",
			OwnerID:          api2.PlatformEntityID,
			StorageQuotaType: string(api.StorageQuotaTypeDevelopmentShare),
		},
	}
	err = suite.manager.accessor.SaveStorageQuotas(suite.DB(), storageItems)
	suite.Nil(err)
	// add child organization node
	organizationID := "00000000-0000-0000-0000-000000000002"
	organizationStorageNode := node.BuildStorageNode(organizationID, api2.EntityIntOrganization, &node.StorageQuota{
		AssetStorageQuota:       500,
		DevelopmentStorageQuota: 500,
	})
	suite.manager.storageQuotaCache.GetCapabilityRootNode().AddChild(organizationStorageNode)
	storageItems = []*api.QuotaStorageItem{
		{
			StorageQuotaGiB:  500,
			OwnerType:        "organization",
			OwnerID:          organizationID,
			StorageQuotaType: string(api.StorageQuotaTypeAsset),
		},
		{
			StorageQuotaGiB:  500,
			OwnerType:        "organization",
			OwnerID:          organizationID,
			StorageQuotaType: string(api.StorageQuotaTypeDevelopment),
		},
	}
	err = suite.manager.accessor.SaveStorageQuotas(suite.DB(), storageItems)
	suite.Nil(err)
	// add organization public node
	organizationPublicStorageNode := node.BuildStorageNode(node.GetPublicStorageID(organizationID), api2.EntityIntProject, &node.StorageQuota{
		AssetStorageQuota:       100,
		DevelopmentStorageQuota: 100,
	})
	suite.manager.storageQuotaCache.GetCapabilityRootNode().FindNodeByID(organizationID).AddChild(organizationPublicStorageNode)
	storageItems = []*api.QuotaStorageItem{
		{
			StorageQuotaGiB:  100,
			OwnerType:        "organization",
			OwnerID:          organizationID,
			StorageQuotaType: string(api.StorageQuotaTypeAssetShare),
		},
		{
			StorageQuotaGiB:  100,
			OwnerType:        "organization",
			OwnerID:          organizationID,
			StorageQuotaType: string(api.StorageQuotaTypeDevelopmentShare),
		},
	}
	err = suite.manager.accessor.SaveStorageQuotas(suite.DB(), storageItems)
	suite.Nil(err)
	// get node and test in cache
	// check in cache
	organizationNode := suite.manager.storageQuotaCache.GetCapabilityRootNode().FindNodeByID(organizationID)
	suite.NotNil(organizationNode)
	suite.Equal(&node.StorageQuota{
		AssetStorageQuota:       500,
		DevelopmentStorageQuota: 500,
	}, organizationNode.GetQuota())
	publicNode := organizationNode.FindNodeByID(node.GetPublicStorageID(organizationID))
	suite.NotNil(publicNode)
	suite.Equal(&node.StorageQuota{
		AssetStorageQuota:       100,
		DevelopmentStorageQuota: 100,
	}, publicNode.GetQuota())

	// update organization storage quota
	err = suite.manager.UpdateStorageQuota(context.Background(), &pb.UpdateStorageQuotaRequest{
		EntityType: string(api2.Organization),
		EntityId:   organizationID,
		StorageQuota: &pbcommon.StorageQuota{
			DevelopmentQuota: &pbcommon.StorageQuotaMeta{
				TotalQuota: 800,
				ShareQuota: 200,
			},
			AssetQuota: &pbcommon.StorageQuotaMeta{
				TotalQuota: 800,
				ShareQuota: 200,
			},
		},
	})
	suite.T().Log(err)
	suite.Nil(err)
	// check in db
	storageItems, err = suite.manager.accessor.ListStorageQuotas(suite.DB(), &dbmodel.StorageQuotaQueryParam{
		BaseQueryParams: dbmodel.BaseQueryParams{
			EntityID:   types.MustParseUUID(organizationID),
			EntityType: "organization",
		},
	})
	suite.Nil(err)
	suite.Len(storageItems, 4)
	for _, item := range storageItems {
		if item.StorageQuotaType == string(api.StorageQuotaTypeAsset) {
			suite.Equal(int64(800), item.StorageQuotaGiB)
		} else if item.StorageQuotaType == string(api.StorageQuotaTypeDevelopment) {
			suite.Equal(int64(800), item.StorageQuotaGiB)
		} else if item.StorageQuotaType == string(api.StorageQuotaTypeAssetShare) {
			suite.Equal(int64(200), item.StorageQuotaGiB)
		} else if item.StorageQuotaType == string(api.StorageQuotaTypeDevelopmentShare) {
			suite.Equal(int64(200), item.StorageQuotaGiB)
		} else {
			suite.Fail("unexpected storage quota type")
		}
	}
	// check in cache
	organizationNode = suite.manager.storageQuotaCache.GetCapabilityRootNode().FindNodeByID(organizationID)
	suite.NotNil(organizationNode)
	suite.Equal(&node.StorageQuota{
		AssetStorageQuota:       800,
		DevelopmentStorageQuota: 800,
	}, organizationNode.GetQuota())
	publicNode = organizationNode.FindNodeByID(node.GetPublicStorageID(organizationID))
	suite.NotNil(publicNode)
	suite.Equal(&node.StorageQuota{
		AssetStorageQuota:       200,
		DevelopmentStorageQuota: 200,
	}, publicNode.GetQuota())

	// update organization public storage quota, quota exceed parent's
	err = suite.manager.UpdateStorageQuota(context.Background(), &pb.UpdateStorageQuotaRequest{
		EntityType: string(api2.Organization),
		EntityId:   organizationID,
		StorageQuota: &pbcommon.StorageQuota{
			DevelopmentQuota: &pbcommon.StorageQuotaMeta{
				TotalQuota: 900,
				ShareQuota: 200,
			},
			AssetQuota: &pbcommon.StorageQuotaMeta{
				TotalQuota: 900,
				ShareQuota: 200,
			},
		},
	})
	suite.T().Log(err)
	suite.NotNil(err)
	suite.Contains(err.Error(), "new asset storage quota exceeds parent's available asset storage quota")
	// update platform storage quota, smaller than children used quota
	err = suite.manager.UpdateStorageQuota(context.Background(), &pb.UpdateStorageQuotaRequest{
		EntityType: string(api2.Platform),
		EntityId:   api2.PlatformEntityID,
		StorageQuota: &pbcommon.StorageQuota{
			DevelopmentQuota: &pbcommon.StorageQuotaMeta{
				TotalQuota: 800,
				ShareQuota: 200,
			},
			AssetQuota: &pbcommon.StorageQuotaMeta{
				TotalQuota: 800,
				ShareQuota: 200,
			},
		},
	})
	suite.T().Log(err)
	suite.NotNil(err)
	suite.Contains(err.Error(), "new asset storage quota is less than sum of children's asset storage quota")
}
