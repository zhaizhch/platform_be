package repo

import (
	"context"
	"strings"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/ticketmanager/api"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	// SortOrderAsc represents ascending sort order
	SortOrderAsc = "ASC"
	// SortOrderDesc represents descending sort order
	SortOrderDesc = "DESC"
)

// CreateTicket create a new ticket
func (ticketRepo *ticketRepo) CreateTicket(ctx context.Context, db *gorm.DB, ticket *api.Ticket) error {
	return db.WithContext(ctx).Create(ticket).Error
}

// CreateTicketLog create ticket activity log
func (ticketRepo *ticketRepo) CreateTicketLog(ctx context.Context, db *gorm.DB, log *api.TicketLog) error {
	return db.WithContext(ctx).Create(log).Error
}

// applyFilters applies all the filter conditions to the query
func (ticketRepo *ticketRepo) applyFilters(query *gorm.DB, req *api.ListTicketsParams) *gorm.DB {
	// Apply organization_id filter
	if !req.OrganizationID.IsEmpty() {
		query = query.Where("organization_id = ?", req.OrganizationID)
	}

	// Apply project_id filter
	if len(req.ProjectIDs) > 0 {
		query = query.Where("project_id IN ?", req.ProjectIDs)
	}

	// Apply creator_id filter
	if req.CreatorID > 0 {
		query = query.Where("creator_id = ?", req.CreatorID)
	}

	// Apply type filter
	if len(req.Types) > 0 {
		query = query.Where("type IN ?", req.Types)
	}

	// Apply status filter
	if len(req.Statuses) > 0 {
		query = query.Where("status IN ?", req.Statuses)
	}

	// Apply title filter
	if req.Title != nil && *req.Title != "" {
		query = query.Where("title LIKE ?", "%"+*req.Title+"%")
	}

	// Apply created_at_start filter
	if req.CreatedAtStart != nil && *req.CreatedAtStart != "" {
		startTime, err := time.Parse("2006-01-02", *req.CreatedAtStart)
		if err == nil {
			query = query.Where("created_at >= ?", startTime)
		}
	}

	// Apply created_at_end filter
	if req.CreatedAtEnd != nil && *req.CreatedAtEnd != "" {
		endTime, err := time.Parse("2006-01-02", *req.CreatedAtEnd)
		if err == nil {
			// Add one day to include the end date
			endTime = endTime.AddDate(0, 0, 1)
			query = query.Where("created_at < ?", endTime)
		}
	}

	return query
}

// applySorting applies sorting logic to the query
func (ticketRepo *ticketRepo) applySorting(query *gorm.DB, req *api.ListTicketsParams) *gorm.DB {
	col := req.Sort
	if col == "" {
		col = "created_at"
	}

	// Special sorting logic for duration column
	if col == "duration" {
		desc := SortOrderDesc
		if strings.EqualFold(req.Order, SortOrderAsc) {
			desc = SortOrderAsc
		}

		// 直接使用 Order 方法传入完整排序表达式
		query = query.Order("CASE WHEN status IN ('CLOSE', 'REJECTED', 'CANCELED') THEN 1 ELSE 0 END " + SortOrderAsc).
			Order("created_at " + desc)
	} else {
		// Normal sorting logic
		desc := true
		if strings.EqualFold(req.Order, SortOrderAsc) {
			desc = false
		}
		query = query.Order(clause.OrderByColumn{
			Column: clause.Column{Name: col},
			Desc:   desc,
		})
	}

	return query
}

// ListTickets list tickets with filters
func (ticketRepo *ticketRepo) ListTickets(
	ctx context.Context,
	db *gorm.DB,
	req *api.ListTicketsParams,
) ([]*api.Ticket, int64, error) {
	var tickets []*api.Ticket
	var total int64
	query := db.WithContext(ctx).Model(&api.Ticket{})

	// Apply filters
	query = ticketRepo.applyFilters(query, req)

	// Get total count
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	// Apply sorting
	query = ticketRepo.applySorting(query, req)

	// Apply pagination
	query.Offset(req.Paging.Offset()).Limit(req.Limit())

	// Execute query
	if err := query.Find(&tickets).Error; err != nil {
		return nil, 0, err
	}

	return tickets, total, nil
}

// GetTicketById get ticket by ID
func (ticketRepo *ticketRepo) GetTicketByID(
	ctx context.Context,
	db *gorm.DB,
	ticketID types.UUID,
) (*api.Ticket, error) {
	var ticket api.Ticket
	err := db.WithContext(ctx).Where("id = ?", ticketID).First(&ticket).Error
	return &ticket, err
}

// GetTicketLogs get ticket logs by ticket id ordered by created_at desc
func (ticketRepo *ticketRepo) GetTicketLogs(
	ctx context.Context,
	db *gorm.DB,
	ticketID types.UUID,
) ([]*api.TicketLog, error) {
	var logs []*api.TicketLog
	err := db.WithContext(ctx).Where("ticket_id = ?", ticketID).Order("created_at DESC").Find(&logs).Error
	if err != nil {
		return nil, err
	}
	return logs, nil
}

// UpdateTicketStatus update ticket status and admin operator
func (ticketRepo *ticketRepo) UpdateTicketStatus(
	ctx context.Context,
	db *gorm.DB,
	ticketID types.UUID,
	status string,
	adminOperatorID *int64,
) error {
	updateFields := map[string]interface{}{
		"status":     status,
		"updated_at": time.Now(),
	}

	// Update admin operator if provided
	if adminOperatorID != nil {
		updateFields["admin_operator_id"] = *adminOperatorID
	}

	return db.WithContext(ctx).
		Model(&api.Ticket{}).
		Where("id = ?", ticketID).
		Updates(updateFields).Error
}
