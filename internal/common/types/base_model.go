package types

import (
	"time"

	"gorm.io/gorm"
)

// BaseModel is the common fields of database model
type BaseModel struct {
	ID        UUID           `gorm:"column:id;primaryKey;" json:"id"`
	CreatedAt time.Time      `gorm:"column:created_at;"    json:"created_at,omitempty"`
	UpdatedAt time.Time      `gorm:"column:updated_at;"    json:"updated_at,omitempty"`
	DeletedAt gorm.DeletedAt `gorm:"column:deleted_at;"    json:"deleted_at,omitempty"`
}

// NewBaseModel creates BaseModel
func NewBaseModel(id UUID) BaseModel {
	return BaseModel{ID: id}
}

// BeforeCreate hook which will be called before create
func (m *BaseModel) BeforeCreate(_ *gorm.DB) (err error) {
	if m == nil {
		return nil
	}
	if !m.ID.IsEmpty() { // do not generate id if it is set
		return nil
	}
	m.ID, err = NewRandomUUID()
	return err
}

// HasDeleted has deleted?
func (m *BaseModel) HasDeleted() bool {
	return m.DeletedAt.Valid
}

// BaseModelIntID is the common fields of database model which id is int type
type BaseModelIntID struct {
	ID        int64          `gorm:"column:id;primaryKey;autoIncrement;" json:"id"`
	CreatedAt time.Time      `gorm:"column:created_at;"                  json:"created_at,omitempty"`
	UpdatedAt time.Time      `gorm:"column:updated_at;"                  json:"updated_at,omitempty"`
	DeletedAt gorm.DeletedAt `gorm:"column:deleted_at;"                  json:"deleted_at,omitempty"`
}

// ColumnName defines common column name
type ColumnName = string

const (
	// CreatedAt indicates created_at column name
	CreatedAt ColumnName = "created_at"
	// UpdatedAt indicates updated_at column name
	UpdatedAt ColumnName = "updated_at"
)
