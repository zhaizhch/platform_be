package api

import (
	"gitlab.bjuci.io/platform-be/internal/common/types"
)

// InferServicePO 表示在线推理服务资产的持久化对象
// 对应数据库表 infer_serving_services
type InferServicePO struct {
	types.BaseModel // 基础模型，包含ID、创建/更新时间等

	Name           string     `gorm:"column:name"`                  // 服务名称
	InferServingID types.UUID `gorm:"column:infer_serving_id"`      // 关联的推理服务ID
	ScopeType      int32      `gorm:"column:scope_type"`            // 作用域类型
	OrganizationID types.UUID `gorm:"column:organization_id"`       // 所属组织ID
	ProjectID      types.UUID `gorm:"column:project_id"`            // 所属项目ID
	OwnerID        int64      `gorm:"column:owner_id"`              // 所属用户ID
	State          int32      `gorm:"column:state"`                 // 服务状态
	CreatorID      int64      `gorm:"column:creator_id"`            // 创建者用户ID
	ModelInfo      *ModelInfo `gorm:"column:model_info;type:jsonb"` // 模型信息（JSON 格式）
	Description    *string    `gorm:"column:description;type:text"` // 服务描述
	// 从infer_serving_instances表关联查询获取，仅查询时使用，写入时忽略
	HealthStatus int32  `gorm:"column:health_status;<-:false"` // 健康状态（可读不可写）
	EndpointURL  string `gorm:"column:endpoint_url;<-:false"`  // 推理服务的实际访问端点URL（可读不可写）
	Protocol     string `gorm:"column:protocol;<-:false"`      // 推理协议类型（可读不可写）
}

// TableName 数据库表名
func (q *InferServicePO) TableName() string {
	return "infer_serving_services"
}
