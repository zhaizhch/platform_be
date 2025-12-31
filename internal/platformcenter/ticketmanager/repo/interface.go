// Package repo provides repository interfaces and implementations for ticket management.
package repo

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/ticketmanager/api"

	"gorm.io/gorm"
)

// TicketRepo ticket repository interface
type TicketRepo interface {
	// CreateTicket create a new ticket
	CreateTicket(ctx context.Context, db *gorm.DB, ticket *api.Ticket) error

	// CreateTicketLog create ticket activity log
	CreateTicketLog(ctx context.Context, db *gorm.DB, log *api.TicketLog) error

	// CheckAndIncrementRestartCount checks if ticket can be restarted and increments restart count
	// Uses SELECT FOR UPDATE to prevent race conditions
	// Returns error if ticket has already been restarted
	CheckAndIncrementRestartCount(ctx context.Context, tx *gorm.DB, ticketID types.UUID) error

	// ListTickets list tickets with filters
	ListTickets(ctx context.Context, db *gorm.DB, req *api.ListTicketsParams) ([]*api.Ticket, int64, error)

	// GetTicketByID get ticket by ID
	GetTicketByID(ctx context.Context, db *gorm.DB, ticketID types.UUID) (*api.Ticket, error)

	// GetTicketByIDForUpdate get ticket by ID with FOR UPDATE locking
	GetTicketByIDForUpdate(ctx context.Context, tx *gorm.DB, ticketID types.UUID) (*api.Ticket, error)

	// GetTicketLogs get ticket logs by ticket id ordered by created_at desc
	GetTicketLogs(ctx context.Context, db *gorm.DB, ticketID types.UUID) ([]*api.TicketLog, error)

	// UpdateTicketFields updates ticket fields
	UpdateTicketFields(
		ctx context.Context,
		db *gorm.DB,
		ticketID types.UUID,
		fields map[string]interface{},
	) error

	// CountTicketsByType counts tickets grouped by type with filters
	CountTicketsByType(ctx context.Context, db *gorm.DB, req *api.CountTicketsParams) (map[string]int64, error)

	// CountTicketsByStatus counts tickets grouped by status with filters
	CountTicketsByStatus(ctx context.Context, db *gorm.DB, req *api.CountTicketsParams) (map[string]int64, error)

	// GetTicketByDatasetAndVersionForUpdate get ticket by dataset_id and version_id with row lock (SELECT FOR UPDATE)
	// Used in failover to prevent concurrent updates
	GetTicketByDatasetAndVersionForUpdate(
		ctx context.Context,
		tx *gorm.DB,
		datasetID string,
		versionID string,
	) (*api.Ticket, error)

	// GetTicketByModelAndRevisionForUpdate get ticket by model_id and revision_id with row lock (SELECT FOR UPDATE)
	// Used in failover to prevent concurrent updates
	GetTicketByModelAndRevisionForUpdate(
		ctx context.Context,
		tx *gorm.DB,
		modelID string,
		revisionID string,
	) (*api.Ticket, error)
}

type ticketRepo struct{}

// NewTicketRepo creates and returns a new instance of ticketRepo
func NewTicketRepo() TicketRepo {
	return &ticketRepo{}
}
