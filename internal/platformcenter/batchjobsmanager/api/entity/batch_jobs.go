// Package entity defines the data entities for the batch jobs service.
package entity

import (
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/batchjobsmanager/api/data"

	"gorm.io/datatypes"
)

// BatchJobsEntity 批量任务
type BatchJobsEntity struct {
	types.BaseModelIntID `gorm:"embedded"` // 包含 id, create_at, update_at, delete_at

	JobID           types.UUID           `gorm:"column:job_id"`          // 任务ID
	StartTime       *time.Time           `gorm:"column:start_time"`      // 任务开始时间
	EndTime         *time.Time           `gorm:"column:end_time"`        // 任务结束时间
	UserID          int64                `gorm:"column:user_id"`         // 用户ID
	ProjectID       types.UUID           `gorm:"column:project_id"`      // 工作空间标识
	OrganizationID  types.UUID           `gorm:"column:organization_id"` // 组织名称
	JobName         string               `gorm:"column:job_name"`        // 任务名称
	Description     string               `gorm:"column:description"`     // 作业描述
	JobType         string               `gorm:"column:job_type"`        // 任务类型
	PathConfig      datatypes.JSON       `gorm:"column:path_config"`     // 路径配置
	DatasetsConfig  datatypes.JSON       `gorm:"column:datasets_config"` // 数据集配置
	ModelConfig     datatypes.JSON       `gorm:"column:model_config"`    // 模型信息
	ImageConfig     datatypes.JSON       `gorm:"column:image_config"`    // 镜像信息
	RuntimeConfig   datatypes.JSON       `gorm:"column:runtime_config"`  // 运行时信息
	ResourceConfig  datatypes.JSON       `gorm:"column:resource_config"` // 资源配置
	ExtraConfig     datatypes.JSON       `gorm:"column:extra_config"`    // 其他配置
	Status          int32                `gorm:"column:status"`          // 状态
	RunResult       datatypes.JSON       `gorm:"column:run_result"`      // 运行结果
	RunResultConfig data.RunResultConfig `gorm:"-"`                      // 训练结果配置 (不存数据库)
	Version         int32                `gorm:"column:version"`         // 版本
	Msg             string               `gorm:"column:msg"`             // 结果消息
}

// TableName 表名设置
func (BatchJobsEntity) TableName() string {
	return "batch_jobs"
}
