// Package entity defines the data entities for the training service.
package entity

import (
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/data"

	"gorm.io/datatypes"
)

// TrainDetailEntity 训练详情
type TrainDetailEntity struct {
	types.BaseModelIntID `gorm:"embedded"` // 包含 id, create_at, update_at, delete_at

	TrainID                   types.UUID              `gorm:"column:train_id"`                     // 训练ID
	Name                      string                  `gorm:"column:name"`                         // 名字
	Description               string                  `gorm:"column:description"`                  // 作业描述
	BeginTime                 *time.Time              `gorm:"column:begin_time"`                   // 训练开始时间
	EndTime                   *time.Time              `gorm:"column:end_time"`                     // 训练结束时间
	UserID                    int64                   `gorm:"column:user_id"`                      // 用户ID
	ProjectID                 types.UUID              `gorm:"column:project_id"`                   // 工作空间标识
	OrganizationID            types.UUID              `gorm:"column:organization_id"`              // 组织名称
	JobType                   string                  `gorm:"column:job_type"`                     // 训练任务类型:training/fine_tuning
	TrainFramework            string                  `gorm:"column:train_framework"`              // 训练框架:PyTorch/TensorFlow/MPI等
	FineTuneType              string                  `gorm:"column:fine_tune_type"`               // 微调类型:post_pre_train/sft/dpo/spo
	FineTuneParameterStrategy string                  `gorm:"column:fine_tune_parameter_strategy"` // 参数训练策略:FULL/LORA/Freeze/QLORA
	Model                     datatypes.JSON          `gorm:"column:model"`                        // 基础模型
	TrainDatasets             datatypes.JSON          `gorm:"column:train_datasets"`               // 训练和测试数据集配置
	HyperParameters           datatypes.JSON          `gorm:"column:hyper_parameters"`             // 超参数配置
	TrainCode                 datatypes.JSON          `gorm:"column:train_code"`                   // 训练脚本和命令
	RuntimeConfig             datatypes.JSON          `gorm:"column:runtime_config"`               // 运行环境和资源配置
	SchedulingConfig          datatypes.JSON          `gorm:"column:scheduling_config"`            // 调度参数配置
	TrainResults              datatypes.JSON          `gorm:"column:train_results"`                // 训练结果存放配置
	TrainResultsConfig        data.TrainResultsConfig `gorm:"-"`                                   // 训练结果配置 (不存数据库)
	TrainStatus               int32                   `gorm:"column:train_status"`                 // 训练状态
	RetryContext              string                  `gorm:"column:retry_context"`                // 重试上下文
	Token                     string                  `gorm:"column:token"`                        // 用户鉴权token
	Version                   int                     `gorm:"column:version"`                      // 版本
	RetryCount                int                     `gorm:"column:retry_count"`                  // 重试次数
	TrainMsg                  string                  `gorm:"column:train_msg"`                    // 训练结果
}

// TableName 表名设置
func (TrainDetailEntity) TableName() string {
	return "train_detail"
}
