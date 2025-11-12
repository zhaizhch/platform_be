package manager

import (
	"context"
	"testing"
	"time"

	commonapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/client"
	"gitlab.bjuci.io/platform-be/internal/common/controller/framework"
	"gitlab.bjuci.io/platform-be/internal/common/retryhandler"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	dataapi "gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/models"
	modelapi "gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/domain"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/manager"
	cache "gitlab.bjuci.io/platform-be/internal/quotamanager/cache/computing_quota_cache"
	storagequotacache "gitlab.bjuci.io/platform-be/internal/quotamanager/cache/storage_quota_cache"
	"gitlab.bjuci.io/platform-be/internal/storagemanager/filesystem/directorynode"
	"gitlab.bjuci.io/platform-be/internal/storagemanager/filesystem/mock"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/quotamanager"

	"github.com/stretchr/testify/suite"
	"go.uber.org/zap"
)

type StorageQuotaFailoverSuite struct {
	*types.DatabaseSuite
	manager         *InternalQuotaManager
	externalManager *manager.QuotaManager
}

func TestStorageQuotaFailover(t *testing.T) {
	s := &StorageQuotaFailoverSuite{
		DatabaseSuite: types.NewDatabaseSuite(
			&api.PhysicalMachine{},
			&api.Quota{},
			&api.QuotaComputingItem{},
			&api.QuotaOwnerBinding{},
			&api.QuotaStorageItem{},
			&models.Image{},
			&dataapi.Dataset{},
			&dataapi.DatasetVersion{},
			&modelapi.ModelEntity{},
			&modelapi.ModelRevisionEntity{},
			&api.QuotaPackage{},
		),
	}
	suite.Run(t, s)
}

func (suite *StorageQuotaFailoverSuite) SetupSuite() {
	suite.DatabaseSuite.SetupSuite()
	node := &directorynode.DirectoryNode{
		Name:  "development",
		Path:  "/",
		Quota: -1,
		Children: []*directorynode.DirectoryNode{
			{
				Name:     "development_public",
				Path:     "00000000-0000-0000-0000-000000000001_public/",
				Quota:    -1,
				Children: nil,
			},
			{
				Name:  "00000000-0000-0000-0000-000000000002",
				Path:  "00000000-0000-0000-0000-000000000002/",
				Quota: -1,
				Children: []*directorynode.DirectoryNode{
					{
						Name:     "00000000-0000-0000-0000-000000000002_public",
						Path:     "00000000-0000-0000-0000-000000000002/00000000-0000-0000-0000-000000000002_public",
						Quota:    -1,
						Children: nil,
					},
					{
						Name:  "00000000-0000-0000-0000-000000000003",
						Path:  "00000000-0000-0000-0000-000000000002/00000000-0000-0000-0000-000000000002",
						Quota: -1,
						Children: []*directorynode.DirectoryNode{
							{
								Name:     "00000000-0000-0000-0000-000000000003_public",
								Path:     "00000000-0000-0000-0000-000000000002/00000000-0000-0000-0000-000000000003/00000000-0000-0000-0000-000000000003_public",
								Quota:    -1,
								Children: nil,
							},
							{
								Name:     "00000000-0000-0000-0000-000000000003_1001",
								Path:     "00000000-0000-0000-0000-000000000002/00000000-0000-0000-0000-000000000003/00000000-0000-0000-0000-000000000003_1001",
								Quota:    -1,
								Children: nil,
							},
						},
					},
				},
			},
		},
	}
	fileSystem := mock.NewMock(node, "/sharefs-root/development/")
	resourceClient := client.NewResourceClientOrDie(&client.ResourceClientOptions{
		FakeK8S: true,
	})
	suite.manager = NewInternalQuotaManager(suite.DB(), fileSystem, resourceClient, NewFakeJobManager())
	suite.externalManager = manager.NewQuotaManager(suite.DB())
	suite.manager.computingQuotaCache.(*cache.ComputingQuotaCache).InitForUT()
	suite.manager.storageQuotaCache = &storagequotacache.StorageQuotaCache{}
}

func (suite *StorageQuotaFailoverSuite) TearDownSuite() {
	suite.manager.computingQuotaCache.(*cache.ComputingQuotaCache).InitForUT()
	suite.manager.storageQuotaCache = &storagequotacache.StorageQuotaCache{}
	suite.DatabaseSuite.TearDownSuite()
}

func (suite *StorageQuotaFailoverSuite) prepareData() {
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
				StorageQuota: &pbcommon.StorageQuota{
					DevelopmentQuota: &pbcommon.StorageQuotaMeta{
						TotalQuota: 500,
						ShareQuota: 100,
					},
					AssetQuota: &pbcommon.StorageQuotaMeta{
						TotalQuota: 2000,
						ShareQuota: 400,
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
	createQuotaRequest.EntityQuota.QuotaInfo.StorageQuota.DevelopmentQuota.TotalQuota = 400
	createQuotaRequest.EntityQuota.QuotaInfo.StorageQuota.DevelopmentQuota.ShareQuota = 100
	createQuotaRequest.EntityQuota.QuotaInfo.StorageQuota.AssetQuota.TotalQuota = 1600
	createQuotaRequest.EntityQuota.QuotaInfo.StorageQuota.AssetQuota.ShareQuota = 400
	_, err = suite.manager.CreateQuota(context.Background(), createQuotaRequest)
	suite.Nil(err)
	// create project quota
	createQuotaRequest.EntityQuota.EntityType = commonapi.Project
	createQuotaRequest.EntityQuota.QuotaInfo.QuotaId = types.MustParseUUID("30000000-0000-0000-0000-000000000003").String()
	createQuotaRequest.EntityQuota.EntityId = types.MustParseUUID("00000000-0000-0000-0000-000000000003").String()
	createQuotaRequest.EntityQuota.ProjectId = types.MustParseUUID("00000000-0000-0000-0000-000000000003").String()
	createQuotaRequest.EntityQuota.ProjectName = "Test Project"
	createQuotaRequest.EntityQuota.QuotaInfo.StorageQuota.DevelopmentQuota.TotalQuota = 300
	createQuotaRequest.EntityQuota.QuotaInfo.StorageQuota.DevelopmentQuota.ShareQuota = 100
	createQuotaRequest.EntityQuota.QuotaInfo.StorageQuota.AssetQuota.TotalQuota = 1200
	createQuotaRequest.EntityQuota.QuotaInfo.StorageQuota.AssetQuota.ShareQuota = 200
	_, err = suite.manager.CreateQuota(context.Background(), createQuotaRequest)
	suite.Nil(err)
	// 为用户添加存储配额
	err = suite.manager.SaveUserStorageQuota(&pb.UserStorageQuota{
		UserId:                     1001,
		ProjectId:                  "00000000-0000-0000-0000-000000000003",
		OrganizationId:             "00000000-0000-0000-0000-000000000002",
		DevelopmentStorageQuotaGib: 200,
		AssetStorageQuotaGib:       200,
	})
	suite.Nil(err)
	//
	// create image to make sure the image table is not empty
	projectID := types.MustParseUUID("00000000-0000-0000-0000-000000000003")
	organizationID := types.MustParseUUID("00000000-0000-0000-0000-000000000002")
	image := &models.Image{
		ID:             types.MustParseUUID("40000000-0000-0000-0000-000000000010"),
		Fqin:           "registry.test.com/test/image:latest/1",
		OwnerID:        "1001",
		OwnerType:      types.OwnerTypeUser,
		Status:         models.Active,
		Type:           models.Custom,
		ProjectID:      &projectID,
		OrganizationID: &organizationID,
		UsedFor:        models.Bit16(1011),
		CreatedAt:      time.Now(),
		UpdatedAt:      time.Now(),
		Size:           1024 * 1024 * 1024, // 1GB
	}
	err = suite.DB().Create(image).Error
	suite.Nil(err)
	image = &models.Image{
		ID:             types.MustParseUUID("40000000-0000-0000-0000-000000000011"),
		Fqin:           "registry.test.com/test/image:latest/2",
		OwnerID:        projectID.String(),
		OwnerType:      types.OwnerTypeProject,
		Status:         models.Active,
		Type:           models.Custom,
		ProjectID:      &projectID,
		OrganizationID: &organizationID,
		UsedFor:        models.Bit16(1011),
		CreatedAt:      time.Now(),
		UpdatedAt:      time.Now(),
		Size:           1024 * 1024 * 1024, // 1GB
	}
	err = suite.DB().Create(image).Error
	suite.Nil(err)
	image = &models.Image{
		ID:             types.MustParseUUID("40000000-0000-0000-0000-000000000012"),
		Fqin:           "registry.test.com/test/image:latest/3",
		OwnerID:        organizationID.String(),
		OwnerType:      types.OwnerTypeOrganization,
		Status:         models.Active,
		Type:           models.Custom,
		OrganizationID: &organizationID,
		UsedFor:        models.Bit16(1011),
		CreatedAt:      time.Now(),
		UpdatedAt:      time.Now(),
		Size:           1024 * 1024 * 1024, // 1GB
	}
	err = suite.DB().Create(image).Error
	suite.Nil(err)
	image = &models.Image{
		ID:        types.MustParseUUID("40000000-0000-0000-0000-000000000013"),
		Fqin:      "registry.test.com/test/image:latest/4",
		OwnerID:   commonapi.GetPlatformID().String(),
		OwnerType: types.OwnerTypePlatform,
		Status:    models.Active,
		Type:      models.Custom,
		CreatedAt: time.Now(),
		UsedFor:   models.Bit16(1011),
		UpdatedAt: time.Now(),
		Size:      1024 * 1024 * 1024, // 1GB
	}
	err = suite.DB().Create(image).Error
	suite.Nil(err)
}

func (suite *StorageQuotaFailoverSuite) TestRestoreStorageQuotaFromFailover() {
	_ = retryhandler.GetInstance().Initialize(&framework.ControllerOption{})
	suite.prepareData()
	logger, _ := zap.NewDevelopment()
	zap.ReplaceGlobals(logger)
	suite.manager.RestoreStorageQuotaFromFailover(false)
	rootNode := suite.manager.storageQuotaCache.GetCapabilityRootNode()
	suite.NotNil(rootNode)
	suite.Equal("00000000-0000-0000-0000-000000000001", rootNode.GetID())
	suite.Equal(int64(500), rootNode.GetQuota().DevelopmentStorageQuotaGiB)
	suite.Equal(int64(2000), rootNode.GetQuota().AssetStorageQuotaGiB)
	suite.Equal(commonapi.EntityIntPlatform, rootNode.GetEntityIntType())
	orgNode := rootNode.FindNodeByID("00000000-0000-0000-0000-000000000002")
	suite.NotNil(orgNode)
	suite.Equal(int64(400), orgNode.GetQuota().DevelopmentStorageQuotaGiB)
	suite.Equal(int64(1600), orgNode.GetQuota().AssetStorageQuotaGiB)
	suite.Equal(commonapi.EntityIntOrganization, orgNode.GetEntityIntType())
	projectNode := orgNode.FindNodeByID("00000000-0000-0000-0000-000000000003")
	suite.NotNil(projectNode)
	suite.Equal(int64(300), projectNode.GetQuota().DevelopmentStorageQuotaGiB)
	suite.Equal(int64(1200), projectNode.GetQuota().AssetStorageQuotaGiB)
	suite.Equal(commonapi.EntityIntProject, projectNode.GetEntityIntType())
	userNode := projectNode.FindNodeByID("00000000-0000-0000-0000-000000000003_1001")
	suite.NotNil(userNode)
	suite.Equal(int64(200), userNode.GetQuota().DevelopmentStorageQuotaGiB)
	suite.Equal(int64(200), userNode.GetQuota().AssetStorageQuotaGiB)
	suite.Equal(commonapi.EntityIntUser, userNode.GetEntityIntType())
}
