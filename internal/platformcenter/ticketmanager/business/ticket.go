package business

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/ticketmanager/api"
	ticketrepo "gitlab.bjuci.io/platform-be/internal/platformcenter/ticketmanager/repo"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/ticketmanager"

	"go.uber.org/zap"
	"google.golang.org/protobuf/encoding/protojson"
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
func (b *ticketBusiness) CreateTicket(
	ctx context.Context,
	ticket *api.Ticket,
	refTicketID *types.UUID,
	comment *string,
) (*types.UUID, error) {
	logger := trace.GetLogger(ctx)
	// 记录入参信息
	logger.Infof(
		"Starting ticket creation process - Ticket: %+v, RefTicketID: %v, Comment: %v",
		ticket,
		refTicketID,
		comment,
	)

	// 如果指定了refTicketID，说明是基于已有终态工单创建，提取该工单对应信息
	if refTicketID != nil {
		err := b.processReferenceTicket(ctx, ticket, refTicketID)
		if err != nil {
			return nil, err
		}
	}

	logger.Infof("Starting database transaction for ticket creation")
	err := b.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 直接插入工单到数据库
		if err := b.ticketRepo.CreateTicket(ctx, tx, ticket); err != nil {
			// 检查是否是唯一约束冲突错误
			if isUniqueConstraintError(err) {
				logger.Errorf("Unique constraint violation when creating ticket: %v", err)
				return NewErrAlreadyExists("a non-final ticket")
			}
			logger.Errorf("Failed to create ticket: %v", err)
			return NewErrInternal(err)
		}
		logger.Infof("Successfully created ticket with ID: %s", ticket.ID.String())

		// 在ticketlog中添加一条创建日志
		logComment := ""
		if comment != nil {
			logComment = *comment
		}

		log := &api.TicketLog{
			BaseModelIntID: types.BaseModelIntID{},
			TicketID:       ticket.ID,
			OperatorID:     ticket.CreatorID,
			Action:         TicketActionCreate.String(),
			OldStatus:      nil,
			NewStatus:      ticket.Status,
			Comment:        &logComment,
		}

		if err := b.ticketRepo.CreateTicketLog(ctx, tx, log); err != nil {
			return NewErrInternal(fmt.Errorf("failed to create ticket log: %w", err))
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	return &ticket.ID, nil
}

// isFinalStatus 检查工单状态是否为终态
func (b *ticketBusiness) isFinalStatus(status string) bool {
	ticketStatus := FromStringTicketStatus(status)
	return ticketStatus.IsFinal()
}

// processReferenceTicket handles the logic for creating a ticket based on a reference ticket
func (b *ticketBusiness) processReferenceTicket(
	ctx context.Context,
	ticket *api.Ticket,
	refTicketID *types.UUID,
) error {
	logger := trace.GetLogger(ctx)

	logger.Infof("Creating ticket from reference ticket: %s", refTicketID.String())
	refTicket, err := b.ticketRepo.GetTicketByID(ctx, b.db, *refTicketID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return NewErrNotFound("ticket", refTicketID.String())
		}
		return NewErrInternal(err)
	}

	// 检查该用户是否为工单owner，否则没有权限
	if refTicket.CreatorID != ticket.CreatorID {
		return NewErrPermissionDenied("ticket", refTicketID.String())
	}

	// 检查工单状态，非终态报错
	if !b.isFinalStatus(refTicket.Status) {
		return NewErrAlreadyExists("a non-final ticket")
	}

	// TODO: 调用dataset接口，检查version状态，empty状态才允许创建工单

	// 如果基于现有工单ID，赋值数据库中的内容
	ticket.Type = refTicket.Type
	ticket.OrganizationID = refTicket.OrganizationID
	ticket.ProjectID = refTicket.ProjectID
	ticket.ExtraInfo = refTicket.ExtraInfo

	return nil
}

// ListTickets 列出工单（业务层返回业务数据结构）
func (b *ticketBusiness) ListTickets(
	ctx context.Context,
	req *api.ListTicketsParams,
) ([]*BizTicketListItem, int64, error) {
	tickets, total, err := b.ticketRepo.ListTickets(ctx, b.db, req)
	if err != nil {
		return nil, 0, NewErrInternal(err)
	}

	// TODO: 获取用户名、项目名等名称（这里可以调用相应的服务获取真实数据）

	// Convert api.Ticket to business layer TicketListItem
	ticketList := make([]*BizTicketListItem, len(tickets))
	now := time.Now()

	for i, ticket := range tickets {
		// Calculate duration value (current time - CreatedAt for non-final state tickets)
		var duration *int64
		ticketStatus := FromStringTicketStatus(ticket.Status)
		if !ticketStatus.IsFinal() && !ticket.CreatedAt.IsZero() {
			secs := int64(now.Sub(ticket.CreatedAt).Seconds())
			duration = &secs
		}

		ticketList[i] = &BizTicketListItem{
			Ticket:            *ticket,
			CreatorName:       "real_user_name", // 替换为实际用户名获取逻辑
			OrganizationName:  "real_org_name",  // 替换为实际组织名获取逻辑
			AdminOperatorName: "real_admin_name",
			ProjectName:       "real_project_name",
			Duration:          duration,
		}
	}

	return ticketList, total, nil
}

// GetTicketByID get ticket by id with activity logs
func (b *ticketBusiness) GetTicketByID(
	ctx context.Context,
	header *common.Header,
	ticketID types.UUID,
) (*BizTicketDetail, error) {
	if header == nil || header.GetContext() == nil || header.GetUser() == nil {
		return nil, NewErrInternalWithMessage("invalid header which is nil or contains nil object")
	}

	logger := trace.GetLogger(ctx)
	logger.Infof("Starting GetTicketById - TicketID: %s", ticketID.String())

	// Get ticket details
	ticket, err := b.ticketRepo.GetTicketByID(ctx, b.db, ticketID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, NewErrNotFound("ticket", ticketID.String())
		}
		return nil, NewErrInternal(err)
	}

	// 如果非管理员，需要检查属主
	mgmtMode := header.GetContext().InManagementMode
	if !mgmtMode && ticket.CreatorID != header.GetUser().Id {
		// 返回无权限
		logger.Errorf("you are not allowed to get ticket detail owned by others, management mode: %v", mgmtMode)

		return nil, api.ErrPermissionDenied
	}

	// Get ticket logs
	logs, err := b.ticketRepo.GetTicketLogs(ctx, b.db, ticketID)
	if err != nil {
		return nil, NewErrInternal(err)
	}

	// Convert logs to business layer format
	activityLogs := make([]*BizActivityLog, len(logs))
	for i, log := range logs {
		activityLogs[i] = &BizActivityLog{
			TicketLog:     *log,
			OperatorName:  "real_operator_name", // TODO:wy  Get real operator name from user service
			OperatorEmail: "real_operator_email",
		}
	}

	// Build business layer ticket detail
	bizTicketDetail := &BizTicketDetail{
		Ticket:             *ticket,
		CreatorName:        "real_creator_name", // TODO:wy Get real creator name from user service
		CreatorEmail:       "real_creator_email",
		OrganizationName:   "real_organization_name",   // TODO:wy Get real organization name
		AdminOperatorName:  "real_admin_operator_name", // TODO:wy Get real admin operator name
		AdminOperatorEmail: "real_admin_operator_email",
		ProjectName:        "real_project_name", // TODO:wy Get real project name
		ActivityLogs:       activityLogs,
	}

	logger.Infof("GetTicketById completed successfully - TicketID: %s, LogCount: %d", ticketID, len(activityLogs))
	return bizTicketDetail, nil
}

// GetTicketStats get ticket statistics
func (b *ticketBusiness) GetTicketStats(
	ctx context.Context,
	req *api.CountTicketsParams,
) (*api.TicketStatsResult, error) {
	logger := trace.GetLogger(ctx)
	logger.Debugf("GetTicketStats called with params: %+v", req)

	// Initialize result
	result := &api.TicketStatsResult{
		ByType:   make(map[string]int64),
		ByStatus: make(map[string]int64),
	}

	// Get count by type directly from repo
	countByType, err := b.ticketRepo.CountTicketsByType(ctx, b.db, req)
	if err != nil {
		logger.Errorf("Failed to get ticket count by type: %v", err)
		return nil, NewErrInternal(err)
	}
	result.ByType = countByType

	// Get count by status (categorized) directly from repo
	countByStatus, err := b.ticketRepo.CountTicketsByStatus(ctx, b.db, req)
	if err != nil {
		logger.Errorf("Failed to get ticket count by status: %v", err)
		return nil, NewErrInternal(err)
	}

	result.ByStatus = countByStatus

	// Calculate total from countByType or countByStatus
	var total int64
	for _, count := range countByType {
		total += count
	}
	// If countByType is empty, calculate from countByStatus
	if total == 0 {
		for _, count := range countByStatus {
			total += count
		}
	}
	result.Total = total

	logger.Debugf("GetTicketStats completed - Total: %d, ByType: %+v, ByStatus: %+v",
		result.Total, result.ByType, result.ByStatus)
	return result, nil
}

// UpdateTicket update ticket status and add activity log
func (b *ticketBusiness) UpdateTicket(ctx context.Context, req *UpdateTicketRequest) error {
	logger := trace.GetLogger(ctx)
	logger.Infof(
		"Starting UpdateTicket - TicketID: %s, Action: %s, OperatorID: %d, IsAdmin: %v",
		req.TicketID.String(),
		req.Action,
		req.OperatorID,
		req.IsAdmin,
	)

	// Get and validate current ticket
	currentTicket, err := b.getCurrentTicket(ctx, req)
	if err != nil {
		return err
	}

	// Validate permissions
	if err := b.validateTicketPermissions(req, currentTicket, logger); err != nil {
		return err
	}

	// Extract version ID and validate status transition
	versionID, newStatus, err := b.validateAndPrepareUpdate(ctx, currentTicket, req)
	if err != nil {
		return err
	}

	// Execute pre-transaction operations
	if err := b.executePreTransactionOperations(ctx, req, currentTicket, versionID, logger); err != nil {
		return err
	}

	// Execute database transaction
	if err := b.executeTicketUpdateTransaction(ctx, req, currentTicket, newStatus); err != nil {
		return err
	}

	logger.Infof("UpdateTicket completed successfully - TicketID: %s, NewStatus: %s", req.TicketID.String(), newStatus)
	return nil
}

// getCurrentTicket retrieves and validates the existence of a ticket
func (b *ticketBusiness) getCurrentTicket(ctx context.Context, req *UpdateTicketRequest) (*api.Ticket, error) {
	currentTicket, err := b.ticketRepo.GetTicketByID(ctx, b.db, req.TicketID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, NewErrNotFound("ticket", req.TicketID.String())
		}
		return nil, NewErrInternal(err)
	}
	return currentTicket, nil
}

// validateTicketPermissions checks if the user has permission to update the ticket
func (b *ticketBusiness) validateTicketPermissions(
	req *UpdateTicketRequest,
	currentTicket *api.Ticket,
	logger *zap.SugaredLogger,
) error {
	if !req.IsAdmin && currentTicket.CreatorID != req.OperatorID {
		logger.Errorf("you are not allowed to update ticket owned by others, management mode: %v", req.IsAdmin)
		return api.ErrPermissionDenied
	}
	return nil
}

// validateAndPrepareUpdate extracts version ID, validates status transition, and determines new status
func (b *ticketBusiness) validateAndPrepareUpdate(
	ctx context.Context,
	currentTicket *api.Ticket,
	req *UpdateTicketRequest,
) (string, TicketStatus, error) {
	// Extract version ID from ticket's extra_info based on ticket type
	versionID, err := b.extractVersionIDFromTicket(currentTicket)
	if err != nil {
		trace.GetLogger(ctx).Errorf("Failed to extract version ID from ticket: %v", err)
		return "", "", NewErrInternal(fmt.Errorf("failed to extract version ID: %w", err))
	}

	// Validate status transition
	currentStatus := FromStringTicketStatus(currentTicket.Status)
	if err := b.validateStatusTransition(currentStatus, req.Action, versionID, req.IsAdmin); err != nil {
		return "", "", err
	}

	// Determine new status based on action
	newStatus, err := b.getNewStatusFromAction(req.Action)
	if err != nil {
		return "", "", err
	}

	return versionID, newStatus, nil
}

// executePreTransactionOperations handles dataset operations before database transaction
func (b *ticketBusiness) executePreTransactionOperations(
	ctx context.Context,
	req *UpdateTicketRequest,
	currentTicket *api.Ticket,
	versionID string,
	logger *zap.SugaredLogger,
) error {
	ticketType := api.FromStringTicketType(currentTicket.Type)

	// Call dataset interface for synchronous completion operation
	// This should only be done for user acceptance pass action on data/model import tickets
	if req.Action == TicketActionAcceptancePass &&
		(ticketType == api.TicketTypeDataImport || ticketType == api.TicketTypeModelImport) {
		if err := b.triggerSyncVersionComplete(ctx, currentTicket, versionID); err != nil {
			logger.Errorf("Failed to trigger sync version completion for ticket %s: %v", req.TicketID.String(), err)
			return NewErrInternal(fmt.Errorf("failed to trigger version completion: %w", err))
		}
	}

	return nil
}

// executeTicketUpdateTransaction performs the database transaction for ticket update
func (b *ticketBusiness) executeTicketUpdateTransaction(
	ctx context.Context,
	req *UpdateTicketRequest,
	currentTicket *api.Ticket,
	newStatus TicketStatus,
) error {
	// Determine admin operator ID for specific admin actions
	// Only accept, reject, and complete actions update the admin operator
	var adminOperatorID *int64
	if req.Action == TicketActionAccept || req.Action == TicketActionReject || req.Action == TicketActionComplete {
		adminOperatorID = &req.OperatorID
	}

	// Start transaction
	err := b.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Update ticket status
		if err := b.ticketRepo.UpdateTicketStatus(ctx, tx, req.TicketID, newStatus.String(), adminOperatorID); err != nil {
			trace.GetLogger(ctx).Errorf("Failed to update ticket status: %v", err)
			return NewErrInternal(err)
		}

		// Create activity log
		logComment := ""
		if req.Comment != nil {
			logComment = *req.Comment
		}

		log := &api.TicketLog{
			BaseModelIntID: types.BaseModelIntID{},
			TicketID:       req.TicketID,
			OperatorID:     req.OperatorID,
			Action:         req.Action.String(),
			OldStatus:      &currentTicket.Status, // 旧状态可能为空，故使用指针
			NewStatus:      newStatus.String(),
			Comment:        &logComment,
		}

		if err := b.ticketRepo.CreateTicketLog(ctx, tx, log); err != nil {
			trace.GetLogger(ctx).Errorf("Failed to create ticket log: %v", err)
			return NewErrInternal(fmt.Errorf("failed to create ticket log: %w", err))
		}

		return nil
	})

	return err
}

// getNewStatusFromAction determines the new status based on action
func (b *ticketBusiness) getNewStatusFromAction(action TicketAction) (TicketStatus, error) {
	switch action {
	case TicketActionAccept:
		return TicketStatusProcessing, nil
	case TicketActionComplete:
		return TicketStatusToBeAccepted, nil
	case TicketActionReject:
		return TicketStatusRejected, nil
	case TicketActionAcceptancePass:
		return TicketStatusClose, nil
	case TicketActionAcceptanceFail:
		return TicketStatusProcessing, nil
	case TicketActionCancel:
		return TicketStatusCanceled, nil
	default:
		return "", NewErrValidation("action", fmt.Sprintf("invalid action: %s", action))
	}
}

// validateStatusTransition validates if the status transition is allowed
func (b *ticketBusiness) validateStatusTransition(
	currentStatus TicketStatus,
	action TicketAction,
	versionID string,
	isAdmin bool,
) error {
	// Check permissions based on user role
	if err := b.validateActionPermissions(action, isAdmin); err != nil {
		return err
	}

	// Validate specific action transitions
	return b.validateSpecificActionTransition(currentStatus, action, versionID)
}

// validateActionPermissions checks if the user has permission to perform the action
func (b *ticketBusiness) validateActionPermissions(action TicketAction, isAdmin bool) error {
	if isAdmin && !action.IsAdminAction() {
		return NewErrActionNotAllowed(action.String(), "admin")
	}
	if !isAdmin && !action.IsUserAction() {
		return NewErrActionNotAllowed(action.String(), "user")
	}
	return nil
}

// validateSpecificActionTransition validates action-specific status transition rules
func (b *ticketBusiness) validateSpecificActionTransition(
	currentStatus TicketStatus,
	action TicketAction,
	versionID string,
) error {
	switch action {
	case TicketActionAcceptancePass, TicketActionAcceptanceFail:
		return b.validateAcceptanceActions(currentStatus, action, versionID)
	case TicketActionCancel:
		return b.validateCancelAction(currentStatus)
	case TicketActionAccept:
		return b.validateAcceptAction(currentStatus)
	case TicketActionComplete:
		return b.validateCompleteAction(currentStatus)
	case TicketActionReject:
		return b.validateRejectAction(currentStatus)
	default:
		return nil
	}
}

// validateAcceptanceActions validates acceptance pass/fail actions
func (b *ticketBusiness) validateAcceptanceActions(
	currentStatus TicketStatus,
	action TicketAction,
	versionID string,
) error {
	// Only allowed when status is TO_BE_ACCEPTED
	if currentStatus != TicketStatusToBeAccepted {
		return NewErrValidation(
			"action",
			fmt.Sprintf(
				"acceptance actions only allowed when status is TO_BE_ACCEPTED, current status: %s",
				currentStatus,
			),
		)
	}

	// 调用接口获取版本状态，如果版本状态为calculated,说明文件已完成格式验证和大小统计，此时允许用户验收通过
	// Only allow acceptance pass if version status is calculated
	if action == TicketActionAcceptancePass && versionID != "" {
		// TODO: wy: 调用接口获取版本状态，此处使用faked状态
		versionStatus := "Calculated"
		if versionStatus != "Calculated" {
			return NewErrValidation(
				"action",
				fmt.Sprintf(
					"acceptance pass only allowed when version status is calculated, current status: %s",
					versionStatus,
				),
			)
		}
	}

	return nil
}

// validateCancelAction validates cancel action
func (b *ticketBusiness) validateCancelAction(currentStatus TicketStatus) error {
	// User can cancel their own tickets if not in final status
	if currentStatus.IsFinal() {
		return NewErrValidation("action", fmt.Sprintf("cannot cancel ticket in final status: %s", currentStatus))
	}
	return nil
}

// validateAcceptAction validates accept action
func (b *ticketBusiness) validateAcceptAction(currentStatus TicketStatus) error {
	// Admin can accept tickets in TO_BE_PROCESSED status
	if currentStatus != TicketStatusToBeProcessed {
		return NewErrValidation(
			"action",
			fmt.Sprintf(
				"accept action only allowed when status is TO_BE_PROCESSED, current status: %s",
				currentStatus,
			),
		)
	}
	return nil
}

// validateCompleteAction validates complete action
func (b *ticketBusiness) validateCompleteAction(currentStatus TicketStatus) error {
	// Admin can complete tickets in PROCESSING status
	if currentStatus != TicketStatusProcessing {
		return NewErrValidation(
			"action",
			fmt.Sprintf(
				"complete action only allowed when status is PROCESSING, current status: %s",
				currentStatus,
			),
		)
	}
	return nil
}

// validateRejectAction validates reject action
func (b *ticketBusiness) validateRejectAction(currentStatus TicketStatus) error {
	// Admin can reject tickets in TO_BE_PROCESSED or PROCESSING status
	if currentStatus != TicketStatusToBeProcessed && currentStatus != TicketStatusProcessing {
		return NewErrValidation(
			"action",
			fmt.Sprintf(
				"reject action only allowed when status is TO_BE_PROCESSED or PROCESSING, current status: %s",
				currentStatus,
			),
		)
	}
	return nil
}

// extractVersionIDFromTicket extracts version ID from ticket's extra_info based on ticket type
func (b *ticketBusiness) extractVersionIDFromTicket(ticket *api.Ticket) (string, error) {
	ticketType := api.FromStringTicketType(ticket.Type)
	switch ticketType {
	case api.TicketTypeDataImport:
		// Extract version_id from data import ticket's extra_info using protojson
		var extraInfo pb.DataImportCreateInfo
		if err := protojson.Unmarshal(ticket.ExtraInfo, &extraInfo); err != nil {
			return "", fmt.Errorf("failed to unmarshal extra_info for data import ticket: %w", err)
		}
		if extraInfo.VersionId == "" {
			return "", fmt.Errorf("version_id not found in data import ticket extra_info")
		}
		return extraInfo.VersionId, nil

	case api.TicketTypeModelImport:
		// Extract version_id from model import ticket's extra_info using protojson
		var extraInfo pb.ModelImportCreateInfo
		if err := protojson.Unmarshal(ticket.ExtraInfo, &extraInfo); err != nil {
			return "", fmt.Errorf("failed to unmarshal extra_info for model import ticket: %w", err)
		}
		if extraInfo.VersionId == "" {
			return "", fmt.Errorf("version_id not found in model import ticket extra_info")
		}
		return extraInfo.VersionId, nil

	default:
		// For other ticket types, return empty version ID (no version check needed)
		return "", nil
	}
}

// triggerSyncVersionComplete calls dataset/model service to complete version synchronously
// This should be called after user performs acceptance pass action on DATA_IMPORT or MODEL_IMPORT ticket
func (b *ticketBusiness) triggerSyncVersionComplete(ctx context.Context, ticket *api.Ticket, versionID string) error {
	logger := trace.GetLogger(ctx)
	logger.Infof(
		"Triggering sync version completion for ticket %s, version %s, type %s",
		ticket.ID.String(),
		versionID,
		ticket.Type,
	)

	// TODO: wy: Replace with actual service calls
	ticketType := api.FromStringTicketType(ticket.Type)
	switch ticketType {
	case api.TicketTypeDataImport:
		// Call dataset service to complete version synchronously
		logger.Infof("[FAKE] Calling dataset service for version %s completion", versionID)
		return nil // Fake success

	case api.TicketTypeModelImport:
		// Call model service to complete version synchronously
		logger.Infof("[FAKE] Calling model service for version %s completion", versionID)
		return nil // Fake success

	default:
		// Should not reach here based on caller logic
		return fmt.Errorf("unsupported ticket type for version completion: %s", ticket.Type)
	}
}
