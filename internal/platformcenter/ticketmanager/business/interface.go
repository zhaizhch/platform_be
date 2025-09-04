package business

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/ticketmanager/api"
)

// TicketBusiness ticket business interface
type TicketBusiness interface {
	// CreateTicket create a new ticket
	CreateTicket(ctx context.Context, ticket *api.Ticket, refTicketID *types.UUID, comment *string) (*types.UUID, error)

	// ListTickets list tickets with filters
	ListTickets(ctx context.Context, req *api.ListTicketsParams) ([]*BizTicketListItem, int64, error)
}
