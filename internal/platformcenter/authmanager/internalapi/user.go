// Package internalapi the package of iam internal apis
package internalapi

import (
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/dbmodel"

	"gorm.io/gorm"
)

// GetUsersSimplifiedInfo get users' simplified info with a list of user ids
//   - includedDeleted: return deleted users if it is true
func GetUsersSimplifiedInfo(
	db *gorm.DB,
	userIDs []int64,
	includedDeleted bool,
) (map[int64]*api.SimplifiedUserInfo, error) {
	iamDB := dbmodel.NewIAMDB()
	users, err := iamDB.UserListByIDs(db, userIDs, includedDeleted)
	if err != nil {
		return nil, fmt.Errorf("failed to get users on DB errors: %s", err.Error())
	}
	userInfo := make(map[int64]*api.SimplifiedUserInfo, len(users))
	for _, user := range users {
		userInfo[user.ID] = user
	}
	return userInfo, nil
}
