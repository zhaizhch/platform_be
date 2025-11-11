package manager

import (
	"context"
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
			&api.QuotaPackage{},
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
		{
			QuotaID:        organizationQuotaID,
			OwnerID:        organizationID,
			OwnerType:      types.OwnerTypeStringMap[types.OwnerTypeOrganization],
			OrganizationID: organizationID,
		},
		{
			QuotaID:        project1QuotaID,
			OwnerID:        project1ID,
			OwnerType:      types.OwnerTypeStringMap[types.OwnerTypeProject],
			OrganizationID: organizationID,
			ProjectID:      project1ID,
		},
		{
			QuotaID:        project2QuotaID,
			OwnerID:        project2ID,
			OwnerType:      types.OwnerTypeStringMap[types.OwnerTypeProject],
			OrganizationID: organizationID,
			ProjectID:      project2ID,
		},
	}
	err := suite.DB().CreateInBatches(quotaOwnerBindings, 100).Error
	suite.Nil(err)

	quotaComputingItems := []*api.QuotaComputingItem{
		// organization quota
		{
			QuotaID:          organizationQuotaID,
			Priority:         api.High,
			MachineModel:     "A100",
			AcceleratorCount: 16,
			CpuCores:         32,
			HostMemMiB:       256000,
		},
		{
			QuotaID:          organizationQuotaID,
			Priority:         api.Guaranteed,
			MachineModel:     "A100",
			AcceleratorCount: 32,
			CpuCores:         64,
			HostMemMiB:       512000,
		},
		{
			QuotaID:          organizationQuotaID,
			Priority:         api.NonGuaranteed,
			MachineModel:     "A100",
			AcceleratorCount: 16,
			CpuCores:         32,
			HostMemMiB:       256000,
		},
		{
			QuotaID:          organizationQuotaID,
			Priority:         api.High,
			MachineModel:     "V100",
			AcceleratorCount: 16,
			CpuCores:         32,
			HostMemMiB:       256000,
		},
		// project1 quota
		{
			QuotaID:          project1QuotaID,
			Priority:         api.High,
			MachineModel:     "A100",
			AcceleratorCount: 4,
			CpuCores:         16,
			HostMemMiB:       128000,
		},
		{
			QuotaID:          project1QuotaID,
			Priority:         api.Guaranteed,
			MachineModel:     "A100",
			AcceleratorCount: 7,
			CpuCores:         28,
			HostMemMiB:       224000,
		},
		{
			QuotaID:          project1QuotaID,
			Priority:         api.NonGuaranteed,
			MachineModel:     "A100",
			AcceleratorCount: 7,
			CpuCores:         8,
			HostMemMiB:       64000,
		},
		{
			QuotaID:          project1QuotaID,
			Priority:         api.High,
			MachineModel:     "V100",
			AcceleratorCount: 12,
			CpuCores:         24,
			HostMemMiB:       192000,
		},
		// project2 quota
		{
			QuotaID:          project2QuotaID,
			Priority:         api.High,
			MachineModel:     "A100",
			AcceleratorCount: 8,
			CpuCores:         16,
			HostMemMiB:       128000,
		},
		{
			QuotaID:          project2QuotaID,
			Priority:         api.Guaranteed,
			MachineModel:     "A100",
			AcceleratorCount: 16,
			CpuCores:         32,
			HostMemMiB:       256000,
		},
		{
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
		{
			OrganizationID:   organizationID,
			StorageQuotaGiB:  500,
			OwnerType:        api2.Organization,
			OwnerID:          organizationID.String(),
			StorageQuotaType: api.StorageQuotaTypeDevelopment,
			CreatorID:        0,
		},
		{
			OrganizationID:   organizationID,
			StorageQuotaGiB:  200,
			OwnerType:        api2.Organization,
			OwnerID:          organizationID.String(),
			StorageQuotaType: api.StorageQuotaTypeDevelopmentShare,
			CreatorID:        0,
		},
		// project1 storage quota
		{
			OrganizationID:   organizationID,
			ProjectID:        project1ID,
			StorageQuotaGiB:  100,
			OwnerType:        api2.Project,
			OwnerID:          project1ID.String(),
			StorageQuotaType: api.StorageQuotaTypeDevelopment,
			CreatorID:        0,
		},
		{
			OrganizationID:   organizationID,
			ProjectID:        project1ID,
			StorageQuotaGiB:  50,
			OwnerType:        api2.Project,
			OwnerID:          project1ID.String(),
			StorageQuotaType: api.StorageQuotaTypeDevelopmentShare,
			CreatorID:        0,
		},
		// project2 storage quota
		{
			OrganizationID:   organizationID,
			ProjectID:        project2ID,
			StorageQuotaGiB:  96,
			OwnerType:        api2.Project,
			OwnerID:          project2ID.String(),
			StorageQuotaType: api.StorageQuotaTypeDevelopment,
			CreatorID:        0,
		},
		{
			OrganizationID:   organizationID,
			ProjectID:        project2ID,
			StorageQuotaGiB:  38,
			OwnerType:        api2.Project,
			OwnerID:          project2ID.String(),
			StorageQuotaType: api.StorageQuotaTypeDevelopmentShare,
			CreatorID:        0,
		},
	}
	err = suite.DB().CreateInBatches(quotaStorageItems, 100).Error
	suite.Nil(err)
	// prepare quota package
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
	err = suite.DB().Model(&api.QuotaPackage{}).CreateInBatches(quotaPackage, 2).Error
	suite.Nil(err)
}

func (suite *QuotaManagerSuite) TestGetQuota() {
	suite.prepareData()

	// 测试场景1：查询组织的配额详情
	res, err := suite.manager.GetQuota(context.Background(), &pb.GetQuotaRequest{
		EntityType: api2.Organization,
		EntityId:   organizationID.String(),
	})
	suite.Nil(err)
	suite.NotNil(res)
	suite.Equal(2, len(res.Quota.ComputingQuotaMap))
	for _, item := range res.Quota.ComputingQuotaMap {
		suite.T().Logf("%+v", item)
	}
	// 计算配额详情

	suite.Equal("A100", res.Quota.ComputingQuotaMap["A100"].PriorityQuotaMap[api.High].MachineModel)
	suite.Equal(int32(16), res.Quota.ComputingQuotaMap["A100"].PriorityQuotaMap[api.High].AcceleratorCount)
	suite.Equal(int32(32), res.Quota.ComputingQuotaMap["A100"].PriorityQuotaMap[api.High].CpuCores)
	suite.Equal(int64(256000), res.Quota.ComputingQuotaMap["A100"].PriorityQuotaMap[api.High].HostMemMib)
	suite.Equal("A100", res.Quota.ComputingQuotaMap["A100"].PriorityQuotaMap[api.NonGuaranteed].MachineModel)
	suite.Equal(int32(16), res.Quota.ComputingQuotaMap["A100"].PriorityQuotaMap[api.NonGuaranteed].AcceleratorCount)
	suite.Equal(int32(32), res.Quota.ComputingQuotaMap["A100"].PriorityQuotaMap[api.NonGuaranteed].CpuCores)
	suite.Equal(int64(256000), res.Quota.ComputingQuotaMap["A100"].PriorityQuotaMap[api.NonGuaranteed].HostMemMib)
	suite.Equal(int32(32), res.Quota.ComputingQuotaMap["A100"].PriorityQuotaMap[api.Guaranteed].AcceleratorCount)
	suite.Equal(int32(64), res.Quota.ComputingQuotaMap["A100"].PriorityQuotaMap[api.Guaranteed].CpuCores)
	suite.Equal(int64(512000), res.Quota.ComputingQuotaMap["A100"].PriorityQuotaMap[api.Guaranteed].HostMemMib)
	suite.Equal("V100", res.Quota.ComputingQuotaMap["V100"].PriorityQuotaMap[api.High].MachineModel)
	suite.Equal(int32(16), res.Quota.ComputingQuotaMap["V100"].PriorityQuotaMap[api.High].AcceleratorCount)
	suite.Equal(int32(32), res.Quota.ComputingQuotaMap["V100"].PriorityQuotaMap[api.High].CpuCores)
	suite.Equal(int64(256000), res.Quota.ComputingQuotaMap["V100"].PriorityQuotaMap[api.High].HostMemMib)

	suite.Equal("A100", res.Used.ComputingQuotaMap["A100"].PriorityQuotaMap[api.High].MachineModel)
	suite.Equal(int32(12), res.Used.ComputingQuotaMap["A100"].PriorityQuotaMap[api.High].AcceleratorCount)
	suite.Equal(int32(32), res.Used.ComputingQuotaMap["A100"].PriorityQuotaMap[api.High].CpuCores)
	suite.Equal(int64(256000), res.Used.ComputingQuotaMap["A100"].PriorityQuotaMap[api.High].HostMemMib)
	suite.Equal("A100", res.Used.ComputingQuotaMap["A100"].PriorityQuotaMap[api.NonGuaranteed].MachineModel)
	suite.Equal(int32(15), res.Used.ComputingQuotaMap["A100"].PriorityQuotaMap[api.NonGuaranteed].AcceleratorCount)
	suite.Equal(int32(16), res.Used.ComputingQuotaMap["A100"].PriorityQuotaMap[api.NonGuaranteed].CpuCores)
	suite.Equal(int64(192000), res.Used.ComputingQuotaMap["A100"].PriorityQuotaMap[api.NonGuaranteed].HostMemMib)
	suite.Equal("A100", res.Used.ComputingQuotaMap["A100"].PriorityQuotaMap[api.Guaranteed].MachineModel)
	suite.Equal(int32(23), res.Used.ComputingQuotaMap["A100"].PriorityQuotaMap[api.Guaranteed].AcceleratorCount)
	suite.Equal(int32(60), res.Used.ComputingQuotaMap["A100"].PriorityQuotaMap[api.Guaranteed].CpuCores)
	suite.Equal(int64(480000), res.Used.ComputingQuotaMap["A100"].PriorityQuotaMap[api.Guaranteed].HostMemMib)
	suite.Equal("V100", res.Used.ComputingQuotaMap["V100"].PriorityQuotaMap[api.High].MachineModel)
	suite.Equal(int32(12), res.Used.ComputingQuotaMap["V100"].PriorityQuotaMap[api.High].AcceleratorCount)
	suite.Equal(int32(24), res.Used.ComputingQuotaMap["V100"].PriorityQuotaMap[api.High].CpuCores)
	suite.Equal(int64(192000), res.Used.ComputingQuotaMap["V100"].PriorityQuotaMap[api.High].HostMemMib)

	suite.Equal("A100", res.Available.ComputingQuotaMap["A100"].PriorityQuotaMap[api.High].MachineModel)
	suite.Equal(int32(4), res.Available.ComputingQuotaMap["A100"].PriorityQuotaMap[api.High].AcceleratorCount)
	suite.Equal(int32(0), res.Available.ComputingQuotaMap["A100"].PriorityQuotaMap[api.High].CpuCores)
	suite.Equal(int64(0), res.Available.ComputingQuotaMap["A100"].PriorityQuotaMap[api.High].HostMemMib)
	suite.Equal("A100", res.Available.ComputingQuotaMap["A100"].PriorityQuotaMap[api.NonGuaranteed].MachineModel)
	suite.Equal(int32(1), res.Available.ComputingQuotaMap["A100"].PriorityQuotaMap[api.NonGuaranteed].AcceleratorCount)
	suite.Equal(int32(16), res.Available.ComputingQuotaMap["A100"].PriorityQuotaMap[api.NonGuaranteed].CpuCores)
	suite.Equal(int64(64000), res.Available.ComputingQuotaMap["A100"].PriorityQuotaMap[api.NonGuaranteed].HostMemMib)
	suite.Equal("A100", res.Available.ComputingQuotaMap["A100"].PriorityQuotaMap[api.Guaranteed].MachineModel)
	suite.Equal(int32(9), res.Available.ComputingQuotaMap["A100"].PriorityQuotaMap[api.Guaranteed].AcceleratorCount)
	suite.Equal(int32(4), res.Available.ComputingQuotaMap["A100"].PriorityQuotaMap[api.Guaranteed].CpuCores)
	suite.Equal(int64(32000), res.Available.ComputingQuotaMap["A100"].PriorityQuotaMap[api.Guaranteed].HostMemMib)
	suite.Equal("V100", res.Available.ComputingQuotaMap["V100"].PriorityQuotaMap[api.High].MachineModel)
	suite.Equal(int32(4), res.Available.ComputingQuotaMap["V100"].PriorityQuotaMap[api.High].AcceleratorCount)
	suite.Equal(int32(8), res.Available.ComputingQuotaMap["V100"].PriorityQuotaMap[api.High].CpuCores)
	suite.Equal(int64(64000), res.Available.ComputingQuotaMap["V100"].PriorityQuotaMap[api.High].HostMemMib)
	// 存储配额详情
	suite.Equal(int64(500), res.Quota.StorageQuota.DevelopmentQuota.TotalQuota)
	suite.Equal(int64(200), res.Quota.StorageQuota.DevelopmentQuota.ShareQuota)
	suite.Equal(int64(396), res.Used.StorageQuota.DevelopmentQuota.TotalQuota)
	suite.Equal(int64(104), res.Available.StorageQuota.DevelopmentQuota.TotalQuota)

	suite.Equal(int32(1), res.Quota.ComputingQuotaMap["A100"].AcceleratorPackage.AcceleratorCount)
	suite.Equal(int32(16), res.Quota.ComputingQuotaMap["A100"].AcceleratorPackage.CpuCores)
	suite.Equal(int64(160), res.Quota.ComputingQuotaMap["A100"].AcceleratorPackage.HostMemMib)
	suite.Equal(int32(1), res.Quota.ComputingQuotaMap["V100"].AcceleratorPackage.AcceleratorCount)
	suite.Equal(int32(32), res.Quota.ComputingQuotaMap["V100"].AcceleratorPackage.CpuCores)
	suite.Equal(int64(320), res.Quota.ComputingQuotaMap["V100"].AcceleratorPackage.HostMemMib)
}
