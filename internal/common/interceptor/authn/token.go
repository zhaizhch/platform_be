package authn

import (
	"strings"

	apicommon "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/auth"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/service"

	"gorm.io/gorm"
)

var (
	iamSrv        service.IAMService
	apiKeyService service.APIKeyInterface
)

// Init initializes the authentication module with database connection.
func Init(db *gorm.DB) error {
	if err := auth.JWTInit(); err != nil {
		return err
	}

	iamSrv = service.New(db)
	if err := iamSrv.LoadBuildInRolePermissions(); err != nil {
		return err
	}
	apiKeyService = service.NewAPIKeyService(db)

	return nil
}

// ValidateAuth validate the authorization in header
// the Authorization can be in three formats:
//   - Bearer $token
//   - Bearer $apikey
//   - APIKey $apikey (compatible with old way)
//   - Basic  $b64userpass
func ValidateAuth(checkInfo types.CheckTokenInfo) (*types.TokenUser, error) {
	trimmed := strings.TrimSpace(checkInfo.Token)
	splitToken := strings.Fields(trimmed)
	if len(splitToken) < 2 {
		return nil, errors.NewRPCErrorf(codes.InvalidAuthorizationFormat, "invalid authorization header format")
	}
	var err error
	var tokenUser *types.TokenUser
	switch splitToken[0] {
	case auth.AuthzBearer:
		tokenUser, err = auth.ParseJWT(splitToken[1])
		if err != nil {
			tokenUser, err = CheckAPIKey(apiKeyService, splitToken[1])
			if err != nil {
				return nil, errors.NewRPCErrorf(codes.InvalidBearerToken, "invalid bearer token: %v", err)
			}
		}
		return tokenUser, nil
	case auth.AuthzAPIKey:
		tokenUser, err = CheckAPIKey(apiKeyService, splitToken[1])
		if err != nil {
			return nil, errors.NewRPCErrorf(codes.InvalidAPIKey, "invalid api key: %v", err)
		}

	case auth.AuthzUserPass:
		// CheckUserPass will return formated RPC error
		tokenUser, err = CheckUserPass(iamSrv, splitToken[1])
		if err != nil {
			return nil, err
		}
	default:
		return nil, errors.NewRPCErrorf(codes.InvalidAuthorizationType, "the provided authorization type is not supported")
	}
	// check if the user is disabled
	if err = CheckUserStatus(tokenUser); err != nil {
		return nil, err
	}
	return tokenUser, nil
}

// CheckUserStatus checks if the user is disabled
func CheckUserStatus(tokenUser *types.TokenUser) error {
	if tokenUser != nil && tokenUser.ID > 0 {
		status, err := iamSrv.GetUserStatus(tokenUser.ID)
		if err != nil {
			return err
		}
		if status == apicommon.DISABLED {
			return errors.NewRPCErrorf(codes.FailedPrecondition, "user is disabled")
		}
	}
	return nil
}
