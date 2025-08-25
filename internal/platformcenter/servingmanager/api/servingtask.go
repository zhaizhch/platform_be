package api

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"time"

	commonapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
)

// ServingTaskPO 表示推理服务任务的持久化对象
// 包含服务的基本信息、资源配置、状态等
type ServingTaskPO struct {
	ServingTaskInfo `gorm:"embedded"`

	Description   string                 `gorm:"column:description" json:"description"`                            // 服务描述
	Resources     *ServingResourceDemand `gorm:"column:resources;type:jsonb" json:"resources,omitempty"`           // 资源配置（JSON 格式）
	ServiceConfig *ServingConfig         `gorm:"column:service_config;type:jsonb" json:"service_config,omitempty"` // 服务配置（JSON 格式）
	DataPlaneInfo *DataplaneInfo         `gorm:"column:dataplane_info;type:jsonb" json:"dataplane_info,omitempty"` // 数据面信息（JSON 格式）
	LastReplicas  *ServingScaleInfo      `gorm:"column:last_replicas;type:jsonb" json:"last_replicas,omitempty"`   // 上一次副本信息（JSON 格式）
	Epoch         int32                  `gorm:"column:epoch" json:"epoch"`                                        // 纪元号
}

func (q *ServingTaskPO) TableName() string {
	return "infer_serving"
}

// ServingTaskInfo 推理服务任务的基本对象（用于列表查询）
type ServingTaskInfo struct {
	types.BaseModel // 基础模型，包含ID、创建/更新时间等

	Name            string     `gorm:"column:name" json:"name"`                                  // 服务名称，显示给用户
	Version         string     `gorm:"column:version" json:"version"`                            // 服务版本号，如"v1"
	OrganizationID  types.UUID `gorm:"column:organization_id" json:"organization_id"`            // 组织ID
	ProjectID       types.UUID `gorm:"column:project_id" json:"project_id"`                      // 项目ID
	CreatorID       int64      `gorm:"column:creator_id" json:"creator_id"`                      // 创建者用户ID
	State           int32      `gorm:"column:state" json:"state"`                                // 服务状态
	JobID           types.UUID `gorm:"column:job_id" json:"job_id"`                              // 关联的Job ID
	DesiredReplicas int32      `gorm:"column:desired_replicas" json:"desired_replicas"`          // 期望副本数
	StartedAt       time.Time  `gorm:"column:started_at" json:"started_at"`                      // 服务启动时间
	StoppedAt       time.Time  `gorm:"column:stopped_at" json:"stopped_at"`                      // 服务停止时间
	DeployMode      int32      `gorm:"column:deploy_mode" json:"deploy_mode"`                    // 部署模式
	ModelInfo       *ModelInfo `gorm:"column:model_info;type:jsonb" json:"model_info,omitempty"` // 模型信息（JSON 格式）
	OngoingStatus   int32      `gorm:"column:ongoing_status" json:"ongoing_status"`              // 运行中状态
}

// ModelInfo 模型信息定义
type ModelInfo struct {
	ID         string            `json:"id"`
	Revision   string            `json:"revision"`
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

	if len(source) == 0 || string(source) == "null" {
		*m = ModelInfo{}
		return nil
	}
	return json.Unmarshal(source, m)
}

// Value 写库：把结构体ModelInfo序列化成 JSON 存入数据库
func (m ModelInfo) Value() (driver.Value, error) {
	if m.IsZero() {
		return nil, nil // ID 为空时，存 NULL
	}
	return json.Marshal(m)
}

// IsZero 判断 ModelInfo 是否为零值
// 业务逻辑：我们认为当模型的 ID 为空时，它就是一个无效或零值对象。
func (m ModelInfo) IsZero() bool {
	return m.ID == ""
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

	if len(source) == 0 || string(source) == "null" {
		*s = ServingScaleInfo{}
		return nil
	}
	return json.Unmarshal(source, s)
}

// Value 实现 driver.Valuer 接口, 转换 Go 结构体到数据库 JSON
func (s ServingScaleInfo) Value() (driver.Value, error) {
	if s.IsZero() {
		return nil, nil // 所有字段为0时，存 NULL
	}
	return json.Marshal(s)
}

// IsZero 判断 ServingScaleInfo 是否为零值
// 业务逻辑：当所有字段都为0时，认为它是零值。
func (s ServingScaleInfo) IsZero() bool {
	return s.Replicas == 0 && s.PReplicas == 0 && s.DReplicas == 0 &&
		s.MinReplicas == 0 && s.MinPReplicas == 0 && s.MinDReplicas == 0
}

// ServingResourceDemand 服务资源需求定义
type ServingResourceDemand struct {
	QueueID  string `json:"queue_id"`
	Priority string `json:"priority"`
	// 只会有一个不为 nil
	Resource *InstanceResourceDemand   `json:"resource,omitempty"`
	Roleset  *PDInstanceResourceDemand `json:"roleset,omitempty"`
}

// InstanceResourceDemand 单实例资源需求
type InstanceResourceDemand struct {
	Nodes           int32                            `json:"nodes"`
	ResourcePerNode *commonapi.ComputingResourceSpec `json:"resource_per_node"`
}

// PDInstanceResourceDemand P/D分离模式的资源需求
type PDInstanceResourceDemand struct {
	PReplicas int32                   `json:"p_replicas"`
	Prefill   *InstanceResourceDemand `json:"prefill"`
	DReplicas int32                   `json:"d_replicas"`
	Decoder   *InstanceResourceDemand `json:"decoder"`
}

// Scan 实现 sql.Scanner 接口, 从数据库 JSON 转换到 Go 结构体
//
// 1. 修正了当 DB 值为 NULL 时的逻辑，正确地将结构体置为零值。
// 2. 使用 type switch 来健壮地处理来自不同数据库驱动的多种源类型。
// 3. 增加了对 JSON 'null' 字符串的处理。
func (s *ServingResourceDemand) Scan(src any) error {
	if src == nil {
		// 当数据库值为 NULL 时，将结构体清零
		*s = ServingResourceDemand{}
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
	if len(source) == 0 || string(source) == "null" {
		*s = ServingResourceDemand{}
		return nil
	}

	return json.Unmarshal(source, s)
}

// Value 实现 driver.Valuer 接口, 转换 Go 结构体到数据库 JSON
func (s ServingResourceDemand) Value() (driver.Value, error) {
	if s.IsZero() {
		return nil, nil // 对于零值结构体，存入 NULL
	}
	return json.Marshal(s)
}

// IsZero 判断 ServingResourceDemand 是否为零值。
//
// 1. 提供了一个清晰、无反射的零值判断逻辑。
// 2. 业务逻辑明确：当关键字段为空时，我们视其为零值。
func (s ServingResourceDemand) IsZero() bool {
	// 根据业务定义，如果 QueueID 为空，并且两种资源需求都未定义，
	// 则认为这是一个零值对象。
	return s.QueueID == "" && s.Resource == nil && s.Roleset == nil
}

// ServingConfig 服务配置参数
type ServingConfig struct {
	RuntimeName  string            `json:"runtime_name"`
	RuntimeImage string            `json:"runtime_image"`
	UserLauncher string            `json:"user_launcher"`
	UserArgs     []string          `json:"user_args"`
	UserEnvs     map[string]string `json:"user_envs"`
	VllmParams   map[string]any    `json:"vllm_params"`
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
	if len(source) == 0 || string(source) == "null" {
		*s = ServingConfig{}
		return nil
	}

	return json.Unmarshal(source, s)
}

// Value 实现 driver.Valuer 接口, 转换 Go 结构体到数据库 JSON
// 1. 避免使用 reflect.DeepEqual，提高性能。
// 2. 通过一个简单的 IsZero() 方法来判断是否为零值，逻辑更清晰。
func (s ServingConfig) Value() (driver.Value, error) {
	if s.IsZero() {
		return nil, nil // 存 NULL
	}
	return json.Marshal(s)
}

// IsZero 判断 ServingConfig 是否为零值
func (s ServingConfig) IsZero() bool {
	// 根据业务逻辑决定如何判断 "零值"。
	// 最严格的判断是所有字段都为零值，但通常我们只关心几个关键字段。
	// 这里我们选择一个或几个关键字段来判断。如果 RuntimeName 为空，我们就认为它是无效的/零值。
	return s.RuntimeName == "" && s.RuntimeImage == "" && s.UserLauncher == "" &&
		len(s.UserArgs) == 0 && len(s.UserEnvs) == 0 && len(s.VllmParams) == 0
}

// DataplaneInfo 数据平面运行信息
type DataplaneInfo struct {
	Endpoint string `json:"endpoint"`
	Status   int32  `json:"status"`
}

// Scan 实现 sql.Scanner 接口, 从数据库 JSON 转换到 Go 结构体
func (d *DataplaneInfo) Scan(src any) error {
	if src == nil {
		*d = DataplaneInfo{}
		return nil
	}

	var source []byte
	switch v := src.(type) {
	case []byte:
		source = v
	case string:
		source = []byte(v)
	default:
		return fmt.Errorf("invalid data type for DataplaneInfo: got %T", src)
	}

	if len(source) == 0 || string(source) == "null" {
		*d = DataplaneInfo{}
		return nil
	}
	return json.Unmarshal(source, d)
}

// Value 实现 driver.Valuer 接口, 转换 Go 结构体到数据库 JSON
func (d DataplaneInfo) Value() (driver.Value, error) {
	if d.IsZero() {
		return nil, nil // Endpoint 为空时，存 NULL
	}
	return json.Marshal(d)
}

// IsZero 判断 DataplaneInfo 是否为零值
// 业务逻辑：当 Endpoint 为空时，认为它是零值。
func (d DataplaneInfo) IsZero() bool {
	return d.Status == 0
}
