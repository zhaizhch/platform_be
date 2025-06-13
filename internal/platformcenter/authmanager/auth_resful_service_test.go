package authmanager

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/suite"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	iamdb "gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/implementation/db"
	"gitlab.bjuci.io/platform-be/proto/platform/v1/common"
	pb "gitlab.bjuci.io/platform-be/proto/platform/v1/platformcenter/authmanager"
)

type AuthTestSuite struct {
	*types.DatabaseSuiteWithData
}

func TestAuth(t *testing.T) {
	ds := types.NewDatabaseWithDataSuite("../../../deploy/platform/schema/iam-test.sql", &iamdb.TbUser{})
	suite.Run(t, &AuthTestSuite{DatabaseSuiteWithData: ds})
}

func (suite *AuthTestSuite) TestAuth() {
	platformSrv, _ := NewPlatformAuthService()

	req1 := &pb.GetTokenRequest{
		Header: &common.Header{
			User: &common.User{
				Id:       0,
				Username: "admin",
			},
		},
		ResponseType: "JWTToken",
		ValidTime:    "24h",
	}

	resp, err := platformSrv.GetToken(context.Background(), req1)
	suite.Nil(err)
	suite.Assert().NotEqual(resp.JwtToken, "")
	suite.Assert().GreaterOrEqual(resp.ExpireTime, time.Now().Unix()+24*60*60)

	req2 := &pb.GetTokenRequest{
		Header: &common.Header{
			User: &common.User{
				Id:       0,
				Username: "admin",
			},
		},
	}

	_, err = platformSrv.GetToken(context.Background(), req2)
	suite.Nil(err)
	suite.Assert().NotEqual(resp.JwtToken, "")
	suite.Assert().GreaterOrEqual(resp.ExpireTime, time.Now().Unix()+8*60*60)
}
