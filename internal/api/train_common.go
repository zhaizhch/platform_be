// Package api provides the common API definitions and handlers for batch training jobs.
package api

import (
	"context"
	"database/sql/driver"
	"encoding/json"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/components"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
)

// ResourceIdentifier 资源标识符
type ResourceIdentifier struct {
	// 资源的唯一标识符,必填
	ID string `json:"id"`
	// 资源名,可选
	Name string `json:"name,omitempty"`
	// 资源的版本, 必填
	Rev string `json:"rev,omitempty"`
}

// Value 实现 driver.Valuer 接口，用于将 ResourceIdentifier 序列化为 JSON 存储到数据库
func (r *ResourceIdentifier) Value() (driver.Value, error) {
	if r.ID == "" && r.Name == "" && r.Rev == "" {
		return nil, nil
	}
	return json.Marshal(r)
}

// Scan 实现 sql.Scanner 接口，用于从数据库中读取 JSON 并反序列化为 ResourceIdentifier
func (r *ResourceIdentifier) Scan(value interface{}) error {
	if value == nil {
		*r = ResourceIdentifier{}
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

// ModelRevision 模型信息 从模型仓库拿到进行填充
type ModelRevision struct {
	// 模型的唯一标识符,必填
	ModelID string `json:"model_id"`
	// 模型的名称,必填
	SourceName string `json:"source_name,omitempty"`
	// 模型的状态,必填
	State string `json:"state,omitempty"`
	// 模型的存储地址,必填
	StoragePath string `json:"storage_path"`
}

// IsEmpty 检查 ModelRevision 是否为空
func (m *ModelRevision) IsEmpty() bool {
	return m.ModelID == "" && m.SourceName == "" && m.State == "" && m.StoragePath == ""
}

// Value 实现 driver.Valuer 接口，用于将 ModelRevision 序列化为 JSON 存储到数据库
func (m *ModelRevision) Value() (driver.Value, error) {
	if m.IsEmpty() {
		return nil, nil
	}
	return json.Marshal(m)
}

// Scan 实现 sql.Scanner 接口，用于从数据库中读取 JSON 并反序列化为 ModelRevision
func (m *ModelRevision) Scan(value interface{}) error {
	if value == nil {
		*m = ModelRevision{}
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

	return json.Unmarshal(bytes, m)
}

// DatasetVersion 数据集版本信息 从数据集仓库拿到进行填充
type DatasetVersion struct {
	// 数据集的唯一标识符,必填
	DatasetID string `json:"dataset_id"`
	// 数据集的存储,必填
	StoragePath string `json:"storage_path"`
	// 数据集的版本 必填
	VersionID string `json:"version_id"`
}

// Value 实现 driver.Valuer 接口，用于将 DatasetVersion 序列化为 JSON 存储到数据库
func (d *DatasetVersion) Value() (driver.Value, error) {
	if d.DatasetID == "" && d.StoragePath == "" && d.VersionID == "" {
		return nil, nil
	}
	return json.Marshal(d)
}

// Scan 实现 sql.Scanner 接口，用于从数据库中读取 JSON 并反序列化为 DatasetVersion
func (d *DatasetVersion) Scan(value interface{}) error {
	if value == nil {
		*d = DatasetVersion{}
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

// RuntimeImage 运行时镜像结构体
type RuntimeImage struct {
	// 模型的名称,必填
	Name string `json:"name"`
	// 模型的id,必填
	ID string `json:"ID"`
	// 模型的镜像,必填
	Image string `json:"image"`
	// 模型的launcher,必填
	Launcher string `json:"launcher"`
	// 环境变量 非必填
	Envs map[string]string `json:"envs,omitempty"`
	// 其他自定义参数,以map形式存储
	CondaHome string `json:"conda_home,omitempty"`
	// 其他自定义参数,以map形式存储
	CondaEnv string `json:"conda_env,omitempty"`
}

// IsEmpty 检查 RuntimeImage 是否为空
func (r *RuntimeImage) IsEmpty() bool {
	return r.Name == "" && r.ID == "" && r.Image == "" && r.Launcher == ""
}

// Value 实现 driver.Valuer 接口，用于将 RuntimeImage 序列化为 JSON 存储到数据库
func (r *RuntimeImage) Value() (driver.Value, error) {
	if r.IsEmpty() {
		return nil, nil
	}
	return json.Marshal(r)
}

// Scan 实现 sql.Scanner 接口，用于从数据库中读取 JSON 并反序列化为 RuntimeImage
func (r *RuntimeImage) Scan(value interface{}) error {
	if value == nil {
		*r = RuntimeImage{}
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

// GPUResource GPU资源结构体
type GPUResource struct {
	// GPU类型,可选
	Type string `json:"type,omitempty"`
	// Name
	Name string `json:"name,omitempty"`
	// CoreType
	CoreType string `json:"core_type,omitempty"`
	// MemoryType
	MemoryType string `json:"memory_type,omitempty"`
	// memory_unit
	MemoryUnit int32 `json:"memory_unit,omitempty"`
}

// ResourceIdentifiers 是 ResourceIdentifier 的切片类型
type ResourceIdentifiers []ResourceIdentifier

// Value 实现 driver.Valuer 接口，用于将 ResourceIdentifiers 序列化为 JSON 存储到数据库
func (r *ResourceIdentifiers) Value() (driver.Value, error) {
	if r == nil || len(*r) == 0 {
		return nil, nil
	}
	return json.Marshal(*r)
}

// Scan 实现 sql.Scanner 接口，用于从数据库中读取 JSON 并反序列化为 ResourceIdentifiers
func (r *ResourceIdentifiers) Scan(value interface{}) error {
	if value == nil {
		*r = nil
		return nil
	}

	bytes, ok := value.([]byte)
	if !ok {
		return nil
	}

	if len(bytes) == 0 {
		*r = ResourceIdentifiers{}
		return nil
	}

	// 首先尝试按切片方式解析
	if err := json.Unmarshal(bytes, r); err == nil {
		return nil
	}

	// 如果按切片解析失败，尝试按单个对象解析
	var single ResourceIdentifier
	if err := json.Unmarshal(bytes, &single); err != nil {
		// 如果两种方式都失败，则返回原始错误
		return err
	}

	// 将单个对象转换为切片
	*r = ResourceIdentifiers{single}
	return nil
}

// ResourceConfig 是 map[string]*commonpb.ComputingQuotaItem 的自定义类型
type ResourceConfig map[string]*commonpb.ComputingQuotaItem

// Value 实现 driver.Valuer 接口，用于将 ResourceConfig 序列化为 JSON 存储到数据库
func (r *ResourceConfig) Value() (driver.Value, error) {
	if r == nil || len(*r) == 0 {
		return nil, nil
	}
	return json.Marshal(*r)
}

// Scan 实现 sql.Scanner 接口，用于从数据库中读取 JSON 并反序列化为 ResourceConfig
func (r *ResourceConfig) Scan(value interface{}) error {
	if value == nil {
		*r = nil
		return nil
	}

	bytes, ok := value.([]byte)
	if !ok {
		return nil
	}

	if len(bytes) == 0 {
		*r = ResourceConfig{}
		return nil
	}

	return json.Unmarshal(bytes, r)
}

// HeaderAndPermissionCheckResult 请求头部和权限检查结果
type HeaderAndPermissionCheckResult struct {
	Context       context.Context
	Logger        *zap.SugaredLogger
	UserID        int64
	ProjectIDList types.UUIDList
	TraceID       string
	AllowManage   bool
	QueueName     string
}

const (
	// NonTerminalJobsPageSize 获取非终态任务时的页面大小
	NonTerminalJobsPageSize = 10000
	// JobSyncPageSize 同步任务状态时的页面大小
	JobSyncPageSize = 1000
)

// FailoverManagerInterface 定义故障转移管理器接口
type FailoverManagerInterface interface {
	AcquireLock(ctx context.Context, lockKey string, expiry time.Duration) (bool, error)
	SyncNonTerminalJobs(ctx context.Context) error
}

// FailoverManager 处理服务的故障转移逻辑
type FailoverManager struct {
	RedisClient *redis.Client
	Service     interface{}
	Components  components.PlatformComponents
}

// TrainCodeConfig 训练作业所使用的训练脚本和命令
type TrainCodeConfig struct {
	// 训练代码的标识符
	CodeAddress string `json:"code_address,omitempty"`
	// 启动命令
	LaunchCmd string `json:"launch_cmd,omitempty"`
	// Git分支
	Branch string `json:"branch,omitempty"`
	// 其他自定义参数,以map形式存储
	ExtraParams map[string]interface{} `json:"extra_params,omitempty"`
	// 代码来源
	CodeSource string `json:"code_source,omitempty"`
}

// Value 实现 driver.Valuer 接口，用于将 TrainCodeConfig 序列化为 JSON 存储到数据库
func (t *TrainCodeConfig) Value() (driver.Value, error) {
	// 检查是否为空值
	if t.CodeAddress == "" && t.LaunchCmd == "" && t.Branch == "" && len(t.ExtraParams) == 0 && t.CodeSource == "" {
		return nil, nil
	}
	return json.Marshal(t)
}

// Scan 实现 sql.Scanner 接口，用于从数据库中读取 JSON 并反序列化为 TrainCodeConfig
func (t *TrainCodeConfig) Scan(value interface{}) error {
	if value == nil {
		*t = TrainCodeConfig{}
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

	return json.Unmarshal(bytes, t)
}

// BaseQueryParams base parameters for querying items
type BaseQueryParams struct {
	types.Paging

	// Filtering parameters
	Name           string
	OrganizationID types.UUID
	UserID         int64
	States         []int
	IsAdmin        bool
	Priority       []string     // 训练优先级
	JobType        string       // 任务类型
	ProjectList    []types.UUID // projectID 的列表
	QueueID        types.UUID   // 队列ID
	StartTime      *time.Time   // 训练记录时间
	BeginTime      *time.Time   // 训练开始时间
}

// TrainServiceQueryParams parameters for querying trainService items
type TrainServiceQueryParams struct {
	BaseQueryParams           BaseQueryParams // BaseQueryParams contains common query parameters
	FineTuneType              []string        // 微调类型
	FineTuneParameterStrategy []string        // 微调参数策略
	TrainFramework            []string        // 训练框架
}

// WorkspaceServiceQueryParams parameters for querying workspaceService items
type WorkspaceServiceQueryParams struct {
	BaseQueryParams BaseQueryParams // BaseQueryParams contains common query parameters
	EnvType         []string        // 环境类型
	ResourceType    []string        // 资源类型
}

// WorkspaceStats 开发环境统计信息
type WorkspaceStats struct {
	Total   int64 `json:"total"`   // 总计
	Running int64 `json:"running"` // 运行中（status == Running）
	Pending int64 `json:"pending"` // 等待中（status == Pending）
	Init    int64 `json:"init"`    // 初始化（status == Init）
	Stopped int64 `json:"stopped"` // 已停止（status == Stopped）
	Other   int64 `json:"other"`   // 其他状态（除上述4种状态外的所有状态）
}

// CheckAuthParams 鉴权公共结构
type CheckAuthParams struct {
	Header         *commonpb.Header
	UserID         int64
	ProjectID      types.UUID
	ProjectIDList  types.UUIDList
	OrganizationID string
}

// TaskKeyInfo 任务密钥信息
type TaskKeyInfo struct {
	ID         string `json:"id"`
	TaskAPIKey string `json:"task_api_key"`
}
