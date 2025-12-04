package authn

import (
	"context"
	"encoding/base64"
	"fmt"
	"strings"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/service"

	"go.uber.org/zap"
)

// CheckUserPass decode the Basic type authorization, check the user and password against the iam service
// It will return the formated RPC error and won't need caller to generate
func CheckUserPass(iamSrv service.IAMService, b64UserPass string) (*types.TokenUser, error) {
	// decode with base64
	userPass, err := base64.StdEncoding.DecodeString(b64UserPass)
	if err != nil {
		err := fmt.Errorf("fail to decode user and password string with error '%s'", err.Error())
		zap.S().Errorf(err.Error())

		return nil, errors.NewRPCErrorf(codes.InvalidBasicToken, "invalid basic token: %v", err)
	}

	// decoded string should be with format user:pass
	splitStrs := strings.Split(string(userPass), ":")
	if len(splitStrs) != 2 {
		err := fmt.Errorf("decoded user and password is with invalid format")

		return nil, errors.NewRPCErrorf(codes.InvalidBasicToken, "invalid basic token: %v", err)
	}

	username := splitStrs[0]
	password := splitStrs[1]
	if username == api.ServiceTokenUserName {
		return nil, errors.NewRPCErrorf(codes.InvalidBasicToken, "the user is not allowed")
	}

	userInfo, authErr := iamSrv.CheckUserPass(username, password)
	if authErr != nil {
		zap.S().Errorf("fail to check user and password with error '%v'", authErr)

		return nil, errors.NewRPCErrorf(authErr.ErrorCode, "%s", authErr.ErrorDetail)
	}

	// set the user id and name
	return &types.TokenUser{
		ID:       userInfo.ID,
		Username: userInfo.Username,
		AuthInfo: types.AuthInfo{
			AuthType: types.UserPass,
		},
	}, nil
}

// CheckAPIKey check the api key against the iam service
func CheckAPIKey(apiKeyService service.APIKeyInterface, apiKey string) (*types.TokenUser, error) {
	apiKeyInfo, authErr := apiKeyService.ValidateAPIKey(context.Background(), apiKey)
	if authErr != nil {
		zap.S().Errorf("fail to validate api key with error '%v'", authErr)
		return nil, authErr
	}
	return &types.TokenUser{
		ID:       apiKeyInfo.UserID,
		Username: apiKeyInfo.UserName,
		AuthInfo: types.AuthInfo{
			AuthType:  types.APIKey,
			KeyID:     apiKeyInfo.KeyID,
			ExpiredAt: apiKeyInfo.ExpireTime,
		},
	}, nil
}
