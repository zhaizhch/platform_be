package db

import (
	"database/sql"

	"gitlab.bjuci.io/platform-be/internal/common/util"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/implementation/api"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

func (userdb *iamDB) GetUser(db *gorm.DB, username string) (*TbUser, error) {
	user := &TbUser{}
	tx := db.Find(user, "username = ?", username)
	if err := tx.Error; err != nil {
		zap.S().Errorf("failed to check user with username %s, error: %v", username, err.Error())

		return nil, err
	}
	if tx.RowsAffected == 0 {
		zap.S().Infof("no user found with username %s", username)

		return nil, gorm.ErrRecordNotFound
	}

	return user, nil

}

func (userdb *iamDB) CreateUser(db *gorm.DB, user *api.User) (*TbUser, error) {
	tbUser := TbUser{
		Username:    user.Username,
		DisplayName: user.DiaplayName,
		Password:    util.EncodeMd5(user.Password),
		Phone:       user.Phone,
		Email:       user.Email,
		LastLoginAt: sql.NullTime{Valid: false},
	}

	err := db.Transaction(func(tx *gorm.DB) error {
		//create user
		if err := tx.Create(&tbUser).Error; err != nil {

			zap.S().Errorf("create user %v failed, error: %s", user, err.Error())
			return err
		}

		//TODO - lxj add role related handling
		return nil
	})

	if err != nil {
		return nil, err
	}

	//return the newly created user's data incuding the id etc
	userInfo, err := userdb.GetUser(db, user.Username)
	if err != nil {
		return nil, err
	}
	return userInfo, nil
}
