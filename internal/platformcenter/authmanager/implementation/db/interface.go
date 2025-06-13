package db

import (
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/implementation/api"
	"gorm.io/gorm"
)

// IAM DB interface
type IAMDB interface {
	// get user info
	GetUser(db *gorm.DB, username string) (*TbUser, error)
	// add user
	CreateUser(db *gorm.DB, user *api.User) (*TbUser, error)
}

type iamDB struct{}

func New() IAMDB {
	return &iamDB{}
}
