// Package entity defines the data entities for the workspace jobs service.
package entity

import (
	"database/sql/driver"
	"encoding/json"
	"time"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	"gorm.io/datatypes"
)

// WorkspaceJobsEntity 开发环境实体（支持 Jupyter、SSH、VSCode 等）
type WorkspaceJobsEntity struct {
	types.BaseModelIntID `gorm:"embedded"` // 包含 id, create_at, update_at, delete_at

	WorkspaceID    types.UUID                `gorm:"column:workspace_id"`               // 开发环境唯一标识（UUID）
	ServingTaskID  types.UUID                `gorm:"column:serving_task_id"`            // Serving 任务 ID
	StartTime      *time.Time                `gorm:"column:start_time"`                 // 开发环境启动时间
	EndTime        *time.Time                `gorm:"column:end_time"`                   // 开发环境结束时间
	TTLHours       int32                     `gorm:"column:ttl_hours;default:48"`       // 到期释放时间，单位小时
	UserID         int64                     `gorm:"column:user_id"`                    // 用户 ID
	ProjectID      types.UUID                `gorm:"column:project_id"`                 // 工作空间标识
	OrganizationID types.UUID                `gorm:"column:organization_id"`            // 组织名称
	WorkspaceName  string                    `gorm:"column:workspace_name"`             // 开发环境名称
	Description    string                    `gorm:"column:description"`                // 开发环境描述
	EnvType        string                    `gorm:"column:env_type"`                   // 开发环境类型：jupyter, ssh, vscode 等
	DatasetsConfig api.ResourceIdentifiers   `gorm:"column:datasets_config;type:jsonb"` // 数据集配置
	ModelConfig    api.ResourceIdentifiers   `gorm:"column:model_config;type:jsonb"`    // 模型配置
	ImageConfig    api.ResourceIdentifier    `gorm:"column:image_config;type:jsonb"`    // 镜像配置
	RuntimeConfig  WorkspaceRuntimeConfig    `gorm:"column:runtime_config;type:jsonb"`  // 运行时配置
	ResourceConfig ComputingQuotaItemWrapper `gorm:"column:resource_config;type:jsonb"` // 资源配置
	NetworkConfig  WorkspaceNetworkConfig    `gorm:"column:network_config;type:jsonb"`  // 网络配置
	StorageConfig  WorkspaceStorageConfig    `gorm:"column:storage_config;type:jsonb"`  // 存储配置
	ExtraConfig    datatypes.JSON            `gorm:"column:extra_config"`               // 扩展配置
	Status         int32                     `gorm:"column:status;default:0"`           // 开发环境生命周期状态
	RunResult      RunResult                 `gorm:"column:run_result;type:jsonb"`      // 运行结果
	Msg            string                    `gorm:"column:msg"`                        // 结果消息
	Version        int32                     `gorm:"column:version;default:1"`          // 版本号
}

// TableName 表名设置
func (WorkspaceJobsEntity) TableName() string {
	return "workspace_jobs"
}

// ComputingQuotaItemWrapper 是 commonpb.ComputingQuotaItem 的包装类型，实现 SQL 扫描接口
type ComputingQuotaItemWrapper struct {
	*commonpb.ComputingQuotaItem
	// EphemeralStorageLimitGib 临时存储大小，单位：GiB
	EphemeralStorageLimitGib int32 `json:"ephemeral_storage_limit_gib,omitempty"`
}

// Value 实现 driver.Valuer 接口，用于将 ComputingQuotaItem 序列化为 JSON 存储到数据库
func (c *ComputingQuotaItemWrapper) Value() (driver.Value, error) {
	if c == nil || c.ComputingQuotaItem == nil {
		return nil, nil
	}
	// 创建一个包含额外字段的临时结构用于序列化
	type wrapperWithExtra struct {
		*commonpb.ComputingQuotaItem
		EphemeralStorageLimitGib int32 `json:"ephemeral_storage_limit_gib,omitempty"`
	}
	temp := &wrapperWithExtra{
		ComputingQuotaItem:       c.ComputingQuotaItem,
		EphemeralStorageLimitGib: c.EphemeralStorageLimitGib,
	}
	return json.Marshal(temp)
}

// Scan 实现 sql.Scanner 接口，用于从数据库中读取 JSON 并反序列化为 ComputingQuotaItem
func (c *ComputingQuotaItemWrapper) Scan(value interface{}) error {
	if value == nil {
		c.ComputingQuotaItem = nil
		c.EphemeralStorageLimitGib = 0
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

	// 如果字节数组为空，设置为 nil
	if len(bytes) == 0 {
		c.ComputingQuotaItem = nil
		c.EphemeralStorageLimitGib = 0
		return nil
	}

	// 创建一个包含额外字段的临时结构用于反序列化
	type wrapperWithExtra struct {
		*commonpb.ComputingQuotaItem
		EphemeralStorageLimitGib int32 `json:"ephemeral_storage_limit_gib,omitempty"`
	}
	temp := &wrapperWithExtra{
		ComputingQuotaItem: &commonpb.ComputingQuotaItem{},
	}
	if err := json.Unmarshal(bytes, temp); err != nil {
		return err
	}

	c.ComputingQuotaItem = temp.ComputingQuotaItem
	c.EphemeralStorageLimitGib = temp.EphemeralStorageLimitGib
	return nil
}

// WorkspaceStorageConfig 开发环境存储配置结构体
type WorkspaceStorageConfig struct {
	// 工作目录
	WorkDirectory string `json:"work_directory,omitempty"`
	// 是否启用个人存储
	EnablePersonalStorage bool `json:"enable_personal_storage,omitempty"`
}

// Value 实现 driver.Valuer 接口,用于将 WorkspaceStorageConfig 序列化为 JSON 存储到数据库
func (d *WorkspaceStorageConfig) Value() (driver.Value, error) {
	if d.WorkDirectory == "" && !d.EnablePersonalStorage {
		return nil, nil
	}
	return json.Marshal(d)
}

// Scan 实现 sql.Scanner 接口，用于从数据库中读取 JSON 并反序列化为 WorkspaceStorageConfig
func (d *WorkspaceStorageConfig) Scan(value interface{}) error {
	if value == nil {
		*d = WorkspaceStorageConfig{}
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

	return json.Unmarshal(bytes, d)
}

// WorkspaceNetworkConfig 开发环境网络配置结构体
type WorkspaceNetworkConfig struct {
	// 服务端口
	ServicePort int32 `json:"service_port,omitempty"`
}

// Value 实现 driver.Valuer 接口，用于将 WorkspaceNetworkConfig 序列化为 JSON 存储到数据库
func (d *WorkspaceNetworkConfig) Value() (driver.Value, error) {
	if d.ServicePort == 0 {
		return nil, nil
	}
	return json.Marshal(d)
}

// Scan 实现 sql.Scanner 接口，用于从数据库中读取 JSON 并反序列化为 WorkspaceNetworkConfig
func (d *WorkspaceNetworkConfig) Scan(value interface{}) error {
	if value == nil {
		*d = WorkspaceNetworkConfig{}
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

	return json.Unmarshal(bytes, d)
}

// WorkspaceRuntimeConfig 开发环境运行时配置结构体
type WorkspaceRuntimeConfig struct {
	// 环境变量，可选
	Envs map[string]string `json:"envs,omitempty"`
	// 队列 ID，可选
	QueueID types.UUID `json:"queue_id,omitempty"`
	// 优先级
	Priority string `json:"priority,omitempty"`
	// Post 启动命令
	PostCommands string `json:"post_commands,omitempty"`
	// 是否保存输出
	SaveOutput bool `json:"save_output,omitempty"`
	// 其他自定义参数，以 map 形式存储
	ExtraParams map[string]interface{} `json:"extra_params,omitempty"`
	// EnableAutoFaultTolerance 是否开启自动容错
	EnableAutoFaultTolerance bool `json:"enable_auto_fault_tolerance,omitempty"`
}

// Value 实现 driver.Valuer 接口，用于将 WorkspaceRuntimeConfig 序列化为 JSON 存储到数据库
func (d *WorkspaceRuntimeConfig) Value() (driver.Value, error) {
	if len(d.Envs) == 0 && d.QueueID.String() == "" && d.Priority == "" &&
		d.PostCommands == "" &&
		!d.SaveOutput && len(d.ExtraParams) == 0 && !d.EnableAutoFaultTolerance {
		return nil, nil
	}
	return json.Marshal(d)
}

// Scan 实现 sql.Scanner 接口，用于从数据库中读取 JSON 并反序列化为 WorkspaceRuntimeConfig
func (d *WorkspaceRuntimeConfig) Scan(value interface{}) error {
	if value == nil {
		*d = WorkspaceRuntimeConfig{}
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

	return json.Unmarshal(bytes, d)
}

// AccessInfo 访问信息结构体
type AccessInfo struct {
	// 访问 URL（Jupyter/VSCode 等 Web 环境）
	URL string `json:"url,omitempty"`
	// SSH 连接串（SSH 环境）
	SSHConnectionString string `json:"ssh_connection_string,omitempty"`
	// SSH 主机地址
	SSHHost string `json:"ssh_host,omitempty"`
	// SSH 端口
	SSHPort int `json:"ssh_port,omitempty"`
	// SSH 用户名
	SSHUser string `json:"ssh_user,omitempty"`
	// 协议类型：http, https, ssh
	Protocol string `json:"protocol,omitempty"`
	// 端口号
	Port int `json:"port,omitempty"`
	// 其他访问相关信息
	ExtraInfo map[string]interface{} `json:"extra_info,omitempty"`
}

// isEmpty 检查 AccessInfo 是否为空
func (a *AccessInfo) isEmpty() bool {
	return a.URL == "" && a.SSHConnectionString == "" && a.SSHHost == "" &&
		a.SSHPort == 0 && a.SSHUser == "" && a.Protocol == "" &&
		a.Port == 0 && len(a.ExtraInfo) == 0
}

// Value 实现 driver.Valuer 接口，用于将 AccessInfo 序列化为 JSON 存储到数据库
func (a *AccessInfo) Value() (driver.Value, error) {
	if a.isEmpty() {
		return nil, nil
	}
	return json.Marshal(a)
}

// Scan 实现 sql.Scanner 接口，用于从数据库中读取 JSON 并反序列化为 AccessInfo
func (a *AccessInfo) Scan(value interface{}) error {
	if value == nil {
		*a = AccessInfo{}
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

	return json.Unmarshal(bytes, a)
}

// RunResult 运行结果配置结构体
type RunResult struct {
	// 结果存储位置，可选
	Location string `json:"location,omitempty"`
	// 输出链接（Notebook、日志等）
	OutputLinks []string `json:"output_links,omitempty"`
	// 日志链接
	LogLink string `json:"log_link,omitempty"`
	// 执行统计
	ExecutionStats map[string]interface{} `json:"execution_stats,omitempty"`
	// RuntimeInfo 运行时信息，可选
	RuntimeInfo api.RuntimeImage `json:"runtime_info,omitempty"`
	// StorageTokenInfo 存储凭证，可选
	StorageTokenInfo api.TaskKeyInfo `json:"storage_token_info,omitempty"`
}

// isEmpty 检查 RunResult 是否为空
func (r *RunResult) isEmpty() bool {
	return r.Location == "" && len(r.OutputLinks) == 0 && r.LogLink == "" &&
		len(r.ExecutionStats) == 0 && r.RuntimeInfo.IsEmpty() && r.StorageTokenInfo.ID == ""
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
