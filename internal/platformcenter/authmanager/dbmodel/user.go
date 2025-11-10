package dbmodel

import (
	"errors"
	"fmt"
	"time"

	apicommon "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/api"
	pbapi "gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/authmanager"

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

func (iamdb *iamDB) GetUserList(db *gorm.DB, queryParam *api.UserQuery) (
	[]*api.User,
	int64,
	error,
) {
	var users []*api.User
	tx := db.Model(&api.User{})
	if len(queryParam.Userids) > 0 {
		tx = tx.Where("id IN ?", queryParam.Userids)
	}
	if queryParam.UserName != "" {
		like := fmt.Sprintf("%%%s%%", queryParam.UserName)
		tx = tx.Where("username LIKE ? OR display_name LIKE ?", like, like)
	}
	var total int64
	if err := tx.Count(&total).Error; err != nil {
		zap.S().Errorf("failed to count users with name %s, err: %v", queryParam.UserName, err)
		return nil, 0, fmt.Errorf("failed to count users: %w", err)
	}
	if queryParam.Paging != nil { // workaround for panic issue
		if queryParam.Paging.PageSize >= 0 && queryParam.Paging.Page >= 0 {
			tx = tx.Offset(queryParam.Paging.Offset()).Limit(queryParam.Paging.LimitOrDefault(10))
		}
	}
	if err := tx.Find(&users).Error; err != nil {
		zap.S().Errorf("failed to get users with query %v, err: %v", queryParam, err)
		return nil, 0, fmt.Errorf("failed to get users : %w", err)
	}
	return users, total, nil
}

func (iamdb *iamDB) GetUserGlobalRolesAndStatus(db *gorm.DB, users []*api.User) (
	[]*pb.UserBasicInfo,
	error,
) {
	platformType := apicommon.Platform
	platformID := types.MustParseUUID(apicommon.PlatformEntityID)

	userBasicInfos := make([]*pb.UserBasicInfo, 0, len(users))
	var upr pbapi.UserPeerRelation
	for _, r := range users {
		if err := db.Model(&pbapi.UserPeerRelation{}).
			Where("user_id = ? AND peer_type = ? AND peer_id = ?", r.ID, platformType, platformID).
			First(&upr).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				ur := &pb.UserBasicInfo{
					UserId:                    r.ID,
					UserName:                  r.Username,
					DisplayName:               r.DisplayName,
					Phone:                     r.Phone,
					Email:                     r.Email,
					CreatedAt:                 r.CreatedAt.Format(time.RFC3339),
					Status:                    apicommon.ACTIVE,
					GlobalRoleNameList:        []string{""},
					GlobalRoleDisplayNameList: []string{""},
				}
				userBasicInfos = append(userBasicInfos, ur)
				continue
			}
			zap.S().Errorf("failed to get user peer relation for user %d, error: %v", r.ID, err)
			return nil, fmt.Errorf("failed to get user peer relation: %w", err)
		}
		var roleIDs []int64
		if err := db.Model(&pbapi.UserRelationRoles{}).
			Select("role_id").
			Where("user_peer_relation_id =?", upr.ID).
			Scan(&roleIDs).Error; err != nil {
			zap.S().Errorf("failed to get user roles for user %d, error: %v", r.ID, err)
			return nil, fmt.Errorf("failed to get user roles: %w", err)
		}
		var roles []api.Role
		if err := db.Model(&api.Role{}).
			Where("id IN ?", roleIDs).
			Scan(&roles).Error; err != nil {
			zap.S().Errorf("failed to get roles info for role IDs %v, error: %v", roleIDs, err)
			return nil, fmt.Errorf("failed to get roles info: %w", err)
		}
		if len(roles) == 0 {
			ur := &pb.UserBasicInfo{
				UserId:                    r.ID,
				UserName:                  r.Username,
				DisplayName:               r.DisplayName,
				Phone:                     r.Phone,
				Email:                     r.Email,
				CreatedAt:                 r.CreatedAt.Format(time.RFC3339),
				Status:                    upr.Status,
				GlobalRoleNameList:        []string{""},
				GlobalRoleDisplayNameList: []string{""},
			}
			userBasicInfos = append(userBasicInfos, ur)
			continue

		}
		var globalRoleNameList []string
		var globalRoleDisplayNameList []string
		for i := range roles {
			role := &roles[i]
			globalRoleNameList = append(globalRoleNameList, role.Name)
			globalRoleDisplayNameList = append(globalRoleDisplayNameList, role.DisplayName)
		}
		ur := &pb.UserBasicInfo{
			UserId:                    r.ID,
			UserName:                  r.Username,
			DisplayName:               r.DisplayName,
			Phone:                     r.Phone,
			Email:                     r.Email,
			CreatedAt:                 r.CreatedAt.Format(time.RFC3339),
			Status:                    upr.Status,
			GlobalRoleNameList:        globalRoleNameList,
			GlobalRoleDisplayNameList: globalRoleDisplayNameList,
		}
		userBasicInfos = append(userBasicInfos, ur)
	}

	return userBasicInfos, nil
}
