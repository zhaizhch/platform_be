// Package api provide common struct and types for serving manager
package api

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	commonapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
)

// JSON常量定义
const (
	// JSONNull 表示JSON null值，用于数据库scan/value操作中的零值表示
	JSONNull = "null"
)

// ServingTaskPO 表示推理服务任务的持久化对象
// 包含服务的基本信息、资源配置、状态等
type ServingTaskPO struct {
	ServingTaskInfo `gorm:"embedded"`

	Description   string                 `gorm:"column:description"               json:"description"`              // 服务描述
	Resources     *ServingResourceDemand `gorm:"column:resources;type:jsonb"      json:"resources,omitempty"`      // 资源配置（JSON 格式）
	ServingConfig *ServingConfig         `gorm:"column:serving_config;type:jsonb" json:"serving_config,omitempty"` // 服务配置（JSON 格式）
	LastReplicas  *ServingScaleInfo      `gorm:"column:last_replicas;type:jsonb"  json:"last_replicas,omitempty"`  // 上一次副本配置信息（JSON 格式）
	Epoch         int32                  `gorm:"column:epoch"                     json:"epoch"`                    // 纪元号

	// 运行时实例信息（通过关联查询获取，不直接存储在infer_serving表中）
	RuntimeInstance *ServingInstancePO `gorm:"foreignKey:InferServingID;references:ID" json:"runtime_instance,omitempty"`
}

// TableName 数据库表名
func (s *ServingTaskPO) TableName() string {
	return "infer_serving"
}

// EnableAutoFaultToleranceEffective 自动容错开关：优先 serving_config JSON，否则使用列表查询派生列。
func (s *ServingTaskPO) EnableAutoFaultToleranceEffective() bool {
	if s == nil {
		return false
	}
	if s.ServingConfig != nil {
		return s.ServingConfig.EnableAutoFaultTolerance
	}
	return s.EnableAutoFaultTolerance
}

// String returns a readable string representation of ServingTaskPO, excluding nil and zero values
func (s *ServingTaskPO) String() string {
	if s == nil {
		return "<nil>"
	}

	// 使用fmt.Sprintf的%+v格式，但过滤掉明显的零值
	result := fmt.Sprintf("ServingTaskPO{ID:%s, Name:%s", s.ID.String(), s.Name)
	result += fmt.Sprintf(", State:%d", s.State)
	result += fmt.Sprintf(", DeployMode:%d", s.DeployMode)

	result += fmt.Sprintf(", DesiredReplicas:%d", s.DesiredReplicas)
	result += fmt.Sprintf(", CreatorID:%d", s.CreatorID)

	result += fmt.Sprintf(", OrgID:%s", s.OrganizationID.String())
	result += fmt.Sprintf(", ProjectID:%s", s.ProjectID.String())

	if !s.JobID.IsEmpty() {
		result += fmt.Sprintf(", JobID:%s", s.JobID.String())
	}
	if s.Epoch != 0 {
		result += fmt.Sprintf(", Epoch:%d", s.Epoch)
	}
	if s.Description != "" {
		result += fmt.Sprintf(", Description:%s", s.Description)
	}

	// 显示内嵌对象，但只显示非nil的
	if s.ModelInfo != nil {
		result += fmt.Sprintf(", ModelInfo:%+v", s.ModelInfo)
	}
	if s.Resources != nil {
		result += fmt.Sprintf(", Resources:%+v", s.Resources)
	}
	if s.ServingConfig != nil {
		result += fmt.Sprintf(", ServingConfig:%+v", s.ServingConfig)
	}
	if s.LastReplicas != nil {
		result += fmt.Sprintf(", LastReplicas:%+v", s.LastReplicas)
	}
	if s.RuntimeInstance != nil {
		result += fmt.Sprintf(", RuntimeInstance:%+v", s.RuntimeInstance)
	}

	result += "}"
	return result
}

// ServingInstancePO 表示推理服务运行时实例的持久化对象
// 对应数据库表 infer_serving_instances，记录任务启动后的运行时动态信息
type ServingInstancePO struct {
	types.BaseModel // 基础模型，包含ID、创建/更新时间等

	// 基础关联信息
	InferServingID types.UUID `gorm:"column:infer_serving_id" json:"infer_serving_id"` // 关联的推理任务ID，外键到infer_serving表
	Name           string     `gorm:"column:name"             json:"name"`             // 实例名称（vLLM实例，用于served model name）

	// 运行时副本信息（动态变化）
	ActualReplicas        int32 `gorm:"column:actual_replicas"         json:"actual_replicas"`         // 当前实际运行的实例总数
	ActualPrefillReplicas int32 `gorm:"column:actual_prefill_replicas" json:"actual_prefill_replicas"` // 当前实际运行的P（Prefill）实例数
	ActualDecoderReplicas int32 `gorm:"column:actual_decoder_replicas" json:"actual_decoder_replicas"` // 当前实际运行的D（Decoder）实例数

	// 运行状态信息（动态变化）
	InstanceState string `gorm:"column:instance_state" json:"instance_state"` // 从JM收到的状态
	HealthStatus  int32  `gorm:"column:health_status"  json:"health_status"`  // 健康状态：0=未知，1=健康，2=不健康，3=降级
	StateReason   string `gorm:"column:state_reason"   json:"state_reason"`   // 状态变更的详细原因或错误信息

	// 运行时动态数据
	RuntimeInfo       *RuntimeParams      `gorm:"column:runtime_info;type:jsonb"       json:"runtime_info,omitempty"`       // 实际运行时参数（内部调用API: /v1/model）
	Metrics           *PerformanceMetrics `gorm:"column:metrics;type:jsonb"            json:"metrics,omitempty"`            // 性能指标（QPS、延迟、吞吐量、GPU利用率等）
	InternalEndpoints *InternalEndpoints  `gorm:"column:internal_endpoints;type:jsonb" json:"internal_endpoints,omitempty"` // 内部服务端点（管理端口、监控端口等）

	// 网络访问信息（运行时分配）
	EndpointURL string `gorm:"column:endpoint_url" json:"endpoint_url"` // 推理服务的实际访问端点URL

	// 时间戳
	StartedAt       time.Time `gorm:"column:started_at"        json:"started_at"`        // 实例实际启动时间
	LastHealthCheck time.Time `gorm:"column:last_health_check" json:"last_health_check"` // 最后一次健康检查时间
}

// TableName 数据库表名
func (s *ServingInstancePO) TableName() string {
	return "infer_serving_instances"
}

// RuntimeParams 运行时参数覆盖
type RuntimeParams map[string]any

// PerformanceMetrics 性能监控指标
type PerformanceMetrics struct {
	QPS          float64 `json:"qps,omitempty"`            // 每秒请求数
	LatencyP50   float64 `json:"latency_p50,omitempty"`    // 50分位延迟(ms)
	LatencyP90   float64 `json:"latency_p90,omitempty"`    // 90分位延迟(ms)
	LatencyP99   float64 `json:"latency_p99,omitempty"`    // 99分位延迟(ms)
	Throughput   float64 `json:"throughput,omitempty"`     // 吞吐量(tokens/s)
	TokensPerSec float64 `json:"tokens_per_sec,omitempty"` // 生成速度(tokens/s)
}

// InternalEndpoints 内部服务端点
type InternalEndpoints struct {
	HealthCheck string `json:"health_check,omitempty"` // 健康检查端点
	Metrics     string `json:"metrics,omitempty"`      // 监控指标端点
	Management  string `json:"management,omitempty"`   // 管理端点
	// Service K8s 集群内访问地址，格式 servicename.namespace:port
	Service string `json:"service,omitempty"`
}

// ServingTaskInfo 推理服务任务的基本对象（用于列表查询；GORM 列与 JSON 字段见各 tag）
type ServingTaskInfo struct {
	types.BaseModel

	Name            string     `gorm:"column:name"                           json:"name"`
	Version         string     `gorm:"column:version"                        json:"version"`
	OrganizationID  types.UUID `gorm:"column:organization_id"                json:"organization_id"`
	ProjectID       types.UUID `gorm:"column:project_id"                     json:"project_id"`
	CreatorID       int64      `gorm:"column:creator_id"                     json:"creator_id"`
	State           int32      `gorm:"column:state"                          json:"state"`
	JobID           types.UUID `gorm:"column:job_id"                         json:"job_id"`
	DesiredReplicas int32      `gorm:"column:desired_replicas"               json:"desired_replicas"`
	StartedAt       time.Time  `gorm:"column:started_at"                     json:"started_at"`
	StoppedAt       time.Time  `gorm:"column:stopped_at"                     json:"stopped_at"`
	DeployMode      int32      `gorm:"column:deploy_mode"                    json:"deploy_mode"`
	TaskType        int32      `gorm:"column:task_type"                      json:"task_type"`
	// EnableAutoFaultTolerance 列表查询由 SQL 从 serving_config 派生；详情以 ServingConfig 为准（见 ServingTaskPO.EnableAutoFaultToleranceEffective）
	EnableAutoFaultTolerance bool       `gorm:"->;column:enable_auto_fault_tolerance" json:"enable_auto_fault_tolerance"`
	ModelInfo                *ModelInfo `gorm:"column:model_info;type:jsonb"          json:"model_info,omitempty"`
	OngoingStatus            int32      `gorm:"column:ongoing_status"                 json:"ongoing_status"`

	// 查询时填充的冗余字段
	QueueID      types.UUID `gorm:"-" json:"queue_id"`
	QueueName    string     `gorm:"-" json:"queue_name"`
	Priority     string     `gorm:"-" json:"priority"`
	HealthStatus int32      `gorm:"-" json:"health_status"`
	EndpointURL  string     `gorm:"-" json:"endpoint_url"`
}

// ModelInfo 模型信息定义
type ModelInfo struct {
	ID         types.UUID        `json:"id"`
	Revision   types.UUID        `json:"revision"`
	Type       string            `json:"type"`
	ServedName string            `json:"served_name"`
	Attributes map[string]string `json:"attributes"`
}

// Scan 实现 sql.Scanner 接口, 从数据库 JSON 转换到 Go 结构体
func (m *ModelInfo) Scan(src any) error {
	if src == nil {
		*m = ModelInfo{}
		return nil
	}

	var source []byte
	switch v := src.(type) {
	case []byte:
		source = v
	case string:
		source = []byte(v)
	default:
		return fmt.Errorf("invalid data type for ModelInfo: got %T", src)
	}

	if len(source) == 0 || string(source) == JSONNull {
		*m = ModelInfo{}
		return nil
	}

	return json.Unmarshal(source, m)
}

// Value 写库：把结构体ModelInfo序列化成 JSON 存入数据库
func (m ModelInfo) Value() (driver.Value, error) {
	if m.IsZero() {
		// 对于零值，返回JSON null以避免nilnil lint警告
		return []byte(JSONNull), nil
	}
	return json.Marshal(m)
}

// IsZero 判断 ModelInfo 是否为零值
// 业务逻辑：我们认为当模型/版本的 ID 为空时，它就是一个无效或零值对象。
func (m *ModelInfo) IsZero() bool {
	return m.ID.IsEmpty() || m.Revision.IsEmpty()
}

// ServingScaleInfo 服务扩缩容信息
type ServingScaleInfo struct {
	Replicas     int32 `json:"replicas"`
	PReplicas    int32 `json:"p_replicas"`
	DReplicas    int32 `json:"d_replicas"`
	MinReplicas  int32 `json:"min_replicas"`
	MinPReplicas int32 `json:"min_p_replicas"`
	MinDReplicas int32 `json:"min_d_replicas"`
}

// Scan 实现 sql.Scanner 接口, 从数据库 JSON 转换到 Go 结构体
func (s *ServingScaleInfo) Scan(src any) error {
	if src == nil {
		*s = ServingScaleInfo{}
		return nil
	}

	var source []byte
	switch v := src.(type) {
	case []byte:
		source = v
	case string:
		source = []byte(v)
	default:
		return fmt.Errorf("invalid data type for ServingScaleInfo: got %T", src)
	}

	if len(source) == 0 || string(source) == JSONNull {
		*s = ServingScaleInfo{}
		return nil
	}

	return json.Unmarshal(source, s)
}

// Value 实现 driver.Valuer 接口, 转换 Go 结构体到数据库 JSON
func (s ServingScaleInfo) Value() (driver.Value, error) {
	if s.IsZero() {
		// 对于零值，返回JSON null以避免nilnil lint警告
		return []byte(JSONNull), nil
	}

	return json.Marshal(s)
}

// IsZero 判断 ServingScaleInfo 是否为零值
// 业务逻辑：当所有字段都为0时，认为它是零值。
func (s *ServingScaleInfo) IsZero() bool {
	return s.Replicas == 0 && s.PReplicas == 0 && s.DReplicas == 0 &&
		s.MinReplicas == 0 && s.MinPReplicas == 0 && s.MinDReplicas == 0
}

// Equal 判断两个 ServingScaleInfo 是否相等
// 比较所有字段的值是否完全相同
func (s *ServingScaleInfo) Equal(other *ServingScaleInfo) bool {
	if s == other {
		return true
	}
	if s == nil || other == nil {
		return false
	}
	return s.Replicas == other.Replicas &&
		s.PReplicas == other.PReplicas &&
		s.DReplicas == other.DReplicas &&
		s.MinReplicas == other.MinReplicas &&
		s.MinPReplicas == other.MinPReplicas &&
		s.MinDReplicas == other.MinDReplicas
}

// ServingResourceDemand 服务资源需求定义
type ServingResourceDemand struct {
	QueueID   types.UUID `json:"queue_id"`
	QueueName string     `json:"queue_name"`
	Priority  string     `json:"priority"`
	// 只会有一个不为 nil
	Resource *InstanceResourceDemand   `json:"resource,omitempty"`
	Roleset  *PDInstanceResourceDemand `json:"roleset,omitempty"`
}

// InstanceResourceDemand 单实例资源需求
type InstanceResourceDemand struct {
	Nodes           int32                            `json:"nodes"`
	ResourcePerNode *commonapi.ComputingResourceSpec `json:"resource_per_node"`
}

// AcceleratorMachineModel 根据资源需求，获取加速卡机器型号
func (r *InstanceResourceDemand) AcceleratorMachineModel() string {
	if r == nil || r.ResourcePerNode == nil {
		return ""
	}

	// 只有指定了加速卡数量才需要返回对应机型
	if r.ResourcePerNode.AcceleratorCount > 0 {
		return r.ResourcePerNode.MachineModel
	}

	return ""
}

// MachineModel 根据资源需求，获取CPU机器型号
func (r *InstanceResourceDemand) MachineModel() string {
	if r == nil || r.ResourcePerNode == nil {
		return ""
	}

	return r.ResourcePerNode.MachineModel
}

// PDInstanceResourceDemand P/D分离模式的资源需求
type PDInstanceResourceDemand struct {
	PReplicas int32                   `json:"p_replicas"`
	Prefill   *InstanceResourceDemand `json:"prefill"`
	DReplicas int32                   `json:"d_replicas"`
	Decoder   *InstanceResourceDemand `json:"decoder"`
}

// AcceleratorMachineModel 根据资源需求，获取所有role的机器型号(prefill在前)
func (r *PDInstanceResourceDemand) AcceleratorMachineModel() ([]string, error) {
	if r == nil || r.Prefill == nil || r.Decoder == nil {
		return nil, fmt.Errorf("serving resource demand is invalid")
	}

	p := r.Prefill.AcceleratorMachineModel()
	d := r.Decoder.AcceleratorMachineModel()
	ret := []string{}
	if p != "" {
		ret = append(ret, p)
	}
	if d != "" && p != d {
		ret = append(ret, d)
	}
	return ret, nil
}

// Scan 实现 sql.Scanner 接口, 从数据库 JSON 转换到 Go 结构体
//
// 1. 修正了当 DB 值为 NULL 时的逻辑，正确地将结构体置为零值。
// 2. 使用 type switch 来健壮地处理来自不同数据库驱动的多种源类型。
// 3. 增加了对 JSON 'null' 字符串的处理。
func (r *ServingResourceDemand) Scan(src any) error {
	if src == nil {
		// 当数据库值为 NULL 时，将结构体清零
		*r = ServingResourceDemand{}
		return nil
	}

	var source []byte
	switch v := src.(type) {
	case []byte:
		source = v
	case string:
		source = []byte(v)
	default:
		return fmt.Errorf("invalid data type for ServingResourceDemand: got %T", src)
	}

	// 如果数据库中的JSON是 'null' 字符串或者空字节数组，也应视为空对象
	if len(source) == 0 || string(source) == JSONNull {
		*r = ServingResourceDemand{}
		return nil
	}

	return json.Unmarshal(source, r)
}

// Value 实现 driver.Valuer 接口, 转换 Go 结构体到数据库 JSON
func (r ServingResourceDemand) Value() (driver.Value, error) {
	if r.IsZero() {
		// 对于零值，返回JSON null以避免nilnil lint警告
		return []byte(JSONNull), nil
	}

	return json.Marshal(r)
}

// IsZero 判断 ServingResourceDemand 是否为零值。
//
// 1. 提供了一个清晰、无反射的零值判断逻辑。
// 2. 业务逻辑明确：当关键字段为空时，我们视其为零值。
func (r *ServingResourceDemand) IsZero() bool {
	// 根据业务定义，如果 QueueID 为空，并且两种资源需求都未定义，
	// 则认为这是一个零值对象。
	return r.QueueID.IsEmpty() && r.Resource == nil && r.Roleset == nil
}

// ServingConfig 服务配置参数
// 后端选择方式（二选一）：
// 1. 使用预定义的 runtime definition：指定 RuntimeName
// 2. 使用自定义后端：指定 CustomBackend
// 如果都不指定，使用系统默认的 vllm runtime
type ServingConfig struct {
	// === 基础配置 ===
	RuntimeName      string `json:"runtime_name,omitempty"`      // 预定义运行时名称
	RuntimeFramework string `json:"runtime_framework,omitempty"` // 运行时框架（vllm, sglang 等）

	// === 运行时参数 ===
	RuntimeParams map[string]any `json:"runtime_params,omitempty"` // 运行时参数（覆盖默认配置）
	VllmParams    map[string]any `json:"vllm_params,omitempty"`    // vLLM 参数（向后兼容，已废弃）

	// === 用户级配置 ===
	UserEnvs map[string]string `json:"user_envs,omitempty"` // 用户环境变量

	// === 自定义后端扩展配置 ===
	CustomBackend *CustomBackendConfig `json:"custom_backend,omitempty"` // 自定义后端配置

	// === APP：数据集版本引用（容器内固定挂载 /workspace/datasets/<revision>/）===
	DatasetRefs []DatasetVersionRef `json:"dataset_refs,omitempty"`

	// EnableAutoFaultTolerance 是否开启自动容错（存于 infer_serving.serving_config JSON）
	EnableAutoFaultTolerance bool `json:"enable_auto_fault_tolerance,omitempty"`
}

// DatasetVersionRef 数据集版本引用，字段语义与 ModelInfo 的 id/revision 一致。
type DatasetVersionRef struct {
	ID       types.UUID `json:"id"`
	Revision types.UUID `json:"revision"`
}

// IsZero 是否未填写有效的数据集 id / 版本 id。
func (d *DatasetVersionRef) IsZero() bool {
	if d == nil {
		return true
	}
	return d.ID.IsEmpty() || d.Revision.IsEmpty()
}

const (
	// MaxDatasetRefsPerServingTask 单任务 dataset_refs 上限
	MaxDatasetRefsPerServingTask = 16
	// MaxShareDevMountsPerServingTask 单任务 share_dev_mounts 上限
	MaxShareDevMountsPerServingTask = 8
)

// ShareDevMount 共享开发存储挂载；读写由平台根据 scope 决定，用户不可配置 read_only。
type ShareDevMount struct {
	Scope     string `json:"scope"`                // user | project | org
	SubPath   string `json:"sub_path,omitempty"`   // 相对该 scope 根；空表示整根（勿使用单独的 "/"）
	MountPath string `json:"mount_path,omitempty"` // 容器内绝对路径
}

// CustomBackendConfig 自定义后端扩展配置
// 用于指定镜像、启动命令、协议、端口、健康检查、启动超时等扩展配置
type CustomBackendConfig struct {
	// === 镜像配置 ===
	RuntimeImage string `json:"runtime_image,omitempty"` // 容器镜像（必填）

	// === 启动配置（二选一）===
	// Launcher 模式: 用户命令通过 DL_USER_CMD 环境变量传递给内置 launcher
	UserCommand string `json:"user_command,omitempty"`
	// 容器入口点模式: 直接覆盖 K8s 容器的 command/args，绕过内置 launcher
	Entrypoint *Entrypoint `json:"entrypoint,omitempty"`

	// === 协议配置 ===
	Protocol        string   `json:"protocol,omitempty"`          // 协议类型: "openai"（默认）| "custom"
	InferPath       string   `json:"infer_path,omitempty"`        // 主推理路径（custom 协议必填），用于构建 EndpointURL
	ExtraInferPaths []string `json:"extra_infer_paths,omitempty"` // 额外推理路径列表（可选，用于多端点场景）

	// === 网络配置 ===
	ServicePort int32 `json:"service_port,omitempty"` // 服务端口（默认 8000）

	// === 健康检查与启动配置 ===
	ReadinessPath     string `json:"readiness_path,omitempty"`      // APP：留空则 Deployment 使用 TCP 就绪/启动探针；非空则对该路径做 HTTP GET。推理 custom 默认 "/health"
	StartupTimeoutSec int32  `json:"startup_timeout_sec,omitempty"` // 启动超时时间（秒，默认 300）

	// === Metrics 配置 ===
	MetricsPort int32  `json:"metrics_port,omitempty"` // Metrics 端口（0 或不设置则使用 service_port）
	MetricsPath string `json:"metrics_path,omitempty"` // Metrics 路径（默认 "/metrics"）

	// === Prometheus 开关 ===
	// 控制是否注入 prometheus.io/scrape 注解。
	// nil 表示使用 task_type 默认（INFERENCE=true, APP=false）
	ExposeMetrics *bool `json:"expose_metrics,omitempty"`

	// === 自定义注解 ===
	Annotations map[string]string `json:"annotations,omitempty"` // Pod 注解（自动加前缀 custom.bjuci.io/）

	// === ConfigMap 挂载（APP 类型专用）===
	// 自动为文件内容生成一个 ConfigMap 并挂载。
	// 配置文件内容（最大 1MB）
	ConfigFileContent string `json:"config_file_content,omitempty"`

	// 配置文件的挂载全路径（包含文件名），如果 ConfigFileContent 非空，则必填。
	// 文件会被挂载到这个路径下。必须以 / 开头。
	ConfigMountPath string `json:"config_mount_path,omitempty"`

	// AuthMode 鉴权模式（仅 APP 类型生效）
	// "passthrough" (默认): 透传给 APP 自行鉴权
	// "platform": 由平台统一鉴权
	AuthMode string `json:"auth_mode,omitempty"`

	// AuthBypassPathPrefixes 仅在 auth_mode=platform 时生效。
	// 基于归一化后的 APP 原生路径（去掉 /apps/... 网关前缀后）做前缀匹配；命中则不调用平台鉴权 RPC。
	AuthBypassPathPrefixes []string `json:"auth_bypass_path_prefixes,omitempty"`

	// GatewayStripPrefix 平台默认入口 HTTPRoute 是否剥掉 /apps/... 前缀再转发（默认 true）。
	// false 时路径原样转发（如 Jupyter 需配置一致的 ServerApp.base_url）。不影响专用 app_hostname 路由。
	GatewayStripPrefix *bool `json:"gateway_strip_prefix,omitempty"`

	// EphemeralStorageLimitGiB APP 容器 K8s ephemeral-storage 的请求与上限（GiB）。
	// 含可写层、emptyDir（如 /tmp）、容器日志等；0 表示平台默认 1Gi；允许范围 [1, 10]。
	EphemeralStorageLimitGiB int32 `json:"ephemeral_storage_limit_gib,omitempty"`

	// === UI 标记（APP 类型专用）===
	HasUI bool `json:"has_ui,omitempty"` // 是否包含 Web UI，前端据此展示 UI 入口

	// === 额外端口（APP 类型专用）===
	ExtraServicePorts []ExtraPort `json:"extra_service_ports,omitempty"` // 额外 K8s Service 端口（集群内部访问）

	// === 持久存储（APP 类型专用）===
	ShareDevMounts []ShareDevMount `json:"share_dev_mounts,omitempty"` // 共享开发目录挂载列表

	// === APP 专用访问域名 ===
	// BindAppDedicatedHostname：是否绑定平台自动分配的子域名（对应 proto bind_app_dedicated_hostname）。
	// true：平台生成 FQDN 并写 AppHostname；nil/false：不自动分配子域名，仅默认 /apps/... 入口。
	BindAppDedicatedHostname *bool `json:"bind_app_dedicated_hostname,omitempty"`
	// AppHostname：持久化中的专用访问 FQDN（与 proto app_hostname 一致）。
	AppHostname string `json:"app_hostname,omitempty"`

	// RunAsRoot 为 true 时主容器以 UID 0 运行，便于开发环境安装系统包。
	// 仍应用 capabilities drop ALL、allowPrivilegeEscalation=false、RuntimeDefault seccomp、privileged=false。
	// 与 root 配套的 UID 0 及能力/seccomp 等仅当 run_as_root；runAsGroup/FSGroup 见 common.sharefs_group（与 root 无关）。
	RunAsRoot bool `json:"run_as_root,omitempty"`
}

// ExtraPort 额外的 K8s Service 端口定义（用于 APP 间内部通信）
type ExtraPort struct {
	Name     string `json:"name"`               // 端口名称（K8s Service port name）
	Port     int32  `json:"port"`               // 端口号
	Protocol string `json:"protocol,omitempty"` // "TCP"（默认）| "UDP"
}

// Custom backend protocol constants.
const (
	ProtocolOpenAI = "openai"
	ProtocolCustom = "custom"
)

// GetEffectiveInferPaths 返回实际使用的 infer 路径集合
// 对于 OpenAI 协议，如果未明确指定主路径，默认返回 ["/v1"]
// 对于 Custom 协议，返回主路径 + 额外路径的组合
func (c *CustomBackendConfig) GetEffectiveInferPaths() []string {
	// OpenAI 协议默认使用 /v1 路径（覆盖 /v1/chat/completions, /v1/embeddings 等）
	if c.GetEffectiveProtocol() == ProtocolOpenAI {
		if c.InferPath != "" {
			// 如果明确指定了主路径，使用主路径 + 额外路径
			paths := []string{c.InferPath}
			paths = append(paths, c.ExtraInferPaths...)
			return paths
		}
		// 未指定主路径，返回默认的 /v1
		return []string{"/v1"}
	}

	// Custom 协议必须指定主路径
	if c.InferPath == "" {
		return nil
	}

	// 返回主路径 + 额外路径
	paths := []string{c.InferPath}
	paths = append(paths, c.ExtraInferPaths...)
	return paths
}

// EffectiveGatewayStripPrefix 平台网关是否剥前缀；未设置时默认 true（与历史行为一致）。
func (c *CustomBackendConfig) EffectiveGatewayStripPrefix() bool {
	if c == nil || c.GatewayStripPrefix == nil {
		return true
	}
	return *c.GatewayStripPrefix
}

// GetPrimaryInferPath 返回主推理路径
// 用于构建 EndpointURL
func (c *CustomBackendConfig) GetPrimaryInferPath() string {
	if c.InferPath != "" {
		return c.InferPath
	}

	// OpenAI 协议默认使用 /v1
	if c.GetEffectiveProtocol() == ProtocolOpenAI {
		return "/v1"
	}

	return ""
}

// Entrypoint 容器入口点配置（对应 K8s 容器的 command 和 args）
type Entrypoint struct {
	Command []string `json:"command,omitempty"` // 容器入口点命令
	Args    []string `json:"args,omitempty"`    // 容器启动参数
}

// HasCommand 检查是否配置了启动命令（任意一种模式）
func (c *CustomBackendConfig) HasCommand() bool {
	if c.UserCommand != "" {
		return true
	}
	if c.Entrypoint != nil && len(c.Entrypoint.Command) > 0 {
		return true
	}
	return false
}

// IsLauncherMode 检查是否使用 Launcher 模式
func (c *CustomBackendConfig) IsLauncherMode() bool {
	return c.UserCommand != ""
}

// IsEntrypointMode 检查是否使用 Entrypoint 模式
func (c *CustomBackendConfig) IsEntrypointMode() bool {
	return c.Entrypoint != nil && len(c.Entrypoint.Command) > 0
}

// Scan 实现 sql.Scanner 接口, 从数据库 JSON 转换到 Go 结构体
func (s *ServingConfig) Scan(src any) error {
	if src == nil {
		*s = ServingConfig{}
		return nil
	}

	var source []byte
	switch v := src.(type) {
	case []byte:
		source = v
	case string:
		source = []byte(v)

	default:
		return fmt.Errorf("invalid data type for ServingConfig: got %T", src)
	}

	// 如果数据库中的JSON是 'null' 字符串或者空字节数组，也应视为空对象
	if len(source) == 0 || string(source) == JSONNull {
		*s = ServingConfig{}
		return nil
	}

	return json.Unmarshal(source, s)
}

// Value 实现 driver.Valuer 接口, 转换 Go 结构体到数据库 JSON
// 1. 避免使用 reflect.DeepEqual，提高性能。
// 2. 通过一个简单的 IsZero() 方法来判断是否为零值，逻辑更清晰。
//
//nolint:gocritic // driver.Valuer 保持值接收者与 GORM 扫描对一致
func (s ServingConfig) Value() (driver.Value, error) {
	if s.IsZero() {
		// 对于零值，返回JSON null以避免nilnil lint警告
		return []byte(JSONNull), nil
	}

	return json.Marshal(s)
}

// IsZero 判断 ServingConfig 是否为零值
func (s *ServingConfig) IsZero() bool {
	return s.RuntimeName == "" && s.RuntimeFramework == "" &&
		s.CustomBackend == nil && len(s.RuntimeParams) == 0 &&
		len(s.VllmParams) == 0 && len(s.UserEnvs) == 0
}

// RuntimeNameCustom 表示使用自定义后端的特殊 runtime_name 值
const RuntimeNameCustom = "custom"

// RuntimeNameAppDefault 表示 APP 大类使用的内置默认运行时定义名称
const RuntimeNameAppDefault = "app-default"

// IsCustomBackend 判断是否使用自定义后端
// 当 runtime_name 为 custom，或以 app- 为前缀（含 app-default、平台预置 APP runtime 名等）时，认为是自定义后端
func (s *ServingConfig) IsCustomBackend() bool {
	if s == nil {
		return false
	}
	if s.RuntimeName == RuntimeNameCustom {
		return true
	}
	return strings.HasPrefix(s.RuntimeName, "app-")
}

// GetEffectiveProtocol 获取有效的协议类型
func (c *CustomBackendConfig) GetEffectiveProtocol() string {
	if c.Protocol == "" {
		return ProtocolOpenAI
	}
	return c.Protocol
}

// GetEffectiveServicePort 获取有效的服务端口
func (c *CustomBackendConfig) GetEffectiveServicePort() int32 {
	if c.ServicePort == 0 {
		return 8000
	}
	return c.ServicePort
}

// GetEffectiveReadinessPath 获取有效的 Readiness 路径
func (c *CustomBackendConfig) GetEffectiveReadinessPath() string {
	if c.ReadinessPath == "" {
		return "/health"
	}
	return c.ReadinessPath
}

// GetEffectiveStartupTimeout 获取有效的启动超时时间
func (c *CustomBackendConfig) GetEffectiveStartupTimeout() int32 {
	if c.StartupTimeoutSec == 0 {
		return 300
	}
	return c.StartupTimeoutSec
}

// GetEffectiveMetricsPort 获取有效的 Metrics 端口
func (c *CustomBackendConfig) GetEffectiveMetricsPort() int32 {
	if c.MetricsPort == 0 {
		return c.GetEffectiveServicePort()
	}
	return c.MetricsPort
}

// GetEffectiveMetricsPath 获取有效的 Metrics 路径
func (c *CustomBackendConfig) GetEffectiveMetricsPath() string {
	if c.MetricsPath == "" {
		return "/metrics"
	}
	return c.MetricsPath
}

// Scan 和 Value 方法实现 - RuntimeParams
func (s *RuntimeParams) Scan(src any) error {
	if src == nil {
		*s = RuntimeParams{}
		return nil
	}

	var source []byte
	switch v := src.(type) {
	case []byte:
		source = v
	case string:
		source = []byte(v)
	default:
		return fmt.Errorf("invalid data type for RuntimeParams: got %T", src)
	}

	if len(source) == 0 || string(source) == JSONNull {
		*s = RuntimeParams{}
		return nil
	}

	return json.Unmarshal(source, s)
}

// Value 实现 driver.Valuer 接口, 转换 Go 结构体到数据库 JSON
func (s RuntimeParams) Value() (driver.Value, error) {
	if len(s) == 0 {
		// 对于空映射，返回JSON null以避免nilnil lint警告
		return []byte(JSONNull), nil
	}

	return json.Marshal(s)
}

// Scan 和 Value 方法实现 - PerformanceMetrics
func (p *PerformanceMetrics) Scan(src any) error {
	if src == nil {
		*p = PerformanceMetrics{}
		return nil
	}

	var source []byte
	switch v := src.(type) {
	case []byte:
		source = v
	case string:
		source = []byte(v)
	default:
		return fmt.Errorf("invalid data type for PerformanceMetrics: got %T", src)
	}

	if len(source) == 0 || string(source) == JSONNull {
		*p = PerformanceMetrics{}
		return nil
	}

	return json.Unmarshal(source, p)
}

// Value 实现 driver.Valuer 接口, 转换 Go 结构体到数据库 JSON
func (p PerformanceMetrics) Value() (driver.Value, error) {
	// 如果所有指标都为0，则返回JSON null
	if p.QPS == 0 && p.LatencyP50 == 0 && p.LatencyP90 == 0 && p.LatencyP99 == 0 && p.Throughput == 0 &&
		p.TokensPerSec == 0 {
		return []byte(JSONNull), nil
	}

	return json.Marshal(p)
}

// Scan 和 Value 方法实现 - InternalEndpoints
func (i *InternalEndpoints) Scan(src any) error {
	if src == nil {
		*i = InternalEndpoints{}
		return nil
	}

	var source []byte
	switch v := src.(type) {
	case []byte:
		source = v
	case string:
		source = []byte(v)
	default:
		return fmt.Errorf("invalid data type for InternalEndpoints: got %T", src)
	}

	if len(source) == 0 || string(source) == JSONNull {
		*i = InternalEndpoints{}
		return nil
	}

	return json.Unmarshal(source, i)
}

// Value 实现 driver.Valuer 接口, 转换 Go 结构体到数据库 JSON
func (i InternalEndpoints) Value() (driver.Value, error) {
	if i.HealthCheck == "" && i.Metrics == "" && i.Management == "" && i.Service == "" {
		// 对于零值，返回JSON null以避免nilnil lint警告
		return []byte(JSONNull), nil
	}

	return json.Marshal(i)
}
