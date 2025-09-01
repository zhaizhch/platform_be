package entity

import (
	"gorm.io/datatypes"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
)

// Status 训练状态
type Status int

const (
	// Init 初始化
	Init Status = iota + 1
	// Pending 等待中
	Pending
	// Starting 启动中
	Starting
	// Running 运行中
	Running
	// Canceling 取消中
	Canceling
	// Canceled 已取消
	Canceled
	// Succeeded 成功
	Succeeded
	// Failed 失败
	Failed
)

// TrainDetailEntity 训练详情
type TrainDetailEntity struct {
	types.BaseModelIntID `gorm:"embedded"` // 包含 id, create_at, update_at, delete_at

	TrainID                   types.UUID     `gorm:"column:train_id" json:"train_id"`                                         // 训练ID
	Name                      string         `gorm:"column:name" json:"name"`                                                 // 名字
	Description               string         `gorm:"column:description" json:"description"`                                   // 作业描述
	BeginTime                 *time.Time     `gorm:"column:begin_time" json:"begin_time"`                                     // 训练开始时间
	EndTime                   *time.Time     `gorm:"column:end_time" json:"end_time"`                                         // 训练结束时间
	UserID                    int64          `gorm:"column:user_id" json:"user_id"`                                           // 用户ID
	ProjectID                 types.UUID     `gorm:"column:project_id" json:"project_id"`                                     // 工作空间标识
	ExperimentID              types.UUID     `gorm:"column:experiment_id" json:"experiment_id"`                               // 实验名称
	OrganizationID            types.UUID     `gorm:"column:organization_id" json:"organization_id"`                           // 组织名称
	JobType                   string         `gorm:"column:job_type" json:"job_type"`                                         // 训练任务类型:training/fine_tuning
	TrainFramework            string         `gorm:"column:train_framework" json:"train_framework"`                           // 训练框架:PyTorch/TensorFlow/MPI等
	FineTuneType              string         `gorm:"column:fine_tune_type" json:"fine_tune_type"`                             // 微调类型:post_pre_train/sft/dpo/spo
	FineTuneParameterStrategy string         `gorm:"column:fine_tune_parameter_strategy" json:"fine_tune_parameter_strategy"` // 参数训练策略:FULL/LORA/Freeze/QLORA
	Model                     datatypes.JSON `gorm:"column:model" json:"model"`                                               // 基础模型
	TrainDatasets             datatypes.JSON `gorm:"column:train_datasets" json:"train_datasets"`                             // 训练和测试数据集配置
	HyperParameters           datatypes.JSON `gorm:"column:hyper_parameters" json:"hyper_parameters"`                         // 超参数配置
	TrainCode                 datatypes.JSON `gorm:"column:train_code" json:"train_code"`                                     // 训练脚本和命令
	RuntimeConfig             datatypes.JSON `gorm:"column:runtime_config" json:"runtime_config"`                             // 运行环境和资源配置
	SchedulingConfig          datatypes.JSON `gorm:"column:scheduling_config" json:"scheduling_config"`                       // 调度参数配置
	TrainResults              datatypes.JSON `gorm:"column:train_results" json:"train_results"`                               // 训练结果存放配置
	TrainStatus               Status         `gorm:"column:train_status" json:"train_status"`                                 // 训练状态
	RetryContext              string         `gorm:"column:retry_context" json:"retry_context"`                               // 重试上下文
	Token                     string         `gorm:"column:token" json:"token"`                                               // 用户鉴权token
	Version                   int            `gorm:"column:version" json:"version"`                                           // 版本
	RetryCount                int            `gorm:"column:retry_count" json:"retry_count"`                                   // 重试次数
	TrainMsg                  string         `gorm:"column:train_msg" json:"train_msg"`                                       // 训练结果

}

// TableName 表名设置
func (TrainDetailEntity) TableName() string {
	return "train_detail"
}
