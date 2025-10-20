package authmanager

import (
	"context"
	"testing"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	iamapi "gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/service"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/authmanager"

	"github.com/stretchr/testify/suite"
)

type AuthTestSuite struct {
	*types.DatabaseSuiteWithData
}

func TestAuth(t *testing.T) {
	ds := types.NewDatabaseWithDataSuite([]string{"../../../deploy/platform/init/iam.sql"}, &iamapi.User{})
	suite.Run(t, &AuthTestSuite{DatabaseSuiteWithData: ds})
}

func (suite *AuthTestSuite) TestAuth() {
	platformSrv := PlatformAuthService{
		iamService: service.New(suite.DB()),
	}

	req1 := &pb.GetTokenRequest{
		Header: &common.Header{
			User: &common.User{
				Id:       0,
				Username: "admin",
			},
		},
		ResponseType: "JWTToken",
		ValidPeriod:  "24h",
	}

	resp, err := platformSrv.GetAuthToken(context.Background(), req1)
	suite.Nil(err)
	suite.Assert().NotEqual(resp.JwtToken, "")
	suite.Assert().GreaterOrEqual(resp.ExpiredTime, time.Now().Unix()+24*60*60)

	req2 := &pb.GetTokenRequest{
		Header: &common.Header{
			User: &common.User{
				Id:       0,
				Username: "admin",
			},
		},
	}

	_, err = platformSrv.GetAuthToken(context.Background(), req2)
	suite.Nil(err)
	suite.Assert().NotEqual(resp.JwtToken, "")
	suite.Assert().GreaterOrEqual(resp.ExpiredTime, time.Now().Unix()+8*60*60)
}

/*
func (suite *AuthTestSuite) TestUser() {
	platformSrv := PlatformAuthService{
		iamService: service.New(suite.DB()),
	}

	req := &pb.GetUserRequest{
		Header: &common.Header{
			User: &common.User{
				Id:       1,
				Username: "admin",
			},
		},
		UserId: 1,
	}

	resp, err := platformSrv.GetUser(context.Background(), req)
	log.Printf("resp %v", resp)
	suite.Nil(err)
	suite.Assert().Equal(resp.UserName, "admin")
	suite.Assert().Equal(resp.GlobalRoleIdList[0], 1)
	suite.Assert().Equal(resp.GlobalRoleNameList[0], "Admin")
}
*/
