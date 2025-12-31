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

// CreateTicket create a new ticket
func (ticketRepo *ticketRepo) CreateTicket(ctx context.Context, db *gorm.DB, ticket *api.Ticket) error {
	return db.WithContext(ctx).Create(ticket).Error
}

// CreateTicketLog create ticket activity log
func (ticketRepo *ticketRepo) CreateTicketLog(ctx context.Context, db *gorm.DB, log *api.TicketLog) error {
	return db.WithContext(ctx).Create(log).Error
}

// CheckAndIncrementRestartCount checks if ticket can be restarted and increments restart count
// Uses SELECT FOR UPDATE to prevent race conditions
// Returns error if ticket has already been restarted
func (ticketRepo *ticketRepo) CheckAndIncrementRestartCount(
	ctx context.Context,
	tx *gorm.DB,
	ticketID types.UUID,
) error {
	var ticket api.Ticket
	// Lock the ticket record for update
	if err := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", ticketID).First(&ticket).Error; err != nil {
		return err
	}

	// Check if ticket has already been restarted (only allow restart once)
	if ticket.Restart >= 1 {
		return gorm.ErrInvalidData // Using standard gorm error to indicate validation failure
	}

	// Increment restart count
	if err := tx.Model(&api.Ticket{}).Where("id = ?", ticketID).Update("restart", ticket.Restart+1).Error; err != nil {
		return err
	}

	return nil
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
		if id, err := types.ParseUUID(*req.Title); err == nil {
			query = query.Where("id = ?", id.String())
		} else {
			query = query.Where("title LIKE ?", "%"+*req.Title+"%")
		}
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
		desc := types.SortOrderDesc
		if strings.EqualFold(req.Order, types.SortOrderAsc) {
			desc = types.SortOrderAsc
		}

		// 直接使用 Order 方法传入完整排序表达式
		query = query.Order("CASE WHEN status IN ('CLOSE', 'REJECTED', 'CANCELED') THEN 1 ELSE 0 END " + types.SortOrderAsc).
			Order("created_at " + desc)
	} else {
		// Normal sorting logic
		desc := true
		if strings.EqualFold(req.Order, types.SortOrderAsc) {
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

// GetTicketByIDForUpdate retrieves a ticket by id using SELECT ... FOR UPDATE locking.
// tx must be a transaction DB handle.
func (ticketRepo *ticketRepo) GetTicketByIDForUpdate(
	ctx context.Context,
	tx *gorm.DB,
	ticketID types.UUID,
) (*api.Ticket, error) {
	var ticket api.Ticket
	// Use locking clause to obtain a row-level lock
	err := tx.WithContext(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ?", ticketID).
		First(&ticket).
		Error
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

// UpdateTicketFields updates arbitrary fields of a ticket by id.
// The caller must provide the fields to update in `fields` map.
func (ticketRepo *ticketRepo) UpdateTicketFields(
	ctx context.Context,
	db *gorm.DB,
	ticketID types.UUID,
	fields map[string]interface{},
) error {
	if fields == nil {
		return nil
	}

	return db.WithContext(ctx).
		Model(&api.Ticket{}).
		Where("id = ?", ticketID).
		Updates(fields).Error
}

// (already defined above)

// CountTicketsByType counts tickets grouped by type with filters
func (ticketRepo *ticketRepo) CountTicketsByType(
	ctx context.Context,
	db *gorm.DB,
	req *api.CountTicketsParams,
) (map[string]int64, error) {
	var results []map[string]interface{}
	query := db.WithContext(ctx).Model(&api.Ticket{})

	// Apply filters
	query = ticketRepo.applyCountFilters(query, req)

	// Group by type and count
	if err := query.Select("type, count(*) as count").Group("type").Find(&results).Error; err != nil {
		return nil, err
	}

	// Convert to map
	countMap := make(map[string]int64)
	for _, r := range results {
		if typeVal, ok := r["type"].(string); ok {
			if countVal, ok := r["count"].(int64); ok {
				countMap[typeVal] = countVal
			}
		}
	}

	return countMap, nil
}

// CountTicketsByStatus counts tickets grouped by status with filters
func (ticketRepo *ticketRepo) CountTicketsByStatus(
	ctx context.Context,
	db *gorm.DB,
	req *api.CountTicketsParams,
) (map[string]int64, error) {
	type Result struct {
		Status string `json:"status"`
		Count  int64  `json:"count"`
	}

	var results []Result
	query := db.WithContext(ctx).Model(&api.Ticket{})

	// Apply filters
	query = ticketRepo.applyCountFilters(query, req)

	// Group by status and count
	if err := query.Select("status, count(*) as count").Group("status").Find(&results).Error; err != nil {
		return nil, err
	}

	// Categorize statuses according to requirements:
	// 1. New (新建) - TO_BE_PROCESSED
	// 2. Intermediate states (中间状态) - PROCESSING, TO_BE_ACCEPTED (aggregated)
	// 3. Final state (终态) - CLOSE, REJECTED, CANCELED (aggregated)
	categorizedCountMap := make(map[string]int64)
	categorizedCountMap["NEW"] = 0          // 新建
	categorizedCountMap["INTERMEDIATE"] = 0 // 中间状态
	categorizedCountMap["FINAL"] = 0        // 终态

	for _, r := range results {
		switch r.Status {
		case "TO_BE_PROCESSED":
			categorizedCountMap["NEW"] += r.Count
		case "PROCESSING", "TO_BE_ACCEPTED":
			categorizedCountMap["INTERMEDIATE"] += r.Count
		case "CLOSE", "REJECTED", "CANCELED":
			categorizedCountMap["FINAL"] += r.Count
		}
	}

	return categorizedCountMap, nil
}

// applyCountFilters applies filter conditions for CountTicketsParams
func (ticketRepo *ticketRepo) applyCountFilters(query *gorm.DB, req *api.CountTicketsParams) *gorm.DB {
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

	return query
}

// GetTicketByDatasetAndVersionForUpdate get ticket by dataset_id and version_id with row lock (SELECT FOR UPDATE)
// Used in failover to prevent concurrent updates
func (ticketRepo *ticketRepo) GetTicketByDatasetAndVersionForUpdate(
	ctx context.Context,
	tx *gorm.DB,
	datasetID string,
	versionID string,
) (*api.Ticket, error) {
	var ticket api.Ticket
	// Query extra_info jsonb field with SELECT FOR UPDATE
	// Note: This assumes PostgreSQL dialect
	err := tx.WithContext(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("extra_info ->> 'dataset_id' = ? AND extra_info ->> 'version_id' = ?", datasetID, versionID).
		First(&ticket).Error
	if err != nil {
		return nil, err
	}
	return &ticket, nil
}

// GetTicketByModelAndRevisionForUpdate get ticket by model_id and revision_id with row lock (SELECT FOR UPDATE)
// Used in failover to prevent concurrent updates
func (ticketRepo *ticketRepo) GetTicketByModelAndRevisionForUpdate(
	ctx context.Context,
	tx *gorm.DB,
	modelID string,
	revisionID string,
) (*api.Ticket, error) {
	var ticket api.Ticket
	// Query extra_info jsonb field with SELECT FOR UPDATE
	// Note: This assumes PostgreSQL dialect
	err := tx.WithContext(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("extra_info ->> 'model_id' = ? AND extra_info ->> 'revision_id' = ?", modelID, revisionID).
		First(&ticket).Error
	if err != nil {
		return nil, err
	}
	return &ticket, nil
}
