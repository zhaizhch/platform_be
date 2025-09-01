package entity

import (
	"gorm.io/datatypes"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
)

// TrainMetricsDetailEntity 对应 train_metrics_detail 表的结构体
type TrainMetricsDetailEntity struct {
	types.BaseModelIntID `gorm:"embedded"` // 包含 id, create_at, update_at, delete_at

	ProjectID     types.UUID     `gorm:"column:project_id" json:"project_id"`         // 项目ID
	UserID        int64          `gorm:"column:user_id" json:"user_id"`               // 用户ID
	TrainID       types.UUID     `gorm:"column:train_id" json:"train_id"`             // 训练ID
	MetricsDetail datatypes.JSON `gorm:"column:metrics_detail" json:"metrics_detail"` // 指标详情
	Step          int            `gorm:"column:step" json:"step"`                     // 步骤
	RecordTime    time.Time      `gorm:"column:record_time" json:"record_time"`       // 记录时间
}

// TableName 表名设置
func (TrainMetricsDetailEntity) TableName() string {
	return "train_metrics_detail"
}
