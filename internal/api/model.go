package api

import (
	"gitlab.bjuci.io/platform-be/internal/common/types"
)

// ModelUnit 模型单元结构体，用于表示模型或版本的基本信息
type ModelUnit struct {
	Type string     `json:"type"` // "model" 或 "revision"
	ID   types.UUID `json:"id"`   // 模型或版本的UUID
}

// ModelUnitInfo 模型单元详细信息
type ModelUnitInfo struct {
	Type string     `json:"type"` // "model" 或 "revision"
	ID   types.UUID `json:"id"`   // 模型或版本的UUID
	Name string     `json:"name"` // 模型或版本的名称
}
