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
			Action:         pb.TicketAction_CREATE.String(),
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
