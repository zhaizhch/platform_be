// Package types defines the types for the common use.
package types

import (
	v1 "github.com/kubeflow/training-operator/pkg/apis/kubeflow.org/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

// JobID job-id
type JobID = UUID

// QueueID queue_id
type QueueID = UUID

// QuotaID quota_id
type QuotaID = UUID

// SupportedJobGroupVersionResource are supported job TODO: need change type later
var SupportedJobGroupVersionResource = []schema.GroupVersionResource{
	v1.SchemeGroupVersion.WithResource(v1.MPIJobPlural),
	v1.SchemeGroupVersion.WithResource(v1.TFJobPlural),
	v1.SchemeGroupVersion.WithResource(v1.PyTorchJobPlural),
	v1.SchemeGroupVersion.WithResource(v1.PaddleJobPlural),
}

const (
	// ArchAMD64 represents x86_64/amd64 architecture
	ArchAMD64 = "x86_64"
	// ArchARM64 represents aarch64/arm64 architecture
	ArchARM64 = "aarch64"

	// BJUCILabelPostfix is general BJUCI label postfix
	BJUCILabelPostfix string = ".bjuci.io/"
	// JobHeadLabel is job label head
	JobHeadLabel = "job" + BJUCILabelPostfix
	// JobTypeLabel is job type label
	JobTypeLabel = JobHeadLabel + "type"
	// JobNameLabel is job name label
	JobNameLabel = JobHeadLabel + "name"
	// JobIDLabel is job ID label
	JobIDLabel = JobHeadLabel + "id"
	// JobWorkloadIDLabel is job workload ID label
	JobWorkloadIDLabel = JobHeadLabel + "workload-id"
	// JobPriorityLabel is job priority label
	JobPriorityLabel = JobHeadLabel + "priority"
	// JobQueueIDLabel is job queue ID label
	JobQueueIDLabel = JobHeadLabel + "queue-id"
	// EnableAutoFaultToleranceLabel marks whether job enables automated fault tolerance.
	// When set to "true" on Pod templates, the fault-tolerance engine may execute active intervention.
	EnableAutoFaultToleranceLabel = JobHeadLabel + "enable-auto-fault-tolerance"

	// NodeFaultLabelValueTrue is the value of the node fault label
	NodeFaultLabelValueTrue = "true"

	nodeLabel = "machine" + BJUCILabelPostfix
	// MachineModelLabel is machine model label
	MachineModelLabel = nodeLabel + "model"
	// NodeFaultLabel 标记节点处于故障态、暂停参与调度。
	// 由自动容错 / 运维流程在节点发生硬件故障时设置；
	// 具体屏蔽范围由 value 决定（见 NodeFaultValueGPU / NodeFaultValueNode）。
	// 只要该标签仍存在，容错模块就视为节点尚未修复，拒绝生成同 (node_name, fault_type) 新记录。
	NodeFaultLabel = nodeLabel + "unavailable"
	// NodeFaultValueGPU 只屏蔽 GPU 类 Pod 调度，CPU 类负载仍可继续使用该节点；
	// 适用于 GPU 部分故障场景（XID / ECC 隔离等）。
	NodeFaultValueGPU = "gpu"
	// NodeFaultValueNode 屏蔽全部 Pod 调度；
	// 适用于整机故障场景（宕机 / 网络失联 / RDMA 跌落等）。
	NodeFaultValueNode = "node"

	// ServedModelAibrixLabel is model name label for AIBrix
	ServedModelAibrixLabel = "model.aibrix.ai/name"
	// ServedModelIDLabel is serving model ID label
	ServedModelIDLabel = "aipilot" + BJUCILabelPostfix + "model-id"
	// PrometheusRuntimeLabel runtime type label
	PrometheusRuntimeLabel = "aipilot" + BJUCILabelPostfix + "runtime-type"
	// AppGatewayExtProcLabel selects whether EnvoyExtensionPolicy attaches ext_proc to this HTTPRoute.
	// "true": platform APP (InferProxy calls AuthorizeAppService). "false": passthrough APP (no ext_proc).
	// Only set on APP HTTPRoutes; inference routes use runtime-type=dl-inference only.
	AppGatewayExtProcLabel = "aipilot" + BJUCILabelPostfix + "app-ext-proc"
	// PrometheusDiscoveryLabel is prometheus discovery label
	PrometheusDiscoveryLabel = "prometheus-discovery"

	// QueueNameAnnotation is queue name annotation
	QueueNameAnnotation = "scheduling.volcano.sh/queue-name"

	// HighPriorityClass high job priority class
	HighPriorityClass = "high-priority"
	// MediumPriorityCLass medium job priority class
	MediumPriorityCLass = "medium-priority"
	// LowPriorityClass low job priority class
	LowPriorityClass = "low-priority"

	// PriorityNameLabel is priority name key
	PriorityNameLabel = "priority" + BJUCILabelPostfix + "name"
	// ClusterIDLabel is cluster ID label
	ClusterIDLabel = "cluster" + BJUCILabelPostfix + "id"
)

// JobPriority is job priority
type JobPriority = string

const (
	// High priority
	High JobPriority = "high"
	// Medium priority
	Medium JobPriority = "medium"
	// Low priority
	Low JobPriority = "low"
)

// JobPriorityToPriorityClass maps JobPriority to PriorityClass name
var JobPriorityToPriorityClass = map[JobPriority]string{
	High:   HighPriorityClass,
	Medium: MediumPriorityCLass,
	Low:    LowPriorityClass,
}

// GetPriorityClassName returns the PriorityClass name for the given JobPriority
// Returns empty string if the priority is not found
func GetPriorityClassName(priority JobPriority) string {
	if className, ok := JobPriorityToPriorityClass[priority]; ok {
		return className
	}
	return ""
}

// PriorityClassRepo are supported priority class
var PriorityClassRepo = map[string]int32{
	HighPriorityClass:   1000000,
	MediumPriorityCLass: 1000,
	LowPriorityClass:    -1,
}

// WorkloadType 负载类型
type WorkloadType string

const (
	// WorkloadTypeTraining 训练负载
	WorkloadTypeTraining WorkloadType = "TRAINING"
	// WorkloadTypeInfer 推理负载
	WorkloadTypeInfer WorkloadType = "INFER"
	// WorkloadTypeDsPreprocess 数据集预处理负载
	WorkloadTypeDsPreprocess WorkloadType = "DS_PREPROCESS"
	// WorkloadTypeBatchInfer 批量推理负载
	WorkloadTypeBatchInfer WorkloadType = "BATCH_INFER"
	// WorkloadTypeTrainingFT 训练负载-微调
	WorkloadTypeTrainingFT WorkloadType = "TRAINING_FT"
	// WorkloadTypeWorkspace 工作空间
	WorkloadTypeWorkspace WorkloadType = "WORKSPACE"
	// WorkloadTypeAppGeneral 通用 APP 服务（与 common.WorkloadType.APP_GENERAL 一致）
	WorkloadTypeAppGeneral WorkloadType = "APP_GENERAL"
	// WorkloadTypeAppWorkspace 工作区 / 开发环境类 APP
	WorkloadTypeAppWorkspace WorkloadType = "APP_WORKSPACE" // #nosec G101 -- workload type enum string, not a credential
	// WorkloadTypeAppLabelStudio 标注工坊类 APP
	WorkloadTypeAppLabelStudio WorkloadType = "APP_LABELSTUDIO"
)

// State is job state
type State int32

const (
	// Init 初始化
	Init State = iota
	// Pending state
	Pending State = 1
	// Scheduling state 负载scheduling对应k8s JobStateScheduled
	Scheduling State = 2
	// Starting state
	Starting State = 3
	// Running state
	Running State = 4
	// Canceling state
	Canceling State = 5
	// Cancelled state
	Cancelled State = 6
	// Succeed state
	Succeed State = 7
	// Failed state
	Failed State = 8
	// Stopping  state
	Stopping State = 9
	// Stopped state
	Stopped State = 10
)

const (
	// Unavailable 不可用
	Unavailable State = iota
	// Available 可用
	Available State = 1
)

// StatusToString 函数 将状态数字转状态名称映射
func StatusToString(status State) string {
	switch status {
	case Init:
		return "Init"
	case Pending:
		return "Pending"
	case Starting:
		return "Starting"
	case Scheduling:
		return "Scheduling"
	case Running:
		return "Running"
	case Canceling:
		return "Canceling"
	case Cancelled:
		return "Cancelled"
	case Succeed:
		return "Succeed"
	case Failed:
		return "Failed"
	case Stopping:
		return "Stopping"
	case Stopped:
		return "Stopped"
	default:
		return "Unknown"
	}
}

// StringToStateMap 状态字符串到State枚举的反向映射
// 用于将API请求中的字符串表示转换为内部State枚举值
var StringToStateMap = map[string]State{
	"Init":       Init,
	"Pending":    Pending,
	"Starting":   Starting,
	"Scheduling": Scheduling,
	"Running":    Running,
	"Canceling":  Canceling,
	"Cancelled":  Cancelled,
	"Succeed":    Succeed,
	"Failed":     Failed,
	"Stopping":   Stopping,
	"Stopped":    Stopped,
}

// ParseState 从字符串解析State
// 用于将API请求中的字符串参数转换为内部枚举类型
// 参数s: 字符串表示的状态（如 "Running", "Stopped", "Failed" 等）
// 返回值: 对应的State枚举值，无效输入返回0
func ParseState(s string) State {
	if state, ok := StringToStateMap[s]; ok {
		return state
	}
	// 返回0表示无效值
	return 0
}

// RuntimeType is the type of runtime
type RuntimeType = string

const (
	// RuntimeTypeInfer is the type of runtime for inference
	RuntimeTypeInfer RuntimeType = "dl-inference"
	// RuntimeTypeApplication is the type of runtime for generic applications
	RuntimeTypeApplication RuntimeType = "application"
	// RuntimeTypeTrain is the type of runtime for training
	RuntimeTypeTrain RuntimeType = "dl-training"
	// RuntimeTypePreProcess is the type of runtime for pre-processing
	RuntimeTypePreProcess RuntimeType = "dl-preprocess"
)

const (
	// PlatformLevel 平台级
	PlatformLevel = "platform"
	// OrganizationLevel 组织级
	OrganizationLevel = "organization"
	// ProjectLevel 项目级
	ProjectLevel = "project"
	// UserLevel 用户级
	UserLevel = "user"
	// QueueLevel queue
	QueueLevel = "queue"
	// JobLevel 作业级
	JobLevel = "job"
	// PodLevel Pod 级
	PodLevel = "pod"
	// UnknownLevel 未知
	UnknownLevel = "unknown"
)

// Location 表示请求的定位级别
type Location string

// OwnerType 资源所有者类型
//
// 设计思路：
// 1. 使用 int 类型而非 string，提供更好的性能和类型安全
// 2. 从 1 开始编号，避免零值混淆，确保所有有效值都是正数
// 3. 提供双向映射（int <-> string），支持与 proto/API 层的字符串表示转换
// 4. 实现 String() 方法，支持标准的字符串化操作
// 5. 提供解析和验证方法，确保类型转换的安全性
//
// 适用场景：
// - 数据库存储：使用 int 类型，节省存储空间
// - API 交互：通过 String() 方法转换为字符串
// - Proto 消息：通过映射表与 proto 枚举值对应
type OwnerType int32

const (
	// OwnerTypeUser represents user owner type
	OwnerTypeUser OwnerType = iota + 1 // 用户
	// OwnerTypeProject represents project owner type
	OwnerTypeProject // 项目
	// OwnerTypeOrganization represents organization owner type
	OwnerTypeOrganization // 组织
	// OwnerTypePlatform represents platform owner type
	OwnerTypePlatform // 平台
	// OwnerTypeQueue represents queue owner type
	OwnerTypeQueue // 队列
	// OwnerTypeJob represents job owner type
	OwnerTypeJob // 作业
	// OwnerTypePod represents pod owner type
	OwnerTypePod // Pod
)

// OwnerTypeStringMap 所有者类型到字符串的映射
// 用于将内部 int 枚举值转换为 API/Proto 层使用的字符串表示
// 统一使用 user 作为个人类型的字符串表示，与 proto 定义保持一致
var OwnerTypeStringMap = map[OwnerType]string{
	OwnerTypeUser:         UserLevel,
	OwnerTypeProject:      ProjectLevel,
	OwnerTypeOrganization: OrganizationLevel,
	OwnerTypePlatform:     PlatformLevel,
	OwnerTypeQueue:        QueueLevel,
	OwnerTypeJob:          JobLevel,
	OwnerTypePod:          PodLevel,
}

// StringToOwnerTypeMap 字符串到所有者类型的反向映射
// 用于将 API/Proto 层的字符串表示转换为内部 int 枚举值
var StringToOwnerTypeMap = map[string]OwnerType{
	UserLevel:         OwnerTypeUser,
	ProjectLevel:      OwnerTypeProject,
	OrganizationLevel: OwnerTypeOrganization,
	PlatformLevel:     OwnerTypePlatform,
	QueueLevel:        OwnerTypeQueue,
	JobLevel:          OwnerTypeJob,
	PodLevel:          OwnerTypePod,
}

// String 返回 OwnerType 的字符串表示
// 实现 fmt.Stringer 接口，支持标准的字符串化操作
// 返回与 proto 枚举对应的字符串值，用于 API 响应和日志输出
func (ot OwnerType) String() string {
	if str, ok := OwnerTypeStringMap[ot]; ok {
		return str
	}
	// 对于无效值返回空字符串，避免返回 "UNSPECIFIED" 造成混淆
	return ""
}

// ParseOwnerType 从字符串解析 OwnerType
// 用于将 API 请求中的字符串参数转换为内部枚举类型
// 参数 s: 字符串表示的所有者类型（如 "user", "project", "organization", "platform" 等）
// 返回值: 对应的 OwnerType 枚举值，无效输入返回 0
func ParseOwnerType(s string) OwnerType {
	if ot, ok := StringToOwnerTypeMap[s]; ok {
		return ot
	}
	// 返回 0 表示无效值，调用方需要检查 IsValid() 来验证
	return 0
}

// IsValid 检查 OwnerType 是否为有效的枚举值
// 用于验证从外部输入解析得到的枚举值是否合法
// 返回 true 表示该值在预定义的枚举范围内
func (ot OwnerType) IsValid() bool {
	_, ok := OwnerTypeStringMap[ot]
	return ok
}

// CodeSourceList 训练代码获取方式列表
var CodeSourceList = []string{
	"git",
	"personal_storage",
	"image",
}

// OptimizationMethod 优化方法列表
const (
	// OptimizationMethodAuto 自动选择
	OptimizationMethodAuto = "auto"

	// OptimizationMethodFA Flash Attention
	OptimizationMethodFA = "flash_attn"

	// OptimizationMethodUnSloth unsloth的前端传递值
	OptimizationMethodUnSloth = "unsloth"

	// OptimizationMethodUnSlothKey 下发参数key名称
	OptimizationMethodUnSlothKey = "use_unsloth"

	// OptimizationMethodLigerKernel  liger kernel
	OptimizationMethodLigerKernel = "liger_kernel"

	// OptimizationMethodLigerKernelKey 下发参数key名称
	OptimizationMethodLigerKernelKey = "enable_liger_kernel"
)

const (
	// MemberStr the string "member"
	MemberStr = "member"
)

// EntityNameMap 实体名称映射，使用二级map避免UUID冲突
type EntityNameMap map[OwnerType]map[UUID]string

// GetEntityName 从实体名称映射中获取指定类型的实体名称
func (entityNames EntityNameMap) GetEntityName(entityType OwnerType, id UUID) (string, bool) {
	if names, exists := entityNames[entityType]; exists {
		if name, found := names[id]; found {
			return name, true
		}
	}
	return "", false
}

const (
	// PlatformEntityID 平台实体ID
	PlatformEntityID = "00000000-0000-0000-0000-000000000001"
)

// ServingHealthStatus 健康状态：0=未知，1=健康，2=不健康，3=降级
type ServingHealthStatus int32

const (
	// ServingHealthStatusUnknown indicates unknown health status
	ServingHealthStatusUnknown ServingHealthStatus = iota
	// ServingHealthStatusHealthy indicates healthy status
	ServingHealthStatusHealthy
	// ServingHealthStatusUnhealthy indicates unhealthy status
	ServingHealthStatusUnhealthy
	// ServingHealthStatusDegraded indicates degraded status
	ServingHealthStatusDegraded
)
