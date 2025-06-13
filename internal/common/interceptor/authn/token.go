package authn

import (
	"fmt"
	"strings"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/implementation/service"
	"gorm.io/gorm"
)

var iamSrv service.IAMService

func Init(db *gorm.DB) error {
	if err := JWTInit(); err != nil {
		return err
	}

	iamSrv = service.New(db)

	return nil
}

// parse the authorization in header
// the Authorization can be in three formats:
//   - Bearer $token
//   - Bearer $apikey
//   - APIKey $apikey (compatible with old way)
//   - Basic  $b64userpass
func ValidateAuth(checkInfo types.CheckTokenInfo) (*types.TokenUser, error) {
	splitToken := strings.Split(checkInfo.Token, " ")
	switch splitToken[0] {
	case AuthzBearer:
		return parseJWT(splitToken[1])
	case AuthzAPIKey:
		//TODO - lxj
	case AuthzUserPass:
		return CheckUserPass(iamSrv, splitToken[1])
	default:
	}
	return nil, fmt.Errorf("The specified Authorization cannot be recognized")
}
