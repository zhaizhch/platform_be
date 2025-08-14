package api

import (
	"database/sql"

	"gitlab.bjuci.io/platform-be/internal/common/types"
)

type User struct {
	types.BaseModelIntID

	Username    string       `gorm:"type:varchar(63);not null;unique" json:"username"`
	DisplayName string       `gorm:"type:varchar(127)" json:"displayName"`
	Password    string       `gorm:"type:char(60);column:password_hash" json:"-"`
	Phone       string       `gorm:"type:varchar(31)" json:"phone"`
	Email       string       `gorm:"type:varchar(255);not null;unique" json:"email"`
	LastLoginAt sql.NullTime `json:"lastLoginAt"`
}

type Role struct {
	types.BaseModelIntID

	Name        string `gorm:"type:varchar(63);not null;unique" json:"name"`
	DisplayName string `gorm:"type:varchar(127);not null" json:"displayName"`
	RoleType    string `gorm:"type:varchar(31);not null" json:"roleType"`
	Description string `gorm:"type:text" json:"description"`
}
