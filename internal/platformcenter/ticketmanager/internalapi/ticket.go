// Package internalapi provides internal APIs for ticket management.
package internalapi

import (
	"context"
	"errors"
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/ticketmanager/api"
	ticketrepo "gitlab.bjuci.io/platform-be/internal/platformcenter/ticketmanager/repo"

	"gorm.io/gorm"
)

// isUniqueConstraintError 检查是否是唯一约束冲突错误
func isUniqueConstraintError(err error) bool {
	if err == nil {
		return false
	}

	// 首先检查GORM的内置错误类型（最可靠的方式）
	return errors.Is(err, gorm.ErrDuplicatedKey)
}

// CreateTicketDirect creates a new ticket directly in the database without reference ticket logic.
// This function is intended for internal use where we don't have a full TicketBusiness instance
// and need to bypass some checks or logic (like refticket support).
func CreateTicketDirect(
	ctx context.Context,
	db *gorm.DB,
	ticket *api.Ticket,
) (*types.UUID, error) {
	logger := trace.GetLogger(ctx)
	logger.Infof("Starting direct ticket creation - Ticket: %+v", ticket)

	repo := ticketrepo.NewTicketRepo()

	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Directly insert ticket into database
		if err := repo.CreateTicket(ctx, tx, ticket); err != nil {
			// Check if it is a unique constraint error
			if isUniqueConstraintError(err) {
				logger.Infof("Ticket already exists, skipping creation: %v", err)
				return nil
			}
			logger.Errorf("Failed to create ticket: %v", err)
			return api.ErrInternal
		}
		logger.Infof("Successfully created ticket with ID: %s", ticket.ID.String())

		// Create initial log
		log := &api.TicketLog{
			BaseModelIntID: types.BaseModelIntID{},
			TicketID:       ticket.ID,
			OperatorID:     ticket.CreatorID,
			Action:         api.TicketActionCreate.String(), // Use constant from api package
			OldStatus:      nil,
			NewStatus:      ticket.Status,
			Comment:        nil,
		}

		if err := repo.CreateTicketLog(ctx, tx, log); err != nil {
			return fmt.Errorf("failed to create ticket log: %w", err)
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	return &ticket.ID, nil
}
