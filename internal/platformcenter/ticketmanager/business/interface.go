package business

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/ticketmanager/api"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
)

// TicketBusiness ticket business interface
type TicketBusiness interface {
	// CreateTicket create a new ticket
	CreateTicket(ctx context.Context, ticket *api.Ticket, refTicketID *types.UUID, comment *string) (*types.UUID, error)

	// ListTickets list tickets with filters
	ListTickets(ctx context.Context, req *api.ListTicketsParams) ([]*BizTicketListItem, int64, error)

	// GetTicketByID get ticket by id with activity logs
	GetTicketByID(ctx context.Context, header *common.Header, ticketID types.UUID) (*BizTicketDetail, error)

	// UpdateTicket update ticket status and add activity log
	UpdateTicket(ctx context.Context, header *common.Header, req *UpdateTicketRequest) error

	// GetTicketStats get ticket statisticss
	GetTicketStats(ctx context.Context, req *api.CountTicketsParams) (*api.TicketStatsResult, error)

	// // CheckProjectViewPermission checks if user has permission to view project
	// CheckProjectViewPermission(ctx context.Context, userID int64, projectID types.UUID, inManagementMode bool, failOnNonActive bool) error

	// // CheckTicketProcessPermission checks if user has permission to process tickets
	// CheckTicketProcessPermission(ctx context.Context, userID int64, projectID types.UUID, inManagementMode bool, failOnNonActive bool) error
}
