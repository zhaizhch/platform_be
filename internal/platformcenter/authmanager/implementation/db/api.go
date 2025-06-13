package db

import (
	"database/sql"
	"time"

	"gorm.io/gorm"
)

type TbUser struct {
	Id          int            `gorm:"primaryKey;autoIncrement"`
	Username    string         `gorm:"type:varchar(63); not null"`
	DisplayName string         `gorm:"type:varchar(127)"`
	Password    string         `gorm:"type:varchar(127)"`
	Phone       string         `gorm:"type:varchar(31)"`
	Email       string         `gorm:"type:varchar(127)"`
	CreatedAt   time.Time      `json:"created_at"`
	UpdatedAt   time.Time      `json:"updated_at"`
	DeletedAt   gorm.DeletedAt `json:"deleted_at"`
	LastLoginAt sql.NullTime   `json:"last_login_at"`
}
