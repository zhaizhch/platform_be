package domain

import (
	"encoding/json"

	"gitlab.bjuci.io/platform-be/internal/common/types"
)

// 核心实体任务Job的定义
type Job struct {
	types.BaseModel
	// 元数据
	Metadata JobMeta `gorm:"embedded"`
	// 任务规格
	// Spec JobSpec `gorm:"embedded"`
	// 任务状况
	Status JobStatus `gorm:"embedded"`
}

func (Job) TableName() string {
	return "jobs"
}

// func (svc *Job) BeforeSave(tx *gorm.DB) error {
// 	var confBytes, statusBytes []byte
// 	var err error
// 	if confBytes, err = json.Marshal(svc.ServiceConfig); err != nil {
// 		return err
// 	}
// 	if statusBytes, err = json.Marshal(svc.DataPlaneStatus); err != nil {
// 		return err
// 	}
// 	// 设置version和state的默认值
// 	if len(svc.Version) == 0 {
// 		svc.Version = "v1"
// 	}
// 	if len(svc.State) == 0 {
// 		svc.State = ServiceStateInit
// 	}
// 	svc.ServiceConfigJson = string(confBytes)
// 	svc.DataPlaneStatusJson = string(statusBytes)
// 	return nil
// }

// func (svc *Job) AfterFind(tx *gorm.DB) error {
// 	if err := json.Unmarshal([]byte(svc.ServiceConfigJson), &svc.ServiceConfig); err != nil {
// 		return err
// 	}
// 	if len(svc.DataPlaneStatusJson) == 0 {
// 		return nil
// 	}
// 	if err := json.Unmarshal([]byte(svc.DataPlaneStatusJson), &svc.DataPlaneStatus); err != nil {
// 		return err
// 	}
// 	return nil
// }

// 任务相关的其他结构体的定义
type (
	// 任务元数据
	JobMeta struct {
		// 负载ID
		WorkloadID types.UUID
		// 负载类型
		WorkloadType WorkloadType
		// 所有权
		Ownership Ownership `gorm:"embedded"`
		// 配额ID
		QuotaID types.UUID
		// 任务优先级
		Priority JobPriority
		// 引用的模型列表
		// ModelRefs []VersionedResource
		// ModelRefs的json格式
		// ModelRefsJson string `gorm`
		// 引用的数据集列表
		// DatasetRefs []VersionedResource
	}

	// 拥有权相关属性
	Ownership struct {
		// 创建者用户ID
		OwnerID int64
		// 所属队列ID
		QueueID types.UUID
		// 所属项目ID
		ProjectID types.UUID
		// 所属组织ID
		OrgnizationID types.UUID
	}

	// 任务规格
	JobSpec struct {
		// k8s对象列表
		K8sObjects []WrappedK8sObject
		// 任务配额申请详情
		JobQuotaRequestDetail any
	}

	// 任务状况
	JobStatus struct {
		// 任务状态
		State JobState
		// 未完成的扩缩容操作
		// OngoingScaleOp *JobOperation
	}

	// 以下枚举类型，以同名proto定义为准
	// 负载类型
	WorkloadType string
	// 任务优先级
	JobPriority string
	// 任务k8s对象类型
	JobK8sObjectType string
	// 任务状态
	JobState string

	// 以下自定义类型是为了方便与db的jsonb字段序列化/反序列化

	// 有版本的资源
	VersionedResource struct {
		// 资源ID
		ResourceID types.UUID
		// 版本ID
		VersionID types.UUID
	}

	// 封装的k8s对象
	WrappedK8sObject struct {
		// 类型
		Type JobK8sObjectType
		// 是否核心对象
		IsCrucial bool
		// 对象实体
		K8sObject any
	}

	// todo: 先跑通fvt，再测这些自定义类型的存储方法
	JSON json.RawMessage
)

// var _ sql.Scanner = new(JSON)
// var _ driver.Value = new(JSON)

// // Scan scan value into Jsonb, implements sql.Scanner interface
// func (j *JSON) Scan(value interface{}) error {
// 	bytes, ok := value.([]byte)
// 	if !ok {
// 	  return errors.New(fmt.Sprint("Failed to unmarshal JSONB value:", value))
// 	}

// 	result := json.RawMessage{}
// 	err := json.Unmarshal(bytes, &result)
// 	*j = JSON(result)
// 	return err
//   }

//   // Value return json value, implement driver.Valuer interface
//   func (j JSON) Value() (driver.Value, error) {
// 	if len(j) == 0 {
// 	  return nil, nil
// 	}
// 	return json.RawMessage(j).MarshalJSON()
//   }
