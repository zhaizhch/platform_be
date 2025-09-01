package manager

import (
	"context"
	"sort"
	"testing"

	api2 "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/api"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/quotamanager"

	"github.com/stretchr/testify/suite"
)

type QuotaManagerSuite struct {
	*types.DatabaseSuite
	manager *QuotaManager
}

func TestQuotaManager(t *testing.T) {
	s := &QuotaManagerSuite{
		DatabaseSuite: types.NewDatabaseSuite(
			&api.PhysicalMachine{},
			&api.QuotaComputingItem{},
			&api.QuotaOwnerBinding{},
			&api.QuotaStorageItem{},
		),
	}
	suite.Run(t, s)
}

func (suite *QuotaManagerSuite) SetupSuite() {
	suite.DatabaseSuite.SetupSuite()
	suite.manager = NewQuotaManager(suite.DB())
}

func (suite *QuotaManagerSuite) TearDownSuite() {
	suite.DatabaseSuite.TearDownSuite()
}

var (
	organizationID = types.NewUUID()
	project1ID     = types.NewUUID()
	project2ID     = types.NewUUID()
)

func (suite *QuotaManagerSuite) prepareData() {
	organizationQuotaID := types.NewUUID()
	project1QuotaID := types.NewUUID()
	project2QuotaID := types.NewUUID()

	quotaOwnerBindings := []*api.QuotaOwnerBinding{
		&api.QuotaOwnerBinding{
			QuotaID:        organizationQuotaID,
			OwnerID:        organizationID,
			OwnerType:      "organization",
			OrganizationID: organizationID,
		},
		&api.QuotaOwnerBinding{
			QuotaID:        project1QuotaID,
			OwnerID:        project1ID,
			OwnerType:      "project",
			OrganizationID: organizationID,
			ProjectID:      project1ID,
		},
		&api.QuotaOwnerBinding{
			QuotaID:        project2QuotaID,
			OwnerID:        project2ID,
			OwnerType:      "project",
			OrganizationID: organizationID,
			ProjectID:      project2ID,
		},
	}
	err := suite.DB().CreateInBatches(quotaOwnerBindings, 100).Error
	suite.Nil(err)

	quotaComputingItems := []*api.QuotaComputingItem{
		// organization quota
		&api.QuotaComputingItem{
			QuotaID:          organizationQuotaID,
			Priority:         api.High,
			MachineModel:     "A100",
			AcceleratorCount: 16,
			CpuCores:         32,
			HostMemMiB:       256000,
		},
		&api.QuotaComputingItem{
			QuotaID:          organizationQuotaID,
			Priority:         api.Guaranteed,
			MachineModel:     "A100",
			AcceleratorCount: 32,
			CpuCores:         64,
			HostMemMiB:       512000,
		},
		&api.QuotaComputingItem{
			QuotaID:          organizationQuotaID,
			Priority:         api.NonGuaranteed,
			MachineModel:     "A100",
			AcceleratorCount: 16,
			CpuCores:         32,
			HostMemMiB:       256000,
		},
		&api.QuotaComputingItem{
			QuotaID:          organizationQuotaID,
			Priority:         api.High,
			MachineModel:     "V100",
			AcceleratorCount: 16,
			CpuCores:         32,
			HostMemMiB:       256000,
		},
		// project1 quota
		&api.QuotaComputingItem{
			QuotaID:          project1QuotaID,
			Priority:         api.High,
			MachineModel:     "A100",
			AcceleratorCount: 4,
			CpuCores:         16,
			HostMemMiB:       128000,
		},
		&api.QuotaComputingItem{
			QuotaID:          project1QuotaID,
			Priority:         api.Guaranteed,
			MachineModel:     "A100",
			AcceleratorCount: 7,
			CpuCores:         28,
			HostMemMiB:       224000,
		},
		&api.QuotaComputingItem{
			QuotaID:          project1QuotaID,
			Priority:         api.NonGuaranteed,
			MachineModel:     "A100",
			AcceleratorCount: 7,
			CpuCores:         8,
			HostMemMiB:       64000,
		},
		&api.QuotaComputingItem{
			QuotaID:          project1QuotaID,
			Priority:         api.High,
			MachineModel:     "V100",
			AcceleratorCount: 12,
			CpuCores:         24,
			HostMemMiB:       192000,
		},
		// project2 quota
		&api.QuotaComputingItem{
			QuotaID:          project2QuotaID,
			Priority:         api.High,
			MachineModel:     "A100",
			AcceleratorCount: 8,
			CpuCores:         16,
			HostMemMiB:       128000,
		},
		&api.QuotaComputingItem{
			QuotaID:          project2QuotaID,
			Priority:         api.Guaranteed,
			MachineModel:     "A100",
			AcceleratorCount: 16,
			CpuCores:         32,
			HostMemMiB:       256000,
		},
		&api.QuotaComputingItem{
			QuotaID:          project2QuotaID,
			Priority:         api.NonGuaranteed,
			MachineModel:     "A100",
			AcceleratorCount: 8,
			CpuCores:         8,
			HostMemMiB:       128000,
		},
	}

	err = suite.DB().CreateInBatches(quotaComputingItems, 100).Error
	suite.Nil(err)
	quotaStorageItems := []*api.QuotaStorageItem{
		// organization storage quota
		&api.QuotaStorageItem{
			OrganizationID:   organizationID,
			StorageQuotaGiB:  500,
			OwnerType:        string(api2.Organization),
			OwnerID:          organizationID.String(),
			StorageQuotaType: string(api.StorageQuotaTypeDevelopment),
			CreatorID:        0,
		},
		&api.QuotaStorageItem{
			OrganizationID:   organizationID,
			StorageQuotaGiB:  200,
			OwnerType:        string(api2.Organization),
			OwnerID:          organizationID.String(),
			StorageQuotaType: string(api.StorageQuotaTypeDevelopmentShare),
			CreatorID:        0,
		},
		// project1 storage quota
		&api.QuotaStorageItem{
			OrganizationID:   organizationID,
			ProjectID:        project1ID,
			StorageQuotaGiB:  100,
			OwnerType:        string(api2.Project),
			OwnerID:          project1ID.String(),
			StorageQuotaType: string(api.StorageQuotaTypeDevelopment),
			CreatorID:        0,
		},
		&api.QuotaStorageItem{
			OrganizationID:   organizationID,
			ProjectID:        project1ID,
			StorageQuotaGiB:  50,
			OwnerType:        string(api2.Project),
			OwnerID:          project1ID.String(),
			StorageQuotaType: string(api.StorageQuotaTypeDevelopmentShare),
			CreatorID:        0,
		},
		// project2 storage quota
		&api.QuotaStorageItem{
			OrganizationID:   organizationID,
			ProjectID:        project2ID,
			StorageQuotaGiB:  96,
			OwnerType:        string(api2.Project),
			OwnerID:          project2ID.String(),
			StorageQuotaType: string(api.StorageQuotaTypeDevelopment),
			CreatorID:        0,
		},
		&api.QuotaStorageItem{
			OrganizationID:   organizationID,
			ProjectID:        project2ID,
			StorageQuotaGiB:  38,
			OwnerType:        string(api2.Project),
			OwnerID:          project2ID.String(),
			StorageQuotaType: string(api.StorageQuotaTypeDevelopmentShare),
			CreatorID:        0,
		},
	}
	err = suite.DB().CreateInBatches(quotaStorageItems, 100).Error
	suite.Nil(err)

}

func (suite *QuotaManagerSuite) TestGetQuota() {
	suite.prepareData()

	// 测试场景1：查询组织的配额详情
	res, err := suite.manager.GetQuota(context.Background(), &pb.GetQuotaRequest{
		EntityType: string(api2.Organization),
		EntityId:   organizationID.String(),
	})
	suite.Nil(err)
	suite.NotNil(res)
	suite.Equal(4, len(res.Quota.QuotaInfo.ComputingQuotaItemList))
	for _, item := range res.Quota.QuotaInfo.ComputingQuotaItemList {
		suite.T().Logf("%+v", item)
	}
	// 计算配额详情
	sort.Slice(res.Quota.QuotaInfo.ComputingQuotaItemList, func(i, j int) bool {
		if res.Quota.QuotaInfo.ComputingQuotaItemList[i].ResourceSpec.MachineModel == res.Quota.QuotaInfo.ComputingQuotaItemList[j].ResourceSpec.MachineModel {
			return res.Quota.QuotaInfo.ComputingQuotaItemList[i].Priority < res.Quota.QuotaInfo.ComputingQuotaItemList[j].Priority
		}
		return res.Quota.QuotaInfo.ComputingQuotaItemList[i].ResourceSpec.MachineModel < res.Quota.QuotaInfo.ComputingQuotaItemList[j].ResourceSpec.MachineModel
	})

	suite.Equal("A100", res.Quota.QuotaInfo.ComputingQuotaItemList[1].ResourceSpec.MachineModel)
	suite.Equal(api.High, res.Quota.QuotaInfo.ComputingQuotaItemList[1].Priority)
	suite.Equal(int32(16), res.Quota.QuotaInfo.ComputingQuotaItemList[1].ResourceSpec.AcceleratorCount)
	suite.Equal(int32(32), res.Quota.QuotaInfo.ComputingQuotaItemList[1].ResourceSpec.CpuCores)
	suite.Equal(int64(256000), res.Quota.QuotaInfo.ComputingQuotaItemList[1].ResourceSpec.HostMemMib)
	suite.Equal("A100", res.Quota.QuotaInfo.ComputingQuotaItemList[2].ResourceSpec.MachineModel)
	suite.Equal(api.NonGuaranteed, res.Quota.QuotaInfo.ComputingQuotaItemList[2].Priority)
	suite.Equal(int32(16), res.Quota.QuotaInfo.ComputingQuotaItemList[2].ResourceSpec.AcceleratorCount)
	suite.Equal(int32(32), res.Quota.QuotaInfo.ComputingQuotaItemList[2].ResourceSpec.CpuCores)
	suite.Equal(int64(256000), res.Quota.QuotaInfo.ComputingQuotaItemList[2].ResourceSpec.HostMemMib)
	suite.Equal("A100", res.Quota.QuotaInfo.ComputingQuotaItemList[0].ResourceSpec.MachineModel)
	suite.Equal(api.Guaranteed, res.Quota.QuotaInfo.ComputingQuotaItemList[0].Priority)
	suite.Equal(int32(32), res.Quota.QuotaInfo.ComputingQuotaItemList[0].ResourceSpec.AcceleratorCount)
	suite.Equal(int32(64), res.Quota.QuotaInfo.ComputingQuotaItemList[0].ResourceSpec.CpuCores)
	suite.Equal(int64(512000), res.Quota.QuotaInfo.ComputingQuotaItemList[0].ResourceSpec.HostMemMib)
	suite.Equal("V100", res.Quota.QuotaInfo.ComputingQuotaItemList[3].ResourceSpec.MachineModel)
	suite.Equal(api.High, res.Quota.QuotaInfo.ComputingQuotaItemList[3].Priority)
	suite.Equal(int32(16), res.Quota.QuotaInfo.ComputingQuotaItemList[3].ResourceSpec.AcceleratorCount)
	suite.Equal(int32(32), res.Quota.QuotaInfo.ComputingQuotaItemList[3].ResourceSpec.CpuCores)
	suite.Equal(int64(256000), res.Quota.QuotaInfo.ComputingQuotaItemList[3].ResourceSpec.HostMemMib)

	sort.Slice(res.Used.QuotaInfo.ComputingQuotaItemList, func(i, j int) bool {
		if res.Used.QuotaInfo.ComputingQuotaItemList[i].ResourceSpec.MachineModel == res.Used.QuotaInfo.ComputingQuotaItemList[j].ResourceSpec.MachineModel {
			return res.Used.QuotaInfo.ComputingQuotaItemList[i].Priority < res.Used.QuotaInfo.ComputingQuotaItemList[j].Priority
		}
		return res.Used.QuotaInfo.ComputingQuotaItemList[i].ResourceSpec.MachineModel < res.Used.QuotaInfo.ComputingQuotaItemList[j].ResourceSpec.MachineModel
	})
	suite.Equal("A100", res.Used.QuotaInfo.ComputingQuotaItemList[1].ResourceSpec.MachineModel)
	suite.Equal(api.High, res.Used.QuotaInfo.ComputingQuotaItemList[1].Priority)
	suite.Equal(int32(12), res.Used.QuotaInfo.ComputingQuotaItemList[1].ResourceSpec.AcceleratorCount)
	suite.Equal(int32(32), res.Used.QuotaInfo.ComputingQuotaItemList[1].ResourceSpec.CpuCores)
	suite.Equal(int64(256000), res.Used.QuotaInfo.ComputingQuotaItemList[1].ResourceSpec.HostMemMib)
	suite.Equal("A100", res.Used.QuotaInfo.ComputingQuotaItemList[2].ResourceSpec.MachineModel)
	suite.Equal(api.NonGuaranteed, res.Used.QuotaInfo.ComputingQuotaItemList[2].Priority)
	suite.Equal(int32(15), res.Used.QuotaInfo.ComputingQuotaItemList[2].ResourceSpec.AcceleratorCount)
	suite.Equal(int32(16), res.Used.QuotaInfo.ComputingQuotaItemList[2].ResourceSpec.CpuCores)
	suite.Equal(int64(192000), res.Used.QuotaInfo.ComputingQuotaItemList[2].ResourceSpec.HostMemMib)
	suite.Equal("A100", res.Used.QuotaInfo.ComputingQuotaItemList[0].ResourceSpec.MachineModel)
	suite.Equal(api.Guaranteed, res.Used.QuotaInfo.ComputingQuotaItemList[0].Priority)
	suite.Equal(int32(23), res.Used.QuotaInfo.ComputingQuotaItemList[0].ResourceSpec.AcceleratorCount)
	suite.Equal(int32(60), res.Used.QuotaInfo.ComputingQuotaItemList[0].ResourceSpec.CpuCores)
	suite.Equal(int64(480000), res.Used.QuotaInfo.ComputingQuotaItemList[0].ResourceSpec.HostMemMib)
	suite.Equal("V100", res.Used.QuotaInfo.ComputingQuotaItemList[3].ResourceSpec.MachineModel)
	suite.Equal(api.High, res.Used.QuotaInfo.ComputingQuotaItemList[3].Priority)
	suite.Equal(int32(12), res.Used.QuotaInfo.ComputingQuotaItemList[3].ResourceSpec.AcceleratorCount)
	suite.Equal(int32(24), res.Used.QuotaInfo.ComputingQuotaItemList[3].ResourceSpec.CpuCores)
	suite.Equal(int64(192000), res.Used.QuotaInfo.ComputingQuotaItemList[3].ResourceSpec.HostMemMib)

	sort.Slice(res.Available.QuotaInfo.ComputingQuotaItemList, func(i, j int) bool {
		if res.Available.QuotaInfo.ComputingQuotaItemList[i].ResourceSpec.MachineModel == res.Available.QuotaInfo.ComputingQuotaItemList[j].ResourceSpec.MachineModel {
			return res.Available.QuotaInfo.ComputingQuotaItemList[i].Priority < res.Available.QuotaInfo.ComputingQuotaItemList[j].Priority
		}
		return res.Available.QuotaInfo.ComputingQuotaItemList[i].ResourceSpec.MachineModel < res.Available.QuotaInfo.ComputingQuotaItemList[j].ResourceSpec.MachineModel
	})
	suite.Equal("A100", res.Available.QuotaInfo.ComputingQuotaItemList[1].ResourceSpec.MachineModel)
	suite.Equal(api.High, res.Available.QuotaInfo.ComputingQuotaItemList[1].Priority)
	suite.Equal(int32(4), res.Available.QuotaInfo.ComputingQuotaItemList[1].ResourceSpec.AcceleratorCount)
	suite.Equal(int32(0), res.Available.QuotaInfo.ComputingQuotaItemList[1].ResourceSpec.CpuCores)
	suite.Equal(int64(0), res.Available.QuotaInfo.ComputingQuotaItemList[1].ResourceSpec.HostMemMib)
	suite.Equal("A100", res.Available.QuotaInfo.ComputingQuotaItemList[2].ResourceSpec.MachineModel)
	suite.Equal(api.NonGuaranteed, res.Available.QuotaInfo.ComputingQuotaItemList[2].Priority)
	suite.Equal(int32(1), res.Available.QuotaInfo.ComputingQuotaItemList[2].ResourceSpec.AcceleratorCount)
	suite.Equal(int32(16), res.Available.QuotaInfo.ComputingQuotaItemList[2].ResourceSpec.CpuCores)
	suite.Equal(int64(64000), res.Available.QuotaInfo.ComputingQuotaItemList[2].ResourceSpec.HostMemMib)
	suite.Equal("A100", res.Available.QuotaInfo.ComputingQuotaItemList[0].ResourceSpec.MachineModel)
	suite.Equal(api.Guaranteed, res.Available.QuotaInfo.ComputingQuotaItemList[0].Priority)
	suite.Equal(int32(9), res.Available.QuotaInfo.ComputingQuotaItemList[0].ResourceSpec.AcceleratorCount)
	suite.Equal(int32(4), res.Available.QuotaInfo.ComputingQuotaItemList[0].ResourceSpec.CpuCores)
	suite.Equal(int64(32000), res.Available.QuotaInfo.ComputingQuotaItemList[0].ResourceSpec.HostMemMib)
	suite.Equal("V100", res.Available.QuotaInfo.ComputingQuotaItemList[3].ResourceSpec.MachineModel)
	suite.Equal(api.High, res.Available.QuotaInfo.ComputingQuotaItemList[3].Priority)
	suite.Equal(int32(4), res.Available.QuotaInfo.ComputingQuotaItemList[3].ResourceSpec.AcceleratorCount)
	suite.Equal(int32(8), res.Available.QuotaInfo.ComputingQuotaItemList[3].ResourceSpec.CpuCores)
	suite.Equal(int64(64000), res.Available.QuotaInfo.ComputingQuotaItemList[3].ResourceSpec.HostMemMib)
	// 存储配额详情
	suite.Equal(int64(500), res.Quota.QuotaInfo.StorageQuota.DevelopmentQuota.TotalQuota)
	suite.Equal(int64(200), res.Quota.QuotaInfo.StorageQuota.DevelopmentQuota.ShareQuota)
	suite.Equal(int64(396), res.Used.QuotaInfo.StorageQuota.DevelopmentQuota.TotalQuota)
	suite.Equal(int64(104), res.Available.QuotaInfo.StorageQuota.DevelopmentQuota.TotalQuota)
}
