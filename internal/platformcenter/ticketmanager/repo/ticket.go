package repo

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/platformcenter/ticketmanager/api"
	"gorm.io/gorm"
)

// CreateTicket create a new ticket
func (ticketRepo *ticketRepo) CreateTicket(ctx context.Context, db *gorm.DB, ticket *api.Ticket) error {
	return nil
}

// CreateTicketLog create ticket activity log
func (ticketRepo *ticketRepo) CreateTicketLog(ctx context.Context, db *gorm.DB, log *api.TicketLog) error {
	return nil
}
