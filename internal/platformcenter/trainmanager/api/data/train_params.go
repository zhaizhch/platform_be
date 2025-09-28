// Package data defines data structures used in the train manager service.
package data

// TrainResultsConfig 训练结果配置结构体
type TrainResultsConfig struct {
	// 结果存储位置,必填
	Location string `json:"location"`
	// 目标模型,可选
	TargetModel ResourceIdentifier `json:"target_model,omitempty"`
	// 模型版本信息,训练任务中可选，支持多个模型
	ModelRevisions []ModelRevision `json:"model_revisions,omitempty"`
	// 单个模型版本信息，为了向后兼容保留
	ModelRevision ModelRevision `json:"model_revision,omitempty"`
	// 数据集版本信息,必填
	DatasetVersionInfo []DatasetVersion `json:"dataset_version_info"      binding:"required"`
	// RuntimeInfo 运行时信息,必填
	RuntimeInfo RuntimeImage `json:"runtime_info"              binding:"required"`
	// 训练生成的yaml
	Yaml interface{} `json:"yaml"                      binding:"required"`
	// TaskJoBID 任务ID, 选填
	TaskKeyInfo TaskKeyInfo `json:"task_key_info,omitempty"`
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

// ResourceIdentifier 模型/数据集标识结构体
type ResourceIdentifier struct {
	// 资源的唯一标识符,必填
	ID string `json:"id"             binding:"required"`
	// 项目空间名,可选
	Name string `json:"name,omitempty"`
	// 资源的版本,可选 必须为数字
	Rev string `json:"rev,omitempty"`
}

// DatasetVersion 数据集版本信息 从数据集仓库拿到进行填充
type DatasetVersion struct {
	// 数据集的唯一标识符,必填
	DatasetID string `json:"dataset_id"   binding:"required"`
	// 数据集的存储,必填
	StoragePath string `json:"storage_path" binding:"required"`
	// 数据集的版本 必填
	VersionID string `json:"version_id"   binding:"required"`
}

// TaskKeyInfo 任务密钥信息
type TaskKeyInfo struct {
	ID         string `json:"id"`
	TaskAPIKey string `json:"task_api_key"`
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
	CondaEnvname string `json:"conda_envname,omitempty"`
	// GPU资源,可选
	GPUResource GPUResource `json:"gpu_resource,omitempty"`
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
