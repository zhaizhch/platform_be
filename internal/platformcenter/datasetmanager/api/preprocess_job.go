package api

import (
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"

	"gorm.io/datatypes"
)

// PreprocessJob 预处理任务表结构体
type PreprocessJob struct {
	types.BaseModel

	// Identifiers and ownership
	Name           string     `json:"name"            gorm:"not null;size:100"`
	Description    *string    `json:"description"     gorm:"type:text"`
	JobDescription *string    `json:"job_description" gorm:"type:text"`
	CreatorID      int64      `json:"creator_id"      gorm:"not null"`
	OrganizationID types.UUID `json:"organization_id" gorm:"type:uuid"`
	ProjectID      types.UUID `json:"project_id"      gorm:"type:uuid"`
	ClusterID      types.UUID `json:"cluster_id"      gorm:"type:uuid"`

	// Dataset linkage
	DatasetID       types.UUID `json:"dataset_id"        gorm:"not null;type:uuid"`
	VersionID       types.UUID `json:"version_id"        gorm:"not null;type:uuid"`
	TargetVersionID types.UUID `json:"target_version_id" gorm:"not null;type:uuid"`

	// Job classification
	Category DatasetCategory `json:"category" gorm:"not null;size:255"`
	Format   DatasetFormat   `json:"format"   gorm:"not null;size:255"`
	Purpose  string          `json:"purpose"  gorm:"not null;size:50"`

	// Status and lifecycle
	Status        types.State `json:"status"         gorm:"type:smallint;not null"`
	JobStatus     types.State `json:"job_status"     gorm:"type:smallint"`
	PreprocessMsg string      `json:"preprocess_msg" gorm:"size:255"`
	StartedAt     *time.Time  `json:"started_at"     gorm:"type:timestamp with time zone"`
	CompletedAt   *time.Time  `json:"completed_at"   gorm:"type:timestamp with time zone"`

	// Scheduling and resources
	// ResourceDetail datatypes.JSON `json:"resource_detail" gorm:"not null;type:jsonb"`
	// 废弃，由 ComputingQuotaItem 和 QueueID 替代
	ComputingQuotaItem datatypes.JSON `json:"computing_quota_item" gorm:"not null;type:jsonb"` // 计算资源配额项详情
	QueueID            types.UUID     `json:"queue_id"             gorm:"not null;type:uuid"`  // 队列ID

	// Size metrics
	InputSizeBytes int64  `json:"input_size_bytes"`
	TotalSizeBytes *int64 `json:"total_size_bytes"`
}

// TableName returns the name of the database table used for storing PreprocessJob records.
// This method is used by GORM to determine the table name.
func (PreprocessJob) TableName() string {
	return "preprocess_job"
}
