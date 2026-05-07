// Package api provides data structures for the dataset manager.
package api

import (
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"

	"gorm.io/datatypes"
)

// Dataset 数据集表结构体
type Dataset struct {
	types.BaseModel

	Name            string                      `json:"name"              gorm:"not null;size:255"`
	CreatorID       int64                       `json:"creator_id"        gorm:"not null"`
	ClusterID       types.UUID                  `json:"cluster_id"        gorm:"type:uuid"`
	OrganizationID  types.UUID                  `json:"organization_id"   gorm:"type:uuid"`
	ProjectID       types.UUID                  `json:"project_id"        gorm:"type:uuid"`
	OwnerID         int64                       `json:"owner_id"          gorm:"not null"`
	OwnerType       types.OwnerType             `json:"owner_type"        gorm:"not null"` // 1 个人 2 项目共享 3 组织共享 4 平台共享
	Description     *string                     `json:"description"       gorm:"type:text"`
	Category        types.DatasetCategory       `json:"category"          gorm:"not null;size:255"`
	Format          types.DatasetFormat         `json:"format"            gorm:"not null;size:255"`
	Purpose         types.DatasetPurpose        `json:"purpose"           gorm:"not null;size:50"`
	Tags            datatypes.JSONSlice[string] `json:"tags"              gorm:"type:jsonb"` // 标签列表，JSONB数组格式存储
	Status          types.DatasetState          `json:"status"            gorm:"not null;size:50"`
	AvailableAt     *time.Time                  `json:"available_at"      gorm:"type:timestamp with time zone"`
	SourceName      string                      `json:"source_name"       gorm:"not null;size:255"`
	ExtraInfo       datatypes.JSON              `json:"extra_info"        gorm:"type:jsonb"`
	IsForAnnotation bool                        `json:"is_for_annotation" gorm:"not null;default:false"` // 是否用于标注
}

// TableName returns the table name for Dataset model
func (Dataset) TableName() string {
	return "dataset"
}

// DatasetVersion 数据集版本表结构体
type DatasetVersion struct {
	types.BaseModel

	DatasetID         types.UUID                `json:"dataset_id"          gorm:"not null;type:uuid"`
	Name              string                    `json:"name"                gorm:"not null;size:255"`
	Description       *string                   `json:"description"         gorm:"type:text"`
	TotalSizeBytes    *int64                    `json:"total_size_bytes"    gorm:"default:null"`
	InputSizeBytes    int64                     `json:"input_size_bytes"    gorm:"default:0"`
	AvailableAt       *time.Time                `json:"available_at"        gorm:"type:timestamp with time zone"`
	Status            types.DatasetVersionState `json:"status"              gorm:"not null;size:50"`
	ImportMethod      types.DatasetImportMethod `json:"import_method"       gorm:"not null;size:50"`
	SourceID          types.UUID                `json:"source_id"           gorm:"type:uuid"`
	StoragePath       string                    `json:"storage_path"        gorm:"size:500"`
	ExtraInfo         datatypes.JSON            `json:"extra_info"          gorm:"type:jsonb"`
	SaveasStoragePath string                    `json:"saveas_storage_path" gorm:"size:500"`
}

// TableName returns the table name for DatasetVersion model
func (DatasetVersion) TableName() string {
	return "dataset_version"
}

// DatasetVersionSource 数据集版本源表结构体
type DatasetVersionSource struct {
	types.BaseModel

	FileStoragePath string `json:"file_storage_path" gorm:"not null;size:500"`
}

// TableName returns the table name for DatasetVersionSource model
func (DatasetVersionSource) TableName() string {
	return "dataset_version_source"
}
