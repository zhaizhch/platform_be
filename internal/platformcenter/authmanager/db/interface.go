package db

import (
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/api"

	"gorm.io/gorm"
)

// IAMDB IAM DB interface
type IAMDB interface {
	// GetUser get user info
	GetUser(db *gorm.DB, username string) (*api.User, error)
	// CreateUser add user
	CreateUser(db *gorm.DB, user *api.User) error

	GetRoleList(db *gorm.DB, queryParam *api.RoleQuery) ([]*api.Role, int64, error)
}

type iamDB struct{}

// NewIAMDB new IAMDB
func NewIAMDB() IAMDB {
	return &iamDB{}
}
