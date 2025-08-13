package business

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/platformcenter/ticketmanager/api"
)

// TicketBusiness ticket business logic interface
type TicketBusiness interface {
	// CreateTicket create a new ticket
	CreateTicket(ctx context.Context, req *api.CreateTicketRequest) (*api.Ticket, error)
}
