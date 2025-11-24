// Package internalapi the package of iam internal apis
package internalapi

import (
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/api"
	iamapi "gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/api"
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

// GetNamesByUserIDs 根据用户ID列表获取用户名称
func GetNamesByUserIDs(db *gorm.DB, userIDs []int64) (names map[int64]string, err error) {
	result, err := GetUsersSimplifiedInfo(db, userIDs, false)
	if err != nil {
		return nil, err
	}

	names = make(map[int64]string)
	for _, user := range result {
		names[user.ID] = user.DisplayName
	}
	return names, err
}

// GetUsersSimplifiedInfoWithFuzzyName get users' simplified info with fuzzy username / displayname
func GetUsersSimplifiedInfoWithFuzzyName(
	db *gorm.DB,
	username string,
) (map[int64]*api.SimplifiedUserInfo, error) {
	iamDB := dbmodel.NewIAMDB()
	users, _, err := iamDB.GetUserList(db, &iamapi.UserQuery{
		UserName: username,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get users on DB errors: %s", err.Error())
	}
	userInfo := make(map[int64]*api.SimplifiedUserInfo, len(users))
	for _, user := range users {
		userInfo[user.ID] = buildSimplifiedUserInfo(user)
	}
	return userInfo, nil
}

// GetUsersWithRoles get all platform users and their global roles
func GetUsersWithRoles(db *gorm.DB) ([]*iamapi.UserDetailResponse, error) {
	iamDB := dbmodel.NewIAMDB()
	return iamDB.GetAllUsersWithRoles(db)
}

func buildSimplifiedUserInfo(user *iamapi.User) *api.SimplifiedUserInfo {
	return &api.SimplifiedUserInfo{
		ID:          user.ID,
		Username:    user.Username,
		DisplayName: user.DisplayName,
		Email:       user.Email,
	}
}
