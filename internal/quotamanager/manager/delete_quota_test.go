package manager

import (
	"context"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/controller/framework"
	"gitlab.bjuci.io/platform-be/internal/common/retryhandler"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/dbmodel"
	"gitlab.bjuci.io/platform-be/internal/quotamanager/cache/node"
	pbcenter "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/quotamanager"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/quotamanager"

	"go.uber.org/zap"
	"k8s.io/apimachinery/pkg/util/wait"
)

func (suite *ComputingQuotaManagerSuite) TestDeleteQuota() {
	// 准备测试数据
	suite.prepareData()
	// 初始化retry相关的controller
	_ = retryhandler.GetInstance().Initialize(&framework.ControllerOption{})
	framework.ForeachController(func(c framework.Controller) {
		if err := c.Initialize(&framework.ControllerOption{
			ResourceClient: nil,
			WorkerNum:      2,
			SchedulePeriod: 2,
		}); err != nil {
			zap.S().Errorf("Failed to initialize controller <%s>: %v", c.Name(), err)
			return
		}
		go c.Run(wait.NeverStop)
	})

	quotaItems, err := suite.manager.accessor.ListStorageQuotas(suite.DB(), &dbmodel.StorageQuotaQueryParam{
		BaseQueryParams: dbmodel.BaseQueryParams{
			EntityType:  types.UserLevel,
			EntityIDStr: "1001",
		},
	})
	suite.NoError(err)
	suite.Equal(2, len(quotaItems))

	nodeID := node.GetUserStorageID(types.MustParseUUID("00000000-0000-0000-0000-000000000003"), 1001)
	userStorageNode := suite.manager.storageQuotaCache.GetCapabilityRootNode().FindNodeByID(nodeID)
	suite.NotNil(userStorageNode)
	suite.Equal(int64(20), userStorageNode.GetQuota().DevelopmentStorageQuotaGiB)
	suite.Equal(int64(30), userStorageNode.GetQuota().AssetStorageQuotaGiB)
	// 场景0 删除用户的存储配额
	suite.manager.DeleteQuota(context.Background(), &pb.DeleteQuotaRequest{
		EntityType: types.UserLevel,
		EntityOrUserInfo: &pb.DeleteQuotaRequest_UserInfo{
			UserInfo: &pb.DeleteUserStorageInfo{
				UserId:    1001,
				ProjectId: "00000000-0000-0000-0000-000000000003",
			},
		},
		OrganizationId:     "00000000-0000-0000-0000-000000000002",
		DeleteStorageQuota: true,
	})
	time.Sleep(1 * time.Second) // 等待删除操作完成
	// 验证quota已被删除，数据库中的数据已被删除
	quotaItems, err = suite.manager.accessor.ListStorageQuotas(suite.DB(), &dbmodel.StorageQuotaQueryParam{
		BaseQueryParams: dbmodel.BaseQueryParams{
			EntityType:  types.UserLevel,
			EntityIDStr: "1001",
		},
	})
	suite.NoError(err)
	suite.Equal(0, len(quotaItems))

	reply, err := suite.manager.centerManager.GetQuota(context.Background(), &pbcenter.GetQuotaRequest{
		EntityType: types.ProjectLevel,
		EntityId:   "00000000-0000-0000-0000-000000000003",
	})
	suite.NoError(err)
	suite.NotNil(reply)
	suite.Equal(2, len(reply.Quota.ComputingQuotaMap))
	suite.Equal(3, len(reply.Quota.ComputingQuotaMap["A100"].PriorityQuotaMap))
	suite.Equal(2, len(reply.Quota.ComputingQuotaMap["V100"].PriorityQuotaMap))
	// 验证存储配额未被删除
	suite.Equal(int64(500), reply.Quota.StorageQuota.DevelopmentQuota.TotalQuota)
	suite.Equal(int64(0), reply.Quota.StorageQuota.DevelopmentQuota.ShareQuota)
	suite.Equal(int64(2000), reply.Quota.StorageQuota.AssetQuota.TotalQuota)
	suite.Equal(int64(0), reply.Quota.StorageQuota.AssetQuota.ShareQuota)
	projectNode := suite.manager.computingQuotaCache.GetQuotaRootNode().FindNodeByID(types.MustParseUUID("00000000-0000-0000-0000-000000000003"))
	suite.NotNil(projectNode)
	storageNode := suite.manager.storageQuotaCache.GetCapabilityRootNode().FindNodeByID("00000000-0000-0000-0000-000000000003")
	suite.NotNil(storageNode)
	// 验证cache已被删除
	userStorageNode = suite.manager.storageQuotaCache.GetCapabilityRootNode().FindNodeByID(nodeID)
	suite.Nil(userStorageNode)
	// 场景1 删除队列。计算配额，存储配额均不删除
	suite.manager.DeleteQuota(context.Background(), &pb.DeleteQuotaRequest{
		EntityType: types.QueueLevel,
		EntityOrUserInfo: &pb.DeleteQuotaRequest_EntityId{
			EntityId: "00000000-0000-0000-0000-000000000004",
		},
		DeleteComputingQuota: false,
		DeleteStorageQuota:   false,
	})
	reply, err = suite.manager.centerManager.GetQuota(context.Background(), &pbcenter.GetQuotaRequest{
		EntityType: types.QueueLevel,
		EntityId:   "00000000-0000-0000-0000-000000000004",
	})
	suite.NoError(err)
	suite.NotNil(reply)
	suite.Equal(2, len(reply.Quota.ComputingQuotaMap["A100"].PriorityQuotaMap))
	newQueueQuotaID, err := suite.manager.computingQuotaCache.
		GetQuotaIDByEntityID("00000000-0000-0000-0000-000000000004")
	suite.Nil(err)
	_, exist := suite.manager.computingQuotaCache.GetTotalQuota()[types.MustParseUUID(newQueueQuotaID)]
	suite.True(exist)
	queueNode := suite.manager.computingQuotaCache.GetQuotaRootNode().FindNodeByID(types.MustParseUUID("00000000-0000-0000-0000-000000000004"))
	suite.NotNil(queueNode)
	// 场景2 删除队列的计算配额，存储配额均删除（队列没有存储配额）
	err = suite.manager.DeleteQuota(context.Background(), &pb.DeleteQuotaRequest{
		EntityType: types.QueueLevel,
		EntityOrUserInfo: &pb.DeleteQuotaRequest_EntityId{
			EntityId: "00000000-0000-0000-0000-000000000004",
		},
		DeleteComputingQuota: true,
		DeleteStorageQuota:   true,
	})
	suite.Nil(err)
	time.Sleep(1 * time.Second) // 等待删除操作完成
	// 验证quota已被删除，数据库中的数据已被删除
	reply, err = suite.manager.centerManager.GetQuota(context.Background(), &pbcenter.GetQuotaRequest{
		EntityType: types.QueueLevel,
		EntityId:   "00000000-0000-0000-0000-000000000004",
	})
	suite.NoError(err)
	suite.NotNil(reply)
	suite.Equal(0, len(reply.Quota.ComputingQuotaMap))
	// 验证cache已被删除
	_, exist = suite.manager.computingQuotaCache.GetTotalQuota()[types.MustParseUUID(newQueueQuotaID)]
	suite.False(exist)
	queueNode = suite.manager.computingQuotaCache.GetQuotaRootNode().FindNodeByID(types.MustParseUUID("00000000-0000-0000-0000-000000000004"))
	suite.Nil(queueNode)
	// 场景3 删除项目的计算配额，存储配额均不删除
	suite.manager.DeleteQuota(context.Background(), &pb.DeleteQuotaRequest{
		EntityType: types.ProjectLevel,
		EntityOrUserInfo: &pb.DeleteQuotaRequest_EntityId{
			EntityId: "00000000-0000-0000-0000-000000000003",
		},
		OrganizationId:       "00000000-0000-0000-0000-000000000002",
		DeleteComputingQuota: false,
		DeleteStorageQuota:   false,
	})
	reply, err = suite.manager.centerManager.GetQuota(context.Background(), &pbcenter.GetQuotaRequest{
		EntityType: types.ProjectLevel,
		EntityId:   "00000000-0000-0000-0000-000000000003",
	})
	suite.NoError(err)
	suite.NotNil(reply)
	suite.Equal(2, len(reply.Quota.ComputingQuotaMap))
	suite.Equal(3, len(reply.Quota.ComputingQuotaMap["A100"].PriorityQuotaMap))
	suite.Equal(2, len(reply.Quota.ComputingQuotaMap["V100"].PriorityQuotaMap))
	// 验证存储配额未被删除
	suite.Equal(int64(500), reply.Quota.StorageQuota.DevelopmentQuota.TotalQuota)
	suite.Equal(int64(0), reply.Quota.StorageQuota.DevelopmentQuota.ShareQuota)
	suite.Equal(int64(2000), reply.Quota.StorageQuota.AssetQuota.TotalQuota)
	suite.Equal(int64(0), reply.Quota.StorageQuota.AssetQuota.ShareQuota)
	projectNode = suite.manager.computingQuotaCache.GetQuotaRootNode().FindNodeByID(types.MustParseUUID("00000000-0000-0000-0000-000000000003"))
	suite.NotNil(projectNode)
	storageNode = suite.manager.storageQuotaCache.GetCapabilityRootNode().FindNodeByID("00000000-0000-0000-0000-000000000003")
	suite.NotNil(storageNode)
}

func (suite *ComputingQuotaManagerSuite) TestDeleteOrganizationQuota() {
	// 准备测试数据
	suite.prepareData()
	// 初始化retry相关的controller
	_ = retryhandler.GetInstance().Initialize(&framework.ControllerOption{})
	framework.ForeachController(func(c framework.Controller) {
		if err := c.Initialize(&framework.ControllerOption{
			ResourceClient: nil,
			WorkerNum:      2,
			SchedulePeriod: 2,
		}); err != nil {
			zap.S().Errorf("Failed to initialize controller <%s>: %v", c.Name(), err)
			return
		}
		go c.Run(wait.NeverStop)
	})
	// 查询组织数据
	reply, err := suite.manager.centerManager.GetQuota(context.Background(), &pbcenter.GetQuotaRequest{
		EntityType: types.OrganizationLevel,
		EntityId:   "00000000-0000-0000-0000-000000000002",
	})
	suite.NoError(err)
	suite.NotNil(reply)
	suite.Equal(2, len(reply.Quota.ComputingQuotaMap))
	suite.Equal(3, len(reply.Quota.ComputingQuotaMap["A100"].PriorityQuotaMap))
	suite.Equal(2, len(reply.Quota.ComputingQuotaMap["V100"].PriorityQuotaMap))
	// 验证存储配额未被删除
	suite.Equal(int64(500), reply.Quota.StorageQuota.DevelopmentQuota.TotalQuota)
	suite.Equal(int64(0), reply.Quota.StorageQuota.DevelopmentQuota.ShareQuota)
	suite.Equal(int64(2000), reply.Quota.StorageQuota.AssetQuota.TotalQuota)
	suite.Equal(int64(0), reply.Quota.StorageQuota.AssetQuota.ShareQuota)
	organizationNode := suite.manager.computingQuotaCache.GetQuotaRootNode().FindNodeByID(types.MustParseUUID(
		"00000000-0000-0000-0000-000000000002"))
	suite.NotNil(organizationNode)
	storageNode := suite.manager.storageQuotaCache.GetCapabilityRootNode().FindNodeByID(
		"00000000-0000-0000-0000-000000000002")
	suite.NotNil(storageNode)
	err = suite.manager.DeleteQuota(context.Background(), &pb.DeleteQuotaRequest{
		EntityType: types.OrganizationLevel,
		EntityOrUserInfo: &pb.DeleteQuotaRequest_EntityId{
			EntityId: "00000000-0000-0000-0000-000000000002",
		},
		DeleteComputingQuota: true,
		DeleteStorageQuota:   true,
	})
	suite.Nil(err)
	reply, err = suite.manager.centerManager.GetQuota(context.Background(), &pbcenter.GetQuotaRequest{
		EntityType: types.OrganizationLevel,
		EntityId:   "00000000-0000-0000-0000-000000000002",
	})
	suite.Nil(err)
	suite.Equal(0, len(reply.Quota.ComputingQuotaMap))
	suite.Equal(int64(0), reply.Quota.StorageQuota.DevelopmentQuota.TotalQuota)
	suite.Equal(int64(0), reply.Quota.StorageQuota.DevelopmentQuota.ShareQuota)
	suite.Equal(int64(0), reply.Quota.StorageQuota.AssetQuota.TotalQuota)
	suite.Equal(int64(0), reply.Quota.StorageQuota.AssetQuota.ShareQuota)
	// 验证cache已被删除
	suite.Require().Eventually(func() bool {
		organizationNode = suite.manager.computingQuotaCache.GetQuotaRootNode().FindNodeByID(types.MustParseUUID(
			"00000000-0000-0000-0000-000000000002"))
		return organizationNode == nil
	}, 5*time.Second, 100*time.Millisecond)
	storageNode = suite.manager.storageQuotaCache.GetCapabilityRootNode().FindNodeByID(
		"00000000-0000-0000-0000-000000000002")
	suite.Nil(storageNode)
	// organization 下的project也被删除
	reply, err = suite.manager.centerManager.GetQuota(context.Background(), &pbcenter.GetQuotaRequest{
		EntityType: types.ProjectLevel,
		EntityId:   "00000000-0000-0000-0000-000000000003",
	})
	suite.Nil(err)
	suite.Equal(0, len(reply.Quota.ComputingQuotaMap))
	suite.Equal(int64(0), reply.Quota.StorageQuota.DevelopmentQuota.TotalQuota)
	suite.Equal(int64(0), reply.Quota.StorageQuota.DevelopmentQuota.ShareQuota)
	suite.Equal(int64(0), reply.Quota.StorageQuota.AssetQuota.TotalQuota)
	suite.Equal(int64(0), reply.Quota.StorageQuota.AssetQuota.ShareQuota)
	// 验证cache已被删除
	organizationNode = suite.manager.computingQuotaCache.GetQuotaRootNode().FindNodeByID(types.MustParseUUID(
		"00000000-0000-0000-0000-000000000003"))
	suite.Nil(organizationNode)
	storageNode = suite.manager.storageQuotaCache.GetCapabilityRootNode().FindNodeByID(
		"00000000-0000-0000-0000-000000000003")
	suite.Nil(storageNode)
}
