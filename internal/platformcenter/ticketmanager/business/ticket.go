package business

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/common/util"
	datasetservice "gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/service"
	modelinternalapi "gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/internalapi"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/ticketmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/ticketmanager/infra/dmclient"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/ticketmanager/infra/iam"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/ticketmanager/infra/modelclient"
	ticketrepo "gitlab.bjuci.io/platform-be/internal/platformcenter/ticketmanager/repo"
	projectAPI "gitlab.bjuci.io/platform-be/internal/projectcommon/internalapi"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbdataset "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/datasetmanager"
	pbmodel "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/modelrepo"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/ticketmanager"

	"google.golang.org/protobuf/encoding/protojson"
	"gorm.io/gorm"
)

// ticketBusiness implements TicketBusiness interface
type ticketBusiness struct {
	ticketRepo    ticketrepo.TicketRepo
	db            *gorm.DB
	datasetClient pbdataset.DatasetManagerServiceClient
	modelClient   pbmodel.ModelServiceClient
}

// NewTicketBusiness creates a new ticket business instance
func NewTicketBusiness(
	db *gorm.DB,
	datasetClient pbdataset.DatasetManagerServiceClient,
	modelClient pbmodel.ModelServiceClient,
) TicketBusiness {
	ticketRepo := ticketrepo.NewTicketRepo()
	return &ticketBusiness{
		ticketRepo:    ticketRepo,
		db:            db,
		datasetClient: datasetClient,
		modelClient:   modelClient,
	}
}

// CreateTicket creates a new ticket
func (b *ticketBusiness) CreateTicket(
	ctx context.Context,
	header *pbcommon.Header,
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
	if ticket.Restart > 0 && refTicketID != nil {
		err := b.processReferenceTicket(ctx, header, ticket, refTicketID)
		if err != nil {
			return nil, err
		}
	}

	// 如果是模型导入类型的重启工单，调用模型服务的RemanualUpload接口
	ticketType := api.FromStringTicketType(ticket.Type)
	if ticket.Restart > 0 && refTicketID != nil && ticketType == api.TicketTypeModelImport {
		return b.handleModelImportRestart(ctx, header, ticket, refTicketID)
	}

	logger.Infof("Starting database transaction for ticket creation")
	err := b.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 如果是restart操作，需要加锁检查并更新reference ticket的restart计数
		if ticket.Restart > 0 && refTicketID != nil {
			if err := b.handleRestartOperation(ctx, tx, ticket, refTicketID, logger); err != nil {
				return err
			}
		}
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

// isFinalStatus checks if the ticket status is a final state
func (b *ticketBusiness) isFinalStatus(status string) bool {
	ticketStatus := FromStringTicketStatus(status)
	return ticketStatus.IsFinal()
}

// createServiceHeaderWithContext creates a service header with trace and context information from the original header
// This is used when calling modelrepo/dataset services that require service token authentication
// Parameters:
//   - ctx: context for logging
//   - header: original header containing trace and context information
//   - operationName: name of the operation (e.g., "CompleteUpload", "AcceptRevision") for error messages
//
// Returns:
//   - *pbcommon.Header: service header with trace and context information preserved
//   - error: error if service token is not available
//
//nolint:nestif // complex nested blocks are necessary
func (b *ticketBusiness) createServiceHeaderWithContext(
	ctx context.Context,
	header *pbcommon.Header,
	operationName string,
) (*pbcommon.Header, error) {
	logger := trace.GetLogger(ctx)
	// 创建 service header
	serviceHeader := util.CreateServiceHeader()
	// 检查 service token 是否存在
	if serviceHeader.Token == "" {
		logger.Errorf("SERVICE_TOKEN environment variable is not set, cannot call %s", operationName)
		return nil, fmt.Errorf("SERVICE_TOKEN environment variable is required for %s", operationName)
	}
	// 保留原始 header 的 trace 和 context 信息以便链路追踪和配额管理
	// 注意：不保留 User 信息，因为拦截器会根据 service token 设置 User 为 service user
	if header != nil {
		if header.Trace != nil {
			serviceHeader.Trace = header.Trace
		}
		if header.Context != nil {
			if serviceHeader.Context == nil {
				serviceHeader.Context = &pbcommon.Context{}
			}
			if header.Context.OrganizationId != "" {
				serviceHeader.Context.OrganizationId = header.Context.OrganizationId
			}
			if header.Context.ProjectId != "" {
				serviceHeader.Context.ProjectId = header.Context.ProjectId
			}
		}
	}
	return serviceHeader, nil
}

// handleRestartOperation handles the restart operation logic
func (b *ticketBusiness) handleRestartOperation(
	ctx context.Context,
	tx *gorm.DB,
	ticket *api.Ticket,
	refTicketID *types.UUID,
	logger interface {
		Errorf(string, ...interface{})
		Infof(string, ...interface{})
	},
) error {
	// Check and increment restart count
	if err := b.ticketRepo.CheckAndIncrementRestartCount(ctx, tx, *refTicketID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			logger.Errorf("Reference ticket not found: %v", refTicketID)
			return NewErrNotFound("ticket", refTicketID.String())
		}
		if errors.Is(err, gorm.ErrInvalidData) {
			logger.Errorf("Ticket %s has already been restarted", refTicketID.String())
			return NewErrValidation("restart", "ticket has already been restarted")
		}
		logger.Errorf("Failed to check and increment restart count: %v", err)
		return NewErrInternal(err)
	}
	logger.Infof("Updated reference ticket %s restart count", refTicketID.String())

	// Reset new ticket restart count to 0
	ticket.Restart = 0
	return nil
}

// handleModelImportRestart handles the restart logic for model import tickets
func (b *ticketBusiness) handleModelImportRestart(
	ctx context.Context,
	header *pbcommon.Header,
	ticket *api.Ticket,
	refTicketID *types.UUID,
) (*types.UUID, error) {
	logger := trace.GetLogger(ctx)

	// Extract modelID and revisionID from ExtraInfo
	var extraInfo pb.ModelImportCreateInfo
	if err := protojson.Unmarshal(ticket.ExtraInfo, &extraInfo); err != nil {
		return nil, fmt.Errorf("failed to unmarshal extra_info for model import ticket: %w", err)
	}
	modelID := types.MustParseUUID(extraInfo.ModelId)
	versionID := types.MustParseUUID(extraInfo.VersionId)

	// Call RemanualUpload
	resp, err := modelclient.RemanualUpload(ctx, header, modelID, versionID, b.modelClient)
	if err != nil {
		logger.Errorf("Failed to call RemanualUpload: %v", err)
		return nil, NewErrInternal(err)
	}

	newTicketID := types.MustParseUUID(resp.TicketId)

	err = b.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Update restart count for refTicket
		if err := b.handleRestartOperation(ctx, tx, ticket, refTicketID, logger); err != nil {
			return err
		}

		// Append restart description to new ticket
		appendText := util.DerefString(ticket.Description)
		if appendText != "" {
			existingTicket, getErr := b.ticketRepo.GetTicketByIDForUpdate(ctx, tx, newTicketID)
			if getErr != nil {
				return getErr
			}
			baseDesc := util.DerefString(existingTicket.Description)
			newDesc := baseDesc + appendText

			updateFields := map[string]interface{}{
				"description": newDesc,
			}
			if updateErr := b.ticketRepo.UpdateTicketFields(ctx, tx, newTicketID, updateFields); updateErr != nil {
				return updateErr
			}
		}
		return nil
	})
	if err != nil {
		return nil, NewErrInternal(err)
	}

	logger.Infof(
		"Successfully restarted model import ticket via RemanualUpload, new ticket ID: %s",
		newTicketID.String(),
	)

	return &newTicketID, nil
}

// processReferenceTicket handles the logic for creating a ticket based on a reference ticket
func (b *ticketBusiness) processReferenceTicket(
	ctx context.Context,
	header *pbcommon.Header,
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

	// 根据工单类型，调用dataset或者model接口，检查version状态
	ticketType := api.FromStringTicketType(refTicket.Type)
	if ticketType == api.TicketTypeDataImport || ticketType == api.TicketTypeModelImport {
		if err := b.processVersionStatusCheck(ctx, header, ticketType, refTicket); err != nil {
			return err
		}
	}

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

	// Collect user IDs and organization units
	userIDs, orgUnits := b.collectUserAndOrgInfo(tickets)

	// Batch fetch user names
	userNames := b.fetchUserNames(ctx, userIDs)

	// Batch fetch organization and project names and statuses
	orgUnitMap, err := iam.GetOrgUnitNamesAndStatuses(ctx, b.db, orgUnits)
	if err != nil {
		// Log error but continue with empty map
		logger := trace.GetLogger(ctx)
		logger.Errorw("failed to get org unit names and statuses", "error", err)
		orgUnitMap = make(map[string]*projectAPI.OrgUnitInTree)
	}

	// Convert tickets to business layer items
	ticketList := b.convertTicketsToBizItems(ctx, tickets, userNames, orgUnitMap)

	return ticketList, total, nil
}

// collectUserAndOrgInfo collects user IDs and organization units from tickets
func (b *ticketBusiness) collectUserAndOrgInfo(tickets []*api.Ticket) (map[int64]bool, []*projectAPI.OrgUnit) {
	userIDs := make(map[int64]bool)
	orgUnits := make([]*projectAPI.OrgUnit, 0)

	// Collect unique user IDs and organization units
	for _, ticket := range tickets {
		userIDs[ticket.CreatorID] = true
		// AdminOperatorID is 0 when not set
		if ticket.AdminOperatorID != 0 {
			userIDs[ticket.AdminOperatorID] = true
		}
		if !ticket.OrganizationID.IsEmpty() {
			orgUnits = append(orgUnits, &projectAPI.OrgUnit{
				Type: "organization",
				ID:   ticket.OrganizationID,
			})
		}
		if !ticket.ProjectID.IsEmpty() {
			orgUnits = append(orgUnits, &projectAPI.OrgUnit{
				Type: "project",
				ID:   ticket.ProjectID,
			})
		}
	}

	return userIDs, orgUnits
}

// fetchUserNames retrieves usernames in batch
func (b *ticketBusiness) fetchUserNames(ctx context.Context, userIDs map[int64]bool) map[int64]string {
	userNames := make(map[int64]string)
	if len(userIDs) > 0 {
		userIDList := make([]int64, 0, len(userIDs))
		for id := range userIDs {
			userIDList = append(userIDList, id)
		}
		names, err := iam.GetNamesByUserIDs(ctx, b.db, userIDList)
		if err != nil {
			// Log error but continue with empty names
			logger := trace.GetLogger(ctx)
			logger.Errorw("failed to get user names", "error", err)
		} else {
			for id, name := range names {
				userNames[id] = name
			}
		}
	}
	return userNames
}

// convertTicketsToBizItems converts API tickets to business layer items
func (b *ticketBusiness) convertTicketsToBizItems(
	ctx context.Context,
	tickets []*api.Ticket,
	userNames map[int64]string,
	orgUnitMap map[string]*projectAPI.OrgUnitInTree,
) []*BizTicketListItem {
	_ = ctx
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

		// Get creator name
		creatorName := ""
		if name, exists := userNames[ticket.CreatorID]; exists {
			creatorName = name
		}

		// Get admin operator name
		adminOperatorName := ""
		if ticket.AdminOperatorID != 0 {
			if name, exists := userNames[ticket.AdminOperatorID]; exists {
				adminOperatorName = name
			}
		}

		// Get organization name and status
		organizationName := ""
		organizationStatus := ""
		if !ticket.OrganizationID.IsEmpty() {
			if orgUnit, exists := orgUnitMap[ticket.OrganizationID.String()]; exists {
				organizationName = orgUnit.Name
				organizationStatus = orgUnit.Status
			}
		}

		// Get project name and status
		projectName := ""
		projectStatus := ""
		if !ticket.ProjectID.IsEmpty() {
			if orgUnit, exists := orgUnitMap[ticket.ProjectID.String()]; exists {
				projectName = orgUnit.Name
				projectStatus = orgUnit.Status
				// Get organization status from parent if not already set
				if organizationStatus == "" && orgUnit.Parent != nil {
					organizationStatus = orgUnit.Parent.Status
				}
			}
		}

		ticketList[i] = &BizTicketListItem{
			Ticket:             *ticket,
			CreatorName:        creatorName,
			OrganizationName:   organizationName,
			AdminOperatorName:  adminOperatorName,
			ProjectName:        projectName,
			ProjectStatus:      projectStatus,
			OrganizationStatus: organizationStatus,
			Duration:           duration,
		}
	}

	return ticketList
}

// GetTicketByID get ticket by id with activity logs
func (b *ticketBusiness) GetTicketByID(
	ctx context.Context,
	header *pbcommon.Header,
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

	// Check ownership permissions
	if err := b.checkTicketOwnership(ctx, header, ticket); err != nil {
		return nil, err
	}

	// Get ticket logs
	logs, err := b.ticketRepo.GetTicketLogs(ctx, b.db, ticketID)
	if err != nil {
		return nil, NewErrInternal(err)
	}

	// Collect all user IDs and organization units for batch fetching
	userIDs, orgUnits := b.collectTicketDetailInfo(ticket, logs)

	// Batch fetch user names and emails
	userNames, userEmails := b.fetchUserDetails(ctx, userIDs)

	// Batch fetch organization and project names and statuses
	orgUnitMap, err := iam.GetOrgUnitNamesAndStatuses(ctx, b.db, orgUnits)
	if err != nil {
		// Log error but continue with empty map
		logger.Errorw("failed to get org unit names and statuses", "error", err)
		orgUnitMap = make(map[string]*projectAPI.OrgUnitInTree)
	}

	// Build business layer ticket detail
	bizTicketDetail := b.buildTicketDetail(ticket, logs, userNames, userEmails, orgUnitMap)

	return bizTicketDetail, nil
}

// checkTicketOwnership verifies if the user has permission to access the ticket
func (b *ticketBusiness) checkTicketOwnership(
	ctx context.Context,
	header *pbcommon.Header,
	ticket *api.Ticket,
) error {
	logger := trace.GetLogger(ctx)
	// 如果非管理员，需要检查属主
	mgmtMode := header.GetContext().InManagementMode
	if !mgmtMode && ticket.CreatorID != header.GetUser().Id {
		// 返回无权限
		logger.Errorf("you are not allowed to get ticket detail owned by others, management mode: %v", mgmtMode)
		return api.ErrPermissionDenied
	}
	return nil
}

// collectTicketDetailInfo collects user IDs and organization units from ticket and logs
func (b *ticketBusiness) collectTicketDetailInfo(
	ticket *api.Ticket,
	logs []*api.TicketLog,
) (map[int64]bool, []*projectAPI.OrgUnit) {
	// Collect all user IDs for batch fetching
	userIDs := make(map[int64]bool)
	userIDs[ticket.CreatorID] = true
	if ticket.AdminOperatorID != 0 {
		userIDs[ticket.AdminOperatorID] = true
	}

	// Collect operator IDs from logs
	for _, log := range logs {
		userIDs[log.OperatorID] = true
	}

	// Collect organization units for name resolution
	orgUnits := make([]*projectAPI.OrgUnit, 0)
	if !ticket.OrganizationID.IsEmpty() {
		orgUnits = append(orgUnits, &projectAPI.OrgUnit{
			Type: "organization",
			ID:   ticket.OrganizationID,
		})
	}
	if !ticket.ProjectID.IsEmpty() {
		orgUnits = append(orgUnits, &projectAPI.OrgUnit{
			Type: "project",
			ID:   ticket.ProjectID,
		})
	}

	return userIDs, orgUnits
}

// fetchUserDetails retrieves user names and emails in batch
func (b *ticketBusiness) fetchUserDetails(
	ctx context.Context,
	userIDs map[int64]bool,
) (map[int64]string, map[int64]string) {
	userNames := make(map[int64]string)
	userEmails := make(map[int64]string)

	if len(userIDs) > 0 {
		// Convert map keys to slice for batch fetching
		userIDList := make([]int64, 0, len(userIDs))
		for id := range userIDs {
			userIDList = append(userIDList, id)
		}

		simplifiedUsers, err := iam.GetUsersSimplifiedInfo(ctx, b.db, userIDList)
		if err != nil {
			// Log error but continue with empty names
			logger := trace.GetLogger(ctx)
			logger.Errorw("failed to get user info", "error", err)
		} else {
			for id, user := range simplifiedUsers {
				userNames[id] = user.DisplayName
				userEmails[id] = user.Email
			}
		}
	}

	return userNames, userEmails
}

// buildTicketDetail constructs the business layer ticket detail from collected data
func (b *ticketBusiness) buildTicketDetail(
	ticket *api.Ticket,
	logs []*api.TicketLog,
	userNames map[int64]string,
	userEmails map[int64]string,
	orgUnitMap map[string]*projectAPI.OrgUnitInTree,
) *BizTicketDetail {
	// Get creator info
	creatorName := ""
	creatorEmail := ""
	if name, exists := userNames[ticket.CreatorID]; exists {
		creatorName = name
	}
	if email, exists := userEmails[ticket.CreatorID]; exists {
		creatorEmail = email
	}

	// Get admin operator info
	adminOperatorName := ""
	adminOperatorEmail := ""
	if ticket.AdminOperatorID != 0 {
		if name, exists := userNames[ticket.AdminOperatorID]; exists {
			adminOperatorName = name
		}
		if email, exists := userEmails[ticket.AdminOperatorID]; exists {
			adminOperatorEmail = email
		}
	}

	// Get organization name and status
	organizationName := ""
	organizationStatus := ""
	if !ticket.OrganizationID.IsEmpty() {
		if orgUnit, exists := orgUnitMap[ticket.OrganizationID.String()]; exists {
			organizationName = orgUnit.Name
			organizationStatus = orgUnit.Status
		}
	}

	// Get project name and status
	projectName := ""
	projectStatus := ""
	if !ticket.ProjectID.IsEmpty() {
		if orgUnit, exists := orgUnitMap[ticket.ProjectID.String()]; exists {
			projectName = orgUnit.Name
			projectStatus = orgUnit.Status
			// Get organization status from parent if not already set
			if organizationStatus == "" && orgUnit.Parent != nil {
				organizationStatus = orgUnit.Parent.Status
			}
		}
	}

	// Convert logs to business layer format
	activityLogs := make([]*BizActivityLog, len(logs))
	for i, log := range logs {
		operatorName := ""
		operatorEmail := ""
		if name, exists := userNames[log.OperatorID]; exists {
			operatorName = name
		}
		if email, exists := userEmails[log.OperatorID]; exists {
			operatorEmail = email
		}

		activityLogs[i] = &BizActivityLog{
			TicketLog:     *log,
			OperatorName:  operatorName,
			OperatorEmail: operatorEmail,
		}
	}

	// Build business layer ticket detail
	return &BizTicketDetail{
		Ticket:             *ticket,
		CreatorName:        creatorName,
		CreatorEmail:       creatorEmail,
		OrganizationName:   organizationName,
		AdminOperatorName:  adminOperatorName,
		AdminOperatorEmail: adminOperatorEmail,
		ProjectName:        projectName,
		ProjectStatus:      projectStatus,
		OrganizationStatus: organizationStatus,
		ActivityLogs:       activityLogs,
	}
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
func (b *ticketBusiness) UpdateTicket(ctx context.Context, header *pbcommon.Header, req *UpdateTicketRequest) error {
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
	if err := b.executePreTransactionOperations(ctx, header, req, currentTicket, versionID); err != nil {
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
	logger interface {
		Errorf(string, ...interface{})
		Infof(string, ...interface{})
	},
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
	if err := b.validateStatusTransition(currentStatus, req.Action, req.IsAdmin); err != nil {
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
	header *pbcommon.Header,
	req *UpdateTicketRequest,
	currentTicket *api.Ticket,
	versionID string,
) error {
	ticketType := api.FromStringTicketType(currentTicket.Type)

	// Handle synchronous completion operation for acceptance pass action
	if req.Action == TicketActionAcceptancePass &&
		(ticketType == api.TicketTypeDataImport || ticketType == api.TicketTypeModelImport) {
		return b.handleAcceptancePassOperation(ctx, header, req, currentTicket, versionID)
	}

	// Handle version update status operation for complete action
	if req.Action == TicketActionComplete {
		if ticketType == api.TicketTypeDataImport {
			return b.handleCompleteOperation(ctx, header, req, currentTicket, versionID)
		} else if ticketType == api.TicketTypeModelImport {
			return b.handleCompleteModelOperation(ctx, header, req, currentTicket, versionID)
		}
	}

	// Handle cancel or acceptance fail actions with version status checking
	if req.Action == TicketActionAcceptanceFail &&
		(ticketType == api.TicketTypeDataImport || ticketType == api.TicketTypeModelImport) {
		return b.handleCancelOrFailOperation(ctx, header, req, currentTicket, versionID)
	}

	return nil
}

// handleAcceptancePassOperation handles the acceptance pass operation
func (b *ticketBusiness) handleAcceptancePassOperation(
	ctx context.Context,
	header *pbcommon.Header,
	req *UpdateTicketRequest,
	currentTicket *api.Ticket,
	versionID string,
) error {
	logger := trace.GetLogger(ctx)

	// Determine ticket type
	ticketType := api.FromStringTicketType(currentTicket.Type)

	// Check version status based on ticket type
	if versionID != "" {
		versionUUID := types.MustParseUUID(versionID)
		var datasetID types.UUID
		var modelID types.UUID

		switch ticketType {
		case api.TicketTypeDataImport:
			// Extract dataset ID from ticket extra info
			var extraInfo pb.DataImportResponseInfo
			if err := protojson.Unmarshal(currentTicket.ExtraInfo, &extraInfo); err != nil {
				return fmt.Errorf("failed to unmarshal extra_info for data import ticket: %w", err)
			}
			datasetID = types.MustParseUUID(extraInfo.DatasetId)

		case api.TicketTypeModelImport:
			// Extract model ID from ticket extra info
			var extraInfo pb.ModelImportCreateInfo
			if err := protojson.Unmarshal(currentTicket.ExtraInfo, &extraInfo); err != nil {
				return fmt.Errorf("failed to unmarshal extra_info for model import ticket: %w", err)
			}
			modelID = types.MustParseUUID(extraInfo.ModelId)
		}

		// Check version status for acceptance pass
		if err := b.checkVersionStatusForAcceptancePass(
			ctx,
			header,
			ticketType,
			datasetID,
			modelID,
			versionUUID,
		); err != nil {
			return err
		}
	}

	if err := b.triggerSyncVersionComplete(ctx, header, currentTicket, versionID); err != nil {
		logger.Errorf("Failed to trigger sync version completion for ticket %s: %v", req.TicketID.String(), err)
		return NewErrInternal(fmt.Errorf("failed to trigger version completion: %w", err))
	}
	return nil
}

// handleCompleteOperation handles the complete operation for data import tickets
func (b *ticketBusiness) handleCompleteOperation(
	ctx context.Context,
	header *pbcommon.Header,
	req *UpdateTicketRequest,
	currentTicket *api.Ticket,
	versionID string,
) error {
	logger := trace.GetLogger(ctx)
	// Parse the version ID
	versionUUID := types.MustParseUUID(versionID)

	// Extract dataset ID from ticket extra info
	var extraInfo pb.DataImportResponseInfo
	if err := protojson.Unmarshal(currentTicket.ExtraInfo, &extraInfo); err != nil {
		return fmt.Errorf("failed to unmarshal extra_info for data import ticket: %w", err)
	}
	datasetUUID := types.MustParseUUID(extraInfo.DatasetId)

	// Call the dataset manager service to update version status
	if err := dmclient.VersionUpdateStatus(ctx, header, datasetUUID, versionUUID, b.datasetClient); err != nil {
		logger.Errorf("Failed to trigger version update status for ticket %s: %v", req.TicketID.String(), err)
		return NewErrInternal(fmt.Errorf("failed to trigger version update status: %w", err))
	}
	return nil
}

// handleCompleteModelOperation handles the complete operation for model import tickets
func (b *ticketBusiness) handleCompleteModelOperation(
	ctx context.Context,
	header *pbcommon.Header,
	req *UpdateTicketRequest,
	currentTicket *api.Ticket,
	versionID string,
) error {
	logger := trace.GetLogger(ctx)
	// Parse the version ID
	versionUUID := types.MustParseUUID(versionID)

	// Extract model ID from ticket extra info
	var extraInfo pb.ModelImportCreateInfo
	if err := protojson.Unmarshal(currentTicket.ExtraInfo, &extraInfo); err != nil {
		return fmt.Errorf("failed to unmarshal extra_info for model import ticket: %w", err)
	}
	modelUUID := types.MustParseUUID(extraInfo.ModelId)

	// 创建 service header（CompleteUpload 需要 service token）
	serviceHeader, err := b.createServiceHeaderWithContext(ctx, header, "CompleteUpload")
	if err != nil {
		return err
	}

	// Call the model manager service to complete upload
	if _, err := modelclient.CompleteUpload(ctx, serviceHeader, modelUUID, versionUUID, b.modelClient); err != nil {
		logger.Errorf("Failed to trigger complete upload for ticket %s: %v", req.TicketID.String(), err)
		return NewErrInternal(fmt.Errorf("failed to trigger complete upload: %w", err))
	}
	return nil
}

// handleCancelOrFailOperation handles cancel or acceptance fail operations with version status checking
//

func (b *ticketBusiness) handleCancelOrFailOperation(
	ctx context.Context,
	header *pbcommon.Header,
	req *UpdateTicketRequest,
	currentTicket *api.Ticket,
	versionID string,
) error {
	logger := trace.GetLogger(ctx)

	// Determine ticket type
	ticketType := api.FromStringTicketType(currentTicket.Type)

	switch ticketType {
	case api.TicketTypeDataImport:
		// Handle data import ticket (existing logic)
		// Parse the version ID
		versionUUID := types.MustParseUUID(versionID)

		// Extract dataset ID from ticket extra info
		var extraInfo pb.DataImportResponseInfo
		if err := protojson.Unmarshal(currentTicket.ExtraInfo, &extraInfo); err != nil {
			return fmt.Errorf("failed to unmarshal extra_info for data import ticket: %w", err)
		}
		datasetUUID := types.MustParseUUID(extraInfo.DatasetId)

		// Get the version information
		versionInfo, err := dmclient.GetVersion(ctx, header, datasetUUID, versionUUID, b.datasetClient)
		if err != nil {
			logger.Errorf("Failed to get version info for ticket %s: %v", req.TicketID.String(), err)
			return NewErrInternal(fmt.Errorf("failed to get version info: %w", err))
		}

		// 验收不通过条件判断，Check if version is in calculating or quota pending state
		if versionInfo.VersionItem != nil {
			versionStatus := datasetservice.ConvertProtoToDatasetVersionState(versionInfo.VersionItem.Status)
			if versionStatus == types.DatasetVersionStateCalculating ||
				versionStatus == types.DatasetVersionStateQuotaPending ||
				versionStatus == types.DatasetVersionStateAvailable ||
				versionStatus == types.DatasetVersionStateDeleting {
				return NewErrValidation("version_status",
					fmt.Sprintf("version is in %s state, cannot cancel or reject", versionStatus))
			}
		}

	case api.TicketTypeModelImport:
		// Handle model import ticket (new logic)
		// Parse the version ID
		versionUUID := types.MustParseUUID(versionID)

		// Extract model ID from ticket extra info
		var extraInfo pb.ModelImportCreateInfo
		if err := protojson.Unmarshal(currentTicket.ExtraInfo, &extraInfo); err != nil {
			return fmt.Errorf("failed to unmarshal extra_info for model import ticket: %w", err)
		}
		modelUUID := types.MustParseUUID(extraInfo.ModelId)

		// Call model client to get model and revision information
		modelResponse, err := modelclient.GetModelRevision(ctx, header, modelUUID, versionUUID, b.modelClient)
		if err != nil {
			logger.Errorf("Failed to get model info for ticket %s: %v", req.TicketID.String(), err)
			return NewErrInternal(fmt.Errorf("failed to get model info: %w", err))
		}

		// Check if model revision is in a state that prevents cancellation
		if modelResponse != nil && modelResponse.Revision != nil {
			// Get the state from the revision
			state := modelResponse.Revision.State

			// Check if model revision is in imported or import_committing state
			// IMPORT_COMMITTING 状态表示大小已计算但配额尚未扣减，允许取消或拒绝
			if state != pbmodel.RevisionState_REVISION_IMPORTED &&
				state != pbmodel.RevisionState_REVISION_IMPORT_COMMITTING {
				return NewErrValidation(
					"model_revision_state",
					fmt.Sprintf(
						"model revision is in %s state, cannot cancel or reject (must be IMPORTED or IMPORT_COMMITTING)",
						state.String(),
					),
				)
			}

			// Log the model info for debugging
			logger.Infof("Model info retrieved - ID: %s, Revision: %s, State: %s",
				modelResponse.Revision.ModelId, modelResponse.Revision.Id, state.String())

			// If action is acceptance fail, update revision state to importing
			if req.Action == TicketActionAcceptanceFail {
				// Call internal API to update revision state
				updateReq := &modelinternalapi.UpdateRevisionStateRequest{
					RevisionID: versionUUID,
					State:      types.RevisionStateImporting,
				}

				_, err := modelinternalapi.UpdateRevisionState(ctx, b.db, updateReq)
				if err != nil {
					return fmt.Errorf("failed to update revision state to importing: %w", err)
				}
				logger.Infof("Updated revision %s state to IMPORTING after acceptance fail", versionUUID.String())
			}
		}

	default:
		// For other ticket types, no special handling needed
		return nil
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
		// Update ticket status using generic fields map
		updateFields := map[string]interface{}{
			"status": newStatus.String(),
		}
		if adminOperatorID != nil {
			updateFields["admin_operator_id"] = *adminOperatorID
		}
		if err := b.ticketRepo.UpdateTicketFields(ctx, tx, req.TicketID, updateFields); err != nil {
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
	isAdmin bool,
) error {
	// Check permissions based on user role
	if err := b.validateActionPermissions(action, isAdmin); err != nil {
		return err
	}

	// Validate specific action transitions
	return b.validateSpecificActionTransition(currentStatus, action)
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
) error {
	switch action {
	case TicketActionAcceptancePass, TicketActionAcceptanceFail:
		return b.validateAcceptanceActions(currentStatus)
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
func (b *ticketBusiness) triggerSyncVersionComplete(
	ctx context.Context,
	header *pbcommon.Header,
	ticket *api.Ticket,
	versionID string,
) error {
	logger := trace.GetLogger(ctx)
	logger.Infof(
		"Triggering sync version completion for ticket %s, version %s, type %s",
		ticket.ID.String(),
		versionID,
		ticket.Type,
	)

	ticketType := api.FromStringTicketType(ticket.Type)
	switch ticketType {
	case api.TicketTypeDataImport:
		// Call dataset service to complete version synchronously
		logger.Infof("Calling dataset service for version %s completion", versionID)

		// Parse the version ID
		versionUUID := types.MustParseUUID(versionID)

		// Extract dataset ID from ticket extra info
		var extraInfo pb.DataImportResponseInfo
		if err := protojson.Unmarshal(ticket.ExtraInfo, &extraInfo); err != nil {
			return fmt.Errorf("failed to unmarshal extra_info for data import ticket: %w", err)
		}
		datasetUUID := types.MustParseUUID(extraInfo.DatasetId)

		// Call the dataset manager service to complete the version
		return dmclient.VersionComplete(ctx, header, datasetUUID, versionUUID, b.datasetClient)

	case api.TicketTypeModelImport:
		// Call model service to complete version synchronously
		logger.Infof("Calling model service for version %s completion", versionID)

		// Parse the version ID
		versionUUID := types.MustParseUUID(versionID)

		// 创建 service header（AcceptRevision 需要 service token）
		serviceHeader, err := b.createServiceHeaderWithContext(ctx, header, "AcceptRevision")
		if err != nil {
			return err
		}

		// 调用 modelrepo 的验收接口（imported -> available）
		acceptResp, err := modelclient.AcceptRevision(ctx, serviceHeader, versionUUID, b.modelClient)
		if err != nil {
			logger.Errorf(
				"Failed to accept model revision via gRPC - revision_id: %s, error: %v",
				versionUUID.String(),
				err,
			)
			return fmt.Errorf("failed to accept model revision: %w", err)
		}
		if acceptResp != nil {
			logger.Infof(
				"Accepted model revision via gRPC - revision_id: %s, model_id: %s, state: %s -> %s, quota_size: %d",
				acceptResp.RevisionId,
				acceptResp.ModelId,
				acceptResp.OldState,
				acceptResp.NewState,
				acceptResp.QuotaSize,
			)
		} else {
			logger.Infof("Accepted model revision %s via gRPC (no response details)", versionUUID.String())
		}
		return nil

	default:
		// Should not reach here based on caller logic
		return fmt.Errorf("unsupported ticket type for version completion: %s", ticket.Type)
	}
}

// processVersionStatusCheck extracts version info from ticket and checks version status
func (b *ticketBusiness) processVersionStatusCheck(
	ctx context.Context,
	header *pbcommon.Header,
	ticketType api.TicketType,
	refTicket *api.Ticket,
) error {
	var versionID types.UUID
	var datasetID types.UUID
	var modelID types.UUID

	if ticketType == api.TicketTypeDataImport {
		var extraInfo pb.DataImportResponseInfo
		if err := protojson.Unmarshal(refTicket.ExtraInfo, &extraInfo); err != nil {
			return fmt.Errorf("failed to unmarshal extra_info for data import ticket: %w", err)
		}
		versionID = types.MustParseUUID(extraInfo.VersionId)
		datasetID = types.MustParseUUID(extraInfo.DatasetId)
	} else {
		// ticketType == api.TicketTypeModelImport
		var extraInfo pb.ModelImportCreateInfo
		if err := protojson.Unmarshal(refTicket.ExtraInfo, &extraInfo); err != nil {
			return fmt.Errorf("failed to unmarshal extra_info for model import ticket: %w", err)
		}
		versionID = types.MustParseUUID(extraInfo.VersionId)
		modelID = types.MustParseUUID(extraInfo.ModelId)
	}

	// Check version status for ticket creation
	return b.checkVersionStatusForTicketCreation(ctx, header, ticketType, datasetID, modelID, versionID)
}

// checkVersionStatusForTicketCreation checks if the version status allows ticket creation
func (b *ticketBusiness) checkVersionStatusForTicketCreation(
	ctx context.Context,
	header *pbcommon.Header,
	ticketType api.TicketType,
	datasetID types.UUID,
	modelID types.UUID,
	versionID types.UUID,
) error {
	return b.checkVersionStatus(ctx, header, ticketType, datasetID, modelID, versionID, versionCheckTypeTicketCreation)
}

// checkVersionStatusForAcceptancePass checks if the version status allows acceptance pass
func (b *ticketBusiness) checkVersionStatusForAcceptancePass(
	ctx context.Context,
	header *pbcommon.Header,
	ticketType api.TicketType,
	datasetID types.UUID,
	modelID types.UUID,
	versionID types.UUID,
) error {
	return b.checkVersionStatus(ctx, header, ticketType, datasetID, modelID, versionID, versionCheckTypeAcceptancePass)
}

// versionCheckType defines the type of version status check to perform
type versionCheckType int

const (
	versionCheckTypeTicketCreation versionCheckType = iota
	versionCheckTypeAcceptancePass
)

// getVersionStatusErrorMessage returns the error message based on check type
func (b *ticketBusiness) getVersionStatusErrorMessage(
	checkType versionCheckType,
	currentStatus types.DatasetVersionState,
) string {
	switch checkType {
	case versionCheckTypeTicketCreation:
		return fmt.Sprintf("version status must be EMPTY to create ticket, current status: %s", string(currentStatus))
	case versionCheckTypeAcceptancePass:
		return fmt.Sprintf(
			"version status must be CALCULATED for acceptance pass, current status: %s",
			string(currentStatus),
		)
	default:
		return fmt.Sprintf("version status check failed, current status: %s", string(currentStatus))
	}
}

// checkVersionStatus performs the actual version status check based on ticket type and check type
func (b *ticketBusiness) checkVersionStatus(
	ctx context.Context,
	header *pbcommon.Header,
	ticketType api.TicketType,
	datasetID types.UUID,
	modelID types.UUID,
	versionID types.UUID,
	checkType versionCheckType,
) error {
	switch ticketType {
	case api.TicketTypeDataImport:
		return b.checkDatasetVersionStatus(ctx, header, datasetID, versionID, checkType)
	case api.TicketTypeModelImport:
		return b.checkModelVersionStatus(ctx, header, modelID, versionID, checkType)
	default:
		return nil
	}
}

// checkDatasetVersionStatus validates the dataset version status for data import tickets
func (b *ticketBusiness) checkDatasetVersionStatus(
	ctx context.Context,
	header *pbcommon.Header,
	datasetID types.UUID,
	versionID types.UUID,
	checkType versionCheckType,
) error {
	logger := trace.GetLogger(ctx)

	if datasetID.IsEmpty() || versionID.IsEmpty() {
		return fmt.Errorf(
			"dataset ID or versionID is required for data import tickets, got datasetID: %s, versionID: %s",
			datasetID.String(),
			versionID.String(),
		)
	}

	versionInfo, err := dmclient.GetVersion(ctx, header, datasetID, versionID, b.datasetClient)
	if err != nil {
		logger.Errorf("Failed to get dataset version info: %v", err)
		return NewErrInternal(fmt.Errorf("failed to get dataset version info: %w", err))
	}

	if versionInfo.VersionItem == nil {
		return nil
	}

	versionStatus := datasetservice.ConvertProtoToDatasetVersionState(versionInfo.VersionItem.Status)

	if checkType == versionCheckTypeTicketCreation {
		if err := b.validateVersionForTicketCreation(versionStatus); err != nil {
			return err
		}
		return nil
	}
	// 检测checkType == versionCheckTypeAcceptancePass
	if versionStatus != types.DatasetVersionStateCalculated {
		return NewErrValidation("version_status", b.getVersionStatusErrorMessage(checkType, versionStatus))
	}
	return nil
}

// checkModelVersionStatus validates the model version status for model import tickets
func (b *ticketBusiness) checkModelVersionStatus(
	ctx context.Context,
	header *pbcommon.Header,
	modelID types.UUID,
	versionID types.UUID,
	checkType versionCheckType,
) error {
	logger := trace.GetLogger(ctx)

	if modelID.IsEmpty() || versionID.IsEmpty() {
		return fmt.Errorf(
			"model ID and version ID are required for model import tickets, got modelID: %s, versionID: %s",
			modelID.String(),
			versionID.String(),
		)
	}

	modelResponse, err := modelclient.GetModelRevision(ctx, header, modelID, versionID, b.modelClient)
	if err != nil {
		logger.Errorf("Failed to get model revision info: %v", err)
		return NewErrInternal(fmt.Errorf("failed to get model revision info: %w", err))
	}

	if modelResponse == nil || modelResponse.Revision == nil {
		return nil
	}

	return b.validateModelRevisionState(modelResponse.Revision.State, checkType)
}

// validateVersionForTicketCreation checks if dataset version is in an allowed state for ticket creation
func (b *ticketBusiness) validateVersionForTicketCreation(versionStatus types.DatasetVersionState) error {
	switch versionStatus {
	case types.DatasetVersionStateCalculating, types.DatasetVersionStateQuotaPending:
		return NewErrValidation(
			"version_status",
			fmt.Sprintf(
				"cannot create restart ticket for version in %s state, please wait for processing to complete",
				string(versionStatus),
			),
		)
	case types.DatasetVersionStateAvailable:
		return NewErrValidation(
			"version_status",
			"cannot create restart ticket for version in available state",
		)
	case types.DatasetVersionStateDeleting:
		return NewErrValidation(
			"version_status",
			"cannot create restart ticket for version in deleting state",
		)
	}
	return nil
}

// validateModelRevisionState validates the model revision state
func (b *ticketBusiness) validateModelRevisionState(
	state pbmodel.RevisionState,
	checkType versionCheckType,
) error {
	if checkType == versionCheckTypeTicketCreation {
		switch state {
		case pbmodel.RevisionState_REVISION_AVAILABLE:
			return NewErrValidation(
				"model_revision_state",
				"cannot create restart ticket for revision in available state",
			)
		case pbmodel.RevisionState_REVISION_DELETING:
			return NewErrValidation(
				"model_revision_state",
				"cannot create restart ticket for revision in deleting state",
			)
		case pbmodel.RevisionState_REVISION_IMPORT_COMMITTING:
			// IMPORT_COMMITTING 状态允许创建重启工单（类似 IMPORTED）
			return nil
		}
		return nil
	}

	if checkType == versionCheckTypeAcceptancePass {
		if state != pbmodel.RevisionState_REVISION_IMPORTED {
			return NewErrValidation(
				"model_revision_state",
				fmt.Sprintf(
					"model revision status must be IMPORTED for acceptance pass, current status: %s",
					state.String(),
				),
			)
		}
		return nil
	}

	return NewErrValidation(
		"model_revision_state",
		fmt.Sprintf(
			"model revision status must be ALLOCATED to create ticket, current status: %s",
			state.String(),
		),
	)
}
