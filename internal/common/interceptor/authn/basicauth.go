package authn

import (
	"encoding/base64"
	"fmt"
	"strings"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/implementation/service"
	"go.uber.org/zap"
)

func CheckUserPass(iamSrv service.IAMService, b64UserPass string) (*types.TokenUser, error) {
	//decode with base64
	userPass, err := base64.StdEncoding.DecodeString(b64UserPass)
	if err != nil {
		err := fmt.Errorf("fail to decode user and password string with error '%s'", err.Error())
		zap.S().Errorf(err.Error())

		return nil, err
	}

	//decoded string should be with format user:pass
	splitStrs := strings.Split(string(userPass), ":")
	if len(splitStrs) != 2 {
		err := fmt.Errorf("decoded user and password is with invalid format")

		return nil, err
	}

	username := splitStrs[0]
	password := splitStrs[1]
	userInfo, errInfo := iamSrv.CheckUserPass(username, password)
	if errInfo != nil {
		err := fmt.Errorf("fail to check user and password with minor errcode '%s' and error message '%s'",
			errInfo.ErrCode, errInfo.ErrStr)

		return nil, err
	}

	// set the user id and name
	return &types.TokenUser{
		ID:       int64(userInfo.Id),
		Username: userInfo.Username,
	}, nil
}
