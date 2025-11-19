// Package dbmodel provides database models and interfaces for auth module.
package dbmodel

import (
	"errors"

	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/api"

	"gorm.io/gorm"
)

// AuthDBModel defines the interface for user database operations.
type AuthDBModel interface {
	CreateUser(db *gorm.DB, user *api.User, RoleIDList []int64) error
	UpdateUserGlobalRole(db *gorm.DB, userID int64, RoleIDList []int64) error
	UpdateUser(db *gorm.DB, userID int64, colNames []UserColumn, colValues []interface{}) error
	DeleteUser(db *gorm.DB, userID int64) error
	CheckUserStatus(db *gorm.DB, userID int64) (string, error)
}

// ErrOperationConstraintFailed fails due to unsatisfied operation constraints
var ErrOperationConstraintFailed = errors.New("operation failed")

type authDBModel struct{}

// NewAuthDBModel creates a new instance of AuthDBModel.
func NewAuthDBModel() AuthDBModel {
	return &authDBModel{}
}

// UserColumn represents a column name in the users database table.
type UserColumn string

// User column constants for database operations.
const (
	Username    UserColumn = "username"
	DisplayName UserColumn = "display_name"
	Password    UserColumn = "password_hash"
	Phone       UserColumn = "phone"
	Email       UserColumn = "email"
	Status      UserColumn = "status"
)
