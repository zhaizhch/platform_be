package dbmodel

import (
	"reflect"
	"strconv"
	"testing"

	api2 "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/api"

	"github.com/stretchr/testify/suite"
)

type StorageQuotaSuite struct {
	*types.DatabaseSuite
	accessor QuotaAccessor
}

func TestStorageQuota(t *testing.T) {
	s := &StorageQuotaSuite{
		DatabaseSuite: types.NewDatabaseSuite(
			&api.QuotaStorageItem{},
		),
	}
	suite.Run(t, s)
}

func (suite *StorageQuotaSuite) SetupSuite() {
	suite.DatabaseSuite.SetupSuite()
	suite.accessor = NewQuotaAccessor()
}

func (suite *StorageQuotaSuite) TestStorageQuota() {
	// 准备测试数据
	quotaItem1ID := types.NewUUID()
	quotaItem2ID := types.NewUUID()
	orgID := types.NewUUID()
	projectID := types.NewUUID()
	entityID := types.NewUUID()

	storageQuotas := []*api.QuotaStorageItem{
		{
			BaseModel: types.BaseModel{
				ID: quotaItem1ID,
			},
			OrganizationID:   orgID,
			ProjectID:        projectID,
			OwnerID:          strconv.Itoa(1001),
			OwnerType:        string(api2.User),
			StorageQuotaType: string(api.StorageQuotaTypeAsset),
			UserID:           1001,
			StorageQuotaGiB:  1, // 1GB
		},
		{
			BaseModel: types.BaseModel{
				ID: quotaItem2ID,
			},
			OrganizationID:   orgID,
			ProjectID:        projectID,
			OwnerID:          entityID.String(),
			OwnerType:        string(api2.Project),
			StorageQuotaType: string(api.StorageQuotaTypeAssetShare),
			UserID:           1002,
			StorageQuotaGiB:  2, // 2GB
		},
	}

	// 测试保存配额项
	err := suite.accessor.SaveStorageQuotas(suite.DB(), storageQuotas)
	suite.Nil(err)

	// 测试查询所有配额项
	suite.Run("ListAll", func() {
		quotaList, err := suite.accessor.ListStorageQuotas(suite.DB(), &StorageQuotaQueryParam{})
		suite.Nil(err)
		suite.Equal(2, len(quotaList))
		for i, quota := range quotaList {
			suite.True(reflect.DeepEqual(storageQuotas[i], quota))
		}
	})

	// 测试按组织ID查询
	suite.Run("ListByOrgID", func() {
		quotaList, err := suite.accessor.ListStorageQuotas(suite.DB(), &StorageQuotaQueryParam{
			BaseQueryParams: BaseQueryParams{
				OrganizationID: orgID,
			},
		})
		suite.Nil(err)
		suite.Equal(2, len(quotaList))
	})

	// 测试按项目ID查询
	suite.Run("ListByProjectID", func() {
		quotaList, err := suite.accessor.ListStorageQuotas(suite.DB(), &StorageQuotaQueryParam{
			BaseQueryParams: BaseQueryParams{
				ProjectID: projectID,
			},
		})
		suite.Nil(err)
		suite.Equal(2, len(quotaList))
	})

	// 测试按实体类型查询
	suite.Run("ListByEntityType", func() {
		quotaList, err := suite.accessor.ListStorageQuotas(suite.DB(), &StorageQuotaQueryParam{
			BaseQueryParams: BaseQueryParams{
				EntityType: api2.User,
			},
		})
		suite.Nil(err)
		suite.Equal(1, len(quotaList))
		suite.Equal(string(api2.User), quotaList[0].OwnerType)
	})

	// 测试按存储配额类型查询
	suite.Run("ListByStorageQuotaType", func() {
		quotaList, err := suite.accessor.ListStorageQuotas(suite.DB(), &StorageQuotaQueryParam{
			StorageQuotaType: api.StorageQuotaTypeAsset,
		})
		suite.Nil(err)
		suite.Equal(1, len(quotaList))
		suite.Equal(string(api.StorageQuotaTypeAsset), quotaList[0].StorageQuotaType)
	})

	// 测试按用户ID查询
	suite.Run("ListByUserID", func() {
		quotaList, err := suite.accessor.ListStorageQuotas(suite.DB(), &StorageQuotaQueryParam{
			UserID: 1001,
		})
		suite.Nil(err)
		suite.Equal(1, len(quotaList))
		suite.Equal(int64(1001), quotaList[0].UserID)
	})

	// 测试组合条件查询
	suite.Run("ListByMultipleConditions", func() {
		quotaList, err := suite.accessor.ListStorageQuotas(suite.DB(), &StorageQuotaQueryParam{
			BaseQueryParams: BaseQueryParams{
				OrganizationID: orgID,
				ProjectID:      projectID,
				EntityType:     api2.User,
			},
			StorageQuotaType: api.StorageQuotaTypeAsset,
			UserID:           1001,
		})
		suite.Nil(err)
		suite.Equal(1, len(quotaList))
		suite.Equal(quotaItem1ID, quotaList[0].ID)
	})

	// 测试更新配额项
	suite.Run("UpdateQuotas", func() {
		storageQuotas[0].StorageQuotaGiB = 3 // 3GB
		storageQuotas[1].UserID = 1003

		err = suite.accessor.SaveStorageQuotas(suite.DB(), storageQuotas)
		suite.Nil(err)

		// 验证更新结果
		quotaList, err := suite.accessor.ListStorageQuotas(suite.DB(), &StorageQuotaQueryParam{})
		suite.Nil(err)
		suite.Equal(2, len(quotaList))
		for i, quota := range quotaList {
			suite.True(reflect.DeepEqual(storageQuotas[i], quota))
		}
	})

	// 测试Queue类型的错误场景
	suite.Run("TestQueueEntityType", func() {
		_, err := suite.accessor.ListStorageQuotas(suite.DB(), &StorageQuotaQueryParam{
			BaseQueryParams: BaseQueryParams{
				EntityType: api2.Queue,
			},
		})
		suite.Error(err)
	})

	// 测试删除配额项
	suite.Run("DeleteQuotas", func() {
		err = suite.accessor.DeleteStorageQuotas(suite.DB(), &StorageQuotaQueryParam{
			BaseQueryParams: BaseQueryParams{
				OrganizationID: orgID,
			},
		})
		suite.Nil(err)

		// 验证删除结果
		quotaList, err := suite.accessor.ListStorageQuotas(suite.DB(), &StorageQuotaQueryParam{})
		suite.Nil(err)
		suite.Equal(0, len(quotaList))
	})
	// 在 TestStorageQuota 函数中添加以下删除测试场景
	// 测试删除功能
	suite.Run("TestDeleteQuotas", func() {
		suite.CreateQuotaStorageItem(storageQuotas)
		// 删除场景1：按组织ID删除
		suite.Run("DeleteByOrgID", func() {
			err := suite.accessor.DeleteStorageQuotas(suite.DB(), &StorageQuotaQueryParam{
				BaseQueryParams: BaseQueryParams{
					OrganizationID: orgID,
				},
			})
			suite.Nil(err)

			// 验证删除结果
			quotaList, err := suite.accessor.ListStorageQuotas(suite.DB(), &StorageQuotaQueryParam{
				BaseQueryParams: BaseQueryParams{
					OrganizationID: orgID,
				},
			})
			suite.Nil(err)
			suite.Equal(0, len(quotaList))
		})

		suite.CreateQuotaStorageItem(storageQuotas)
		// 删除场景2：按项目ID删除
		suite.Run("DeleteByProjectID", func() {
			err := suite.accessor.DeleteStorageQuotas(suite.DB(), &StorageQuotaQueryParam{
				BaseQueryParams: BaseQueryParams{
					ProjectID: projectID,
				},
			})
			suite.Nil(err)

			// 验证删除结果
			quotaList, err := suite.accessor.ListStorageQuotas(suite.DB(), &StorageQuotaQueryParam{
				BaseQueryParams: BaseQueryParams{
					ProjectID: projectID,
				},
			})
			suite.Nil(err)
			suite.Equal(0, len(quotaList))
		})

		suite.CreateQuotaStorageItem(storageQuotas)
		// 删除场景3：按实体类型删除
		suite.Run("DeleteByEntityType", func() {
			err := suite.accessor.DeleteStorageQuotas(suite.DB(), &StorageQuotaQueryParam{
				BaseQueryParams: BaseQueryParams{
					EntityType: api2.User,
				},
			})
			suite.Nil(err)

			// 验证删除结果
			quotaList, err := suite.accessor.ListStorageQuotas(suite.DB(), &StorageQuotaQueryParam{
				BaseQueryParams: BaseQueryParams{
					EntityType: api2.User,
				},
			})
			suite.Nil(err)
			suite.Equal(0, len(quotaList))
		})

		suite.CreateQuotaStorageItem(storageQuotas)
		// 删除场景4：按存储配额类型删除
		suite.Run("DeleteByStorageQuotaType", func() {
			err := suite.accessor.DeleteStorageQuotas(suite.DB(), &StorageQuotaQueryParam{
				StorageQuotaType: api.StorageQuotaTypeAsset,
			})
			suite.Nil(err)

			// 验证删除结果
			quotaList, err := suite.accessor.ListStorageQuotas(suite.DB(), &StorageQuotaQueryParam{
				StorageQuotaType: api.StorageQuotaTypeAsset,
			})
			suite.Nil(err)
			suite.Equal(0, len(quotaList))
		})

		// 删除场景5：按用户ID删除
		suite.CreateQuotaStorageItem(storageQuotas)
		suite.Run("DeleteByUserID", func() {
			err := suite.accessor.DeleteStorageQuotas(suite.DB(), &StorageQuotaQueryParam{
				UserID: 1001,
			})
			suite.Nil(err)

			// 验证删除结果
			quotaList, err := suite.accessor.ListStorageQuotas(suite.DB(), &StorageQuotaQueryParam{
				UserID: 1001,
			})
			suite.Nil(err)
			suite.Equal(0, len(quotaList))
		})

		// 删除场景6：组合条件删除
		suite.CreateQuotaStorageItem(storageQuotas)
		suite.Run("DeleteByMultipleConditions", func() {
			err := suite.accessor.DeleteStorageQuotas(suite.DB(), &StorageQuotaQueryParam{
				BaseQueryParams: BaseQueryParams{
					OrganizationID: orgID,
					ProjectID:      projectID,
					EntityType:     api2.User,
				},
				StorageQuotaType: api.StorageQuotaTypeAsset,
				UserID:           1001,
			})
			suite.Nil(err)

			// 验证删除结果
			quotaList, err := suite.accessor.ListStorageQuotas(suite.DB(), &StorageQuotaQueryParam{
				BaseQueryParams: BaseQueryParams{
					OrganizationID: orgID,
					ProjectID:      projectID,
					EntityType:     api2.User,
				},
				StorageQuotaType: api.StorageQuotaTypeAsset,
				UserID:           1001,
			})
			suite.Nil(err)
			suite.Equal(0, len(quotaList))
		})

		// 删除场景7：删除不存在的记录
		suite.Run("DeleteNonExistent", func() {
			err := suite.accessor.DeleteStorageQuotas(suite.DB(), &StorageQuotaQueryParam{
				BaseQueryParams: BaseQueryParams{
					OrganizationID: types.NewUUID(),
				},
			})
			suite.Nil(err) // 删除不存在的记录应该返回nil而不是错误
		})
	})

}

func (suite *StorageQuotaSuite) CreateQuotaStorageItem(storageQuotas []*api.QuotaStorageItem) {
	// 测试保存配额项
	err := suite.accessor.SaveStorageQuotas(suite.DB(), storageQuotas)
	suite.Nil(err)

	// 测试查询所有配额项
	suite.Run("ListAll", func() {
		quotaList, err := suite.accessor.ListStorageQuotas(suite.DB(), &StorageQuotaQueryParam{})
		suite.Nil(err)
		suite.Equal(2, len(quotaList))
		for i, quota := range quotaList {
			suite.True(reflect.DeepEqual(storageQuotas[i], quota))
		}
	})

}
