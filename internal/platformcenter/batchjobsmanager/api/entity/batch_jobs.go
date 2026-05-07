// Package entity defines the data entities for the batch jobs service.
package entity

import (
	"database/sql/driver"
	"encoding/json"
	"time"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"

	"gorm.io/datatypes"
)

// BatchJobsEntity 批量任务
type BatchJobsEntity struct {
	types.BaseModelIntID `gorm:"embedded"` // 包含 id, create_at, update_at, delete_at

	JobID          types.UUID              `gorm:"column:job_id"`                    // 任务ID
	StartTime      *time.Time              `gorm:"column:start_time"`                // 任务开始时间
	EndTime        *time.Time              `gorm:"column:end_time"`                  // 任务结束时间
	UserID         int64                   `gorm:"column:user_id"`                   // 用户ID
	ProjectID      types.UUID              `gorm:"column:project_id"`                // 工作空间标识
	OrganizationID types.UUID              `gorm:"column:organization_id"`           // 组织名称
	JobName        string                  `gorm:"column:job_name"`                  // 任务名称
	Description    string                  `gorm:"column:description"`               // 作业描述
	JobType        string                  `gorm:"column:job_type"`                  // 任务类型
	DatasetsConfig api.ResourceIdentifiers `gorm:"column:datasets_config;type:json"` // 数据集配置
	ModelConfig    api.ResourceIdentifiers `gorm:"column:model_config;type:json"`    // 模型信息
	ImageConfig    api.ResourceIdentifier  `gorm:"column:image_config;type:json"`    // 镜像信息
	RuntimeConfig  BatchRuntimeConfig      `gorm:"column:runtime_config;type:json"`  // 运行时信息
	ResourceConfig api.ResourceConfig      `gorm:"column:resource_config;type:json"` // 资源配置
	ExtraConfig    datatypes.JSON          `gorm:"column:extra_config"`              // 其他配置
	JobCode        api.TrainCodeConfig     `gorm:"column:job_code;type:json"`        // 训练脚本和命令
	Status         int32                   `gorm:"column:status"`                    // 状态
	RunResult      RunResult               `gorm:"column:run_result;type:json"`      // 运行结果
	Version        int32                   `gorm:"column:version"`                   // 版本
	Msg            string                  `gorm:"column:msg"`                       // 结果消息
}

// TableName 表名设置
func (BatchJobsEntity) TableName() string {
	return "batch_jobs"
}

// BatchRuntimeConfig 运行时配置结构体
type BatchRuntimeConfig struct {
	// 环境变量,可选
	Envs map[string]string `json:"envs,omitempty"`
	// 队列ID,必填
	QueueID types.UUID `json:"queue_id,omitempty"`
	// 优先级
	Priority string `json:"priority,omitempty"`
	// 专家模式
	ExpertMode bool `json:"expert_mode"`
	// 数据输入类型
	InputDataType string `json:"input_data_type"`
	// 系统提示
	SystemPrompt string `json:"system_prompt"`
	// 用户提示
	UserPrompt string `json:"user_prompt"`
	// 其他自定义参数,以map形式存储
	ExtraParams map[string]interface{} `json:"extra_params,omitempty"`
	// EnableAutoFaultTolerance 是否开启自动容错
	EnableAutoFaultTolerance bool `json:"enable_auto_fault_tolerance,omitempty"`
}

// Value 实现 driver.Valuer 接口，用于将 BatchRuntimeConfig 序列化为 JSON 存储到数据库
func (b *BatchRuntimeConfig) Value() (driver.Value, error) {
	if len(b.Envs) == 0 && b.QueueID.String() == "" && b.Priority == "" && !b.EnableAutoFaultTolerance {
		return nil, nil
	}
	return json.Marshal(b)
}

// Scan 实现 sql.Scanner 接口，用于从数据库中读取 JSON 并反序列化为 BatchRuntimeConfig
func (b *BatchRuntimeConfig) Scan(value interface{}) error {
	if value == nil {
		*b = BatchRuntimeConfig{}
		return nil
	}

	var bytes []byte
	switch v := value.(type) {
	case []byte:
		bytes = v
	case string:
		bytes = []byte(v)
	default:
		return nil
	}

	return json.Unmarshal(bytes, b)
}

// RunResult 运行结果配置结构体
type RunResult struct {
	// 结果存储位置,必填
	Location string `json:"location,omitempty"`
	// 模型版本信息,训练任务中可选，支持多个模型
	ModelRevisions []api.ModelRevision `json:"model_revisions,omitempty"`
	// 单个模型版本信息，为了向后兼容保留
	ModelRevision api.ModelRevision `json:"model_revision,omitempty"`
	// 数据集版本信息,必填
	DatasetVersionInfo []api.DatasetVersion `json:"dataset_version_info,omitempty"`
	// RuntimeInfo 运行时信息,必填
	RuntimeInfo api.RuntimeImage `json:"runtime_info,omitempty"`
	// 训练生成的yaml
	Yaml interface{} `json:"yaml,omitempty"`
	// StorageTokenInfo 存储凭证,可选
	StorageTokenInfo api.TaskKeyInfo `json:"storage_token_info,omitempty"`
}

// isEmpty 检查 RunResult 是否为空
func (r *RunResult) isEmpty() bool {
	return r.Location == "" && len(r.ModelRevisions) == 0 &&
		r.ModelRevision.IsEmpty() && len(r.DatasetVersionInfo) == 0 &&
		r.RuntimeInfo.IsEmpty() && r.Yaml == nil
}

// Value 实现 driver.Valuer 接口，用于将 RunResult 序列化为 JSON 存储到数据库
func (r *RunResult) Value() (driver.Value, error) {
	if r.isEmpty() {
		return nil, nil
	}
	return json.Marshal(r)
}

// Scan 实现 sql.Scanner 接口，用于从数据库中读取 JSON 并反序列化为 RunResult
func (r *RunResult) Scan(value interface{}) error {
	if value == nil {
		*r = RunResult{}
		return nil
	}

	var bytes []byte
	switch v := value.(type) {
	case []byte:
		bytes = v
	case string:
		bytes = []byte(v)
	default:
		return nil
	}

	return json.Unmarshal(bytes, r)
}
