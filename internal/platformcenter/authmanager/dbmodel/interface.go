// Package dbmodel the package of iam db layer operations
package dbmodel

import (
	apicommon "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/api"

	"gorm.io/gorm"
)

// IAMDB IAM DB interface
type IAMDB interface {
	// GetUser get user info
	GetUser(db *gorm.DB, username string) (*api.User, error)
	// GetUserByID get user info by ids
	GetUsersByID(db *gorm.DB, ids []int64) ([]*api.User, error)
	// CreateUser add user
	CreateUser(db *gorm.DB, user *api.User) error
	UserListByIDs(db *gorm.DB, userIDs []int64, skipDeletedUsers bool) (
		users []*apicommon.SimplifiedUserInfo, err error)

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
