package service

import (
	"errors"
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/common/util"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/api"
	iamapi "gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/api"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// CheckUserPass check the username and password and return the user info if they are valid
func (iams *iamService) CheckUserPass(username, password string) (*api.User, *iamapi.AuthErr) {
	if iams.DB == nil {
		//TODO - lxj haven't connected to real DB yet, just allow admin/admin for DB disabled case
		if username == "admin" && password == "admin" {
			return &api.User{
				BaseModelIntID: types.BaseModelIntID{
					ID: int64(1),
				},
				Username: "admin",
			}, nil
		}
		return nil, &iamapi.AuthErr{
			ErrorCode:   codes.AuthFailWithDBNotReady,
			ErrorDetail: "the DB is not ready yet",
		}
	}
	userInfo, err := iams.IAMDB.GetUser(iams.DB, username)
	if err != nil {
		//for user not exist case, will return different http statuscode
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, &iamapi.AuthErr{
				ErrorCode:   codes.AuthFailOnUserNotExist,
				ErrorDetail: "the user is not found",
			}
		}
		return nil, &iamapi.AuthErr{
			ErrorCode:   codes.AuthFailOnDBOpsFail,
			ErrorDetail: fmt.Sprintf("the DB operation fails with error '%v'", err.Error()),
		}
	}

	//check password
	if err := util.VerifyBcryptHashedString(userInfo.Password, password); err != nil {
		zap.S().Errorf("password of user %s is incorrect, error: %v", username, err)

		return nil, &iamapi.AuthErr{
			ErrorCode:   codes.InvalidPassword,
			ErrorDetail: "user's password is invalid",
		}
	}

	return userInfo, nil
}
