package business

import (
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/ticketmanager/api"
)

// BizTicketListItem represents a ticket list item in business layer with additional information
type BizTicketListItem struct {
	api.Ticket
	AdminOperatorName  string
	CreatorName        string
	ProjectName        string
	OrganizationName   string
	ProjectStatus      string
	OrganizationStatus string
	Duration           *int64
}

// BizTicketDetail 工单详情业务层数据结构
type BizTicketDetail struct {
	api.Ticket
	AdminOperatorName  string
	AdminOperatorEmail string
	CreatorName        string
	CreatorEmail       string
	ProjectName        string
	OrganizationName   string
	ProjectStatus      string
	OrganizationStatus string
	ActivityLogs       []*BizActivityLog
}

// BizActivityLog 活动日志业务层数据结构
type BizActivityLog struct {
	api.TicketLog
	OperatorName  string
	OperatorEmail string
}

// UpdateTicketRequest represents the request for updating a ticket
type UpdateTicketRequest struct {
	TicketID   types.UUID   `json:"ticket_id"`   // Ticket ID to update
	Action     TicketAction `json:"action"`      // Action to perform
	OperatorID int64        `json:"operator_id"` // ID of the user performing the action
	IsAdmin    bool         `json:"is_admin"`    // Whether the operator is an admin
	Comment    *string      `json:"comment"`     // Optional comment for the action
}
