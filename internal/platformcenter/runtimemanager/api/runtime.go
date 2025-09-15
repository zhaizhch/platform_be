// Package api provides the runtime manager API.
package api

import (
	"gitlab.bjuci.io/platform-be/internal/common/types"

	"gorm.io/datatypes"
)

// RuntimePO 运行时定义持久化对象
type RuntimePO struct {
	types.BaseModel // 基础模型，包含ID、创建/更新时间等

	Name        string         `gorm:"column:name;type:varchar(255);not null;size:255"         json:"name"`         // 运行时定义名称
	DisplayName string         `gorm:"column:display_name;type:varchar(255);not null;size:255" json:"display_name"` // 运行时显示名称
	Description string         `gorm:"column:description;type:varchar(1000);size:1000"         json:"description"`  // 运行时描述信息
	RuntimeType string         `gorm:"column:runtime_type;type:varchar(100);not null"          json:"runtime_type"` // 运行时类型
	Author      string         `gorm:"column:author;type:varchar(100)"                         json:"author"`       // 创建者
	Builtin     bool           `gorm:"column:builtin;default:false"                            json:"builtin"`      // 是否内置
	Deprecated  bool           `gorm:"column:deprecated;default:false"                         json:"deprecated"`   // 是否已弃用
	ProjectID   string         `gorm:"column:project_id;type:varchar(36);index"                json:"project_id"`   // 项目ID
	Tags        datatypes.JSON `gorm:"column:tags;type:json"                                   json:"tags"`         // 运行时Tag（JSON 格式）
	Definition  datatypes.JSON `gorm:"column:definition;type:json"                             json:"definition"`   // 运行时详细定义（JSON 格式）
}

// TableName 设置表名
func (RuntimePO) TableName() string {
	return "runtime_definitions"
}
