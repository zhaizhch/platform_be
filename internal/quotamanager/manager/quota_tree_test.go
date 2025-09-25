package manager

import (
	"context"

	api2 "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/api"
	pbcenter "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/quotamanager"
)

func (suite *ComputingQuotaManagerSuite) preparePackageData() {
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
}

func (suite *ComputingQuotaManagerSuite) TestListQuotaTree() {
	// build DB data
	suite.prepareData()
	suite.preparePackageData()
	platform, _ := suite.manager.ListQuotaTree(context.Background(), &pbcenter.GetQuotaRequest{})
	suite.NotNil(platform)
	suite.T().Logf("whole: %v", platform)
	suite.Equal(string(api2.Platform), platform.EntityType)
	suite.equalWholeValue(platform)
	suite.NotNil(platform.Children[0].Children)
	suite.Nil(platform.Children[0].Children[0].Children)
	platformQuota, _ := suite.manager.ListQuotaTree(context.Background(), &pbcenter.GetQuotaRequest{
		EntityType: string(api2.Platform),
		EntityId:   api2.PlatformEntityID,
	})
	suite.NotNil(platformQuota)
	suite.Equal(string(api2.Platform), platformQuota.EntityType)
	suite.equalWholeValue(platformQuota)
	suite.NotNil(platformQuota.Children)
	suite.Nil(platformQuota.Children[0].Children)
	organizationQuota, _ := suite.manager.ListQuotaTree(context.Background(), &pbcenter.GetQuotaRequest{
		EntityType: string(api2.Organization),
		EntityId:   "00000000-0000-0000-0000-000000000002",
	})
	suite.NotNil(organizationQuota)
	suite.Equal(string(api2.Organization), organizationQuota.EntityType)
	suite.equalWholeValue(organizationQuota)
	suite.NotNil(organizationQuota.Children)
	suite.Nil(organizationQuota.Children[0].Children)
}

func (suite *ComputingQuotaManagerSuite) equalWholeValue(quotaList *pbcenter.ListQuotaResponse) {
	suite.equalValue(quotaList)
	for _, child := range quotaList.Children {
		suite.equalWholeValue(child)
	}
}

func (suite *ComputingQuotaManagerSuite) equalValue(quotaList *pbcenter.ListQuotaResponse) {
	suite.NotNil(quotaList)
	suite.NotNil(quotaList.Quota)
	suite.NotNil(quotaList.Quota.ComputingQuotaMap)
	suite.NotNil(quotaList.Quota.StorageQuota)
	suite.NotNil(quotaList.Quota.StorageQuota.DevelopmentQuota)
	suite.NotNil(quotaList.Quota.StorageQuota.AssetQuota)
	suite.Equal(2, len(quotaList.GetQuota().ComputingQuotaMap))
	suite.Equal(int32(8), quotaList.Quota.ComputingQuotaMap["A100"].PriorityQuotaMap[api.High].AcceleratorCount)
	suite.Equal(int32(80), quotaList.Quota.ComputingQuotaMap["A100"].PriorityQuotaMap[api.High].CpuCores)
	suite.Equal(int64(800), quotaList.Quota.ComputingQuotaMap["A100"].PriorityQuotaMap[api.High].HostMemMib)
	suite.Equal(int32(16), quotaList.Quota.ComputingQuotaMap["A100"].PriorityQuotaMap[api.Guaranteed].AcceleratorCount)
	suite.Equal(int32(160), quotaList.Quota.ComputingQuotaMap["A100"].PriorityQuotaMap[api.Guaranteed].CpuCores)
	suite.Equal(int64(1600), quotaList.Quota.ComputingQuotaMap["A100"].PriorityQuotaMap[api.Guaranteed].HostMemMib)
	suite.Equal(int32(8), quotaList.Quota.ComputingQuotaMap["A100"].PriorityQuotaMap[api.NonGuaranteed].AcceleratorCount)
	suite.Equal(int32(80), quotaList.Quota.ComputingQuotaMap["A100"].PriorityQuotaMap[api.NonGuaranteed].CpuCores)
	suite.Equal(int64(800), quotaList.Quota.ComputingQuotaMap["A100"].PriorityQuotaMap[api.NonGuaranteed].HostMemMib)
	suite.Equal(int32(1), quotaList.Quota.ComputingQuotaMap["A100"].AcceleratorPackage.AcceleratorCount)
	suite.Equal(int32(16), quotaList.Quota.ComputingQuotaMap["A100"].AcceleratorPackage.CpuCores)
	suite.Equal(int64(160), quotaList.Quota.ComputingQuotaMap["A100"].AcceleratorPackage.HostMemMib)
	suite.Equal("A100", quotaList.Quota.ComputingQuotaMap["A100"].AcceleratorPackage.MachineModel)
	suite.Equal(int32(16), quotaList.Quota.ComputingQuotaMap["V100"].PriorityQuotaMap[api.High].AcceleratorCount)
	suite.Equal(int32(80), quotaList.Quota.ComputingQuotaMap["V100"].PriorityQuotaMap[api.High].CpuCores)
	suite.Equal(int64(800), quotaList.Quota.ComputingQuotaMap["V100"].PriorityQuotaMap[api.High].HostMemMib)
	suite.Equal(int32(32), quotaList.Quota.ComputingQuotaMap["V100"].PriorityQuotaMap[api.Guaranteed].AcceleratorCount)
	suite.Equal(int32(160), quotaList.Quota.ComputingQuotaMap["V100"].PriorityQuotaMap[api.Guaranteed].CpuCores)
	suite.Equal(int64(1600), quotaList.Quota.ComputingQuotaMap["V100"].PriorityQuotaMap[api.Guaranteed].HostMemMib)
	suite.Equal(int32(1), quotaList.Quota.ComputingQuotaMap["V100"].AcceleratorPackage.AcceleratorCount)
	suite.Equal(int32(32), quotaList.Quota.ComputingQuotaMap["V100"].AcceleratorPackage.CpuCores)
	suite.Equal(int64(320), quotaList.Quota.ComputingQuotaMap["V100"].AcceleratorPackage.HostMemMib)
	suite.Equal("V100", quotaList.Quota.ComputingQuotaMap["V100"].AcceleratorPackage.MachineModel)
	suite.Equal(int64(500), quotaList.Quota.StorageQuota.DevelopmentQuota.TotalQuota)
	suite.Equal(int64(0), quotaList.Quota.StorageQuota.DevelopmentQuota.ShareQuota)
	suite.Equal(int64(2000), quotaList.Quota.StorageQuota.AssetQuota.TotalQuota)
	suite.Equal(int64(0), quotaList.Quota.StorageQuota.AssetQuota.ShareQuota)
}
