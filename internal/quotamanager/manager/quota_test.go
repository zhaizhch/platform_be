package manager

import (
	"context"
	"testing"

	"github.com/stretchr/testify/suite"

	commonapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/manager"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/quotamanager"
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
		),
	}
	suite.Run(t, s)
}

func (suite *QuotaManagerSuite) SetupSuite() {
	suite.DatabaseSuite.SetupSuite()
	suite.manager = NewInternalQuotaManager(suite.DB())
	suite.externalManager = manager.NewQuotaManager(suite.DB())
}

func (suite *QuotaManagerSuite) TearDownSuite() {
	suite.DatabaseSuite.TearDownSuite()
}

func (suite *QuotaManagerSuite) TestCreateQuota() {
	// create platform quota
	_, err := suite.manager.CreateQuota(context.Background(), &pb.CreateQuotaRequest{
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
						Priority: types.High,
					},
					{
						ResourceSpec: &pbcommon.ComputingResourceSpec{
							MachineModel:     "A100",
							AcceleratorCount: 8,
							CpuCores:         80,
							HostMemMib:       800,
						},
						Priority: types.Medium,
					},
					{
						ResourceSpec: &pbcommon.ComputingResourceSpec{
							MachineModel:     "A100",
							AcceleratorCount: 8,
							CpuCores:         80,
							HostMemMib:       800,
						},
						Priority: types.Low,
					},
					{
						ResourceSpec: &pbcommon.ComputingResourceSpec{
							MachineModel:     "V100",
							AcceleratorCount: 16,
							CpuCores:         80,
							HostMemMib:       800,
						},
						Priority: types.High,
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
		},
	})
	suite.Nil(err)
	// create organization quota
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
						Priority: types.High,
					},
					{
						ResourceSpec: &pbcommon.ComputingResourceSpec{
							MachineModel:     "A100",
							AcceleratorCount: 8,
							CpuCores:         80,
							HostMemMib:       800,
						},
						Priority: types.Medium,
					},
					{
						ResourceSpec: &pbcommon.ComputingResourceSpec{
							MachineModel:     "A100",
							AcceleratorCount: 8,
							CpuCores:         80,
							HostMemMib:       800,
						},
						Priority: types.Low,
					},
					{
						ResourceSpec: &pbcommon.ComputingResourceSpec{
							MachineModel:     "V100",
							AcceleratorCount: 16,
							CpuCores:         80,
							HostMemMib:       800,
						},
						Priority: types.High,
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
			EntityType:       string(commonapi.Organization),
			EntityId:         types.MustParseUUID("00000000-0000-0000-0000-000000000002").String(),
			OrganizationId:   types.MustParseUUID("00000000-0000-0000-0000-000000000002").String(),
			OrganizationName: "Test Organization",
		},
	})
	suite.Nil(err)
	// create organization quota with insufficient computing quota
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
							AcceleratorCount: 1,
						},
						Priority: types.High,
					},
				},
			},
			EntityType:       string(commonapi.Organization),
			EntityId:         types.MustParseUUID("00000000-0000-0000-0000-000000000003").String(),
			OrganizationId:   types.MustParseUUID("00000000-0000-0000-0000-000000000003").String(),
			OrganizationName: "Test Organization2",
		},
	})
	suite.Equal(true, errors.IsError(err, codes.QuotaNotEnough))
	// create organization quota with insufficient storage quota
	_, err = suite.manager.CreateQuota(context.Background(), &pb.CreateQuotaRequest{
		Header: &pbcommon.Header{
			User: &pbcommon.User{
				Id: 1001,
			},
		},
		EntityQuota: &pb.EntityQuota{
			QuotaInfo: &pbcommon.QuotaInfo{
				StorageQuota: &pbcommon.StorageQuota{
					DevelopmentQuota: &pbcommon.StorageQuotaMeta{
						TotalQuota: 100,
					},
				},
			},
			EntityType:       string(commonapi.Organization),
			EntityId:         types.MustParseUUID("00000000-0000-0000-0000-000000000004").String(),
			OrganizationId:   types.MustParseUUID("00000000-0000-0000-0000-000000000004").String(),
			OrganizationName: "Test Organization3",
		},
	})
	suite.NotNil(err)
	suite.Equal(true, errors.IsError(err, codes.QuotaNotEnough))

}

func (suite *QuotaManagerSuite) TestCreatePlatform() {
	// create platform quota
	_, err := suite.manager.CreateQuota(context.Background(), &pb.CreateQuotaRequest{
		Header: &pbcommon.Header{
			User: &pbcommon.User{
				Id: 1001,
			},
		},
		EntityQuota: &pb.EntityQuota{
			EntityType: string(commonapi.Platform),
			EntityId:   types.MustParseUUID("00000000-0000-0000-0000-000000000001").String(),
		},
	})
	suite.Nil(err)

	platformQuota, err := suite.manager.centerManager.GetQuota(context.Background(), &pb.GetQuotaRequest{
		EntityType: string(commonapi.Platform),
		EntityId:   types.MustParseUUID("00000000-0000-0000-0000-000000000001").String(),
	})
	suite.Nil(err)
	suite.NotNil(platformQuota)
	suite.T().Logf("platformQuota: %v", platformQuota)

}
