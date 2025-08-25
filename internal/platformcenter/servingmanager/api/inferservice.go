package api

import (
	"gitlab.bjuci.io/platform-be/internal/common/types"
)

// InferServicePO 表示在线推理服务资产的持久化对象
// 对应数据库表 infer_serving_services
type InferServicePO struct {
	types.BaseModel // 基础模型，包含ID、创建/更新时间等

	Name           string     `gorm:"column:name" json:"name"`                         // 服务名称
	InferServingID types.UUID `gorm:"column:infer_serving_id" json:"infer_serving_id"` // 关联的推理服务ID
	ScopeType      int32      `gorm:"column:scope_type" json:"scope_type"`             // 作用域类型
	ScopeID        string     `gorm:"column:scope_id" json:"scope_id"`                 // 作用域ID（可为UUID或用户ID）
	State          int32      `gorm:"column:state" json:"state"`                       // 服务状态
	CreatorID      int64      `gorm:"column:creator_id" json:"creator_id"`             // 创建者用户ID
	Description    string     `gorm:"column:description" json:"description"`           // 服务描述
}

func (q *InferServicePO) TableName() string {
	return "infer_serving_services"
}

// InferService 发布推理服务的对象
type InferService struct {
	InferServicePO

	ModelInfo *ModelInfo
}
