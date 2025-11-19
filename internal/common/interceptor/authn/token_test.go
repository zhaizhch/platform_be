package authn

import (
	"crypto/rand"
	"encoding/base64"
	"os"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/auth"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	iamapi "gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/api"
	pbapi "gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"

	"github.com/stretchr/testify/suite"
)

type AuthMiddlewareTestSuite struct {
	*types.DatabaseSuiteWithData
}

func TestAuth(t *testing.T) {
	ds := types.NewDatabaseWithDataSuite([]string{"../../../../deploy/platform/init/iam.sql"},
		&iamapi.User{},
		&pbapi.UserPeerRelation{},
	)

	// set the JWT sign key via env
	_ = os.Setenv("JWT_SIGN_KEY", generateHS256Key())

	suite.Run(t, &AuthMiddlewareTestSuite{DatabaseSuiteWithData: ds})
}

func (suite *AuthMiddlewareTestSuite) TestAuth() {
	_ = Init(suite.DB())

	adminBase64Str := base64.StdEncoding.EncodeToString([]byte("admin:admin"))
	adminJWTStr, _, _ := auth.GetJWT(1, "admin", 0)
	guestBase64Str := base64.StdEncoding.EncodeToString([]byte("guest:Letmein123"))
	guestJWTStr, _, _ := auth.GetJWT(2, "guest", 0)

	tests := []struct {
		name     string
		userName string
		userID   int64
		token    string
	}{
		{
			name:     "test admin basic token",
			userName: "admin",
			userID:   int64(1),
			token:    "Basic " + adminBase64Str,
		},
		{
			name:     "test admin bearer token",
			userName: "admin",
			userID:   int64(1),
			token:    "Bearer " + adminJWTStr,
		},
		{
			name:     "test guest basic token",
			userName: "guest",
			userID:   int64(2),
			token:    "Basic " + guestBase64Str,
		},
		{
			name:     "test guest bearer token",
			userName: "guest",
			userID:   int64(2),
			token:    "Bearer " + guestJWTStr,
		},
	}

	for _, tt := range tests {
		user, err := ValidateAuth(types.CheckTokenInfo{
			Token: tt.token,
		})
		suite.Nil(err)
		suite.Assert().Equal(tt.userName, user.Username)
		suite.Assert().Equal(tt.userID, user.ID)
	}
}

func generateHS256Key() string {
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		panic(err)
	}
	return base64.StdEncoding.EncodeToString(key)[:32]
}
