package repo

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/platformcenter/ticketmanager/api"

	"gorm.io/gorm"
)

// TicketRepo ticket repository interface
type TicketRepo interface {
	// CreateTicket create a new ticket
	CreateTicket(ctx context.Context, db *gorm.DB, ticket *api.Ticket) error

	// CreateTicketLog create ticket activity log
	CreateTicketLog(ctx context.Context, db *gorm.DB, log *api.TicketLog) error
}

type ticketRepo struct {
}

func NewTicketRepo() TicketRepo {
	return &ticketRepo{}
}
