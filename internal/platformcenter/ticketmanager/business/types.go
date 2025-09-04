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
