package service

import (
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/api"
	iamapi "gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/api"
	iamdb "gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/db"

	"gorm.io/gorm"
)

// IAMService interface
type IAMService interface {
	// CheckUserPass check user's password and return user's info if succeed
	CheckUserPass(username, password string) (*api.TbUser, *iamapi.AuthErr)
}

type iamService struct {
	DB    *gorm.DB
	IAMDB iamdb.IAMDB
}

// Initialize func
func New(db *gorm.DB) IAMService {
	return &iamService{
		DB:    db,
		IAMDB: iamdb.New(),
	}
}
