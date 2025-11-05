package dbmodel

import (
	"errors"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	iamapi "gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/api"

	"github.com/stretchr/testify/suite"
	"gorm.io/gorm"
)

type APIKeySuite struct {
	*types.DatabaseSuite
	apiKeyService APIKeyInterface
}

func TestAPIKey(t *testing.T) {
	s := &APIKeySuite{
		DatabaseSuite: types.NewDatabaseSuite(
			&iamapi.APIKey{},
			&iamapi.TaskAPIKey{},
		),
	}
	suite.Run(t, s)
}

func (suite *APIKeySuite) SetupSuite() {
	suite.DatabaseSuite.SetupSuite()
	suite.apiKeyService = NewAPIKeyDBModel()
}

func (suite *APIKeySuite) TearDownSuite() {
	suite.DatabaseSuite.TearDownSuite()
}

func (suite *APIKeySuite) TestAPIKey() {
	apiKey := &iamapi.APIKey{
		BaseModel: types.BaseModel{
			ID: types.NewUUID(),
		},
		UserName:    "zhangsan",
		UserID:      1001,
		Description: "this is a test api key",
		Key:         "api_key_value",
		Iv:          "api_key_iv",
		ExpireTime:  3,
	}
	// 创建api key
	err := suite.apiKeyService.InsertAPIKey(suite.DB(), apiKey)
	suite.Nil(err)
	// 通过ID查询api key
	result, err := suite.apiKeyService.SelectAPIKey(suite.DB(), apiKey.ID)
	suite.Nil(err)
	suite.Equal("zhangsan", result.UserName)
	suite.Equal(int64(1001), result.UserID)
	suite.Equal("this is a test api key", result.Description)
	suite.Equal("api_key_value", result.Key)
	suite.Equal("api_key_iv", result.Iv)
	suite.Equal(int64(3), result.ExpireTime)

	// 更新api key
	apiKey.Key = "updated_api_key_value"
	apiKey.Iv = "updated_api_key_iv"
	err = suite.apiKeyService.UpdAPIKey(suite.DB(), apiKey.ID, apiKey)
	suite.Nil(err)

	// 再次查询验证更新结果
	updatedResult, err := suite.apiKeyService.SelectAPIKey(suite.DB(), apiKey.ID)
	suite.Nil(err)
	suite.Equal("updated_api_key_value", updatedResult.Key)
	suite.Equal("updated_api_key_iv", updatedResult.Iv)

	// 删除api key
	err = suite.apiKeyService.DeleteAPIKey(suite.DB(), apiKey.ID)
	suite.Nil(err)

	// 验证删除结果
	_, err = suite.apiKeyService.SelectAPIKey(suite.DB(), apiKey.ID)
	suite.NotNil(err)
	suite.True(errors.Is(err, gorm.ErrRecordNotFound))

	// 创建多个api key用于分页测试
	apiKey2 := &iamapi.APIKey{
		BaseModel: types.BaseModel{
			ID: types.NewUUID(),
		},
		UserName:    "zhangsan",
		UserID:      1001,
		Description: "this is a test api key",
		Key:         "api_key_value",
		Iv:          "api_key_iv",
		ExpireTime:  3,
	}
	apiKey3 := &iamapi.APIKey{
		BaseModel: types.BaseModel{
			ID: types.NewUUID(),
		},
		UserName:    "zhangsan",
		UserID:      1001,
		Description: "this is another test api key",
		Key:         "api_key_value_2",
		Iv:          "api_key_iv_2",
		ExpireTime:  4,
	}
	err = suite.apiKeyService.InsertAPIKey(suite.DB(), apiKey2)
	suite.Nil(err)
	err = suite.apiKeyService.InsertAPIKey(suite.DB(), apiKey3)
	suite.Nil(err)
	total, apikeys, err := suite.apiKeyService.ListAPIKeys(suite.DB(), 1001, types.Paging{
		Page:     1,
		PageSize: 10,
	})
	suite.Nil(err)
	suite.Equal(int64(2), total)
	suite.Equal(2, len(apikeys))
}

func (suite *APIKeySuite) TestTaskAPIKey() {
	taskAPIKey := &iamapi.TaskAPIKey{
		BaseModel: types.BaseModel{
			ID: types.NewUUID(),
		},
		KeyID:      types.NewUUID(),
		UserName:   "task_user",
		Key:        "task_api_key_value",
		Iv:         "task_api_key_iv",
		ExpireTime: 5,
	}
	// 创建Task API Key
	err := suite.apiKeyService.InsertOrUpdTaskKey(suite.DB(), taskAPIKey)
	suite.Nil(err)
	// 通过ID查询Task API Key
	result, err := suite.apiKeyService.SelectTaskKey(suite.DB(), taskAPIKey.ID)
	suite.Nil(err)
	suite.Equal("task_user", result.UserName)
	suite.Equal("task_api_key_value", result.Key)
	suite.Equal("task_api_key_iv", result.Iv)
	suite.Equal(int64(5), result.ExpireTime)

	// 更新Task API Key
	taskAPIKey.Key = "updated_task_api_key_value"
	taskAPIKey.Iv = "updated_task_api_key_iv"
	err = suite.apiKeyService.InsertOrUpdTaskKey(suite.DB(), taskAPIKey)
	suite.Nil(err)

	// 再次查询验证更新结果
	updatedResult, err := suite.apiKeyService.SelectTaskKey(suite.DB(), taskAPIKey.ID)
	suite.Nil(err)
	suite.Equal("updated_task_api_key_value", updatedResult.Key)
	suite.Equal("updated_task_api_key_iv", updatedResult.Iv)

	// 删除Task API Key
	err = suite.apiKeyService.DeleteTaskKey(suite.DB(), taskAPIKey.ID)
	suite.Nil(err)

	// 验证删除结果
	_, err = suite.apiKeyService.SelectTaskKey(suite.DB(), taskAPIKey.ID)
	suite.NotNil(err)
	suite.True(errors.Is(err, gorm.ErrRecordNotFound))
}
