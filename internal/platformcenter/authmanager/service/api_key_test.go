package service

import (
	"context"
	"reflect"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	iamapi "gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/api"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/authmanager"

	"github.com/stretchr/testify/suite"
)

type APIKeyServiceSuite struct {
	*types.DatabaseSuite
	apiKeyService APIKeyInterface
}

func TestAPIKeyService(t *testing.T) {
	s := &APIKeyServiceSuite{
		DatabaseSuite: types.NewDatabaseSuite(
			&iamapi.APIKey{},
			&iamapi.TaskAPIKey{},
		),
	}
	suite.Run(t, s)
}

func (suite *APIKeyServiceSuite) SetupSuite() {
	suite.DatabaseSuite.SetupSuite()
	suite.apiKeyService = NewAPIKeyService(suite.DB())
}

func (suite *APIKeyServiceSuite) TearDownSuite() {
	suite.DatabaseSuite.TearDownSuite()
}

func (suite *APIKeyServiceSuite) TestAPIKey() {
	// 测试读取AES密钥文件
	err := ReadAESKeyFromFile("../../../../configs/platform/auth/key.sample")
	suite.Nil(err)

	suite.NotEqual(0, len(Key))
	suite.NotEqual(0, KeyCipherBlock.BlockSize())
	suite.T().Logf("AES Key: %d, KeyCipherBlock: %d", Key, KeyCipherBlock)

	// 1. 生成API Key
	keydata, err := suite.apiKeyService.GenerateAPIKey(context.Background(), "zhangsan", 1001, &pb.GetTokenRequest{
		ValidPeriod: "3d",
		Description: "test",
	})
	suite.Nil(err)
	suite.T().Logf("Generated API Key Data: %+v", keydata)
	suite.Equal("zhangsan", keydata.UserName)
	suite.Equal(int64(1001), keydata.UserID)
	suite.NotEmpty(keydata.Key)
	suite.NotEmpty(keydata.KeyID)
	suite.NotEqual(0, keydata.ExpireTime)

	// 2. 验证API Key
	keydata2, err := suite.apiKeyService.ValidateAPIKey(context.Background(), keydata.Key)
	suite.Nil(err)
	suite.Equal(true, reflect.DeepEqual(keydata, keydata2))

	_, err = suite.apiKeyService.ValidateAPIKey(context.Background(), "invalid_api_key")
	suite.NotNil(err)

	// 3. 根据KeyID查询API Key
	keydata3, err := suite.apiKeyService.QueryAPIKeyWithID(context.Background(), keydata.KeyID)
	suite.Nil(err)
	suite.T().Logf("Queried API Key Data by ID: %+v", keydata3)
	suite.Equal(true, reflect.DeepEqual(keydata, keydata3))

	// 4. 刷新API Key
	keyForUser, expireTime, err := suite.apiKeyService.RefreshAPIKey(context.Background(), KeyRefreshData{
		KeyID:     keydata.KeyID,
		UserName:  keydata.UserName,
		UserID:    keydata.UserID,
		ValidTime: "4d",
	})
	suite.Nil(err)
	suite.NotEmpty(keyForUser)
	suite.NotEqual(keyForUser, keydata.Key)
	suite.Equal(true, expireTime > keydata.ExpireTime)

	// 5. 验证刷新后的API Key
	keydata4, err := suite.apiKeyService.QueryAPIKeyWithID(context.Background(), keydata.KeyID)
	suite.Nil(err)
	suite.Equal(keyForUser, keydata4.Key)
	suite.Equal(true, expireTime == keydata4.ExpireTime)

	// 6. 删除API Key
	err = suite.apiKeyService.DeleteAPIKey(context.Background(), keydata.KeyID)
	suite.Nil(err)

	// 7. 验证删除后的API Key
	_, err = suite.apiKeyService.QueryAPIKeyWithID(context.Background(), keydata.KeyID)
	suite.NotNil(err)
}

func (suite *APIKeyServiceSuite) TestTaskAPIKey() {
	// 测试读取AES密钥文件
	err := ReadAESKeyFromFile("../../../../configs/platform/auth/key.sample")
	suite.Nil(err)

	// 1. 生成Task API Key
	taskID := types.NewUUID().String()
	keydata, err := suite.apiKeyService.GenerateTaskAPIKey(context.Background(), "zhangsan", 1001,
		&pb.CreateTaskAPIKeyRequest{
			TaskId:      taskID,
			ValidPeriod: "3d",
		})
	suite.Nil(err)
	suite.T().Logf("Generated Task API Key Data: %+v", keydata)
	suite.Equal("zhangsan", keydata.UserName)
	suite.Equal(int64(1001), keydata.UserID)
	suite.NotEmpty(keydata.Key)
	suite.NotEmpty(keydata.KeyID)
	suite.NotEqual(0, keydata.ExpireTime)
	// 2. 验证Task API Key
	keydata2, err := suite.apiKeyService.ValidateAPIKey(context.Background(), keydata.Key)
	suite.Nil(err)
	suite.T().Logf("Validated Task API Key Data: %+v", keydata2)
	suite.Equal(true, reflect.DeepEqual(keydata, keydata2))

	// 3. 根据TaskID查询Task API Key
	keydata3, err := suite.apiKeyService.QueryTaskAPIKey(context.Background(), types.MustParseUUID(taskID))
	suite.Nil(err)
	suite.T().Logf("Queried Task API Key Data by ID: %+v", keydata3)
	suite.Equal(true, reflect.DeepEqual(keydata, keydata3))

	// 4. 删除Task API Key
	err = suite.apiKeyService.DelTaskAPIKey(context.Background(), types.MustParseUUID(taskID))
	suite.Nil(err)

	// 5. 验证删除后的Task API Key
	_, err = suite.apiKeyService.QueryTaskAPIKey(context.Background(), types.MustParseUUID(taskID))
	suite.NotNil(err)
}
