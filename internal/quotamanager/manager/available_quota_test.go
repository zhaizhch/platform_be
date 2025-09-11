package manager

import (
	"context"
	"testing"

	apicommon "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/client"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/api"
	cache "gitlab.bjuci.io/platform-be/internal/quotamanager/cache/computing_quota_cache"
	storagequotacache "gitlab.bjuci.io/platform-be/internal/quotamanager/cache/storage_quota_cache"
	"gitlab.bjuci.io/platform-be/internal/storagemanager/filesystem/mock"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbcenter "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/quotamanager"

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
	_, err := suite.manager.CreateQuota(context.Background(), createQuotaRequest)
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
			CPUCores:         16,
			HostMemMib:       160,
		},
		{
			PackageModel:     "V100",
			MachineModel:     "V100",
			AcceleratorCount: 1,
			CPUCores:         32,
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
