package api

import (
	"gitlab.bjuci.io/platform-be/internal/common/types"
)

// APIKey APIKey表，记录系统中用户的API Key
type APIKey struct { //nolint // api.APIKey stutters
	types.BaseModel
	UserName    string `gorm:"column:user_name"    json:"user_name"`
	UserID      int64  `gorm:"column:user_id"      json:"user_id"`
	Description string `gorm:"column:description"  json:"description"`
	Key         string `gorm:"column:key"          json:"key"`
	Iv          string `gorm:"column:iv"           json:"iv"`
	ExpireTime  int64  `gorm:"column:expire_time"  json:"expire_time"`
	ValidPeriod string `gorm:"column:valid_period" json:"valid_period"`
}

// TableName APIKey对应表名为tb_apikey
func (APIKey) TableName() string {
	return "tb_apikey"
}

// TaskAPIKey 表，记录系统中为Task生成的API Key
type TaskAPIKey struct {
	types.BaseModel
	KeyID      types.UUID `gorm:"column:key_id"      json:"key_id"`
	UserName   string     `gorm:"column:user_name"   json:"user_name"`
	UserID     int64      `gorm:"column:user_id"     json:"user_id"`
	Key        string     `gorm:"column:key"         json:"key"`
	Iv         string     `gorm:"column:iv"          json:"iv"`
	ExpireTime int64      `gorm:"column:expire_time" json:"expire_time"`
}

// TableName APIKey对应表名为tb_taskapikey
func (TaskAPIKey) TableName() string {
	return "tb_taskapikey"
}
