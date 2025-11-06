package api

import (
	"database/sql"

	"gitlab.bjuci.io/platform-be/internal/common/types"
)

// User the struct for users table
type User struct {
	types.BaseModelIntID

	Username     string       `gorm:"type:varchar(63);not null;unique"   json:"username"`
	DisplayName  string       `gorm:"type:varchar(127)"                  json:"displayName"`
	Password     string       `gorm:"type:char(60);column:password_hash" json:"-"`
	Phone        string       `gorm:"type:varchar(31)"                   json:"phone"`
	Email        string       `gorm:"type:varchar(255);not null;unique"  json:"email"`
	FirstLoginAt sql.NullTime `                                          json:"firstLoginAt"`
}

// Role the struct for roles table
type Role struct {
	types.BaseModelIntID

	Name        string `gorm:"type:varchar(63);not null;unique" json:"name"`
	DisplayName string `gorm:"type:varchar(127);not null"       json:"displayName"`
	RoleType    string `gorm:"type:varchar(31);not null"        json:"roleType"`
	Description string `gorm:"type:text"                        json:"description"`
}

// Permission the struct for permissions table
type Permission struct {
	types.BaseModelIntID

	Name        string `gorm:"type:varchar(63);not null;unique" json:"name"`
	DisplayName string `gorm:"type:varchar(127);not null"       json:"displayName"`
	Description string `gorm:"type:text"                        json:"description"`
}

// RolePermission the struct for role_permissions table
type RolePermission struct {
	types.BaseModelIntID
	RoleID       int64 `gorm:"uniqueIndex:idx_user_role_permission_unique;not null" json:"roleId"`
	PermissionID int64 `gorm:"uniqueIndex:idx_user_role_permission_unique;not null" json:"permissionId"`
}
