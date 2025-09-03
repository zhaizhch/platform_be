package api

import (
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"

	"gorm.io/datatypes"
)

// PreprocessJob 预处理任务表结构体
type PreprocessJob struct {
	types.BaseModel

	Name            string         `json:"name"              gorm:"not null;size:100"`
	StartedAt       *time.Time     `json:"started_at"        gorm:"type:timestamp with time zone"`
	CompletedAt     *time.Time     `json:"completed_at"      gorm:"type:timestamp with time zone"`
	CreatorID       int64          `json:"creator_id"        gorm:"not null"`
	ClusterID       types.UUID     `json:"cluster_id"        gorm:"type:uuid"`
	OrganizationID  types.UUID     `json:"organization_id"   gorm:"type:uuid"`
	ProjectID       types.UUID     `json:"project_id"        gorm:"type:uuid"`
	DatasetID       types.UUID     `json:"dataset_id"        gorm:"not null;type:uuid"`
	VersionID       types.UUID     `json:"version_id"        gorm:"not null;type:uuid"`
	TargetVersionID types.UUID     `json:"target_version_id" gorm:"not null;type:uuid"`
	Status          string         `json:"status"            gorm:"not null;size:50"`
	Category        string         `json:"category"          gorm:"not null;size:255"`
	Format          string         `json:"format"            gorm:"not null;size:255"`
	Purpose         string         `json:"purpose"           gorm:"not null;size:50"`
	ResourceDetail  datatypes.JSON `json:"resource_detail"   gorm:"not null;type:jsonb"`
	JobStatus       string         `json:"job_status"        gorm:"size:50"`
	PreprocessMsg   string         `json:"preprocess_msg"    gorm:"size:255"`
	InputSizeBytes  int64          `json:"input_size_bytes"`
	TotalSizeBytes  *int64         `json:"total_size_bytes"`
}

// TableName returns the name of the database table used for storing PreprocessJob records.
// This method is used by GORM to determine the table name.
func (PreprocessJob) TableName() string {
	return "preprocess_job"
}
