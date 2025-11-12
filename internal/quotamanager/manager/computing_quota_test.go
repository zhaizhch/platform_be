package manager

import (
	"context"
	"testing"

	commonapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/client"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	api2 "gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/dbmodel"
	cache "gitlab.bjuci.io/platform-be/internal/quotamanager/cache/computing_quota_cache"
	storagequotacache "gitlab.bjuci.io/platform-be/internal/quotamanager/cache/storage_quota_cache"
	"gitlab.bjuci.io/platform-be/internal/storagemanager/filesystem/mock"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/quotamanager"

	"github.com/stretchr/testify/suite"
)

type ComputingQuotaManagerSuite struct {
	*types.DatabaseSuite
	manager  *InternalQuotaManager
	jmClient *FakeJobManager
}

func TestComputingQuotaManager(t *testing.T) {
	t.Parallel() // 让整个测试函数并行
	s := &ComputingQuotaManagerSuite{
		DatabaseSuite: types.NewDatabaseSuite(
			&api.Quota{},
			&api.QuotaComputingItem{},
			&api.QuotaOwnerBinding{},
			&api.QuotaStorageItem{},
			&api.QuotaPackage{},
			&api.PhysicalMachine{},
			&api2.Project{},
			&api2.Organization{},
		),
	}
	suite.Run(t, s)
}

func (suite *ComputingQuotaManagerSuite) SetupSuite() {
	suite.DatabaseSuite.SetupSuite()
	fileSystem := mock.NewMock(nil, "")
	resourceClient := client.NewResourceClientOrDie(&client.ResourceClientOptions{
		FakeK8S: true,
	})
	suite.jmClient = NewFakeJobManager()
	suite.manager = NewInternalQuotaManager(suite.DB(), fileSystem, resourceClient, suite.jmClient)
	suite.manager.computingQuotaCache.(*cache.ComputingQuotaCache).InitForUT()
	suite.manager.storageQuotaCache = &storagequotacache.StorageQuotaCache{}
}

func (suite *ComputingQuotaManagerSuite) TearDownSuite() {
	suite.manager.computingQuotaCache.(*cache.ComputingQuotaCache).InitForUT()
	suite.manager.storageQuotaCache = &storagequotacache.StorageQuotaCache{}
	suite.DatabaseSuite.TearDownSuite()
}

func (suite *ComputingQuotaManagerSuite) prepareData() {
	// build physical machine
	physicalMachines := []*api.PhysicalMachine{
		{
			MachineModel:            "A100",
			AcceleratorResourceName: "nvidia.com/gpu",
		},
		{
			MachineModel:            "V100",
			AcceleratorResourceName: "nvidia.com/gpu",
		},
	}
	err := suite.DB().Model(&physicalMachines).Create(&physicalMachines).Error
	suite.Nil(err)
	// create platform quota
	createQuotaRequest := &pb.CreateQuotaRequest{
		Header: &pbcommon.Header{
			User: &pbcommon.User{
				Id: 1001,
			},
		},
		EntityQuota: &pb.EntityQuota{
			QuotaInfo: &pbcommon.QuotaInfo{
				QuotaId: types.MustParseUUID("10000000-0000-0000-0000-000000000001").String(),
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
					{
						ResourceSpec: &pbcommon.ComputingResourceSpec{
							MachineModel:     "V100",
							AcceleratorCount: 32,
							CpuCores:         160,
							HostMemMib:       1600,
						},
						Priority: api.Guaranteed,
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
			PlatformId: types.MustParseUUID("00000000-0000-0000-0000-000000000001").String(),
		},
	}
	_, err = suite.manager.CreateQuota(context.Background(), createQuotaRequest)
	suite.Nil(err)
	// create organization quot
	createQuotaRequest.EntityQuota.EntityType = commonapi.Organization
	createQuotaRequest.EntityQuota.QuotaInfo.QuotaId = types.MustParseUUID("20000000-0000-0000-0000-000000000002").String()
	createQuotaRequest.EntityQuota.EntityId = types.MustParseUUID("00000000-0000-0000-0000-000000000002").String()
	createQuotaRequest.EntityQuota.OrganizationId = types.MustParseUUID("00000000-0000-0000-0000-000000000002").String()
	createQuotaRequest.EntityQuota.OrganizationName = "Test Organization"
	_, err = suite.manager.CreateQuota(context.Background(), createQuotaRequest)
	suite.Nil(err)
	// create project quota
	createQuotaRequest.EntityQuota.EntityType = commonapi.Project
	createQuotaRequest.EntityQuota.QuotaInfo.QuotaId = types.MustParseUUID("30000000-0000-0000-0000-000000000003").String()
	createQuotaRequest.EntityQuota.EntityId = types.MustParseUUID("00000000-0000-0000-0000-000000000003").String()
	createQuotaRequest.EntityQuota.ProjectId = types.MustParseUUID("00000000-0000-0000-0000-000000000003").String()
	createQuotaRequest.EntityQuota.ProjectName = "Test Project"
	_, err = suite.manager.CreateQuota(context.Background(), createQuotaRequest)
	suite.Nil(err)
	_, err = suite.manager.CreateQuota(context.Background(), &pb.CreateQuotaRequest{
		Header: &pbcommon.Header{
			User: &pbcommon.User{
				Id: 1001,
			},
		},
		EntityQuota: &pb.EntityQuota{
			QuotaInfo: &pbcommon.QuotaInfo{
				QuotaId: types.MustParseUUID("40000000-0000-0000-0000-000000000004").String(),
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
							AcceleratorCount: 8,
							CpuCores:         80,
							HostMemMib:       800,
						},
						Priority: api.Guaranteed,
					},
				},
			},
			EntityType:     commonapi.Queue,
			EntityId:       types.MustParseUUID("00000000-0000-0000-0000-000000000004").String(),
			ProjectId:      types.MustParseUUID("00000000-0000-0000-0000-000000000003").String(),
			QueueId:        types.MustParseUUID("00000000-0000-0000-0000-000000000004").String(),
			OrganizationId: types.MustParseUUID("00000000-0000-0000-0000-000000000002").String(),
			PlatformId:     types.MustParseUUID("00000000-0000-0000-0000-000000000001").String(),
		},
	})
	suite.Nil(err)
	quotaOwnerBinding, err := suite.manager.accessor.ListQuotaOwnerBindings(suite.DB(), &dbmodel.QuotaQueryParams{
		BaseQueryParams: dbmodel.BaseQueryParams{
			EntityID: types.MustParseUUID("00000000-0000-0000-0000-000000000004"),
		},
	})
	suite.Nil(err)
	suite.NotEmpty(quotaOwnerBinding)
	suite.Equal(1, len(quotaOwnerBinding))
	suite.Equal(types.MustParseUUID("00000000-0000-0000-0000-000000000004"), quotaOwnerBinding[0].QueueID)
	newQueueQuotaID := quotaOwnerBinding[0].QuotaID.String()
	queueQuota := suite.manager.computingQuotaCache.GetTotalQuota()[types.MustParseUUID(newQueueQuotaID)]
	suite.Equal(int32(8), queueQuota[api.High]["A100"].AcceleratorCount)
	// TODO: 增加几个active consumer，用于测试队列配额的调整
	requestResource := &pbcommon.JobQuotaRequestDetail{
		JobId: types.NewUUID().String(),
		// TODO: modify queueID -> quotaID
		QueueId:  newQueueQuotaID,
		Priority: types.Medium,
		QuotaItems: []*pbcommon.ComputingQuotaItem{
			{
				ComputingResourceSpec: &pbcommon.ComputingResourceSpec{
					MachineModel:     "A100",
					AcceleratorCount: 4,
					CpuCores:         40,
					HostMemMib:       400,
				},
				Priority: types.Medium,
				Replica:  1,
			},
		},
	}
	consumer := cache.PbJobRequestToConsumerInfo(requestResource, types.MustParseUUID(newQueueQuotaID))
	consumerMap := make(map[types.QuotaID]map[types.JobID]*cache.ConsumerInfo)
	consumerMap[types.MustParseUUID(newQueueQuotaID)] = make(map[types.JobID]*cache.ConsumerInfo)
	consumerMap[types.MustParseUUID(newQueueQuotaID)][consumer.ConsumerID] = consumer
	suite.manager.computingQuotaCache.SetActiveConsumers(consumerMap)
	// low-priority job
	requestResource2 := &pbcommon.JobQuotaRequestDetail{
		JobId: types.NewUUID().String(),
		// TODO: modify queueID -> quotaID
		QueueId:  newQueueQuotaID,
		Priority: types.Low,
		QuotaItems: []*pbcommon.ComputingQuotaItem{
			{
				ComputingResourceSpec: &pbcommon.ComputingResourceSpec{
					MachineModel:     "A100",
					AcceleratorCount: 4,
					CpuCores:         40,
					HostMemMib:       400,
				},
				Priority: types.Low,
				Replica:  1,
			},
		},
	}
	consumer2 := cache.PbJobRequestToConsumerInfo(requestResource2, types.MustParseUUID(newQueueQuotaID))
	consumerMap2 := make(map[types.QuotaID]map[types.JobID]*cache.ConsumerInfo)
	consumerMap2[types.MustParseUUID(newQueueQuotaID)] = make(map[types.JobID]*cache.ConsumerInfo)
	consumerMap2[types.MustParseUUID(newQueueQuotaID)][consumer2.ConsumerID] = consumer2
	suite.manager.computingQuotaCache.SetActiveConsumers(consumerMap2)
	// 为用户添加存储配额
	err = suite.manager.SaveUserStorageQuota(&pb.UserStorageQuota{
		UserId:                     1001,
		ProjectId:                  "00000000-0000-0000-0000-000000000003",
		OrganizationId:             "00000000-0000-0000-0000-000000000002",
		DevelopmentStorageQuotaGib: 20,
		AssetStorageQuotaGib:       30,
	})
	suite.Nil(err)
}

func (suite *ComputingQuotaManagerSuite) TestUpdateComputingQuota() {
	suite.prepareData()
	// 场景1:仅改变数量
	updateRequest := &pb.UpdateComputingQuotaRequest{
		Header: &pbcommon.Header{
			User: &pbcommon.User{
				Id: 1001,
			},
		},
		EntityType: commonapi.Project,
		EntityId:   types.MustParseUUID("00000000-0000-0000-0000-000000000003").String(),
		ComputingQuotaItems: []*pbcommon.ComputingQuotaRequestItem{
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
					AcceleratorCount: 12,
					CpuCores:         120,
					HostMemMib:       1200,
				},
				Priority: api.Guaranteed,
			},
			{
				ResourceSpec: &pbcommon.ComputingResourceSpec{
					MachineModel:     "A100",
					AcceleratorCount: 4,
					CpuCores:         40,
					HostMemMib:       400,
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
	}
	err := suite.manager.UpdateComputingQuota(context.Background(), updateRequest)
	suite.Nil(err)
	quota, err := suite.manager.centerManager.GetQuota(context.Background(), &pb.GetQuotaRequest{
		EntityType: commonapi.Project,
		EntityId:   "00000000-0000-0000-0000-000000000003",
	})
	suite.Nil(err)

	suite.Equal(2, len(quota.Quota.ComputingQuotaMap))
	suite.Equal(int32(8), quota.Quota.ComputingQuotaMap["A100"].PriorityQuotaMap[api.High].AcceleratorCount)
	suite.Equal(int32(80), quota.Quota.ComputingQuotaMap["A100"].PriorityQuotaMap[api.High].CpuCores)
	suite.Equal(int64(800), quota.Quota.ComputingQuotaMap["A100"].PriorityQuotaMap[api.High].HostMemMib)
	suite.Equal(int32(4), quota.Quota.ComputingQuotaMap["A100"].PriorityQuotaMap[api.NonGuaranteed].AcceleratorCount)
	suite.Equal(int32(40), quota.Quota.ComputingQuotaMap["A100"].PriorityQuotaMap[api.NonGuaranteed].CpuCores)
	suite.Equal(int64(400), quota.Quota.ComputingQuotaMap["A100"].PriorityQuotaMap[api.NonGuaranteed].HostMemMib)
	suite.Equal(int32(12), quota.Quota.ComputingQuotaMap["A100"].PriorityQuotaMap[api.Guaranteed].AcceleratorCount)
	suite.Equal(int32(120), quota.Quota.ComputingQuotaMap["A100"].PriorityQuotaMap[api.Guaranteed].CpuCores)
	suite.Equal(int64(1200), quota.Quota.ComputingQuotaMap["A100"].PriorityQuotaMap[api.Guaranteed].HostMemMib)
	suite.Equal(int32(16), quota.Quota.ComputingQuotaMap["V100"].PriorityQuotaMap[api.High].AcceleratorCount)
	suite.Equal(int32(80), quota.Quota.ComputingQuotaMap["V100"].PriorityQuotaMap[api.High].CpuCores)
	suite.Equal(int64(800), quota.Quota.ComputingQuotaMap["V100"].PriorityQuotaMap[api.High].HostMemMib)
	// 场景二：删除一种卡型
	err = suite.manager.UpdateComputingQuota(context.Background(), &pb.UpdateComputingQuotaRequest{
		Header: &pbcommon.Header{
			User: &pbcommon.User{
				Id: 1001,
			},
		},
		EntityType: commonapi.Project,
		EntityId:   types.MustParseUUID("00000000-0000-0000-0000-000000000003").String(),
		ComputingQuotaItems: []*pbcommon.ComputingQuotaRequestItem{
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
					AcceleratorCount: 12,
					CpuCores:         120,
					HostMemMib:       1200,
				},
				Priority: api.Guaranteed,
			},
			{
				ResourceSpec: &pbcommon.ComputingResourceSpec{
					MachineModel:     "A100",
					AcceleratorCount: 4,
					CpuCores:         40,
					HostMemMib:       400,
				},
				Priority: api.NonGuaranteed,
			},
		},
	})
	suite.Nil(err)
	quota, err = suite.manager.centerManager.GetQuota(context.Background(), &pb.GetQuotaRequest{
		EntityType: commonapi.Project,
		EntityId:   "00000000-0000-0000-0000-000000000003",
	})
	suite.Nil(err)

	suite.Equal(1, len(quota.Quota.ComputingQuotaMap))
	suite.Equal(3, len(quota.Quota.ComputingQuotaMap["A100"].PriorityQuotaMap))
	suite.Equal(int32(8), quota.Quota.ComputingQuotaMap["A100"].PriorityQuotaMap[api.High].AcceleratorCount)
	suite.Equal(int32(80), quota.Quota.ComputingQuotaMap["A100"].PriorityQuotaMap[api.High].CpuCores)
	suite.Equal(int64(800), quota.Quota.ComputingQuotaMap["A100"].PriorityQuotaMap[api.High].HostMemMib)
	suite.Equal(int32(4), quota.Quota.ComputingQuotaMap["A100"].PriorityQuotaMap[api.NonGuaranteed].AcceleratorCount)
	suite.Equal(int32(40), quota.Quota.ComputingQuotaMap["A100"].PriorityQuotaMap[api.NonGuaranteed].CpuCores)
	suite.Equal(int64(400), quota.Quota.ComputingQuotaMap["A100"].PriorityQuotaMap[api.NonGuaranteed].HostMemMib)
	suite.Equal(int32(12), quota.Quota.ComputingQuotaMap["A100"].PriorityQuotaMap[api.Guaranteed].AcceleratorCount)
	suite.Equal(int32(120), quota.Quota.ComputingQuotaMap["A100"].PriorityQuotaMap[api.Guaranteed].CpuCores)
	suite.Equal(int64(1200), quota.Quota.ComputingQuotaMap["A100"].PriorityQuotaMap[api.Guaranteed].HostMemMib)
	// 场景三：增加一种卡型
	updateRequest.ComputingQuotaItems[3].ResourceSpec.AcceleratorCount = 8
	updateRequest.ComputingQuotaItems[3].ResourceSpec.CpuCores = 40
	updateRequest.ComputingQuotaItems[3].ResourceSpec.HostMemMib = 400
	err = suite.manager.UpdateComputingQuota(context.Background(), updateRequest)
	suite.Nil(err)
	quota, err = suite.manager.centerManager.GetQuota(context.Background(), &pb.GetQuotaRequest{
		EntityType: commonapi.Project,
		EntityId:   "00000000-0000-0000-0000-000000000003",
	})
	suite.Nil(err)
	suite.Equal(2, len(quota.Quota.ComputingQuotaMap))
	suite.Equal(3, len(quota.Quota.ComputingQuotaMap["A100"].PriorityQuotaMap))
	suite.Equal(1, len(quota.Quota.ComputingQuotaMap["V100"].PriorityQuotaMap))
	suite.Equal(int32(8), quota.Quota.ComputingQuotaMap["A100"].PriorityQuotaMap[api.High].AcceleratorCount)
	suite.Equal(int32(80), quota.Quota.ComputingQuotaMap["A100"].PriorityQuotaMap[api.High].CpuCores)
	suite.Equal(int64(800), quota.Quota.ComputingQuotaMap["A100"].PriorityQuotaMap[api.High].HostMemMib)
	suite.Equal(int32(4), quota.Quota.ComputingQuotaMap["A100"].PriorityQuotaMap[api.NonGuaranteed].AcceleratorCount)
	suite.Equal(int32(40), quota.Quota.ComputingQuotaMap["A100"].PriorityQuotaMap[api.NonGuaranteed].CpuCores)
	suite.Equal(int64(400), quota.Quota.ComputingQuotaMap["A100"].PriorityQuotaMap[api.NonGuaranteed].HostMemMib)
	suite.Equal(int32(12), quota.Quota.ComputingQuotaMap["A100"].PriorityQuotaMap[api.Guaranteed].AcceleratorCount)
	suite.Equal(int32(120), quota.Quota.ComputingQuotaMap["A100"].PriorityQuotaMap[api.Guaranteed].CpuCores)
	suite.Equal(int64(1200), quota.Quota.ComputingQuotaMap["A100"].PriorityQuotaMap[api.Guaranteed].HostMemMib)
	suite.Equal(int32(8), quota.Quota.ComputingQuotaMap["V100"].PriorityQuotaMap[api.High].AcceleratorCount)
	suite.Equal(int32(40), quota.Quota.ComputingQuotaMap["V100"].PriorityQuotaMap[api.High].CpuCores)
	suite.Equal(int64(400), quota.Quota.ComputingQuotaMap["V100"].PriorityQuotaMap[api.High].HostMemMib)
	// 场景四：上层资源不足
	err = suite.manager.UpdateComputingQuota(context.Background(), &pb.UpdateComputingQuotaRequest{
		Header: &pbcommon.Header{
			User: &pbcommon.User{
				Id: 1001,
			},
		},
		EntityType: commonapi.Project,
		EntityId:   types.MustParseUUID("00000000-0000-0000-0000-000000000003").String(),
		ComputingQuotaItems: []*pbcommon.ComputingQuotaRequestItem{
			{
				ResourceSpec: &pbcommon.ComputingResourceSpec{
					MachineModel:     "A100",
					AcceleratorCount: 16,
					CpuCores:         800,
					HostMemMib:       8000,
				},
				Priority: api.High,
			},
		},
	})
	suite.NotNil(err)
	suite.Contains(err.Error(), "exceed parent's available quota")
	// 场景五：下层使用量超出
	err = suite.manager.UpdateComputingQuota(context.Background(), &pb.UpdateComputingQuotaRequest{
		Header: &pbcommon.Header{
			User: &pbcommon.User{
				Id: 1001,
			},
		},
		EntityType: commonapi.Project,
		EntityId:   types.MustParseUUID("00000000-0000-0000-0000-000000000003").String(),
		ComputingQuotaItems: []*pbcommon.ComputingQuotaRequestItem{
			{
				ResourceSpec: &pbcommon.ComputingResourceSpec{
					MachineModel:     "A100",
					AcceleratorCount: 1,
				},
				Priority: api.High,
			},
		},
	})
	suite.NotNil(err)
	suite.Contains(err.Error(), "children's used quota exceed the new quota")
	// 场景六：变更优先级
	updateRequest.ComputingQuotaItems[3].Priority = api.Guaranteed
	err = suite.manager.UpdateComputingQuota(context.Background(), updateRequest)
	suite.Nil(err)
	// 场景七：调整队列的配额 4卡的中优任务 + 4卡的低优任务
	err = suite.manager.UpdateComputingQuota(context.Background(), &pb.UpdateComputingQuotaRequest{
		Header: &pbcommon.Header{
			User: &pbcommon.User{
				Id: 1001,
			},
		},
		EntityType: commonapi.Queue,
		EntityId:   types.MustParseUUID("00000000-0000-0000-0000-000000000004").String(),
		ComputingQuotaItems: []*pbcommon.ComputingQuotaRequestItem{
			{
				ResourceSpec: &pbcommon.ComputingResourceSpec{
					MachineModel:     "A100",
					AcceleratorCount: 4,
					CpuCores:         40,
					HostMemMib:       400,
				},
				Priority: api.High,
			},
			{
				ResourceSpec: &pbcommon.ComputingResourceSpec{
					MachineModel:     "A100",
					AcceleratorCount: 8,
					CpuCores:         80,
					HostMemMib:       800,
				},
				Priority: api.Guaranteed,
			},
		},
	})
	suite.Nil(err)
	// 场景八：调整队列的配额，低于已使用量
	err = suite.manager.UpdateComputingQuota(context.Background(), &pb.UpdateComputingQuotaRequest{
		Header: &pbcommon.Header{
			User: &pbcommon.User{
				Id: 1001,
			},
		},
		EntityType: commonapi.Queue,
		EntityId:   types.MustParseUUID("00000000-0000-0000-0000-000000000004").String(),
		ComputingQuotaItems: []*pbcommon.ComputingQuotaRequestItem{
			{
				ResourceSpec: &pbcommon.ComputingResourceSpec{
					MachineModel:     "A100",
					AcceleratorCount: 2,
					CpuCores:         20,
					HostMemMib:       200,
				},
				Priority: api.Guaranteed,
			},
		},
	})
	suite.NotEmpty(err)
	suite.T().Logf("expected error: %v", err)
	suite.Contains(err.Error(), "active job used quota exceed the new quota")
	// 场景九： 删除队列的所有配额
	suite.manager.computingQuotaCache.ClearActiveConsumers()
	err = suite.manager.UpdateComputingQuota(context.Background(), &pb.UpdateComputingQuotaRequest{
		Header: &pbcommon.Header{
			User: &pbcommon.User{
				Id: 1001,
			},
		},
		EntityType:          commonapi.Queue,
		EntityId:            types.MustParseUUID("00000000-0000-0000-0000-000000000004").String(),
		ComputingQuotaItems: []*pbcommon.ComputingQuotaRequestItem{},
	})
	suite.Nil(err)
	queueQuota, err := suite.manager.centerManager.GetQuota(context.Background(), &pb.GetQuotaRequest{
		EntityType: commonapi.Queue,
		EntityId:   types.MustParseUUID("00000000-0000-0000-0000-000000000004").String(),
	})
	suite.Nil(err)
	suite.T().Logf("queueQuota: %v", queueQuota)
	suite.Equal(0, len(queueQuota.Quota.ComputingQuotaMap))
	suite.Equal(0, len(queueQuota.Used.ComputingQuotaMap))
	suite.Equal(0, len(queueQuota.Available.ComputingQuotaMap))
	// 删除项目所有的配额
	err = suite.manager.UpdateComputingQuota(context.Background(), &pb.UpdateComputingQuotaRequest{
		Header: &pbcommon.Header{
			User: &pbcommon.User{
				Id: 1001,
			},
		},
		EntityType:          commonapi.Project,
		EntityId:            types.MustParseUUID("00000000-0000-0000-0000-000000000003").String(),
		ComputingQuotaItems: []*pbcommon.ComputingQuotaRequestItem{},
	})
	suite.Nil(err)
	// 更新平台的配额
	err = suite.manager.UpdateComputingQuota(context.Background(), &pb.UpdateComputingQuotaRequest{
		Header: &pbcommon.Header{
			User: &pbcommon.User{
				Id: 1001,
			},
		},
		EntityType: commonapi.Platform,
		EntityId:   types.MustParseUUID("00000000-0000-0000-0000-000000000001").String(),
		ComputingQuotaItems: []*pbcommon.ComputingQuotaRequestItem{
			{
				ResourceSpec: &pbcommon.ComputingResourceSpec{
					MachineModel:     "A100",
					AcceleratorCount: 16,
					CpuCores:         160,
					HostMemMib:       1600,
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
			{
				ResourceSpec: &pbcommon.ComputingResourceSpec{
					MachineModel:     "V100",
					AcceleratorCount: 32,
					CpuCores:         160,
					HostMemMib:       1600,
				},
				Priority: api.Guaranteed,
			},
		},
	})
	suite.Nil(err)
}
