package types

import (
	"gorm.io/gorm"
	"gorm.io/plugin/soft_delete"
)

// BaseModel is the common fields of database model
type BaseModel struct {
	ID        UUID                  `gorm:"column:id;primaryKey;" json:"id"`
	CreatedAt Datetime              `gorm:"column:created_at;autoCreateTime:milli" json:"createdTime,omitempty"`
	UpdatedAt Datetime              `gorm:"column:updated_at;autoUpdateTime:milli" json:"updatedTime,omitempty"`
	DeletedAt soft_delete.DeletedAt `gorm:"column:deleted_at;softDelete:milli" json:"deletedTime,omitempty"`
}

// NewBaseModel creates BaseModel
func NewBaseModel(id UUID) BaseModel {
	return BaseModel{ID: id}
}

// BeforeCreate hook which will be called before create
func (m *BaseModel) BeforeCreate(tx *gorm.DB) (err error) {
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
	return m.DeletedAt > 0
}

// BaseModelIntID is the common fields of database model which id is int type
type BaseModelIntID struct {
	ID        int64                 `gorm:"column:id;primaryKey;autoIncrement;" json:"id"`
	CreatedAt Datetime              `gorm:"column:created_at;autoCreateTime:milli" json:"createdTime,omitempty"`
	UpdatedAt Datetime              `gorm:"column:updated_at;autoUpdateTime:milli" json:"updatedTime,omitempty"`
	DeletedAt soft_delete.DeletedAt `gorm:"column:deleted_at;softDelete:milli" json:"deletedTime,omitempty"`
}
