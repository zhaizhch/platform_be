package manager

import (
	"context"
	"testing"

	apicommon "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/client"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/dbmodel"
	cache "gitlab.bjuci.io/platform-be/internal/quotamanager/cache/computing_quota_cache"
	storagequotacache "gitlab.bjuci.io/platform-be/internal/quotamanager/cache/storage_quota_cache"
	"gitlab.bjuci.io/platform-be/internal/storagemanager/filesystem/mock"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbcenter "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/quotamanager"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/quotamanager"

	"github.com/stretchr/testify/suite"
)

type AvailableQuotaSuite struct {
	*types.DatabaseSuite
	manager *InternalQuotaManager
}

func TestAvailableQuota(t *testing.T) {
	s := &AvailableQuotaSuite{
		DatabaseSuite: types.NewDatabaseSuite(
			&api.Quota{},
			&api.QuotaComputingItem{},
			&api.QuotaOwnerBinding{},
			&api.QuotaStorageItem{},
			&api.QuotaPackage{},
			&api.PhysicalMachine{},
		),
	}
	suite.Run(t, s)
}

func (suite *AvailableQuotaSuite) SetupSuite() {
	suite.DatabaseSuite.SetupSuite()
	fileSystem := mock.NewMock()
	resourceClient := client.NewResourceClientOrDie(&client.ResourceClientOptions{
		FakeK8S: true,
	})
	suite.manager = NewInternalQuotaManager(suite.DB(), fileSystem, resourceClient, NewFakeJobManager())
	suite.manager.computingQuotaCache.(*cache.ComputingQuotaCache).InitForUT()
	suite.manager.storageQuotaCache = &storagequotacache.StorageQuotaCache{}
}

func (suite *AvailableQuotaSuite) TearDownSuite() {
	suite.manager.computingQuotaCache.(*cache.ComputingQuotaCache).InitForUT()
	suite.manager.storageQuotaCache = &storagequotacache.StorageQuotaCache{}
	suite.DatabaseSuite.TearDownSuite()
}

func (suite *AvailableQuotaSuite) prepareData() {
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
	createQuotaRequest := &pbcenter.CreateQuotaRequest{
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
			EntityType: string(apicommon.Platform),
			EntityId:   types.MustParseUUID("00000000-0000-0000-0000-000000000001").String(),
			PlatformId: types.MustParseUUID("00000000-0000-0000-0000-000000000001").String(),
		},
	}
	_, err = suite.manager.CreateQuota(context.Background(), createQuotaRequest)
	suite.Nil(err)
	// create organization quota
	createQuotaRequest = &pbcenter.CreateQuotaRequest{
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
					{
						ResourceSpec: &pbcommon.ComputingResourceSpec{
							MachineModel:     "V100",
							AcceleratorCount: 8,
							CpuCores:         40,
							HostMemMib:       400,
						},
						Priority: api.High,
					},
					{
						ResourceSpec: &pbcommon.ComputingResourceSpec{
							MachineModel:     "V100",
							AcceleratorCount: 16,
							CpuCores:         80,
							HostMemMib:       800,
						},
						Priority: api.Guaranteed,
					},
				},
				StorageQuota: &pbcommon.StorageQuota{
					DevelopmentQuota: &pbcommon.StorageQuotaMeta{
						TotalQuota: 50,
					},
					AssetQuota: &pbcommon.StorageQuotaMeta{
						TotalQuota: 200,
					},
				},
			},
			EntityType:       string(apicommon.Organization),
			EntityId:         types.MustParseUUID("00000000-0000-0000-0000-000000000002").String(),
			PlatformId:       types.MustParseUUID("00000000-0000-0000-0000-000000000001").String(),
			OrganizationId:   types.MustParseUUID("00000000-0000-0000-0000-000000000002").String(),
			OrganizationName: "Test Organization",
		},
	}
	_, err = suite.manager.CreateQuota(context.Background(), createQuotaRequest)
	suite.Nil(err)
}

func (suite *AvailableQuotaSuite) TestAvailableQuota() {
	// 准备测试数据
	suite.prepareData()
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
	// 场景一，查询A100-1机型的可用资源
	availableQuota, err := suite.manager.GetAvailableQuota(context.Background(), &pbcenter.GetQuotaRequest{
		EntityType: string(apicommon.Platform),
		EntityId:   apicommon.PlatformEntityID,
	})
	suite.Nil(err)
	suite.T().Logf("availableQuota: %v", availableQuota)
	for machineModel, computingQuota := range availableQuota.ComputingQuotaMap {
		if machineModel == "A100" { //nolint // complex nested blocks
			suite.Equal(int32(1), computingQuota.AcceleratorPackage.AcceleratorCount)
			suite.Equal(int32(16), computingQuota.AcceleratorPackage.CpuCores)
			suite.Equal(int64(160), computingQuota.AcceleratorPackage.HostMemMib)
			for priority, quotaItem := range computingQuota.PriorityQuotaMap {
				if priority == api.High {
					suite.Equal(int32(4), quotaItem.AcceleratorCount)
					suite.Equal(int32(40), quotaItem.CpuCores)
					suite.Equal(int64(400), quotaItem.HostMemMib)
				} else if priority == api.Guaranteed {
					suite.Equal(int32(8), quotaItem.AcceleratorCount)
					suite.Equal(int32(80), quotaItem.CpuCores)
					suite.Equal(int64(800), quotaItem.HostMemMib)
				} else if priority == api.NonGuaranteed {
					suite.Equal(int32(8), quotaItem.AcceleratorCount)
					suite.Equal(int32(80), quotaItem.CpuCores)
					suite.Equal(int64(800), quotaItem.HostMemMib)
				}
			}
		} else if machineModel == "V100" {
			suite.Equal(int32(1), computingQuota.AcceleratorPackage.AcceleratorCount)
			suite.Equal(int32(32), computingQuota.AcceleratorPackage.CpuCores)
			suite.Equal(int64(320), computingQuota.AcceleratorPackage.HostMemMib)
			for priority, quotaItem := range computingQuota.PriorityQuotaMap {
				if priority == api.High {
					suite.Equal(int32(8), quotaItem.AcceleratorCount)
					suite.Equal(int32(40), quotaItem.CpuCores)
					suite.Equal(int64(400), quotaItem.HostMemMib)
				} else if priority == api.Guaranteed {
					suite.Equal(int32(16), quotaItem.AcceleratorCount)
					suite.Equal(int32(80), quotaItem.CpuCores)
					suite.Equal(int64(800), quotaItem.HostMemMib)
				}
			}
		}
	}
	suite.Equal(int64(450), availableQuota.StorageQuota.DevelopmentQuota.TotalQuota)
	suite.Equal(int64(1800), availableQuota.StorageQuota.AssetQuota.TotalQuota)
}

func (suite *AvailableQuotaSuite) prepareQueueData() {
	// create platform quota
	createQuotaRequest := &pbcenter.CreateQuotaRequest{
		Header: &pbcommon.Header{
			User: &pbcommon.User{
				Id: 1001,
			},
		},
		EntityQuota: &pbcenter.EntityQuota{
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
			EntityType: apicommon.Platform,
			EntityId:   types.MustParseUUID("00000000-0000-0000-0000-000000000001").String(),
			PlatformId: types.MustParseUUID("00000000-0000-0000-0000-000000000001").String(),
		},
	}
	_, err := suite.manager.CreateQuota(context.Background(), createQuotaRequest)
	suite.Nil(err)
	// create organization quot
	createQuotaRequest.EntityQuota.EntityType = apicommon.Organization
	createQuotaRequest.EntityQuota.QuotaInfo.QuotaId = types.MustParseUUID("20000000-0000-0000-0000-000000000002").String()
	createQuotaRequest.EntityQuota.EntityId = types.MustParseUUID("00000000-0000-0000-0000-000000000002").String()
	createQuotaRequest.EntityQuota.OrganizationId = types.MustParseUUID("00000000-0000-0000-0000-000000000002").String()
	createQuotaRequest.EntityQuota.OrganizationName = "Test Organization"
	_, err = suite.manager.CreateQuota(context.Background(), createQuotaRequest)
	suite.Nil(err)
	// create project quota
	createQuotaRequest.EntityQuota.EntityType = apicommon.Project
	createQuotaRequest.EntityQuota.QuotaInfo.QuotaId = types.MustParseUUID("30000000-0000-0000-0000-000000000003").String()
	createQuotaRequest.EntityQuota.EntityId = types.MustParseUUID("00000000-0000-0000-0000-000000000003").String()
	createQuotaRequest.EntityQuota.ProjectId = types.MustParseUUID("00000000-0000-0000-0000-000000000003").String()
	createQuotaRequest.EntityQuota.ProjectName = "Test Project"
	_, err = suite.manager.CreateQuota(context.Background(), createQuotaRequest)
	suite.Nil(err)
	// create queue quota
	_, err = suite.manager.CreateQuota(context.Background(), &pbcenter.CreateQuotaRequest{
		Header: &pbcommon.Header{
			User: &pbcommon.User{
				Id: 1001,
			},
		},
		EntityQuota: &pbcenter.EntityQuota{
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
			EntityType:     apicommon.Queue,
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
	consumerMap[types.MustParseUUID(newQueueQuotaID)][consumer2.ConsumerID] = consumer2
	suite.manager.computingQuotaCache.SetActiveConsumers(consumerMap)
}

func (suite *AvailableQuotaSuite) TestListComputingQuota() {
	suite.prepareQueueData()
	reply, err := suite.manager.ListComputingQuota(context.Background(), &pb.ListComputingQuotaRequest{
		EntityIds: []string{
			"00000000-0000-0000-0000-000000000001",
			"00000000-0000-0000-0000-000000000002",
			"00000000-0000-0000-0000-000000000003",
			"00000000-0000-0000-0000-000000000004",
		},
	})
	suite.Nil(err)
	suite.NotNil(reply)
	suite.Equal(4, len(reply.EntityQuotaMap))
	for entityID, quotaDetail := range reply.EntityQuotaMap {
		if entityID != "00000000-0000-0000-0000-000000000004" {
			suite.NotNil(quotaDetail)
			suite.Equal(int32(8), quotaDetail.Quota.ComputingQuotaMap["A100"].PriorityQuotaMap[api.High].AcceleratorCount)
			suite.Equal(int32(16), quotaDetail.Quota.ComputingQuotaMap["A100"].PriorityQuotaMap[api.Guaranteed].AcceleratorCount)
			suite.Equal(int32(8), quotaDetail.Quota.ComputingQuotaMap["A100"].PriorityQuotaMap[api.NonGuaranteed].AcceleratorCount)
			suite.Equal(int32(16), quotaDetail.Quota.ComputingQuotaMap["V100"].PriorityQuotaMap[api.High].AcceleratorCount)
			suite.Equal(int32(32), quotaDetail.Quota.ComputingQuotaMap["V100"].PriorityQuotaMap[api.Guaranteed].AcceleratorCount)
			if entityID != "00000000-0000-0000-0000-000000000003" {
				suite.Equal(int32(8), quotaDetail.Used.ComputingQuotaMap["A100"].PriorityQuotaMap[api.High].AcceleratorCount)
				suite.Equal(int32(16), quotaDetail.Used.ComputingQuotaMap["A100"].PriorityQuotaMap[api.Guaranteed].AcceleratorCount)
				suite.Equal(int32(8), quotaDetail.Used.ComputingQuotaMap["A100"].PriorityQuotaMap[api.NonGuaranteed].AcceleratorCount)
				suite.Equal(int32(16), quotaDetail.Used.ComputingQuotaMap["V100"].PriorityQuotaMap[api.High].AcceleratorCount)
				suite.Equal(int32(32), quotaDetail.Used.ComputingQuotaMap["V100"].PriorityQuotaMap[api.Guaranteed].AcceleratorCount)
				suite.Equal(int32(0), quotaDetail.Available.ComputingQuotaMap["A100"].PriorityQuotaMap[api.Guaranteed].AcceleratorCount)
				suite.Equal(int32(0), quotaDetail.Available.ComputingQuotaMap["A100"].PriorityQuotaMap[api.High].AcceleratorCount)
				suite.Equal(int32(0), quotaDetail.Available.ComputingQuotaMap["A100"].PriorityQuotaMap[api.NonGuaranteed].AcceleratorCount)
				suite.Equal(int32(0), quotaDetail.Available.ComputingQuotaMap["V100"].PriorityQuotaMap[api.High].AcceleratorCount)
				suite.Equal(int32(0), quotaDetail.Available.ComputingQuotaMap["V100"].PriorityQuotaMap[api.Guaranteed].AcceleratorCount)
			} else {
				suite.Equal(int32(8), quotaDetail.Used.ComputingQuotaMap["A100"].PriorityQuotaMap[api.High].AcceleratorCount)
				suite.Equal(int32(8), quotaDetail.Used.ComputingQuotaMap["A100"].PriorityQuotaMap[api.Guaranteed].AcceleratorCount)
				suite.Equal(int32(8), quotaDetail.Available.ComputingQuotaMap["A100"].PriorityQuotaMap[api.Guaranteed].AcceleratorCount)
				suite.Equal(int32(0), quotaDetail.Available.ComputingQuotaMap["A100"].PriorityQuotaMap[api.High].AcceleratorCount)
				suite.Equal(int32(8), quotaDetail.Available.ComputingQuotaMap["A100"].PriorityQuotaMap[api.NonGuaranteed].AcceleratorCount)
				suite.Equal(int32(16), quotaDetail.Available.ComputingQuotaMap["V100"].PriorityQuotaMap[api.High].AcceleratorCount)
				suite.Equal(int32(32), quotaDetail.Available.ComputingQuotaMap["V100"].PriorityQuotaMap[api.Guaranteed].AcceleratorCount)
			}
		} else {
			suite.NotNil(quotaDetail)
			suite.T().Logf("queue quotaDetail: %+v", quotaDetail)
			suite.Equal(int32(8), quotaDetail.Quota.ComputingQuotaMap["A100"].PriorityQuotaMap[api.High].AcceleratorCount)
			suite.Equal(int32(8), quotaDetail.Quota.ComputingQuotaMap["A100"].PriorityQuotaMap[api.Guaranteed].AcceleratorCount)
			suite.Equal(int32(4), quotaDetail.Used.ComputingQuotaMap["A100"].PriorityQuotaMap[api.Guaranteed].AcceleratorCount)
			suite.Equal(int32(4), quotaDetail.Used.ComputingQuotaMap["A100"].PriorityQuotaMap[api.NonGuaranteed].AcceleratorCount)
			suite.Equal(int32(8), quotaDetail.Available.ComputingQuotaMap["A100"].PriorityQuotaMap[api.High].AcceleratorCount)
			suite.Equal(int32(4), quotaDetail.Available.ComputingQuotaMap["A100"].PriorityQuotaMap[api.Guaranteed].AcceleratorCount)
			suite.Equal(int32(4), quotaDetail.Available.ComputingQuotaMap["A100"].PriorityQuotaMap[api.NonGuaranteed].AcceleratorCount)
		}
	}
}
