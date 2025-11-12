package api

import (
	"gitlab.bjuci.io/platform-be/internal/common/types"

	"gorm.io/datatypes"
)

// Ticket 工单主表结构体
type Ticket struct {
	types.BaseModel

	Title           string         `json:"title"             gorm:"not null;size:200"`
	Description     *string        `json:"description"       gorm:"type:text"`
	Status          string         `json:"status"            gorm:"not null;size:50"`
	Type            string         `json:"type"              gorm:"not null;size:50"`
	CreatorID       int64          `json:"creator_id"        gorm:"not null"`
	OrganizationID  types.UUID     `json:"organization_id"   gorm:"type:uuid"`
	ProjectID       types.UUID     `json:"project_id"        gorm:"type:uuid"`
	AdminOperatorID int64          `json:"admin_operator_id"`
	ExtraInfo       datatypes.JSON `json:"extra_info"        gorm:"not null;type:jsonb"`
	Restart         int32          `json:"restart"           gorm:"default:0"` // restart次数（0表示未重启，1表示已重启1次）
	// 废弃，基于最新prd，不展示终态工单耗时
	// Duration        *int64         `json:"duration" gorm:"type:bigint"` // 终态工单的持续时间（秒），非终态为空
}

// TableName returns the table name for Ticket model
func (Ticket) TableName() string {
	return "ticket"
}

// TicketLog 工单活动日志表结构体
type TicketLog struct {
	types.BaseModelIntID

	TicketID   types.UUID `json:"ticket_id"   gorm:"not null;type:uuid"`
	OperatorID int64      `json:"operator_id" gorm:"not null"`
	Action     string     `json:"action"      gorm:"not null;size:50"`
	OldStatus  *string    `json:"old_status"  gorm:"size:50"`
	NewStatus  string     `json:"new_status"  gorm:"size:50"`
	Comment    *string    `json:"comment"     gorm:"type:text"`
}

// TableName returns the table name for TicketLog model
func (TicketLog) TableName() string {
	return "ticket_log"
}
