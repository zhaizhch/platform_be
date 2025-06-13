package service

import (
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/util"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/implementation/api"
)

func (iams *iamService) CheckUserPass(username, password string) (*api.User, *api.AuthErr) {
	if iams.DB == nil {
		//TODO - lxj haven't connected to real DB yet, just allow admin/admin for DB disabled case
		if username == "admin" && password == "admin" {
			return &api.User{
				Id:       1,
				Username: "admin",
			}, nil
		}
		return nil, &api.AuthErr{
			ErrCode: "DBNotReady",
			ErrStr:  "the database is not ready yet",
		}
	}
	userInfo, err := iams.IAMDB.GetUser(iams.DB, username)
	if err != nil {
		return nil, &api.AuthErr{
			ErrCode: "FailOnUserDBOps",
			ErrStr:  err.Error(),
		}
	}

	//check password
	if userInfo.Password != util.EncodeMd5(password) {
		err := fmt.Errorf("password of user %s is incorrect", username)

		return nil, &api.AuthErr{
			ErrCode: "InvalidPassword",
			ErrStr:  err.Error(),
		}
	}

	return &api.User{
		Id:       userInfo.Id,
		Username: userInfo.Username,
	}, nil
}
