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
	storageRootNode := node.BuildStorageNode(api2.GetPlatformID().String(), types.OwnerTypePlatform, &node.StorageQuota{
		AssetStorageQuotaGiB:       1000,
		DevelopmentStorageQuotaGiB: 1000,
	})
	suite.manager.storageQuotaCache.SetCapabilityRootNode(storageRootNode)
	storageItems := []*api.QuotaStorageItem{
		{
			StorageQuotaGiB:  1000,
			OwnerType:        types.OwnerTypeStringMap[types.OwnerTypePlatform],
			OwnerID:          api2.GetPlatformID().String(),
			StorageQuotaType: api.StorageQuotaTypeAsset,
		},
		{
			StorageQuotaGiB:  1000,
			OwnerType:        types.OwnerTypeStringMap[types.OwnerTypePlatform],
			OwnerID:          api2.GetPlatformID().String(),
			StorageQuotaType: api.StorageQuotaTypeDevelopment,
		},
	}
	err := suite.manager.accessor.SaveStorageQuotas(suite.DB(), storageItems)
	suite.Nil(err)
	// add platform public node
	publicStorageNode := node.BuildStorageNode(node.GetPublicStorageID(api2.GetPlatformID().String()), types.OwnerTypeOrganization, &node.StorageQuota{
		AssetStorageQuotaGiB:       200,
		DevelopmentStorageQuotaGiB: 200,
	})
	suite.manager.storageQuotaCache.GetCapabilityRootNode().AddChild(publicStorageNode)
	storageItems = []*api.QuotaStorageItem{
		{
			StorageQuotaGiB:  200,
			OwnerType:        types.OwnerTypeStringMap[types.OwnerTypePlatform],
			OwnerID:          api2.GetPlatformID().String(),
			StorageQuotaType: api.StorageQuotaTypeAssetShare,
		},
		{
			StorageQuotaGiB:  200,
			OwnerType:        types.OwnerTypeStringMap[types.OwnerTypePlatform],
			OwnerID:          api2.GetPlatformID().String(),
			StorageQuotaType: api.StorageQuotaTypeDevelopmentShare,
		},
	}
	err = suite.manager.accessor.SaveStorageQuotas(suite.DB(), storageItems)
	suite.Nil(err)
	// add child organization node
	organizationID := "00000000-0000-0000-0000-000000000002"
	organizationStorageNode := node.BuildStorageNode(organizationID, types.OwnerTypeOrganization, &node.StorageQuota{
		AssetStorageQuotaGiB:       500,
		DevelopmentStorageQuotaGiB: 500,
	})
	suite.manager.storageQuotaCache.GetCapabilityRootNode().AddChild(organizationStorageNode)
	storageItems = []*api.QuotaStorageItem{
		{
			StorageQuotaGiB:  500,
			OwnerType:        types.OwnerTypeStringMap[types.OwnerTypeOrganization],
			OwnerID:          organizationID,
			StorageQuotaType: api.StorageQuotaTypeAsset,
		},
		{
			StorageQuotaGiB:  500,
			OwnerType:        types.OwnerTypeStringMap[types.OwnerTypeOrganization],
			OwnerID:          organizationID,
			StorageQuotaType: api.StorageQuotaTypeDevelopment,
		},
	}
	err = suite.manager.accessor.SaveStorageQuotas(suite.DB(), storageItems)
	suite.Nil(err)
	// add organization public node
	organizationPublicStorageNode := node.BuildStorageNode(node.GetPublicStorageID(organizationID), types.OwnerTypeProject, &node.StorageQuota{
		AssetStorageQuotaGiB:       100,
		DevelopmentStorageQuotaGiB: 100,
	})
	suite.manager.storageQuotaCache.GetCapabilityRootNode().FindNodeByID(organizationID).AddChild(organizationPublicStorageNode)
	storageItems = []*api.QuotaStorageItem{
		{
			StorageQuotaGiB:  100,
			OwnerType:        types.OwnerTypeStringMap[types.OwnerTypeOrganization],
			OwnerID:          organizationID,
			StorageQuotaType: api.StorageQuotaTypeAssetShare,
		},
		{
			StorageQuotaGiB:  100,
			OwnerType:        types.OwnerTypeStringMap[types.OwnerTypeOrganization],
			OwnerID:          organizationID,
			StorageQuotaType: api.StorageQuotaTypeDevelopmentShare,
		},
	}
	err = suite.manager.accessor.SaveStorageQuotas(suite.DB(), storageItems)
	suite.Nil(err)
	// get node and test in cache
	// check in cache
	organizationNode := suite.manager.storageQuotaCache.GetCapabilityRootNode().FindNodeByID(organizationID)
	suite.NotNil(organizationNode)
	suite.Equal(&node.StorageQuota{
		AssetStorageQuotaGiB:       500,
		DevelopmentStorageQuotaGiB: 500,
	}, organizationNode.GetQuota())
	publicNode := organizationNode.FindNodeByID(node.GetPublicStorageID(organizationID))
	suite.NotNil(publicNode)
	suite.Equal(&node.StorageQuota{
		AssetStorageQuotaGiB:       100,
		DevelopmentStorageQuotaGiB: 100,
	}, publicNode.GetQuota())

	suite.manager.storageQuotaCache.GetCapabilityRootNode().PrintTree(0)
	// update platform storage quota
	err = suite.manager.UpdateStorageQuota(context.Background(), &pb.UpdateStorageQuotaRequest{
		EntityType: types.PlatformLevel,
		EntityId:   api2.GetPlatformID().String(),
		StorageQuota: &pbcommon.StorageQuota{
			DevelopmentQuota: &pbcommon.StorageQuotaMeta{
				TotalQuota: 1200,
				ShareQuota: 300,
			},
			AssetQuota: &pbcommon.StorageQuotaMeta{
				TotalQuota: 1200,
				ShareQuota: 300,
			},
		},
	})
	suite.T().Log(err)
	suite.Nil(err)
	// update organization storage quota
	err = suite.manager.UpdateStorageQuota(context.Background(), &pb.UpdateStorageQuotaRequest{
		EntityType: types.OrganizationLevel,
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
		if item.StorageQuotaType == api.StorageQuotaTypeAsset {
			suite.Equal(int64(800), item.StorageQuotaGiB)
		} else if item.StorageQuotaType == api.StorageQuotaTypeDevelopment {
			suite.Equal(int64(800), item.StorageQuotaGiB)
		} else if item.StorageQuotaType == api.StorageQuotaTypeAssetShare {
			suite.Equal(int64(200), item.StorageQuotaGiB)
		} else if item.StorageQuotaType == api.StorageQuotaTypeDevelopmentShare {
			suite.Equal(int64(200), item.StorageQuotaGiB)
		} else {
			suite.Fail("unexpected storage quota type")
		}
	}
	// check in cache
	organizationNode = suite.manager.storageQuotaCache.GetCapabilityRootNode().FindNodeByID(organizationID)
	suite.NotNil(organizationNode)
	suite.Equal(&node.StorageQuota{
		AssetStorageQuotaGiB:       800,
		DevelopmentStorageQuotaGiB: 800,
	}, organizationNode.GetQuota())
	publicNode = organizationNode.FindNodeByID(node.GetPublicStorageID(organizationID))
	suite.NotNil(publicNode)
	suite.Equal(&node.StorageQuota{
		AssetStorageQuotaGiB:       200,
		DevelopmentStorageQuotaGiB: 200,
	}, publicNode.GetQuota())

	// update organization public storage quota, quota exceed parent's
	err = suite.manager.UpdateStorageQuota(context.Background(), &pb.UpdateStorageQuotaRequest{
		EntityType: types.OrganizationLevel,
		EntityId:   organizationID,
		StorageQuota: &pbcommon.StorageQuota{
			DevelopmentQuota: &pbcommon.StorageQuotaMeta{
				TotalQuota: 1100,
				ShareQuota: 200,
			},
			AssetQuota: &pbcommon.StorageQuotaMeta{
				TotalQuota: 1100,
				ShareQuota: 200,
			},
		},
	})
	suite.T().Log(err)
	suite.NotNil(err)
	suite.Contains(err.Error(), "new asset storage quota exceeds parent's available asset storage quota")
	// update platform storage quota, smaller than children used quota
	err = suite.manager.UpdateStorageQuota(context.Background(), &pb.UpdateStorageQuotaRequest{
		EntityType: types.PlatformLevel,
		EntityId:   api2.GetPlatformID().String(),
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
	// create project storage node and save project storage quota
	projectID := "00000000-0000-0000-0000-000000000003"
	projectStorageNode := node.BuildStorageNode(projectID, types.OwnerTypeProject, &node.StorageQuota{
		AssetStorageQuotaGiB:       600,
		DevelopmentStorageQuotaGiB: 600,
	})
	suite.manager.storageQuotaCache.GetCapabilityRootNode().FindNodeByID(organizationID).AddChild(projectStorageNode)
	storageItems = []*api.QuotaStorageItem{
		{
			StorageQuotaGiB:  600,
			OwnerType:        types.OwnerTypeStringMap[types.OwnerTypeProject],
			OwnerID:          projectID,
			StorageQuotaType: api.StorageQuotaTypeAsset,
		},
		{
			StorageQuotaGiB:  600,
			OwnerType:        types.OwnerTypeStringMap[types.OwnerTypeProject],
			OwnerID:          projectID,
			StorageQuotaType: api.StorageQuotaTypeDevelopment,
		},
	}
	err = suite.manager.accessor.SaveStorageQuotas(suite.DB(), storageItems)
	suite.Nil(err)
	// create project public storage quota
	projectPublicStorageNode := node.BuildStorageNode(node.GetPublicStorageID(projectID), types.OwnerTypeProject, &node.StorageQuota{
		AssetStorageQuotaGiB:       100,
		DevelopmentStorageQuotaGiB: 100,
	})
	suite.manager.storageQuotaCache.GetCapabilityRootNode().FindNodeByID(projectID).AddChild(projectPublicStorageNode)
	storageItems = []*api.QuotaStorageItem{
		{
			StorageQuotaGiB:  100,
			OwnerType:        types.OwnerTypeStringMap[types.OwnerTypeProject],
			OwnerID:          projectID,
			StorageQuotaType: api.StorageQuotaTypeAssetShare,
		},
		{
			StorageQuotaGiB:  100,
			OwnerType:        types.OwnerTypeStringMap[types.OwnerTypeProject],
			OwnerID:          projectID,
			StorageQuotaType: api.StorageQuotaTypeDevelopmentShare,
		},
	}
	err = suite.manager.accessor.SaveStorageQuotas(suite.DB(), storageItems)
	suite.Nil(err)
	// 此时项目内存储配额为600 + 600， 共享存储配额占用100 + 100
	// 为用户1分配200 +200
	err = suite.manager.SaveUserStorageQuota(&pb.UserStorageQuota{
		UserId:                     1001,
		ProjectId:                  projectID,
		OrganizationId:             organizationID,
		DevelopmentStorageQuotaGib: 200,
		AssetStorageQuotaGib:       200,
	})
	suite.Nil(err)
	storageItems, err = suite.manager.accessor.ListStorageQuotas(suite.DB(), &dbmodel.StorageQuotaQueryParam{
		BaseQueryParams: dbmodel.BaseQueryParams{
			EntityType:  types.UserLevel,
			EntityIDStr: "1001",
		},
	})
	suite.Nil(err)
	suite.Len(storageItems, 2)
	// 为用户2分配400 +400，超过可用存储配额，报错
	err = suite.manager.SaveUserStorageQuota(&pb.UserStorageQuota{
		UserId:                     1002,
		ProjectId:                  projectID,
		OrganizationId:             organizationID,
		DevelopmentStorageQuotaGib: 400,
		AssetStorageQuotaGib:       400,
	})
	suite.NotNil(err)
	suite.Contains(err.Error(), "user's asset storage quota exceeds parent's available asset storage quota")
	// 用户1存储配额调整为400GiB，成功
	err = suite.manager.SaveUserStorageQuota(&pb.UserStorageQuota{
		UserId:                     1001,
		ProjectId:                  projectID,
		OrganizationId:             organizationID,
		DevelopmentStorageQuotaGib: 400,
		AssetStorageQuotaGib:       400,
	})
	suite.Nil(err)
	// 用户1占用存储配额200G，然后将其存储配额调整为100G，报错
	err = suite.manager.storageQuotaCache.PutUsedStorageQuota(&pbcommon.StorageQuotaUsage{
		EntityOrUserInfo: &pbcommon.StorageQuotaUsage_UserInfo{
			UserInfo: &pbcommon.UserStorageInfo{
				UserId:    1001,
				ProjectId: projectID,
			},
		},
		AssetType:  "data",
		AssetId:    types.NewUUID().String(),
		UsageBytes: 200 * api2.GiB,
		Enforce:    false,
	})
	suite.Nil(err)
	err = suite.manager.SaveUserStorageQuota(&pb.UserStorageQuota{
		UserId:                     1001,
		ProjectId:                  projectID,
		OrganizationId:             organizationID,
		DevelopmentStorageQuotaGib: 100,
		AssetStorageQuotaGib:       100,
	})
	suite.NotNil(err)
	suite.Contains(err.Error(), "user's asset storage used exceeds user's asset storage quota")
	// 用户1存储配额调整为200GiB，成功
	err = suite.manager.SaveUserStorageQuota(&pb.UserStorageQuota{
		UserId:                     1001,
		ProjectId:                  projectID,
		OrganizationId:             organizationID,
		DevelopmentStorageQuotaGib: 200,
		AssetStorageQuotaGib:       200,
	})
	suite.Nil(err)
	err = suite.manager.storageQuotaCache.PutUsedStorageQuota(&pbcommon.StorageQuotaUsage{
		EntityOrUserInfo: &pbcommon.StorageQuotaUsage_UserInfo{
			UserInfo: &pbcommon.UserStorageInfo{
				UserId:    1001,
				ProjectId: projectID,
			},
		},
		AssetType:  "data",
		AssetId:    types.NewUUID().String(),
		UsageBytes: 20 * api2.GiB,
		Enforce:    false,
	})
	suite.NotNil(err)
	suite.Contains(err.Error(), "insufficient asset storage quota for node")
}
