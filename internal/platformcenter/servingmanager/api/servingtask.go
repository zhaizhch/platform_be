package api

import (
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"

	"gorm.io/datatypes"
)

// ServingTaskPO 表示推理服务任务的持久化对象
// 包含服务的基本信息、资源配置、状态等
type ServingTaskPO struct {
	types.BaseModel // 基础模型，包含ID、创建/更新时间等

	Name            string         `gorm:"column:name" json:"name"`                         // 服务名称，显示给用户
	Version         string         `gorm:"column:version" json:"version"`                   // 服务版本号，如"v1"
	OrganizationID  types.UUID     `gorm:"column:organization_id" json:"organization_id"`   // 组织ID
	ProjectID       types.UUID     `gorm:"column:project_id" json:"project_id"`             // 项目ID
	CreatorID       int64          `gorm:"column:creator_id" json:"creator_id"`             // 创建者用户ID
	State           int            `gorm:"column:state" json:"state"`                       // 服务状态
	JobID           types.UUID     `gorm:"column:job_id" json:"job_id"`                     // 关联的Job ID
	DesiredReplicas int            `gorm:"column:desired_replicas" json:"desired_replicas"` // 期望副本数
	StartedAt       time.Time      `gorm:"column:started_at" json:"started_at"`             // 服务启动时间
	StoppedAt       time.Time      `gorm:"column:stopped_at" json:"stopped_at"`             // 服务停止时间
	DeployMode      int            `gorm:"column:deploy_mode" json:"deploy_mode"`           // 部署模式
	ModelInfo       datatypes.JSON `gorm:"column:model_info" json:"model_info"`             // 模型信息（JSON 格式）
	Resources       datatypes.JSON `gorm:"column:resources" json:"resources"`               // 资源配置（JSON 格式）
	ServiceConfig   datatypes.JSON `gorm:"column:service_config" json:"service_config"`     // 服务配置（JSON 格式）
	OngoingStatus   int            `gorm:"column:ongoing_status" json:"ongoing_status"`     // 运行中状态
	DataPlaneInfo   datatypes.JSON `gorm:"column:dataplane_info" json:"dataplane_info"`     // 数据面信息（JSON 格式）
	LastReplicas    datatypes.JSON `gorm:"column:last_replicas" json:"last_replicas"`       // 上一次副本信息（JSON 格式）
	Description     string         `gorm:"column:description" json:"description"`           // 服务描述
	Epoch           int            `gorm:"column:epoch" json:"epoch"`                       // 纪元号
}

func (q *ServingTaskPO) TableName() string {
	return "infer_serving"
}
