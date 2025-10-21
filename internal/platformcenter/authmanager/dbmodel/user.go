package dbmodel

import (
	"database/sql"
	"fmt"

	apicommon "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/util"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/api"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// GetUser query the user with provided username
func (iamdb *iamDB) GetUser(db *gorm.DB, username string) (*api.User, error) {
	user := &api.User{}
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

// GetUsersByID query the user with provided ids
func (iamdb *iamDB) GetUsersByID(db *gorm.DB, ids []int64) ([]*api.User, error) {
	var users []*api.User
	tx := db.Find(&users, "id IN ?", ids)
	if err := tx.Error; err != nil {
		zap.S().Errorf("failed to check user with ids %v, error: %v", ids, err.Error())

		return nil, err
	}

	return users, nil
}

// CreateUser create a new user
func (iamdb *iamDB) CreateUser(db *gorm.DB, user *api.User) error {
	user.Password, _ = util.BcryptHash(user.Password)
	if user.Password == "" {
		err := fmt.Errorf("failed to hash password for user %v", user)
		zap.S().Errorf(err.Error())

		return err
	}

	user.LastLoginAt = sql.NullTime{Valid: false}

	// TODO - lxj leave the transaction here as role related handling will be added later
	// remove this comment after the role handling are added
	err := db.Transaction(func(tx *gorm.DB) error {
		// create user
		if err := tx.Create(user).Error; err != nil {

			zap.S().Errorf("create user %v failed, error: %s", user, err.Error())
			return err
		}

		// TODO - lxj add role related handling
		return nil
	})
	if err != nil {
		return err
	}

	return nil
}

func (iamdb *iamDB) UserListByIDs(db *gorm.DB, userIDs []int64, includeDeleted bool) (
	users []*apicommon.SimplifiedUserInfo,
	err error,
) {
	if len(userIDs) > 0 {
		tx := db.Table("users").
			Select("id, username, display_name, email, (deleted_at IS NOT NULL) as deleted").
			Where("id IN (?)", userIDs)

		if !includeDeleted {
			tx = tx.Where("deleted_at IS NULL")
		}

		err = tx.Scan(&users).Error
		if err != nil {
			return nil, err
		}
	}
	return users, nil
}
