package api

import (
	"database/sql"

	"gitlab.bjuci.io/platform-be/internal/common/types"
)

type User struct {
	types.BaseModelIntID

	Username    string       `gorm:"type:varchar(127); not null"`
	DisplayName string       `gorm:"type:varchar(255)"`
	Password    string       `gorm:"type:char(60);column:password_hash"`
	Phone       string       `gorm:"type:varchar(31)"`
	Email       string       `gorm:"type:varchar(255)"`
	LastLoginAt sql.NullTime `json:"last_login_at"`
}
