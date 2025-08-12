package api

import (
	"gorm.io/datatypes"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
)

// TrainMetricsDetail 对应 train_metrics_detail 表的结构体
type TrainMetricsDetail struct {
	types.BaseModelIntID `gorm:"embedded"` // 包含 id, create_at, update_at, delete_at

	ProjectID     string         `gorm:"type:varchar(36);not null;comment:项目ID"`
	UserID        string         `gorm:"type:varchar(127);not null;comment:用户ID"`
	TrainID       string         `gorm:"type:varchar(36);not null;comment:训练ID"`
	MetricsDetail datatypes.JSON `gorm:"type:jsonb;comment:指标详情"`
	Step          int            `gorm:"type:int;not null;default:0;comment:步骤"`
	RecordTime    time.Time      `gorm:"type:timestamp with time zone;not null;default:current_timestamp;comment:记录时间"`
}

// TableName 表名设置
func (TrainMetricsDetail) TableName() string {
	return "train_metrics_detail"
}
