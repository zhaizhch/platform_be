// Package entity defines the data entities for the training service.
package entity

import (
	"database/sql/driver"
	"encoding/json"
	"time"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
)

// TrainDetailEntity 训练详情
type TrainDetailEntity struct {
	types.BaseModelIntID `gorm:"embedded"` // 包含 id, create_at, update_at, delete_at

	TrainID                   types.UUID               `gorm:"column:train_id"`                     // 训练ID
	Name                      string                   `gorm:"column:name"`                         // 名字
	Description               string                   `gorm:"column:description"`                  // 作业描述
	BeginTime                 *time.Time               `gorm:"column:begin_time"`                   // 训练开始时间
	EndTime                   *time.Time               `gorm:"column:end_time"`                     // 训练结束时间
	UserID                    int64                    `gorm:"column:user_id"`                      // 用户ID
	ProjectID                 types.UUID               `gorm:"column:project_id"`                   // 工作空间标识
	OrganizationID            types.UUID               `gorm:"column:organization_id"`              // 组织名称
	JobType                   string                   `gorm:"column:job_type"`                     // 训练任务类型:training/fine_tuning
	TrainFramework            string                   `gorm:"column:train_framework"`              // 训练框架:PyTorch/TensorFlow/MPI等
	FineTuneType              string                   `gorm:"column:fine_tune_type"`               // 微调类型:post_pre_train/sft/dpo/spo
	FineTuneParameterStrategy string                   `gorm:"column:fine_tune_parameter_strategy"` // 参数训练策略:FULL/LORA/Freeze/QLORA
	Model                     ResourceIdentifiersAlias `gorm:"column:model;type:json"`              // 基础模型
	TrainDatasets             TrainDataset             `gorm:"column:train_datasets;type:json"`     // 训练和测试数据集配置
	HyperParameters           HyperParameters          `gorm:"column:hyper_parameters;type:json"`   // 超参数配置
	TrainCode                 api.TrainCodeConfig      `gorm:"column:train_code;type:json"`         // 训练脚本和命令
	RuntimeConfig             TrainingRuntimeConfig    `gorm:"column:runtime_config;type:json"`     // 运行环境和资源配置
	SchedulingConfig          SchedulingConfig         `gorm:"column:scheduling_config;type:json"`  // 调度参数配置
	TrainResults              TrainResults             `gorm:"column:train_results;type:json"`      // 训练结果存放配置
	TrainStatus               int32                    `gorm:"column:train_status"`                 // 训练状态
	RetryContext              string                   `gorm:"column:retry_context"`                // 重试上下文
	Token                     string                   `gorm:"column:token"`                        // 用户鉴权token
	Version                   int                      `gorm:"column:version"`                      // 版本
	RetryCount                int                      `gorm:"column:retry_count"`                  // 重试次数
	TrainMsg                  string                   `gorm:"column:train_msg"`                    // 训练结果
}

// TableName 表名设置
func (TrainDetailEntity) TableName() string {
	return "train_detail"
}

// ResourceIdentifiersAlias 定义一个别名类型用于实现sql.Scanner和driver.Valuer接口
type ResourceIdentifiersAlias []*api.ResourceIdentifier

// Value 实现 driver.Valuer 接口，用于将 ResourceIdentifiersAlias 序列化为 JSON 存储到数据库
func (r *ResourceIdentifiersAlias) Value() (driver.Value, error) {
	if r == nil {
		return nil, nil
	}
	return json.Marshal(r)
}

// Scan 实现 sql.Scanner 接口，用于从数据库中读取 JSON 并反序列化为 ResourceIdentifiersAlias
func (r *ResourceIdentifiersAlias) Scan(value interface{}) error {
	if value == nil {
		*r = ResourceIdentifiersAlias{}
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

	// 尝试将值解析为数组
	if err := json.Unmarshal(bytes, r); err != nil {
		// 如果解析失败，尝试解析为单个对象
		var singleObj *api.ResourceIdentifier
		if err := json.Unmarshal(bytes, &singleObj); err == nil && singleObj != nil {
			// 如果是单个对象，将其放入数组中
			*r = ResourceIdentifiersAlias{singleObj}
			return nil
		}
		// 如果两种方式都失败了，返回原始错误
		return err
	}
	return nil
}

// TrainDataset 训练数据集配置结构体
type TrainDataset struct {
	// 训练数据集的标识符列表,自由训练可以非必填
	Datasets []*api.ResourceIdentifier `json:"datasets,omitempty" gorm:"type:json"`
	// 训练数据集的采样比例,可选
	ValSize int32 `json:"val_size,omitempty"`
}

// Value 实现 driver.Valuer 接口，用于将 TrainDataset 序列化为 JSON 存储到数据库
func (t *TrainDataset) Value() (driver.Value, error) {
	if len(t.Datasets) == 0 && t.ValSize == 0 {
		return nil, nil
	}
	return json.Marshal(t)
}

// Scan 实现 sql.Scanner 接口，用于从数据库中读取 JSON 并反序列化为 TrainDataset
func (t *TrainDataset) Scan(value interface{}) error {
	if value == nil {
		*t = TrainDataset{}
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

// HyperParameters 超参数配置结构体
type HyperParameters struct {
	// 训练的轮数,可选
	Epochs int32 `json:"epochs,omitempty"`
	// 学习率,可选
	LearningRate float64 `json:"learning_rate,omitempty"`
	// 批次大小,可选
	BatchSize int32 `json:"batch_size,omitempty"`
	// 最大样本数,可选
	MaxSamples int32 `json:"max_samples,omitempty"`
	// 预热步数,可选
	WarmupSteps float64 `json:"warmup_steps,omitempty"`
	// 最大序列长度,可选
	MaxSeqLength int32 `json:"max_seq_length,omitempty"`
	// 最大梯度范数,可选
	MaxGradNorm float64 `json:"max_grad_norm,omitempty"`
	// 梯度累积步数,可选
	GradientAccumulationSteps int32 `json:"gradient_accumulation_steps,omitempty"`
	// 优化方法,可选
	OptimizationMethod string `json:"optimization_method,omitempty"`
	// LoRA参数,内联
	LoraParams *LoraParameters `json:"lora_params,omitempty"`
	// 日志记录步数,可选
	LoggingSteps int32 `json:"logging_steps,omitempty"`
	// 保存步数,可选
	SaveSteps int32 `json:"save_steps,omitempty"`
	// 数据模版类型 none/qwen/llama
	Template string `json:"template,omitempty"`
	// Deepspeed配置,可选
	Deepspeed *Deepspeed `json:"deepspeed,omitempty"`
	// 加速方式 fa2 / unsloth / liger_kernel
	AccelerateMode string `json:"accelerate_mode,omitempty"`
	// 分布训练方式 ddp / deepspeed / fsdp
	DistributionMode string `json:"distribution_mode,omitempty"`
	// SFT 训练独有参数
	SFTParams *SFTParameters `json:"sft_params,omitempty"`
	// PT 训练独有参数
	PTParams *PTParameters `json:"pt_params,omitempty"`
	// FSDP 训练参数
	FSDPParams *FSDPParams `json:"fsdp_params,omitempty"`
	// 其他自定义参数,以map形式存储
	ExtraParams map[string]interface{} `json:"extra_params,omitempty"`
	// 量化位数
	QuantizationBit int32 `json:"quantization_bit,omitempty"`
}

// isEmpty 检查 HyperParameters 是否为空值
func (h *HyperParameters) isEmpty() bool {
	if h.hasBasicParams() {
		return false
	}
	if h.hasAdvancedParams() {
		return false
	}
	if h.hasTrainingSpecificParams() {
		return false
	}
	return len(h.ExtraParams) == 0
}

// hasBasicParams 检查是否有基础参数
func (h *HyperParameters) hasBasicParams() bool {
	return h.Epochs != 0 || h.LearningRate != 0 || h.BatchSize != 0 ||
		h.MaxSamples != 0 || h.WarmupSteps != 0 || h.MaxSeqLength != 0 ||
		h.MaxGradNorm != 0 || h.GradientAccumulationSteps != 0 ||
		h.OptimizationMethod != ""
}

// hasAdvancedParams 检查是否有高级参数
func (h *HyperParameters) hasAdvancedParams() bool {
	return h.LoraParams != nil || h.LoggingSteps != 0 || h.SaveSteps != 0 ||
		h.Template != "" || h.Deepspeed != nil || h.AccelerateMode != "" ||
		h.DistributionMode != ""
}

// hasTrainingSpecificParams 检查是否有训练特定参数
func (h *HyperParameters) hasTrainingSpecificParams() bool {
	return h.SFTParams != nil || h.PTParams != nil
}

// SFTParameters Sft 训练独有参数
type SFTParameters struct {
	// 批次大小,可选
	BatchSize int32 `json:"batch_size,omitempty"`
	// 最大梯度范数,可选
	MaxGradNorm float64 `json:"max_grad_norm,omitempty"`
	// 验证集比例
	ValSize int32 `json:"val_size,omitempty"`
}

// PTParameters PrePostTrain 参数
type PTParameters struct {
	// 单设备训练批次大小
	PerDeviceTrainBatchSize int32 `json:"per_device_train_batch_size,omitempty"`
	// 学习率曲线(默认为cosine)
	LrSchedulerType string `json:"lr_scheduler_type,omitempty"`
	// 执行训练(默认为True)
	DoTrain bool `json:"do_train"`
	// 覆盖预处理缓存(默认为True)
	OverwriteCache bool `json:"overwrite_cache"`
	// 预处理线程数(默认为16)
	PreprocessingNumWorkers int32 `json:"preprocessing_num_workers,omitempty"`
	// 绘制损失曲线(默认为True)
	PlotLoss bool `json:"plot_loss"`
	// 覆盖输出目录(默认为True)
	OverwriteOutputDir bool `json:"overwrite_output_dir"`
	// 启用bfloat16精度(默认为True)
	BF16 bool `json:"bf16"`
	// 分布式通信超时时间(默认为180000000)
	DdpTimeout int64 `json:"ddp_timeout,omitempty"`
}

// Deepspeed Zero优化配置 DeepSpeed使用
type Deepspeed struct {
	// train_micro_batch_size_per_gpu : auto
	TrainMicroBatchSizePerGpu string `json:"train_micro_batch_size_per_gpu,omitempty"`
	// zero_optimization
	ZeroOptimization *ZeroOptimization `json:"zero_optimization,omitempty"`
}

// ZeroOptimization Zero优化配置
type ZeroOptimization struct {
	// stage 3
	Stage int32 `json:"stage,omitempty"`
	// offload_optimizer 子结构
	OffloadOptimizer *OffloadOptimizerConfig `json:"offload_optimizer,omitempty"`
	// offload_param 子结构
	OffloadParam *OffloadOptimizerConfig `json:"offload_param,omitempty"`
}

// FSDPParams FSDP参数配置
type FSDPParams struct {
	// fsdp_auto_wrap_policy选项
	FSDPAutoWrapPolicy string `json:"fsdp_auto_wrap_policy,omitempty"`

	// fsdp_backward_prefetch选项
	FSDPBackwardPrefetch string `json:"fsdp_backward_prefetch,omitempty"`

	// fsdp_forward_prefetch开关
	FSDPForwardPrefetch bool `json:"fsdp_forward_prefetch"`

	// fsdp_cpu_ram_efficient_loading开关
	FSDPCPURAMEfficientLoading bool `json:"fsdp_cpu_ram_efficient_loading"`

	// fsdp_offload_params开关
	FSDPOffloadParams bool `json:"fsdp_offload_params"`

	// fsdp_sharding_strategy选项
	FSDPShardingStrategy string `json:"fsdp_sharding_strategy,omitempty"`

	// fsdp_state_dict_type选项
	FSDPStateDictType string `json:"fsdp_state_dict_type,omitempty"`

	// fsdp_sync_module_states开关
	FSDPSyncModuleStates bool `json:"fsdp_sync_module_states"`

	// fsdp_use_orig_params开关
	FSDPUseOrigParams bool `json:"fsdp_use_orig_params"`
}

// Value 实现 driver.Valuer 接口，用于将 HyperParameters 序列化为 JSON 存储到数据库
func (h *HyperParameters) Value() (driver.Value, error) {
	// 检查是否为空值
	if h.isEmpty() {
		return nil, nil
	}
	return json.Marshal(h)
}

// Scan 实现 sql.Scanner 接口，用于从数据库中读取 JSON 并反序列化为 HyperParameters
func (h *HyperParameters) Scan(value interface{}) error {
	if value == nil {
		*h = HyperParameters{}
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

	return json.Unmarshal(bytes, h)
}

// LoraParameters LoRA参数配置结构体
type LoraParameters struct {
	// LoRA的秩,可选
	LoraRank int32 `json:"lora_rank,omitempty"`
	// LoRA的alpha值,可选
	LoraAlpha int32 `json:"lora_alpha,omitempty"`
	// LoRA的dropout率,可选
	LoraDropout float64 `json:"lora_dropout,omitempty"`
	// LoRA的目标模块,可选
	LoraTarget string `json:"lora_target,omitempty"`
	// 额外的目标模块,可选
	AdditionalTarget string `json:"additional_target,omitempty"`
}

// OffloadOptimizerConfig 表示 offload_optimizer 的配置结构
type OffloadOptimizerConfig struct {
	// 设备类型，例如 "cpu"
	Device string `json:"device,omitempty"`
	// 是否固定内存
	PinMemory bool `json:"pin_memory,omitempty"`
}

// TrainingRuntimeConfig 微调运行时配置结构体
type TrainingRuntimeConfig struct {
	// 环境变量,可选
	Envs map[string]string `json:"envs,omitempty"`
	// 队列ID,必填
	QueueID types.UUID `json:"queue_id,omitempty"`
	// 运行优先级
	Priority string `json:"priority,omitempty"`
	// 运行策略 选填
	Strategy string `json:"strategy,omitempty"`
	// 使用 map 存储不同类型的资源节点
	ResourceGroups map[string]*commonpb.ComputingQuotaItem `json:"resource_groups,omitempty"             gorm:"type:json"`
	// 镜像
	Image *api.ResourceIdentifier `json:"image,omitempty"`
	// EnableAutoFaultTolerance 是否开启自动容错（存于 runtime_config JSON）
	EnableAutoFaultTolerance bool `json:"enable_auto_fault_tolerance,omitempty"`
	// FtMaxRetries 自动容错允许的节点故障触发次数上限（口径上称 max retries；0=不限制）
	FtMaxRetries int32 `json:"ft_max_retries,omitempty"`
}

// Value 实现 driver.Valuer 接口，用于将 TrainingRuntimeConfig 序列化为 JSON 存储到数据库
func (t *TrainingRuntimeConfig) Value() (driver.Value, error) {
	// 检查是否为空值
	if len(t.Envs) == 0 &&
		t.QueueID.String() == "" &&
		t.Priority == "" &&
		t.Strategy == "" &&
		len(t.ResourceGroups) == 0 &&
		t.Image == nil &&
		!t.EnableAutoFaultTolerance &&
		t.FtMaxRetries == 0 {
		return nil, nil
	}
	return json.Marshal(t)
}

// Scan 实现 sql.Scanner 接口，用于从数据库中读取 JSON 并反序列化为 TrainingRuntimeConfig
func (t *TrainingRuntimeConfig) Scan(value interface{}) error {
	if value == nil {
		*t = TrainingRuntimeConfig{}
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

// SchedulingConfig 调度参数配置
type SchedulingConfig struct {
	// 调度策略
	Strategy string `json:"strategy,omitempty"`
	// 最大重试次数
	MaxRetries int32 `json:"max_retries,omitempty"`
	// 超时时间（秒）
	Timeout int64 `json:"timeout,omitempty"`
	// 其他自定义调度参数
	ExtraParams map[string]interface{} `json:"extra_params,omitempty"`
}

// Value 实现 driver.Valuer 接口，用于将 SchedulingConfig 序列化为 JSON 存储到数据库
func (s *SchedulingConfig) Value() (driver.Value, error) {
	// 检查是否为空值
	if s.Strategy == "" && s.MaxRetries == 0 && s.Timeout == 0 && len(s.ExtraParams) == 0 {
		return nil, nil
	}
	return json.Marshal(s)
}

// Scan 实现 sql.Scanner 接口，用于从数据库中读取 JSON 并反序列化为 SchedulingConfig
func (s *SchedulingConfig) Scan(value interface{}) error {
	if value == nil {
		*s = SchedulingConfig{}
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

	return json.Unmarshal(bytes, s)
}

// TrainResults 训练结果配置结构体
type TrainResults struct {
	// 结果存储位置,必填
	Location string `json:"location"`
	// 模型版本信息,训练任务中可选，支持多个模型
	ModelRevisions []api.ModelRevision `json:"model_revisions,omitempty"    gorm:"type:json"`
	// 数据集版本信息,必填
	DatasetVersionInfo []api.DatasetVersion `json:"dataset_version_info"         gorm:"type:json" binding:"required"`
	// RuntimeInfo 运行时信息,必填
	RuntimeInfo api.RuntimeImage `json:"runtime_info"                                  binding:"required"`
	// 训练生成的yaml
	Yaml interface{} `json:"yaml"                                          binding:"required"`
	// TaskJoBID 任务ID, 选填
	TaskKeyInfo api.TaskKeyInfo `json:"task_key_info,omitempty"`
	// StorageTokenInfo 存储凭证,可选
	StorageTokenInfo api.TaskKeyInfo `json:"storage_token_info,omitempty"`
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

// DatasetVersion 数据集版本信息 从数据集仓库拿到进行填充
type DatasetVersion struct {
	// 数据集的唯一标识符,必填
	DatasetID string `json:"dataset_id"   binding:"required"`
	// 数据集的存储,必填
	StoragePath string `json:"storage_path" binding:"required"`
	// 数据集的版本 必填
	VersionID string `json:"version_id"   binding:"required"`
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

// Value 实现 driver.Valuer 接口，用于将 TrainResults 序列化为 JSON 存储到数据库
func (t *TrainResults) Value() (driver.Value, error) {
	if t.Location == "" {
		return nil, nil
	}
	return json.Marshal(t)
}

// Scan 实现 sql.Scanner 接口，用于从数据库中读取 JSON 并反序列化为 TrainResults
func (t *TrainResults) Scan(value interface{}) error {
	if value == nil {
		*t = TrainResults{}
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
