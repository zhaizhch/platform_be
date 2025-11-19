// Package dbmodel the package of iam db layer operations
package dbmodel

import (
	apicommon "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/api"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/authmanager"

	"gorm.io/gorm"
)

// IAMDB IAM DB interface
type IAMDB interface {
	// GetUser get user info
	GetUser(db *gorm.DB, username string) (*api.User, error)
	GetUserStatus(db *gorm.DB, userID int64) (string, error)
	UserListByIDs(db *gorm.DB, userIDs []int64, skipDeletedUsers bool) (
		users []*apicommon.SimplifiedUserInfo, err error)
	GetUserList(db *gorm.DB, queryParam *api.UserQuery) ([]*api.User, int64, error)
	GetUserGlobalRolesAndStatus(db *gorm.DB, users []*api.User) ([]*pb.UserBasicInfo, error)
	GetAllUsersWithRoles(db *gorm.DB) ([]*api.UserDetailResponse, error)

	GetRoleList(db *gorm.DB, queryParam *api.RoleQuery) ([]*api.Role, int64, error)
	GetUserRoleList(
		db *gorm.DB,
		userID int64,
		peerType string,
		peerID types.UUID,
	) ([]int64, error)
	GetUserRoleListWithoutScope(db *gorm.DB, userID int64) ([]int64, error)
	GetPermissionList(db *gorm.DB, queryParam *api.PermissionQuery) (permissions []*api.Permission, err error)
	GetRolePermissions(db *gorm.DB, roleID int64) ([]int64, error)
}

type iamDB struct{}

// NewIAMDB new IAMDB
func NewIAMDB() IAMDB {
	return &iamDB{}
}
