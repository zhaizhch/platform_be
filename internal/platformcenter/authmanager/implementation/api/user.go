package api

import (
	"database/sql"
	"time"
)

type User struct {
	Id          int          `json:"id"`
	Username    string       `json:"user_name"`
	DiaplayName string       `json:"display_name"`
	Password    string       `json:"password"`
	Phone       string       `json:"phone"`
	Email       string       `json:"email"`
	CreatedAt   time.Time    `json:"created_at"`
	UpdatedAt   time.Time    `json:"updated_at"`
	DeletedAt   time.Time    `json:"deleted_at"`
	LastLoginAt sql.NullTime `json:"last_login_at"`
}
