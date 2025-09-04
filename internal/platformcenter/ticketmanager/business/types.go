package business

import (
	"gitlab.bjuci.io/platform-be/internal/platformcenter/ticketmanager/api"
)

// BizTicketListItem represents a ticket list item in business layer with additional information
type BizTicketListItem struct {
	api.Ticket
	CreatorName       string
	OrganizationName  string
	AdminOperatorName string
	ProjectName       string
	Duration          *int64
}

// BizTicketDetail 工单详情业务层数据结构
type BizTicketDetail struct {
	api.Ticket
	CreatorName        string
	CreatorEmail       string
	OrganizationName   string
	AdminOperatorName  string
	AdminOperatorEmail string
	ProjectName        string
	ActivityLogs       []*BizActivityLog
}

// BizActivityLog 活动日志业务层数据结构
type BizActivityLog struct {
	api.TicketLog
	OperatorName  string
	OperatorEmail string
}
