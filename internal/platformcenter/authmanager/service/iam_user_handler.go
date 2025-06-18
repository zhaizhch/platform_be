package service

import (
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/common/util"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/api"
	iamapi "gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/api"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

func (iams *iamService) CheckUserPass(username, password string) (*api.TbUser, *iamapi.AuthErr) {
	if iams.DB == nil {
		//TODO - lxj haven't connected to real DB yet, just allow admin/admin for DB disabled case
		if username == "admin" && password == "admin" {
			return &api.TbUser{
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
		if err == gorm.ErrRecordNotFound {
			return nil, &iamapi.AuthErr{
				ErrorCode:   codes.AuthFailOnUserNotExist,
				ErrorDetail: "the user is not found",
			}
		}
	}

	//check password
	if userInfo.Password != util.EncodeMd5(password) {
		zap.S().Errorf("password of user %s is incorrect", username)

		return nil, &iamapi.AuthErr{
			ErrorCode:   codes.InvalidPassword,
			ErrorDetail: "user's password is invalid",
		}
	}

	return userInfo, nil
}
