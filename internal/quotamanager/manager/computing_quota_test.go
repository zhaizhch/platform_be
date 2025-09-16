package manager

import (
	"context"
	"sort"
	"testing"

	commonapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/client"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/api"
	cache "gitlab.bjuci.io/platform-be/internal/quotamanager/cache/computing_quota_cache"
	"gitlab.bjuci.io/platform-be/internal/storagemanager/filesystem/mock"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/quotamanager"

	"github.com/stretchr/testify/suite"
)

type ComputingQuotaManagerSuite struct {
	*types.DatabaseSuite
	manager *InternalQuotaManager
}

func TestComputingQuotaManager(t *testing.T) {
	t.Parallel() // 让整个测试函数并行
	s := &ComputingQuotaManagerSuite{
		DatabaseSuite: types.NewDatabaseSuite(
			&api.Quota{},
			&api.QuotaComputingItem{},
			&api.QuotaOwnerBinding{},
			&api.QuotaStorageItem{},
		),
	}
	suite.Run(t, s)
}

func (suite *ComputingQuotaManagerSuite) SetupSuite() {
	suite.DatabaseSuite.SetupSuite()
	fileSystem := mock.NewMock()
	resourceClient := client.NewResourceClientOrDie(&client.ResourceClientOptions{
		FakeK8S: true,
	})
	suite.manager = NewInternalQuotaManager(suite.DB(), fileSystem, resourceClient)
}

func (suite *ComputingQuotaManagerSuite) TearDownSuite() {
	suite.DatabaseSuite.TearDownSuite()
}

func (suite *ComputingQuotaManagerSuite) prepareData() {
	// create platform quota
	createQuotaRequest := &pb.CreateQuotaRequest{
		Header: &pbcommon.Header{
			User: &pbcommon.User{
				Id: 1001,
			},
		},
		EntityQuota: &pb.EntityQuota{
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
			EntityType: string(commonapi.Platform),
			EntityId:   types.MustParseUUID("00000000-0000-0000-0000-000000000001").String(),
			PlatformId: types.MustParseUUID("00000000-0000-0000-0000-000000000001").String(),
		},
	}
	_, err := suite.manager.CreateQuota(context.Background(), createQuotaRequest)
	suite.Nil(err)
	// create organization quot
	createQuotaRequest.EntityQuota.EntityType = string(commonapi.Organization)
	createQuotaRequest.EntityQuota.EntityId = types.MustParseUUID("00000000-0000-0000-0000-000000000002").String()
	createQuotaRequest.EntityQuota.OrganizationId = types.MustParseUUID("00000000-0000-0000-0000-000000000002").String()
	createQuotaRequest.EntityQuota.OrganizationName = "Test Organization"
	_, err = suite.manager.CreateQuota(context.Background(), createQuotaRequest)
	suite.Nil(err)
	// create project quota
	createQuotaRequest.EntityQuota.EntityType = string(commonapi.Project)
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
			EntityType:     string(commonapi.Queue),
			EntityId:       types.MustParseUUID("00000000-0000-0000-0000-000000000004").String(),
			ProjectId:      types.MustParseUUID("00000000-0000-0000-0000-000000000003").String(),
			QueueId:        types.MustParseUUID("00000000-0000-0000-0000-000000000004").String(),
			OrganizationId: types.MustParseUUID("00000000-0000-0000-0000-000000000002").String(),
			PlatformId:     types.MustParseUUID("00000000-0000-0000-0000-000000000001").String(),
		},
	})
	suite.Nil(err)
	queueQuotaID, err := suite.manager.computingQuotaCache.GetQuotaIDByEntityID("00000000-0000-0000-0000-000000000004")
	suite.Nil(err)
	suite.NotEmpty(queueQuotaID)
	queueQuota := suite.manager.computingQuotaCache.GetTotalQuota()[types.MustParseUUID(queueQuotaID)]
	suite.Equal(int32(8), queueQuota[api.High]["A100"].AcceleratorCount)
	// TODO: 增加几个active consumer，用于测试队列配额的调整
	requestResource := &pbcommon.JobQuotaRequestDetail{
		JobId: types.NewUUID().String(),
		// TODO: modify queueID -> quotaID
		QueueId:  queueQuotaID,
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
	consumer := cache.PbJobRequestToConsumerInfo(requestResource, types.MustParseUUID(queueQuotaID))
	consumerMap := make(map[types.QuotaID]map[types.JobID]*cache.ConsumerInfo)
	consumerMap[types.MustParseUUID(queueQuotaID)] = make(map[types.JobID]*cache.ConsumerInfo)
	consumerMap[types.MustParseUUID(queueQuotaID)][consumer.ConsumerID] = consumer
	suite.manager.computingQuotaCache.SetActiveConsumers(consumerMap)
	// low-priority job
	requestResource2 := &pbcommon.JobQuotaRequestDetail{
		JobId: types.NewUUID().String(),
		// TODO: modify queueID -> quotaID
		QueueId:  queueQuotaID,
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
	consumer2 := cache.PbJobRequestToConsumerInfo(requestResource2, types.MustParseUUID(queueQuotaID))
	consumerMap2 := make(map[types.QuotaID]map[types.JobID]*cache.ConsumerInfo)
	consumerMap2[types.MustParseUUID(queueQuotaID)] = make(map[types.JobID]*cache.ConsumerInfo)
	consumerMap2[types.MustParseUUID(queueQuotaID)][consumer2.ConsumerID] = consumer2
	suite.manager.computingQuotaCache.SetActiveConsumers(consumerMap2)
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
		EntityType: string(commonapi.Project),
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
		EntityType: string(commonapi.Project),
		EntityId:   "00000000-0000-0000-0000-000000000003",
	})
	suite.Nil(err)
	sort.Slice(quota.Quota.QuotaInfo.ComputingQuotaItemList, func(i, j int) bool {
		if quota.Quota.QuotaInfo.ComputingQuotaItemList[i].ResourceSpec.MachineModel == quota.Quota.QuotaInfo.ComputingQuotaItemList[j].ResourceSpec.MachineModel {
			return quota.Quota.QuotaInfo.ComputingQuotaItemList[i].Priority < quota.Quota.QuotaInfo.ComputingQuotaItemList[j].Priority
		}
		return quota.Quota.QuotaInfo.ComputingQuotaItemList[i].ResourceSpec.MachineModel < quota.Quota.QuotaInfo.ComputingQuotaItemList[j].ResourceSpec.MachineModel
	})
	suite.Equal(4, len(quota.Quota.QuotaInfo.ComputingQuotaItemList))
	suite.Equal(int32(8), quota.Quota.QuotaInfo.ComputingQuotaItemList[1].ResourceSpec.AcceleratorCount)
	suite.Equal(api.High, quota.Quota.QuotaInfo.ComputingQuotaItemList[1].Priority)
	suite.Equal(int32(80), quota.Quota.QuotaInfo.ComputingQuotaItemList[1].ResourceSpec.CpuCores)
	suite.Equal(int64(800), quota.Quota.QuotaInfo.ComputingQuotaItemList[1].ResourceSpec.HostMemMib)
	suite.Equal(int32(4), quota.Quota.QuotaInfo.ComputingQuotaItemList[2].ResourceSpec.AcceleratorCount)
	suite.Equal(api.NonGuaranteed, quota.Quota.QuotaInfo.ComputingQuotaItemList[2].Priority)
	suite.Equal(int32(40), quota.Quota.QuotaInfo.ComputingQuotaItemList[2].ResourceSpec.CpuCores)
	suite.Equal(int64(400), quota.Quota.QuotaInfo.ComputingQuotaItemList[2].ResourceSpec.HostMemMib)
	suite.Equal(int32(12), quota.Quota.QuotaInfo.ComputingQuotaItemList[0].ResourceSpec.AcceleratorCount)
	suite.Equal(api.Guaranteed, quota.Quota.QuotaInfo.ComputingQuotaItemList[0].Priority)
	suite.Equal(int32(120), quota.Quota.QuotaInfo.ComputingQuotaItemList[0].ResourceSpec.CpuCores)
	suite.Equal(int64(1200), quota.Quota.QuotaInfo.ComputingQuotaItemList[0].ResourceSpec.HostMemMib)
	suite.Equal(api.High, quota.Quota.QuotaInfo.ComputingQuotaItemList[3].Priority)
	suite.Equal(int32(16), quota.Quota.QuotaInfo.ComputingQuotaItemList[3].ResourceSpec.AcceleratorCount)
	suite.Equal(int32(80), quota.Quota.QuotaInfo.ComputingQuotaItemList[3].ResourceSpec.CpuCores)
	suite.Equal(int64(800), quota.Quota.QuotaInfo.ComputingQuotaItemList[3].ResourceSpec.HostMemMib)
	// 场景二：删除一种卡型
	err = suite.manager.UpdateComputingQuota(context.Background(), &pb.UpdateComputingQuotaRequest{
		Header: &pbcommon.Header{
			User: &pbcommon.User{
				Id: 1001,
			},
		},
		EntityType: string(commonapi.Project),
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
		EntityType: string(commonapi.Project),
		EntityId:   "00000000-0000-0000-0000-000000000003",
	})
	suite.Nil(err)
	sort.Slice(quota.Quota.QuotaInfo.ComputingQuotaItemList, func(i, j int) bool {
		if quota.Quota.QuotaInfo.ComputingQuotaItemList[i].ResourceSpec.MachineModel == quota.Quota.QuotaInfo.ComputingQuotaItemList[j].ResourceSpec.MachineModel {
			return quota.Quota.QuotaInfo.ComputingQuotaItemList[i].Priority < quota.Quota.QuotaInfo.ComputingQuotaItemList[j].Priority
		}
		return quota.Quota.QuotaInfo.ComputingQuotaItemList[i].ResourceSpec.MachineModel < quota.Quota.QuotaInfo.ComputingQuotaItemList[j].ResourceSpec.MachineModel
	})
	suite.Equal(3, len(quota.Quota.QuotaInfo.ComputingQuotaItemList))
	suite.Equal(int32(8), quota.Quota.QuotaInfo.ComputingQuotaItemList[1].ResourceSpec.AcceleratorCount)
	suite.Equal(api.High, quota.Quota.QuotaInfo.ComputingQuotaItemList[1].Priority)
	suite.Equal(int32(80), quota.Quota.QuotaInfo.ComputingQuotaItemList[1].ResourceSpec.CpuCores)
	suite.Equal(int64(800), quota.Quota.QuotaInfo.ComputingQuotaItemList[1].ResourceSpec.HostMemMib)
	suite.Equal(int32(4), quota.Quota.QuotaInfo.ComputingQuotaItemList[2].ResourceSpec.AcceleratorCount)
	suite.Equal(api.NonGuaranteed, quota.Quota.QuotaInfo.ComputingQuotaItemList[2].Priority)
	suite.Equal(int32(40), quota.Quota.QuotaInfo.ComputingQuotaItemList[2].ResourceSpec.CpuCores)
	suite.Equal(int64(400), quota.Quota.QuotaInfo.ComputingQuotaItemList[2].ResourceSpec.HostMemMib)
	suite.Equal(int32(12), quota.Quota.QuotaInfo.ComputingQuotaItemList[0].ResourceSpec.AcceleratorCount)
	suite.Equal(api.Guaranteed, quota.Quota.QuotaInfo.ComputingQuotaItemList[0].Priority)
	suite.Equal(int32(120), quota.Quota.QuotaInfo.ComputingQuotaItemList[0].ResourceSpec.CpuCores)
	suite.Equal(int64(1200), quota.Quota.QuotaInfo.ComputingQuotaItemList[0].ResourceSpec.HostMemMib)
	// 场景三：增加一种卡型
	updateRequest.ComputingQuotaItems[3].ResourceSpec.AcceleratorCount = 8
	updateRequest.ComputingQuotaItems[3].ResourceSpec.CpuCores = 40
	updateRequest.ComputingQuotaItems[3].ResourceSpec.HostMemMib = 400
	err = suite.manager.UpdateComputingQuota(context.Background(), updateRequest)
	suite.Nil(err)
	quota, err = suite.manager.centerManager.GetQuota(context.Background(), &pb.GetQuotaRequest{
		EntityType: string(commonapi.Project),
		EntityId:   "00000000-0000-0000-0000-000000000003",
	})
	suite.Nil(err)
	sort.Slice(quota.Quota.QuotaInfo.ComputingQuotaItemList, func(i, j int) bool {
		if quota.Quota.QuotaInfo.ComputingQuotaItemList[i].ResourceSpec.MachineModel == quota.Quota.QuotaInfo.ComputingQuotaItemList[j].ResourceSpec.MachineModel {
			return quota.Quota.QuotaInfo.ComputingQuotaItemList[i].Priority < quota.Quota.QuotaInfo.ComputingQuotaItemList[j].Priority
		}
		return quota.Quota.QuotaInfo.ComputingQuotaItemList[i].ResourceSpec.MachineModel < quota.Quota.QuotaInfo.ComputingQuotaItemList[j].ResourceSpec.MachineModel
	})
	suite.Equal(4, len(quota.Quota.QuotaInfo.ComputingQuotaItemList))
	suite.Equal(int32(8), quota.Quota.QuotaInfo.ComputingQuotaItemList[1].ResourceSpec.AcceleratorCount)
	suite.Equal(api.High, quota.Quota.QuotaInfo.ComputingQuotaItemList[1].Priority)
	suite.Equal(int32(80), quota.Quota.QuotaInfo.ComputingQuotaItemList[1].ResourceSpec.CpuCores)
	suite.Equal(int64(800), quota.Quota.QuotaInfo.ComputingQuotaItemList[1].ResourceSpec.HostMemMib)
	suite.Equal(int32(4), quota.Quota.QuotaInfo.ComputingQuotaItemList[2].ResourceSpec.AcceleratorCount)
	suite.Equal(api.NonGuaranteed, quota.Quota.QuotaInfo.ComputingQuotaItemList[2].Priority)
	suite.Equal(int32(40), quota.Quota.QuotaInfo.ComputingQuotaItemList[2].ResourceSpec.CpuCores)
	suite.Equal(int64(400), quota.Quota.QuotaInfo.ComputingQuotaItemList[2].ResourceSpec.HostMemMib)
	suite.Equal(int32(12), quota.Quota.QuotaInfo.ComputingQuotaItemList[0].ResourceSpec.AcceleratorCount)
	suite.Equal(api.Guaranteed, quota.Quota.QuotaInfo.ComputingQuotaItemList[0].Priority)
	suite.Equal(int32(120), quota.Quota.QuotaInfo.ComputingQuotaItemList[0].ResourceSpec.CpuCores)
	suite.Equal(int64(1200), quota.Quota.QuotaInfo.ComputingQuotaItemList[0].ResourceSpec.HostMemMib)
	suite.Equal(api.High, quota.Quota.QuotaInfo.ComputingQuotaItemList[3].Priority)
	suite.Equal(int32(8), quota.Quota.QuotaInfo.ComputingQuotaItemList[3].ResourceSpec.AcceleratorCount)
	suite.Equal(int32(40), quota.Quota.QuotaInfo.ComputingQuotaItemList[3].ResourceSpec.CpuCores)
	suite.Equal(int64(400), quota.Quota.QuotaInfo.ComputingQuotaItemList[3].ResourceSpec.HostMemMib)
	// 场景四：上层资源不足
	err = suite.manager.UpdateComputingQuota(context.Background(), &pb.UpdateComputingQuotaRequest{
		Header: &pbcommon.Header{
			User: &pbcommon.User{
				Id: 1001,
			},
		},
		EntityType: string(commonapi.Project),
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
		EntityType: string(commonapi.Project),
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
		EntityType: string(commonapi.Queue),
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
		EntityType: string(commonapi.Queue),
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
		EntityType:          string(commonapi.Queue),
		EntityId:            types.MustParseUUID("00000000-0000-0000-0000-000000000004").String(),
		ComputingQuotaItems: []*pbcommon.ComputingQuotaRequestItem{},
	})
	suite.Nil(err)
	queueQuota, err := suite.manager.centerManager.GetQuota(context.Background(), &pb.GetQuotaRequest{
		EntityType: string(commonapi.Queue),
		EntityId:   types.MustParseUUID("00000000-0000-0000-0000-000000000004").String(),
	})
	suite.Nil(err)
	suite.T().Logf("queueQuota: %v", queueQuota)
	suite.Equal(0, len(queueQuota.Quota.QuotaInfo.ComputingQuotaItemList))
	suite.Equal(0, len(queueQuota.Used.QuotaInfo.ComputingQuotaItemList))
	suite.Equal(0, len(queueQuota.Available.QuotaInfo.ComputingQuotaItemList))
	// 删除项目所有的配额
	err = suite.manager.UpdateComputingQuota(context.Background(), &pb.UpdateComputingQuotaRequest{
		Header: &pbcommon.Header{
			User: &pbcommon.User{
				Id: 1001,
			},
		},
		EntityType:          string(commonapi.Project),
		EntityId:            types.MustParseUUID("00000000-0000-0000-0000-000000000003").String(),
		ComputingQuotaItems: []*pbcommon.ComputingQuotaRequestItem{},
	})
	suite.Nil(err)
}
