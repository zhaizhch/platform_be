package domain

import (
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
)

// ModelEntity 模型实体 - Domain层结构体，用于数据库映射
type ModelEntity struct {
	types.BaseModel

	Name           string      `json:"name" gorm:"not null;size:255"`
	Type           string      `json:"type" gorm:"not null;size:50;check:type IN ('LLM', 'EMBEDDING', 'RERANK', 'MLLM', 'MOE')"`
	Usage          string      `json:"usage" gorm:"not null;size:50"`
	Language       string      `json:"language" gorm:"not null;size:50;check:language IN ('EN', 'CN', 'CN_EN', 'OTHERS')"`
	CreatorID      int64       `json:"creator_id" gorm:"not null"`
	Builtin        bool        `json:"builtin" gorm:"default:false"`
	Recommended    bool        `json:"recommended" gorm:"default:false"`
	ClusterID      types.UUID  `json:"cluster_id" gorm:"not null;type:uuid"`
	OrganizationID *types.UUID `json:"organization_id" gorm:"type:uuid"`
	ProjectID      *types.UUID `json:"project_id" gorm:"type:uuid"`
	OwnerID        *int64      `json:"owner_id"`
	Frameworks     []string    `json:"frameworks" gorm:"type:text[];not null;default:'{}'"`
	Description    *string     `json:"description" gorm:"type:text"`
	Readme         string      `json:"readme" gorm:"not null;type:text"`
	State          string      `json:"state" gorm:"not null;size:50;default:'UNAVAILABLE';check:state IN ('IMPORTING', 'AVAILABLE', 'UNAVAILABLE')"`
	SourceWebsite  *string     `json:"source_website" gorm:"size:50;check:source_website IS NULL OR source_website = '' OR source_website IN ('HUGGINGFACE', 'MODELSCOPE')"`
	SourceModelID  *string     `json:"source_model_id" gorm:"size:255"`
	Specs          []byte      `json:"specs" gorm:"type:jsonb;default:'{}'"`
	ExtraInfo      []byte      `json:"extra_info" gorm:"type:jsonb;default:'{}'"`
}

// TableName 返回表名
func (ModelEntity) TableName() string {
	return "models"
}

// ModelRevisionEntity 模型版本实体 - Domain层结构体
type ModelRevisionEntity struct {
	types.BaseModel

	Name              string     `json:"name" gorm:"not null;size:255"`
	ModelID           types.UUID `json:"model_id" gorm:"not null;type:uuid"`
	Description       *string    `json:"description" gorm:"type:text"`
	AvailableAt       *time.Time `json:"available_at"`
	State             string     `json:"state" gorm:"not null;size:50;check:state IN ('IMPORTING', 'AVAILABLE', 'UNAVAILABLE')"`
	ImportMethod      string     `json:"import_method" gorm:"not null;size:50;check:import_method IN ('DOWNLOAD', 'ManualCopy', 'SaveAs')"`
	SourceID          types.UUID `json:"source_id" gorm:"not null;type:uuid"`
	FileMountPath     *string    `json:"file_mount_path" gorm:"size:255"`
	SaveAsStoragePath *string    `json:"saveas_storage_path" gorm:"size:255"`
	Readme            string     `json:"readme" gorm:"not null;type:text"`
	Files             []byte     `json:"files" gorm:"type:jsonb;default:'[]'"`
	ExtraInfo         []byte     `json:"extra_info" gorm:"type:jsonb;default:'{}'"`

	// 关联关系
	Model  *ModelEntity               `json:"model" gorm:"foreignKey:ModelID;references:ID;constraint:OnDelete:CASCADE"`
	Source *ModelRevisionSourceEntity `json:"source" gorm:"foreignKey:SourceID;references:ID;constraint:OnDelete:CASCADE"`
}

// TableName 返回表名
func (ModelRevisionEntity) TableName() string {
	return "model_revisions"
}

// ModelRevisionSourceEntity 模型版本源实体 - Domain层结构体
type ModelRevisionSourceEntity struct {
	types.BaseModel

	SourceWebsite   *string `json:"source_website" gorm:"size:255"`
	SourceModelID   *string `json:"source_model_id" gorm:"size:255"`
	SourceVersion   *string `json:"source_version" gorm:"size:255"`
	Status          string  `json:"status" gorm:"not null;check:status IN ('Downloading', 'Available')"`
	FileStoragePath string  `json:"file_storage_path" gorm:"not null;size:255"`
}

// TableName 返回表名
func (ModelRevisionSourceEntity) TableName() string {
	return "model_revision_sources"
}

// ModelRevisionJobEntity 模型版本任务实体 - Domain层结构体
type ModelRevisionJobEntity struct {
	types.BaseModel

	PID               int         `json:"pid" gorm:"not null"`
	Status            string      `json:"status" gorm:"not null;size:50;check:status IN ('PENDING', 'RUNNING', 'COMPLETED', 'CANCELED', 'FAILED')"`
	SourceID          *types.UUID `json:"source_id" gorm:"type:uuid"`
	FileStoragePath   string      `json:"file_storage_path" gorm:"not null;size:255"`
	JobType           string      `json:"job_type" gorm:"not null;size:50;check:job_type IN ('COPY', 'DOWNLOAD')"`
	SourceWebsite     *string     `json:"source_website" gorm:"size:255"`
	SourceModelID     *string     `json:"source_model_id" gorm:"size:255"`
	SaveAsStoragePath *string     `json:"saveas_storage_path" gorm:"size:255"`

	// 关联关系
	Source *ModelRevisionSourceEntity `json:"source" gorm:"foreignKey:SourceID;references:ID;constraint:OnDelete:SET NULL"`
}

// TableName 返回表名
func (ModelRevisionJobEntity) TableName() string {
	return "model_revision_jobs"
}
