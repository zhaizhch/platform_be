package dbmodel

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/suite"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/api"
)

type QuotaPackageSuite struct {
	*types.DatabaseSuite
	accessor QuotaAccessor
}

func TestQuotaPackage(t *testing.T) {
	s := &QuotaPackageSuite{
		DatabaseSuite: types.NewDatabaseSuite(
			&api.QuotaPackage{},
		),
	}
	suite.Run(t, s)
}

func (suite *QuotaPackageSuite) SetupSuite() {
	suite.DatabaseSuite.SetupSuite()
	suite.accessor = NewQuotaAccessor()
}

func (suite *QuotaPackageSuite) TearDownSuite() {
	suite.DatabaseSuite.TearDownSuite()
}

func (suite *QuotaPackageSuite) TestListQuotaPackages() {
	// 准备测试数据
	testPackages := []*api.QuotaPackage{
		{
			BaseModel: types.BaseModel{
				ID: types.NewUUID(),
			},
			MachineModel: "model1",
			PackageModel: 1,
		},
		{
			BaseModel: types.BaseModel{
				ID: types.NewUUID(),
			},
			MachineModel: "model2",
			PackageModel: 2,
		},
		{
			BaseModel: types.BaseModel{
				ID: types.NewUUID(),
			},
			MachineModel: "model3",
			PackageModel: 1,
		},
	}

	// 插入测试数据
	for _, pkg := range testPackages {
		err := suite.DB().Create(pkg).Error
		assert.NoError(suite.T(), err)
	}

	// 测试场景1：不带任何查询参数
	suite.Run("ListAll", func() {
		packages, err := suite.accessor.ListQuotaPackages(suite.DB(), &QuotaPackageQueryParam{})
		assert.NoError(suite.T(), err)
		assert.Len(suite.T(), packages, 3)
	})

	// 测试场景2：按机器型号查询
	suite.Run("ListByMachineModel", func() {
		packages, err := suite.accessor.ListQuotaPackages(suite.DB(), &QuotaPackageQueryParam{
			MachineModel: "model1",
		})
		assert.NoError(suite.T(), err)
		assert.Len(suite.T(), packages, 1)
		for _, pkg := range packages {
			assert.Equal(suite.T(), "model1", pkg.MachineModel)
		}
	})

	// 测试场景3：按套餐类型查询
	suite.Run("ListByPackageKind", func() {
		packages, err := suite.accessor.ListQuotaPackages(suite.DB(), &QuotaPackageQueryParam{
			PackageModel: 1,
		})
		assert.NoError(suite.T(), err)
		assert.Len(suite.T(), packages, 2)
		for _, pkg := range packages {
			assert.Equal(suite.T(), int32(1), pkg.PackageModel)
		}
	})

	// 测试场景4：同时按机型和套餐类型查询
	suite.Run("ListByModelAndKind", func() {
		packages, err := suite.accessor.ListQuotaPackages(suite.DB(), &QuotaPackageQueryParam{
			MachineModel: "model1",
			PackageModel: 1,
		})
		assert.NoError(suite.T(), err)
		assert.Len(suite.T(), packages, 1)
		for _, pkg := range packages {
			assert.Equal(suite.T(), "model1", pkg.MachineModel)
			assert.Equal(suite.T(), int32(1), pkg.PackageModel)
		}
	})

	// 测试场景5：查询不存在的记录
	suite.Run("ListNonExistent", func() {
		packages, err := suite.accessor.ListQuotaPackages(suite.DB(), &QuotaPackageQueryParam{
			MachineModel: "non-existent",
		})
		assert.NoError(suite.T(), err)
		assert.Len(suite.T(), packages, 0)
	})
}
