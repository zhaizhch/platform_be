package db

import (
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/api"

	"gorm.io/gorm"
)

// IAM DB interface
type IAMDB interface {
	// get user info
	GetUser(db *gorm.DB, username string) (*api.TbUser, error)
	// add user
	CreateUser(db *gorm.DB, user *api.TbUser) error
}

type iamDB struct{}

func New() IAMDB {
	return &iamDB{}
}
