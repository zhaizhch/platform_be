package api

import (
	"gorm.io/datatypes"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
)

// Status 训练状态
type Status int

const (
	// Init 初始化
	Init Status = iota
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

// TrainDetail 训练详情
type TrainDetail struct {
	types.BaseModelIntID `gorm:"embedded"` // 包含 id, create_at, update_at, delete_at

	TrainID                   string         `gorm:"type:varchar(36);not null;comment:训练ID"`                            // uuid
	Name                      string         `gorm:"type:varchar(255);not null;comment:名字"`                             // varchar
	Description               string         `gorm:"type:text;comment:作业描述"`                                          // text
	BeginTime                 *time.Time     `gorm:"comment:训练开始时间"`                                                // date
	EndTime                   *time.Time     `gorm:"comment:训练结束时间"`                                                // date
	UserID                    string         `gorm:"type:varchar(127);not null;comment:用户ID"`                           // varchar
	ProjectID                 string         `gorm:"type:varchar(127);not null;comment:工作空间标识"`                     // varchar
	ExperimentID              string         `gorm:"type:varchar(127);comment:实验名称"`                                  // varchar
	OrganizationID            string         `gorm:"type:varchar(127);not null;comment:组织名称"`                         // varchar
	JobType                   string         `gorm:"type:varchar(50);not null;comment:训练任务类型:training/fine_tuning"` // varchar
	TrainFramework            string         `gorm:"type:varchar(50);comment:训练框架:PyTorch/TensorFlow/MPI等"`          // varchar
	FineTuneType              string         `gorm:"type:varchar(50);comment:微调类型:post_pre_train/sft/dpo/spo"`        // varchar
	FineTuneParameterStrategy string         `gorm:"type:varchar(50);comment:参数训练策略:FULL/LORA/Freeze/QLORA"`        // varchar
	Model                     datatypes.JSON `gorm:"type:json;comment:基础模型"`                                          // JSONB
	TrainDatasets             datatypes.JSON `gorm:"type:json;comment:训练和测试数据集配置"`                              // JSONB
	HyperParameters           datatypes.JSON `gorm:"type:json;comment:超参数配置"`                                        // JSONB
	TrainCode                 datatypes.JSON `gorm:"type:json;comment:训练脚本和命令"`                                    // JSONB
	RuntimeConfig             datatypes.JSON `gorm:"type:json;comment:运行环境和资源配置"`                                // JSONB
	SchedulingConfig          datatypes.JSON `gorm:"type:json;comment:调度参数配置"`                                      // JSONB (注意原表中字段名拼写错误已修正)
	TrainResults              datatypes.JSON `gorm:"type:json;comment:训练结果存放配置"`                                  // JSONB
	TrainStatus               Status         `gorm:"type:smallint;not null;default:0;comment:训练状态"`                   // SMALLINT
	RetryContext              string         `gorm:"type:text;comment:重试上下文"`                                        // text
	Token                     string         `gorm:"type:varchar(511);comment:用户鉴权token"`                             // varchar
	Version                   int            `gorm:"type:int;not null;default:1;comment:版本"`                            // int
	RetryCount                int            `gorm:"type:int;not null;default:0;comment:重试次数"`                        // int
	TrainMsg                  string         `gorm:"type:varchar(1023);comment:训练结果"`                                 // varchar
}

// TableName 表名设置
func (TrainDetail) TableName() string {
	return "train_detail"
}
