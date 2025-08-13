package business

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/platformcenter/ticketmanager/api"
	ticketrepo "gitlab.bjuci.io/platform-be/internal/platformcenter/ticketmanager/repo"

	"gorm.io/gorm"
)

// ticketBusiness implements TicketBusiness interface
type ticketBusiness struct {
	ticketRepo ticketrepo.TicketRepo
	db         *gorm.DB
}

// NewTicketBusiness creates a new ticket business instance
func NewTicketBusiness(db *gorm.DB) TicketBusiness {
	ticketRepo := ticketrepo.NewTicketRepo()
	return &ticketBusiness{
		ticketRepo: ticketRepo,
		db:         db,
	}
}

// CreateTicket creates a new ticket
func (b *ticketBusiness) CreateTicket(ctx context.Context, req *api.CreateTicketRequest) (*api.Ticket, error) {
	return nil, nil
}
