package manager

import (
	"context"
	"testing"

	commonapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/client"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/manager"
	cache "gitlab.bjuci.io/platform-be/internal/quotamanager/cache/computing_quota_cache"
	node2 "gitlab.bjuci.io/platform-be/internal/quotamanager/cache/node"
	storagequotacache "gitlab.bjuci.io/platform-be/internal/quotamanager/cache/storage_quota_cache"
	"gitlab.bjuci.io/platform-be/internal/storagemanager/filesystem/mock"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbcenter "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/quotamanager"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/quotamanager"

	"github.com/stretchr/testify/suite"
	"google.golang.org/protobuf/proto"
)

type QuotaManagerSuite struct {
	*types.DatabaseSuite
	manager         *InternalQuotaManager
	externalManager *manager.QuotaManager
}

func TestQuotaManager(t *testing.T) {
	s := &QuotaManagerSuite{
		DatabaseSuite: types.NewDatabaseSuite(
			&api.PhysicalMachine{},
			&api.Quota{},
			&api.QuotaComputingItem{},
			&api.QuotaOwnerBinding{},
			&api.QuotaStorageItem{},
			&api.QuotaPackage{},
		),
	}
	suite.Run(t, s)
}

func (suite *QuotaManagerSuite) SetupSuite() {
	suite.DatabaseSuite.SetupSuite()
	fileSystem := mock.NewMock(nil, "")
	resourceClient := client.NewResourceClientOrDie(&client.ResourceClientOptions{
		FakeK8S: true,
	})
	suite.manager = NewInternalQuotaManager(suite.DB(), fileSystem, resourceClient, NewFakeJobManager())
	suite.externalManager = manager.NewQuotaManager(suite.DB())
	suite.manager.computingQuotaCache.(*cache.ComputingQuotaCache).InitForUT()
	suite.manager.storageQuotaCache = &storagequotacache.StorageQuotaCache{}
}

func (suite *QuotaManagerSuite) TearDownSuite() {
	suite.manager.computingQuotaCache.(*cache.ComputingQuotaCache).InitForUT()
	suite.manager.storageQuotaCache = &storagequotacache.StorageQuotaCache{}
	suite.DatabaseSuite.TearDownSuite()
}

func (suite *QuotaManagerSuite) prepareData() {
	// 准备加速卡套餐
	quotaPackage := []*api.QuotaPackage{
		{
			PackageModel:     "A100",
			MachineModel:     "A100",
			AcceleratorCount: 1,
			CpuCores:         16,
			HostMemMib:       160,
		},
		{
			PackageModel:     "V100",
			MachineModel:     "V100",
			AcceleratorCount: 1,
			CpuCores:         32,
			HostMemMib:       320,
		},
	}
	err := suite.DB().Model(&api.QuotaPackage{}).CreateInBatches(quotaPackage, 2).Error
	suite.Nil(err)
	// build physical machine
	physicalMachines := []*api.PhysicalMachine{
		{
			MachineModel:            "A100",
			MachineCount:            100,
			AcceleratorResourceName: "nvidia.com/gpu",
			AcceleratorModel:        "A100",
			AcceleratorCount:        8,
			CpuCores:                160,
			HostMemMiB:              1600,
			CpuCoresLimit:           160,
			HostMemMibLimit:         1600,
			CreatorID:               1001,
		},
		{
			MachineModel:            "V100",
			MachineCount:            100,
			AcceleratorResourceName: "nvidia.com/gpu",
			AcceleratorModel:        "V100",
			AcceleratorCount:        8,
			CpuCores:                160,
			HostMemMiB:              1600,
			CpuCoresLimit:           160,
			HostMemMibLimit:         1600,
			CreatorID:               1001,
		},
	}
	err = suite.DB().CreateInBatches(physicalMachines, 10).Error
	suite.Nil(err)
}

func (suite *QuotaManagerSuite) TestCreateQuota() {
	suite.prepareData()
	// create platform quota
	_, err := suite.manager.CreateQuota(context.Background(), &pbcenter.CreateQuotaRequest{
		Header: &pbcommon.Header{
			User: &pbcommon.User{
				Id: 1001,
			},
		},
		EntityQuota: &pbcenter.EntityQuota{
			QuotaInfo: &pbcommon.QuotaInfo{
				ComputingQuotaItemList: []*pbcommon.ComputingQuotaRequestItem{
					{
						ResourceSpec: &pbcommon.ComputingResourceSpec{
							MachineModel:     "A100",
							AcceleratorCount: 8,
							CpuCores:         80,
							HostMemMib:       800,
						},
						Priority: api.High,
					},
					{
						ResourceSpec: &pbcommon.ComputingResourceSpec{
							MachineModel:     "A100",
							AcceleratorCount: 16,
							CpuCores:         160,
							HostMemMib:       1600,
						},
						Priority: api.Guaranteed,
					},
					{
						ResourceSpec: &pbcommon.ComputingResourceSpec{
							MachineModel:     "A100",
							AcceleratorCount: 8,
							CpuCores:         80,
							HostMemMib:       800,
						},
						Priority: api.NonGuaranteed,
					},
					{
						ResourceSpec: &pbcommon.ComputingResourceSpec{
							MachineModel:     "V100",
							AcceleratorCount: 16,
							CpuCores:         80,
							HostMemMib:       800,
						},
						Priority: api.High,
					},
				},
				StorageQuota: &pbcommon.StorageQuota{
					DevelopmentQuota: &pbcommon.StorageQuotaMeta{
						TotalQuota: 500,
					},
					AssetQuota: &pbcommon.StorageQuotaMeta{
						TotalQuota: 2000,
					},
				},
			},
			EntityType: commonapi.Platform,
			EntityId:   types.MustParseUUID("00000000-0000-0000-0000-000000000001").String(),
			EntityName: "platform",
		},
	})
	suite.Nil(err)
	quotaList, err := suite.externalManager.GetQuota(context.Background(), &pbcenter.GetQuotaRequest{
		EntityType: commonapi.Platform,
		EntityId:   types.MustParseUUID("00000000-0000-0000-0000-000000000001").String(),
	})
	suite.Nil(err)
	suite.NotNil(quotaList)
	suite.T().Logf("quotaList: %v", quotaList)
	suite.Equal(2, len(quotaList.Quota.ComputingQuotaMap))
	node := suite.manager.computingQuotaCache.GetQuotaRootNode()
	suite.NotNil(node)
	suite.Equal(commonapi.EntityStringToIntMap[commonapi.Platform], node.GetEntityIntType())
	suite.Equal(types.MustParseUUID("00000000-0000-0000-0000-000000000001"), node.GetID())
	suite.Equal(3, len(node.GetQuota()))
	suite.Equal(2, len(node.GetQuota()[api.High]))
	suite.Equal(1, len(node.GetQuota()[api.Guaranteed]))
	suite.Equal(1, len(node.GetQuota()[api.NonGuaranteed]))
	suite.Equal(int32(8), node.GetQuota()[api.High]["A100"].AcceleratorCount)
	suite.Equal(int32(80), node.GetQuota()[api.High]["A100"].CpuCores)
	suite.Equal(int64(800), node.GetQuota()[api.High]["A100"].HostMemMiB)
	suite.Equal(int32(16), node.GetQuota()[api.Guaranteed]["A100"].AcceleratorCount)
	suite.Equal(int32(160), node.GetQuota()[api.Guaranteed]["A100"].CpuCores)
	suite.Equal(int64(1600), node.GetQuota()[api.Guaranteed]["A100"].HostMemMiB)
	suite.Equal(int32(8), node.GetQuota()[api.NonGuaranteed]["A100"].AcceleratorCount)
	suite.Equal(int32(80), node.GetQuota()[api.NonGuaranteed]["A100"].CpuCores)
	suite.Equal(int64(800), node.GetQuota()[api.NonGuaranteed]["A100"].HostMemMiB)
	suite.Equal(int32(16), node.GetQuota()[api.High]["V100"].AcceleratorCount)
	suite.Equal(int32(80), node.GetQuota()[api.High]["V100"].CpuCores)
	suite.Equal(int64(800), node.GetQuota()[api.High]["V100"].HostMemMiB)
	storageNode := suite.manager.storageQuotaCache.GetCapabilityRootNode()
	suite.NotNil(storageNode)
	suite.Equal(commonapi.EntityStringToIntMap[commonapi.Platform], storageNode.GetEntityIntType())
	suite.Equal("00000000-0000-0000-0000-000000000001", storageNode.GetID())
	suite.Equal(int64(500), storageNode.GetQuota().DevelopmentStorageQuotaGiB)
	suite.Equal(int64(2000), storageNode.GetQuota().AssetStorageQuotaGiB)
	publicStorageNode := storageNode.FindNodeByID(node2.GetPublicStorageID("00000000-0000-0000-0000-000000000001"))
	suite.NotNil(publicStorageNode)
	suite.Equal(int64(0), publicStorageNode.GetQuota().DevelopmentStorageQuotaGiB)
	suite.Equal(int64(0), publicStorageNode.GetQuota().AssetStorageQuotaGiB)
	// create organization quota
	_, err = suite.manager.CreateQuota(context.Background(), &pbcenter.CreateQuotaRequest{
		Header: &pbcommon.Header{
			User: &pbcommon.User{
				Id: 1001,
			},
		},
		EntityQuota: &pbcenter.EntityQuota{
			QuotaInfo: &pbcommon.QuotaInfo{
				ComputingQuotaItemList: []*pbcommon.ComputingQuotaRequestItem{
					{
						ResourceSpec: &pbcommon.ComputingResourceSpec{
							MachineModel:     "A100",
							AcceleratorCount: 8,
							CpuCores:         80,
							HostMemMib:       800,
						},
						Priority: api.High,
					},
					{
						ResourceSpec: &pbcommon.ComputingResourceSpec{
							MachineModel:     "A100",
							AcceleratorCount: 16,
							CpuCores:         160,
							HostMemMib:       1600,
						},
						Priority: api.Guaranteed,
					},
					{
						ResourceSpec: &pbcommon.ComputingResourceSpec{
							MachineModel:     "A100",
							AcceleratorCount: 8,
							CpuCores:         80,
							HostMemMib:       800,
						},
						Priority: api.NonGuaranteed,
					},
					{
						ResourceSpec: &pbcommon.ComputingResourceSpec{
							MachineModel:     "V100",
							AcceleratorCount: 16,
							CpuCores:         80,
							HostMemMib:       800,
						},
						Priority: api.High,
					},
				},
				StorageQuota: &pbcommon.StorageQuota{
					DevelopmentQuota: &pbcommon.StorageQuotaMeta{
						TotalQuota: 500,
					},
					AssetQuota: &pbcommon.StorageQuotaMeta{
						TotalQuota: 2000,
					},
				},
			},
			EntityType:       commonapi.Organization,
			EntityId:         types.MustParseUUID("00000000-0000-0000-0000-000000000002").String(),
			PlatformId:       types.MustParseUUID("00000000-0000-0000-0000-000000000001").String(),
			OrganizationId:   types.MustParseUUID("00000000-0000-0000-0000-000000000002").String(),
			OrganizationName: "Test Organization",
		},
	})
	suite.Nil(err)
	// create organization quota with insufficient computing quota
	_, err = suite.manager.CreateQuota(context.Background(), &pbcenter.CreateQuotaRequest{
		Header: &pbcommon.Header{
			User: &pbcommon.User{
				Id: 1001,
			},
		},
		EntityQuota: &pbcenter.EntityQuota{
			QuotaInfo: &pbcommon.QuotaInfo{
				ComputingQuotaItemList: []*pbcommon.ComputingQuotaRequestItem{
					{
						ResourceSpec: &pbcommon.ComputingResourceSpec{
							MachineModel:     "A100",
							AcceleratorCount: 1,
						},
						Priority: api.High,
					},
				},
			},
			EntityType:       commonapi.Organization,
			EntityId:         types.MustParseUUID("00000000-0000-0000-0000-000000000003").String(),
			OrganizationId:   types.MustParseUUID("00000000-0000-0000-0000-000000000003").String(),
			OrganizationName: "Test Organization2",
		},
	})
	suite.Equal(true, errors.IsError(err, codes.QuotaNotEnough))
	// create organization quota with insufficient storage quota
	_, err = suite.manager.CreateQuota(context.Background(), &pbcenter.CreateQuotaRequest{
		Header: &pbcommon.Header{
			User: &pbcommon.User{
				Id: 1001,
			},
		},
		EntityQuota: &pbcenter.EntityQuota{
			QuotaInfo: &pbcommon.QuotaInfo{
				StorageQuota: &pbcommon.StorageQuota{
					DevelopmentQuota: &pbcommon.StorageQuotaMeta{
						TotalQuota: 100,
					},
				},
			},
			EntityType:       commonapi.Organization,
			EntityId:         types.MustParseUUID("00000000-0000-0000-0000-000000000004").String(),
			OrganizationId:   types.MustParseUUID("00000000-0000-0000-0000-000000000004").String(),
			OrganizationName: "Test Organization3",
		},
	})
	suite.NotNil(err)
	suite.Equal(true, errors.IsError(err, codes.QuotaNotEnough))
}

func (suite *QuotaManagerSuite) TestCreatePlatform() {
	suite.prepareData()
	// create platform quota
	_, err := suite.manager.CreateQuota(context.Background(), &pbcenter.CreateQuotaRequest{
		Header: &pbcommon.Header{
			User: &pbcommon.User{
				Id: 1001,
			},
		},
		EntityQuota: &pbcenter.EntityQuota{
			EntityType: commonapi.Platform,
			EntityId:   types.MustParseUUID("00000000-0000-0000-0000-000000000001").String(),
		},
	})
	suite.Nil(err)

	platformQuota, err := suite.manager.centerManager.GetQuota(context.Background(), &pbcenter.GetQuotaRequest{
		EntityType: commonapi.Platform,
		EntityId:   types.MustParseUUID("00000000-0000-0000-0000-000000000001").String(),
	})
	suite.Nil(err)
	suite.NotNil(platformQuota)
	suite.T().Logf("platformQuota: %v", platformQuota)
}

func (suite *QuotaManagerSuite) TestPutJobQuota() {
	suite.prepareData()

	queueID1 := types.NewUUID()
	quotaID1 := types.NewUUID()
	quotaItems := make(api.PriorityComputingQuotaMap)
	quotaItems[api.High] = make(api.ComputingQuotaMap)
	quotaItems[api.High]["A100"] = &api.ComputingQuotaDetail{
		QuotaComputingItem: api.QuotaComputingItem{
			QuotaID:          queueID1,
			Priority:         api.High,
			MachineModel:     "A100",
			AcceleratorCount: 8,
			CpuCores:         80,
			HostMemMiB:       800,
		},
	}
	quotaItems[api.Guaranteed] = make(api.ComputingQuotaMap)
	quotaItems[api.Guaranteed]["A100"] = &api.ComputingQuotaDetail{
		QuotaComputingItem: api.QuotaComputingItem{
			QuotaID:          quotaID1,
			Priority:         api.Guaranteed,
			MachineModel:     "A100",
			AcceleratorCount: 8,
			CpuCores:         80,
			HostMemMiB:       800,
		},
	}
	suite.manager.computingQuotaCache.UpdateTotalQuotaOfQueue(quotaID1, quotaItems)

	queueID2 := types.NewUUID()
	quotaID2 := types.NewUUID()
	quotaItems2 := make(api.PriorityComputingQuotaMap)
	quotaItems2[api.High] = make(api.ComputingQuotaMap)
	quotaItems2[api.High]["A100"] = &api.ComputingQuotaDetail{
		QuotaComputingItem: api.QuotaComputingItem{
			QuotaID:          quotaID2,
			Priority:         api.High,
			MachineModel:     "A100",
			AcceleratorCount: 8,
			CpuCores:         80,
			HostMemMiB:       800,
		},
	}
	quotaItems2[api.Guaranteed] = make(api.ComputingQuotaMap)
	quotaItems2[api.Guaranteed]["A100"] = &api.ComputingQuotaDetail{
		QuotaComputingItem: api.QuotaComputingItem{
			QuotaID:          queueID2,
			Priority:         api.Guaranteed,
			MachineModel:     "A100",
			AcceleratorCount: 8,
			CpuCores:         80,
			HostMemMiB:       800,
		},
	}
	suite.manager.computingQuotaCache.UpdateTotalQuotaOfQueue(quotaID2, quotaItems2)

	queueID3 := types.NewUUID()
	quotaID3 := types.NewUUID()
	quotaItems3 := make(api.PriorityComputingQuotaMap)
	quotaItems3[api.High] = make(api.ComputingQuotaMap)
	quotaItems3[api.High]["A100"] = &api.ComputingQuotaDetail{
		QuotaComputingItem: api.QuotaComputingItem{
			QuotaID:          quotaID3,
			Priority:         api.High,
			MachineModel:     "A100",
			AcceleratorCount: 8,
			CpuCores:         80,
			HostMemMiB:       800,
		},
	}
	quotaItems3[api.Guaranteed] = make(api.ComputingQuotaMap)
	quotaItems3[api.Guaranteed]["A100"] = &api.ComputingQuotaDetail{
		QuotaComputingItem: api.QuotaComputingItem{
			QuotaID:          queueID3,
			Priority:         api.Guaranteed,
			MachineModel:     "A100",
			AcceleratorCount: 8,
			CpuCores:         80,
			HostMemMiB:       800,
		},
	}
	suite.manager.computingQuotaCache.UpdateTotalQuotaOfQueue(quotaID3, quotaItems3)
	projectID := types.NewUUID()
	userID := int64(1001)
	entityID := node2.GetUserStorageID(projectID, userID)
	storageNode := node2.BuildStorageNode(entityID, commonapi.EntityIntUser, &node2.StorageQuota{
		AssetStorageQuotaGiB: 200,
	})
	if suite.manager.storageQuotaCache.GetCapabilityRootNode() != nil {
		suite.manager.storageQuotaCache.GetCapabilityRootNode().AddChild(storageNode)
	} else {
		suite.manager.storageQuotaCache.SetCapabilityRootNode(storageNode)
	}

	job1 := &pbcommon.JobQuotaRequestDetail{
		QuotaItems: []*pbcommon.ComputingQuotaItem{
			{
				ComputingResourceSpec: &pbcommon.ComputingResourceSpec{
					MachineModel:     "A100",
					AcceleratorCount: 1,
					CpuCores:         10,
					HostMemMib:       100,
				},
				Replica:  4,
				Priority: api.High,
			},
		},
		QueueId:  queueID1.String(),
		JobId:    types.NewUUID().String(),
		Priority: api.High,
	}

	job2 := &pbcommon.JobQuotaRequestDetail{
		QuotaItems: []*pbcommon.ComputingQuotaItem{
			{
				ComputingResourceSpec: &pbcommon.ComputingResourceSpec{
					MachineModel:     "A100",
					AcceleratorCount: 10,
					CpuCores:         10,
					HostMemMib:       100,
				},
				Replica:  4,
				Priority: api.High,
			},
		},
		QueueId:  queueID2.String(),
		JobId:    types.NewUUID().String(),
		Priority: api.High,
	}

	job3 := &pbcommon.JobQuotaRequestDetail{
		QuotaItems: []*pbcommon.ComputingQuotaItem{
			{
				ComputingResourceSpec: &pbcommon.ComputingResourceSpec{
					MachineModel:     "A100",
					AcceleratorCount: 1,
					CpuCores:         10,
					HostMemMib:       100,
				},
				Replica:  6,
				Priority: api.High,
			},
		},
		StorageQuotaUsages: &pbcommon.StorageQuotaUsage{
			EntityOrUserInfo: &pbcommon.StorageQuotaUsage_UserInfo{
				UserInfo: &pbcommon.UserStorageInfo{
					UserId:    userID,
					ProjectId: projectID.String(),
				},
			},
			AssetType:  "data",
			AssetId:    types.NewUUID().String(),
			UsageBytes: 100 * commonapi.GiB,
			Enforce:    false,
			Precheck:   false,
		},
		QueueId:  queueID3.String(),
		JobId:    types.NewUUID().String(),
		Priority: api.High,
	}

	err := suite.DB().Create(&api.QuotaOwnerBinding{
		BaseModel: types.BaseModel{ID: types.NewUUID()},
		QuotaID:   quotaID1,
		OwnerID:   queueID1,
		OwnerType: "queue",
	}).Error
	suite.Nil(err)
	err = suite.DB().Create(&api.QuotaOwnerBinding{
		BaseModel: types.BaseModel{ID: types.NewUUID()},
		QuotaID:   quotaID2,
		OwnerID:   queueID2,
		OwnerType: "queue",
	}).Error
	suite.Nil(err)

	err = suite.DB().Create(&api.QuotaOwnerBinding{
		BaseModel: types.BaseModel{ID: types.NewUUID()},
		QuotaID:   quotaID3,
		OwnerID:   queueID3,
		OwnerType: "queue",
	}).Error
	suite.Nil(err)

	// 先测试单个job
	reply, err := suite.manager.PutJobQuota(context.Background(), &pb.JobQuotaRequest{
		JobQuotaDetailList: []*pbcommon.JobQuotaRequestDetail{
			job3,
		},
	})
	suite.Nil(err)
	suite.NotNil(reply)
	suite.Equal(1, len(reply.Items))
	suite.Equal(queueID3.String(), reply.Items[0].QueueId)
	suite.Equal(pb.Result_SUCCESS, reply.Items[0].Result)
	suite.Equal("", reply.Items[0].Message)
	suite.Equal(job3.JobId, reply.Items[0].JobId)

	// test computing quota is enough but storage quota is not enough, storage quota scale from 100 to 300, but only have 200
	newJob3 := proto.Clone(job3).(*pbcommon.JobQuotaRequestDetail)
	newJob3.QuotaItems[0].Replica = 2
	newJob3.StorageQuotaUsages.UsageBytes = 300 * commonapi.GiB
	reply, err = suite.manager.PutJobQuota(context.Background(), &pb.JobQuotaRequest{
		JobQuotaDetailList: []*pbcommon.JobQuotaRequestDetail{
			newJob3,
		},
	})
	suite.Nil(err)
	suite.Equal(pb.Result_FAILED, reply.Items[0].Result)
	suite.Contains(reply.Items[0].Message, "insufficient asset storage quota for node")

	activeConsumer, _ := suite.manager.computingQuotaCache.GetActiveConsumers(quotaID3, types.MustParseUUID(job3.JobId))
	suite.NotNil(activeConsumer)
	suite.Equal(int32(6), activeConsumer.AggregatedRequestedResources[0].AcceleratorCount) // 之前的6个还在

	// create a new job, but don't have enough storage quota
	job5 := proto.Clone(job3).(*pbcommon.JobQuotaRequestDetail)
	job5.JobId = types.NewUUID().String()
	job5.QuotaItems[0].Replica = 2
	job5.StorageQuotaUsages.UsageBytes = 300 * commonapi.GiB
	reply, err = suite.manager.PutJobQuota(context.Background(), &pb.JobQuotaRequest{
		JobQuotaDetailList: []*pbcommon.JobQuotaRequestDetail{
			job5,
		},
	})
	suite.Nil(err)
	suite.Equal(pb.Result_FAILED, reply.Items[0].Result)
	suite.Contains(reply.Items[0].Message, "insufficient asset storage quota for node")
	activeConsumer, _ = suite.manager.computingQuotaCache.GetActiveConsumers(quotaID3, types.MustParseUUID(job5.JobId))
	suite.Nil(activeConsumer)

	// 测试批量job
	job4 := proto.Clone(job3).(*pbcommon.JobQuotaRequestDetail)
	job4.JobId = types.NewUUID().String()
	reply, err = suite.manager.PutJobQuota(context.Background(), &pb.JobQuotaRequest{
		JobQuotaDetailList: []*pbcommon.JobQuotaRequestDetail{
			job1, job2, job4,
		},
	})
	suite.Nil(err)
	suite.NotNil(reply)
	for _, r := range reply.Items {
		// queue1中拥有8个A100，job1申请4个，能满足
		suite.T().Logf("reply of job: %v", reply)
		if r.QueueId == queueID1.String() {
			suite.Equal(pb.Result_SUCCESS, r.Result)
			// job2 申请的资源超过单机限制
		} else if r.QueueId == queueID2.String() {
			suite.Equal(pb.Result_PRECHECK_FAILED, r.Result)
			suite.Contains(r.Message, "QuotaPreCheckFailed(010018): the requested acceleratorCount exceeds "+
				"the per-node physical limit. machineModel A100, requested: 10, available: 8")
			// job4 申请的资源超过剩余配额，队列中共有8个，job3在上面已经申请了6个，job4再申请6个，超出剩余配额4个
		} else if r.QueueId == queueID3.String() {
			suite.Equal(pb.Result_FAILED, r.Result)
			suite.Contains(r.Message, "QuotaNotEnough(010001): insufficient quota to start ")
			suite.Contains(r.Message, " err: priority(high) accelerator(A100) insufficient AcceleratorCount. available=2 request:6")
		}
	}

	job6 := &pbcommon.JobQuotaRequestDetail{
		QuotaItems: []*pbcommon.ComputingQuotaItem{
			{
				ComputingResourceSpec: &pbcommon.ComputingResourceSpec{
					MachineModel:     "A100",
					AcceleratorCount: 8,
					CpuCores:         10,
					HostMemMib:       100,
				},
				Replica:  1,
				Priority: types.Medium,
			},
		},
		QueueId:  queueID2.String(),
		JobId:    types.NewUUID().String(),
		Priority: types.Medium,
	}
	reply, err = suite.manager.PutJobQuota(context.Background(), &pb.JobQuotaRequest{
		JobQuotaDetailList: []*pbcommon.JobQuotaRequestDetail{
			job6,
		},
	})
	suite.Nil(err)
	suite.Equal(pb.Result_SUCCESS, reply.Items[0].Result)
}
