package api

import (
	"database/sql"

	"gitlab.bjuci.io/platform-be/internal/common/types"
)

type TbUser struct {
	types.BaseModelIntID

	Username    string       `gorm:"type:varchar(63); not null"`
	DisplayName string       `gorm:"type:varchar(127)"`
	Password    string       `gorm:"type:varchar(127)"`
	Phone       string       `gorm:"type:varchar(31)"`
	Email       string       `gorm:"type:varchar(127)"`
	LastLoginAt sql.NullTime `json:"last_login_at"`
}
