package authn

import (
	"encoding/base64"
	"os"
	"testing"

	"github.com/stretchr/testify/suite"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	iamdb "gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/implementation/db"
)

type AuthMiddlewareTestSuite struct {
	*types.DatabaseSuiteWithData
}

func TestAuth(t *testing.T) {
	ds := types.NewDatabaseWithDataSuite("../../../../deploy/platform/schema/iam-test.sql", &iamdb.TbUser{})

	//set the JWT sign key via env
	os.Setenv("JWT_SIGN_KEY", "this-is-a-test-key")

	suite.Run(t, &AuthMiddlewareTestSuite{DatabaseSuiteWithData: ds})
}

func (suite *AuthMiddlewareTestSuite) TestAuth() {
	Init(suite.DB())

	adminBase64Str := base64.StdEncoding.EncodeToString([]byte("admin:admin"))
	adminJWTStr, _, _ := GetJWT(1, "admin", 0)

	tests := []types.CheckTokenInfo{
		{
			Token: "Basic " + adminBase64Str,
		},
		{
			Token: "Bearer " + adminJWTStr,
		},
	}

	for _, tt := range tests {
		user, err := ValidateAuth(tt)
		suite.Nil(err)
		suite.Assert().Equal("admin", user.Username)
		suite.Assert().Equal(int64(1), user.ID)
	}

}
