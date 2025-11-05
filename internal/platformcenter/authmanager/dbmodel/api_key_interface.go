package dbmodel

import (
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/api"

	"gorm.io/gorm"
)

// APIKeyInterface 定义了apikey相关的数据库操作接口
type APIKeyInterface interface {
	// apikey表相关操作接口
	InsertAPIKey(*gorm.DB, *api.APIKey) error
	SelectAPIKey(*gorm.DB, types.UUID) (*api.APIKey, error)
	ListAPIKeys(*gorm.DB, int64, types.Paging) (int64, []*api.APIKey, error)
	DeleteAPIKey(*gorm.DB, types.UUID) error
	UpdAPIKey(*gorm.DB, types.UUID, *api.APIKey) error

	// Task Apikey表相关操作接口
	InsertOrUpdTaskKey(*gorm.DB, *api.TaskAPIKey) error
	SelectTaskKey(*gorm.DB, types.UUID) (*api.TaskAPIKey, error)
	DeleteTaskKey(*gorm.DB, types.UUID) error
}
