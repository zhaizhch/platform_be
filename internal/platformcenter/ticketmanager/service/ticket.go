package service

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	platformapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/components"
	commonerrors "gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/grpcdial"
	"gitlab.bjuci.io/platform-be/internal/common/interceptor/timeout"
	"gitlab.bjuci.io/platform-be/internal/common/redis"
	"gitlab.bjuci.io/platform-be/internal/common/server"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	modelinternalapi "gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/internalapi"
	projectAPI "gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/internalapi"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/ticketmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/ticketmanager/business"
	dmclient "gitlab.bjuci.io/platform-be/internal/platformcenter/ticketmanager/infra/dmclient"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/ticketmanager/infra/iam"
	ticketrepo "gitlab.bjuci.io/platform-be/internal/platformcenter/ticketmanager/repo"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbdataset "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/datasetmanager"
	pbmodel "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/modelrepo"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/ticketmanager"

	"github.com/prometheus/client_golang/prometheus"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/encoding/protojson"
	"gorm.io/gorm"
)

// TicketManagerService struct.
type TicketManagerService struct {
	server.PlatformServiceBase

	pb.UnimplementedTicketManagerServiceServer

	ticketBusiness business.TicketBusiness
	db             *gorm.DB
	datasetClient  pbdataset.DatasetManagerServiceClient
	modelClient    pbmodel.ModelServiceClient
}

// NewTicketManagerService create service for ticket manager
func NewTicketManagerService(comp components.PlatformComponents, port int) (server.PlatformService, error) {
	if comp.GetDB() == nil {
		return nil, fmt.Errorf("DB instance is nil")
	}
	commonEndpoint := "localhost:" + strconv.Itoa(port)
	db := comp.GetDB()
	commonConn, err := grpc.NewClient(
		commonEndpoint,
		grpcdial.Options(grpcdial.SetOptionParams(timeout.InfinityTimeout))...)
	if err != nil {
		return nil, fmt.Errorf("failed to create gRPC client connection: %w", err)
	}
	datasetClient := pbdataset.NewDatasetManagerServiceClient(commonConn)
	modelClient := pbmodel.NewModelServiceClient(commonConn)

	// Initialize and start failover manager
	ticketRepo := ticketrepo.NewTicketRepo()
	failoverManager := business.NewFailoverManager(db, ticketRepo, datasetClient, modelClient)
	go func() {
		// Wait for server to start and acquire lock
		ctx := context.Background()
		runFlag, err := redis.RequireFailover(ctx,
			comp.GetRedis(), redis.TicketFailoverLockKey, 10*time.Minute)
		if err != nil {
			zap.S().Errorf("Failed to require failover: %v", err)
			return
		}

		if runFlag {
			failoverManager.ProcessFailover(ctx)
		}
	}()

	return &TicketManagerService{
		ticketBusiness: business.NewTicketBusiness(comp.GetDB(), datasetClient, modelClient),
		db:             db,
		datasetClient:  datasetClient,
		modelClient:    modelClient,
	}, nil
}

// CollectMetrics just empty for now.
func (s *TicketManagerService) CollectMetrics() []prometheus.Collector {
	return []prometheus.Collector{}
}

// AttachToServer binds AddService with a grpc server.
func (s *TicketManagerService) AttachToServer(server *grpc.Server) {
	pb.RegisterTicketManagerServiceServer(server, s)
}

// ServiceName returns the service name of AddService.
func (s *TicketManagerService) ServiceName() string {
	return "TicketManagerService"
}

// GetServiceHandlerRegisterFn returns the function of bind the service as a grpc-gateway.
func (s *TicketManagerService) GetServiceHandlerRegisterFn() server.ServiceHandlerRegisterFn {
	return pb.RegisterTicketManagerServiceHandler
}

// CreateTicket function.
func (s *TicketManagerService) CreateTicket(
	ctx context.Context,
	request *pb.CreateTicketRequest,
) (reply *pbcommon.SuccessResponse, err error) {
	// Step 1: Validate request headers
	if err := types.ValidateHeader(request.Header, true, true, false, true); err != nil {
		return nil, err
	}

	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	traceLogger := trace.GetLogger(ctx)

	traceLogger.Infof("CreateTicket request received")

	// Step 2: Validate ticket type - only DATA_IMPORT and MODEL_IMPORT are supported
	if request.Type != pb.TicketType_DATA_IMPORT && request.Type != pb.TicketType_MODEL_IMPORT {
		traceLogger.Errorf("Invalid ticket type: %v", request.Type)
		return nil, commonerrors.NewRPCErrorf(
			codes.InvalidArguments,
			"ticket type %v is not supported, only DATA_IMPORT and MODEL_IMPORT are allowed",
			request.Type,
		)
	}

	// Step 2.5: Check user permissions for project meta view
	_, projectID, err := types.ExtractOrgAndProjectIDs(request.Header)
	if err != nil {
		traceLogger.Errorf("Failed to extract project ID from header: %v", err)
		return nil, commonerrors.NewRPCErrorf(codes.InvalidArguments, "invalid header: %v", err)
	}

	if !projectID.IsEmpty() {
		mgmtMode := false
		if request.Header.Context != nil {
			mgmtMode = request.Header.Context.InManagementMode
		}
		if err := iam.CheckProjectViewPermission(ctx, s.db, userID, projectID, mgmtMode, true); err != nil {
			traceLogger.Errorf("Permission check failed for project %s: %v", projectID.String(), err)
			return nil, commonerrors.NewRPCErrorf(
				codes.PermissionDenied,
				"insufficient permissions to create ticket in this project",
			)
		}
	}

	// Step 3: Convert protobuf request to api.Ticket
	ticket, refTicketID, err := s.convertProtoToTicket(request)
	if err != nil {
		traceLogger.Errorf("Failed to convert proto request: %v", err)
		return nil, commonerrors.NewRPCErrorf(codes.InvalidArguments, "invalid request parameters: %v", err)
	}

	// Step 3.5: Handle restart logic if restart flag is set
	if request.Restart != nil && *request.Restart {
		if refTicketID == nil {
			traceLogger.Errorf("Restart flag set but no reference ticket ID provided")
			return nil, commonerrors.NewRPCErrorf(
				codes.InvalidArguments,
				"restart flag requires a reference ticket ID (ticket_id parameter)",
			)
		}

		// Check if the reference ticket has already been restarted
		refTicket, err := s.ticketBusiness.GetTicketByID(ctx, request.Header, *refTicketID)
		if err != nil {
			traceLogger.Errorf("Failed to get reference ticket: %v", err)
			return nil, commonerrors.NewRPCErrorf(codes.TicketNotFound, "reference ticket not found")
		}

		if refTicket.Restart > 0 {
			traceLogger.Errorf("Reference ticket %s has already been restarted", refTicketID.String())
			return nil, commonerrors.NewRPCErrorf(
				codes.InvalidArguments,
				"cannot restart a ticket that has already been restarted",
			)
		}

		// Mark the new ticket as a restart
		ticket.Restart = 1
	}

	// Step 4: Call business layer to create ticket
	ticketID, err := s.ticketBusiness.CreateTicket(ctx, request.Header, ticket, refTicketID, &request.Comment)
	if err != nil {
		traceLogger.Errorf("Business layer failed to create ticket: %v", err)
		return nil, s.handleBusinessError(err)
	}

	traceLogger.Infof("Ticket created successfully with ID: %s", ticketID.String())
	return &pbcommon.SuccessResponse{Id: ticketID.String()}, nil
}

// GetTicketByID retrieves ticket details by ticket ID
func (s *TicketManagerService) GetTicketByID(
	ctx context.Context,
	request *pb.GetTicketByIdRequest,
) (*pb.GetTicketByIdResponse, error) {
	// Step 1: Validate request headers and extract trace information
	userID, _, projectID, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	traceLogger := trace.GetLogger(ctx)

	// Log the incoming request for debugging and auditing
	traceLogger.Infof("GetTicketById request received: %+v", request.GetTicketId())

	// Step 2: Authentication based on management mode
	// Extract management mode from header
	mgmtMode := false
	if request.Header.Context != nil {
		mgmtMode = request.Header.Context.InManagementMode
	}

	if mgmtMode {
		// In management mode, check if user has PermissionProcessTicket
		if err := iam.CheckTicketProcessPermission(ctx, s.db, userID, mgmtMode, false); err != nil {
			traceLogger.Errorf("Permission check failed for ticket processing: %v", err)
			return nil, commonerrors.NewRPCErrorf(codes.PermissionDenied, "insufficient permissions to process tickets")
		}
	} else {
		// In normal mode, check if user has PermissionViewProjectMeta
		if err := iam.CheckProjectViewPermission(ctx, s.db, userID, projectID, mgmtMode, false); err != nil {
			traceLogger.Errorf("Permission check failed for project view: %v", err)
			return nil, commonerrors.NewRPCErrorf(codes.PermissionDenied, "insufficient permissions to view project")
		}
	}

	// Step 3: Call business layer to get ticket details
	ticketID := types.MustParseUUID(request.TicketId)
	bizTicketDetail, err := s.ticketBusiness.GetTicketByID(ctx, request.Header, ticketID)
	if err != nil {
		traceLogger.Errorf("Business layer failed to get ticket: %v", err)
		return nil, s.handleBusinessError(err)
	}

	traceLogger.Infof(
		"Successfully retrieved ticket details - ID: %s, LogCount: %d",
		request.TicketId,
		len(bizTicketDetail.ActivityLogs),
	)

	// Step 4: Fetch dataset and version names for data import tickets
	var datasetName, versionName string
	var modelDetails *modelinternalapi.GetModelRevisionDetailsResponse

	if bizTicketDetail.Type == api.TicketTypeDataImport.String() {
		if names, err := s.fetchDatasetVersionNames(ctx, request.Header, bizTicketDetail); err != nil {
			traceLogger.Warnf("Failed to fetch dataset and version names: %v", err)
			// Don't fail the request, just log the warning
		} else {
			datasetName = names.datasetName
			versionName = names.versionName
		}
	} else if bizTicketDetail.Type == api.TicketTypeModelImport.String() {
		var err error
		if modelDetails, err = s.fetchModelRevisionDetails(ctx, bizTicketDetail); err != nil {
			traceLogger.Warnf("Failed to fetch model details: %v", err)
			// Don't fail the request, just log the warning
		}
	}

	// Step 5: Convert business objects to protobuf format
	protoResponse, err := s.convertBizTicketDetailToProto(ctx, bizTicketDetail, datasetName, versionName, modelDetails)
	if err != nil {
		traceLogger.Errorf("Failed to convert ticket detail to proto: %v", err)
		return nil, commonerrors.NewRPCErrorf(codes.UnknownInternalError, "failed to convert ticket detail: %v", err)
	}

	traceLogger.Infof("GetTicketById completed successfully - ID: %s", request.TicketId)
	return protoResponse, nil
}

// UpdateTicket updates a ticket with the provided information
func (s *TicketManagerService) UpdateTicket(
	ctx context.Context,
	request *pb.UpdateTicketRequest,
) (*pbcommon.SuccessResponse, error) {
	// Step 1: Validate request headers
	if err := types.ValidateHeader(request.Header, true, true, false, true); err != nil {
		return nil, commonerrors.NewRPCErrorf(codes.InvalidArguments, "invalid request header: %v", err)
	}

	userID, _, projectID, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	traceLogger := trace.GetLogger(ctx)

	traceLogger.Infof(
		"UpdateTicket request received for ticket ID: %s, action: %s",
		request.TicketId,
		request.Action.String(),
	)

	// Step 2: parse ticket ID
	ticketID := types.MustParseUUID(request.TicketId)

	// Step 3: Check if project and organization are active
	if !projectID.IsEmpty() {
		if err := s.checkProjectAndOrgActive(ctx, projectID); err != nil {
			return nil, err
		}
	}

	// Step 4: Determine if user is admin based on management mode
	isAdmin := false
	if request.Header != nil && request.Header.Context != nil {
		isAdmin = request.Header.Context.InManagementMode
		traceLogger.Infof(
			"Admin status determined - InManagementMode: %v, isAdmin: %v",
			request.Header.Context.InManagementMode,
			isAdmin,
		)

	} else {
		traceLogger.Debugf("Header or Context is nil, defaulting isAdmin to: %v", isAdmin)
	}

	if isAdmin {
		// In management mode, check if user has PermissionProcessTicket
		if err := iam.CheckTicketProcessPermission(ctx, s.db, userID, isAdmin, true); err != nil {
			traceLogger.Errorf("Permission check failed for ticket processing: %v", err)
			return nil, commonerrors.NewRPCErrorf(codes.PermissionDenied, "insufficient permissions to process tickets")
		}
	} else {
		// In normal mode, check if user has PermissionViewProjectMeta
		if err := iam.CheckProjectViewPermission(ctx, s.db, userID, projectID, isAdmin, true); err != nil {
			traceLogger.Errorf("Permission check failed for project view: %v", err)
			return nil, commonerrors.NewRPCErrorf(codes.PermissionDenied, "insufficient permissions to view project")
		}
	}

	// Step 5: Prepare comment
	var comment *string
	if request.Comment != "" {
		comment = &request.Comment
	}

	// Step 6: Call business layer to update ticket
	// Convert protobuf action to business enum
	var businessAction business.TicketAction
	switch request.Action {
	case pb.TicketAction_ACCEPT:
		businessAction = business.TicketActionAccept
	case pb.TicketAction_CANCEL:
		businessAction = business.TicketActionCancel
	case pb.TicketAction_REJECT:
		businessAction = business.TicketActionReject
	case pb.TicketAction_COMPLETE:
		businessAction = business.TicketActionComplete
	case pb.TicketAction_ACCEPTANCE_PASS:
		businessAction = business.TicketActionAcceptancePass
	case pb.TicketAction_ACCEPTANCE_FAIL:
		businessAction = business.TicketActionAcceptanceFail
	default:
		traceLogger.Errorf("Invalid action: %v", request.Action)
		return nil, commonerrors.NewRPCErrorf(codes.InvalidArguments, "invalid action: %v", request.Action)
	}

	updateReq := &business.UpdateTicketRequest{
		TicketID:   ticketID,
		Action:     businessAction,
		OperatorID: userID,
		IsAdmin:    isAdmin,
		Comment:    comment,
	}

	err := s.ticketBusiness.UpdateTicket(ctx, request.Header, updateReq)
	if err != nil {
		traceLogger.Errorf("Business layer failed to update ticket: %v", err)
		return nil, s.handleBusinessError(err)
	}

	traceLogger.Infof("UpdateTicket completed successfully for ticket ID: %s", request.TicketId)
	return &pbcommon.SuccessResponse{Id: request.TicketId}, nil
}

// ListTickets lists tickets with optional filtering and paging.
func (s *TicketManagerService) ListTickets(
	ctx context.Context,
	request *pb.ListTicketsRequest,
) (*pb.ListTicketsResponse, error) {
	// Step 1: Validate request headers and extract trace information

	userID, _, projectID, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	traceLogger := trace.GetLogger(ctx)

	mgmtMode := false
	if request.Header.Context != nil {
		mgmtMode = request.Header.Context.InManagementMode
	}

	// Declare projectIDs variable to be used later
	var projectIDs types.UUIDList
	var err error

	// Handle permission checking based on management mode
	projectIDs, err = s.handlePermissionChecking(ctx, userID, mgmtMode, projectID)
	if err != nil {
		return nil, err
	}

	// Step 2: Build and validate query parameters
	params, err := buildTicketsQueryParams(request, projectIDs)
	if err != nil {
		traceLogger.Errorf("Failed to build query parameters: %v", err)
		return nil, err
	}

	traceLogger.Debugf("request to list tickets: %+v", params)

	// Step 3: Execute business logic to retrieve tickets
	ticketList, total, err := s.ticketBusiness.ListTickets(ctx, params)
	if err != nil {
		traceLogger.Errorf("Business layer failed to list tickets: %v", err)
		return nil, commonerrors.NewRPCErrorf(codes.ListServingTaskFailed, "failed to list tickets: %v", err)
	}

	traceLogger.Infof("Successfully retrieved %d tickets out of %d total", len(ticketList), total)

	// Step 4: Convert business objects to protobuf format
	protoTickets := s.convertBizTicketsToProto(ticketList)
	traceLogger.Debugf("Converted %d business tickets to proto format", len(protoTickets))

	// Step 5: Build response with pagination information
	response := &pb.ListTicketsResponse{
		Tickets: protoTickets,
		Paging: &pbcommon.PagingInfo{
			Total:    total,
			Page:     params.Page,
			PageSize: params.PageSize,
		},
	}

	traceLogger.Infof("ListTickets completed successfully - Returned %d tickets, Total: %d, Page: %d",
		len(protoTickets), total, params.Page)

	return response, nil
}

// handlePermissionChecking handles permission checking based on management mode
func (s *TicketManagerService) handlePermissionChecking(
	ctx context.Context,
	userID int64,
	mgmtMode bool,
	projectID types.UUID,
) (types.UUIDList, error) {
	var projectIDs types.UUIDList

	if mgmtMode {
		return projectIDs, s.handleManagementModePermissions(ctx, userID, mgmtMode)
	}

	return s.handleUserModePermissions(ctx, userID, mgmtMode, projectID)
}

// handleManagementModePermissions handles permission checking in management mode
func (s *TicketManagerService) handleManagementModePermissions(
	ctx context.Context,
	userID int64,
	mgmtMode bool,
) error {
	traceLogger := trace.GetLogger(ctx)
	// In management mode, check if user has PermissionProcessTicket
	if err := iam.CheckTicketProcessPermission(ctx, s.db, userID, mgmtMode, false); err != nil {
		traceLogger.Errorf("Permission check failed for ticket processing: %v", err)
		return commonerrors.NewRPCErrorf(codes.PermissionDenied, "insufficient permissions to process tickets")
	}
	return nil
}

// handleUserModePermissions handles permission checking in user mode
func (s *TicketManagerService) handleUserModePermissions(
	ctx context.Context,
	userID int64,
	mgmtMode bool,
	projectID types.UUID,
) (types.UUIDList, error) {
	traceLogger := trace.GetLogger(ctx)
	projectIDs, err := iam.GetUserProjectsByPermission(
		ctx,
		s.db,
		userID,
		platformapi.PermissionViewProjectMeta,
		mgmtMode,
	)
	if err != nil {
		traceLogger.Errorf("Failed to get user projects: %v", err)
		return nil, commonerrors.NewRPCErrorf(codes.PermissionDenied, "failed to retrieve user projects")
	}
	traceLogger.Infof("User has access to %d projects", len(projectIDs))

	// If not in management mode and projectID is specified, check if user has access to this project
	if !projectID.IsEmpty() {
		if err := s.checkProjectAccess(ctx, projectIDs, projectID); err != nil {
			return nil, err
		}
	}

	return projectIDs, nil
}

// checkProjectAccess verifies if user has access to the specified project
func (s *TicketManagerService) checkProjectAccess(
	ctx context.Context,
	projectIDs types.UUIDList,
	projectID types.UUID,
) error {
	traceLogger := trace.GetLogger(ctx)
	hasAccess := false
	for _, id := range projectIDs {
		if id == projectID {
			hasAccess = true
			break
		}
	}
	if !hasAccess {
		traceLogger.Errorf("User does not have access to project %s", projectID.String())
		return commonerrors.NewRPCErrorf(codes.PermissionDenied, "insufficient permissions to view project")
	}
	return nil
}

// GetTicketStats function.
func (s *TicketManagerService) GetTicketStats(
	ctx context.Context,
	request *pb.TicketStatsRequest,
) (reply *pb.TicketStatsResponse, err error) {
	traceLogger := trace.GetLogger(ctx)
	traceLogger.Infof("GetTicketStats request received: %+v", request)

	// 1. 校验并解析请求对象，获得项目ID

	userID, _, projectID, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)

	mgmtMode := false
	if request.Header.Context != nil {
		mgmtMode = request.Header.Context.InManagementMode
	}

	// Declare projectIDs variable to be used later
	var projectIDs types.UUIDList

	// Handle permission checking based on management mode
	projectIDs, err = s.handlePermissionChecking(ctx, userID, mgmtMode, projectID)
	if err != nil {
		traceLogger.Errorf("Failed to handle permission checking: %v", err)
		return nil, err
	}

	// 2. 构建查询参数
	params, err := buildTicketsQueryParamsForStats(request, projectIDs)
	if err != nil {
		traceLogger.Errorf("Failed to build tickets query params for stats: %v", err)
		return nil, err
	}

	// 3. 调用业务层获取统计结果
	statsResult, err := s.ticketBusiness.GetTicketStats(ctx, params)
	if err != nil {
		traceLogger.Errorf("Failed to get ticket stats: %v", err)
		return nil, s.handleBusinessError(err)
	}

	// 4. 转换为proto并返回
	response := &pb.TicketStatsResponse{
		Total:    statsResult.Total,
		ByType:   statsResult.ByType,
		ByStatus: statsResult.ByStatus,
	}

	traceLogger.Infof("GetTicketStats completed successfully - Total: %d", statsResult.Total)
	return response, nil
}

// buildTicketsQueryParams constructs query parameters from the ListTicketsRequest.
func buildTicketsQueryParams(req *pb.ListTicketsRequest, projectIDs types.UUIDList) (*api.ListTicketsParams, error) {
	// Initialize base parameters with common filters
	params := &api.ListTicketsParams{
		Paging:         types.NewPagingFromRequest(req.Paging),
		Title:          req.Title,
		CreatedAtStart: req.CreatedAtStart,
		CreatedAtEnd:   req.CreatedAtEnd,
	}

	// Convert and validate ticket types filter
	if len(req.Type) > 0 {
		params.Types = make([]string, len(req.Type))
		for i, ticketType := range req.Type {
			params.Types[i] = ticketType.String()
		}
	}

	// Convert and validate ticket statuses filter
	if len(req.Status) > 0 {
		params.Statuses = make([]string, len(req.Status))
		for i, ticketStatus := range req.Status {
			params.Statuses[i] = ticketStatus.String()
		}
	}

	// Apply context-based filtering and access control
	err := applyContextFilters(req, params, projectIDs)
	if err != nil {
		return nil, err
	}

	return params, nil
}

// buildTicketsQueryParamsForStats constructs query parameters from the TicketStatsRequest.
func buildTicketsQueryParamsForStats(
	req *pb.TicketStatsRequest,
	projectIDs types.UUIDList,
) (*api.CountTicketsParams, error) {
	// Initialize base parameters
	params := &api.CountTicketsParams{}

	// Check if header and context are present
	if req.Header == nil || req.Header.Context == nil {
		return nil, commonerrors.NewRPCErrorf(codes.InvalidArguments, "invalid request header")
	}

	// Set organization ID and project ID from context
	orgID, projectID, err := types.ExtractOrgAndProjectIDs(req.Header)
	if err != nil {
		return nil, err
	}

	// Apply organization and project filters if provided
	if !orgID.IsEmpty() {
		params.OrganizationID = orgID
	}

	if !projectID.IsEmpty() {
		params.ProjectIDs = []types.UUID{projectID}
	} else if len(projectIDs) > 0 {
		// If projectID is empty but we have a list of project IDs the user has access to,
		// use that list for filtering
		params.ProjectIDs = projectIDs
	}

	// Apply user-specific access control based on management mode
	ctx := req.Header.Context
	if !ctx.InManagementMode {
		// User mode: restrict to user's own tickets
		params.CreatorID = req.Header.User.Id
	}
	return params, nil
}

// applyContextFilters applies context-based filtering from request header to query parameters
func applyContextFilters(req *pb.ListTicketsRequest, params *api.ListTicketsParams, projectIDs types.UUIDList) error {
	// Check if header and context are present
	if req.Header == nil || req.Header.Context == nil {
		return nil
	}

	// Set organization ID and project ID from context
	orgID, projectID, err := types.ExtractOrgAndProjectIDs(req.Header)
	if err != nil {
		return err
	}

	// Apply organization and project filters if provided
	if !orgID.IsEmpty() {
		params.OrganizationID = orgID
	}

	if !projectID.IsEmpty() {
		params.ProjectIDs = []types.UUID{projectID}
	} else if len(projectIDs) > 0 {
		// If projectID is empty but we have a list of project IDs the user has access to,
		// use that list for filtering
		params.ProjectIDs = projectIDs
	}

	// Apply user-specific access control based on management mode
	ctx := req.Header.Context
	if !ctx.InManagementMode {
		// User mode: restrict to user's own tickets
		if params.CreatorID == 0 {
			params.CreatorID = req.Header.User.Id
		} else if params.CreatorID != req.Header.User.Id {
			// Security check: prevent users from viewing others' tickets in user mode
			return commonerrors.NewRPCErrorf(codes.PermissionDenied,
				"permission denied: cannot view tickets owned by other users")
		}
	}

	return nil
}

// handleBusinessError converts business layer errors to appropriate RPC errors
func (s *TicketManagerService) handleBusinessError(err error) error {
	if err == nil {
		return nil
	}

	// If the error is already an RPCError (e.g., from modelrepo service), return it directly
	// This preserves the original error code and message from downstream services
	if commonerrors.IsRPCError(err) {
		return err
	}

	// Handle specific business errors
	switch {
	case errors.Is(err, api.ErrNotFound):
		return commonerrors.NewRPCErrorf(codes.TicketNotFound, "%s", err.Error())
	case errors.Is(err, api.ErrValidation):
		return commonerrors.NewRPCErrorf(codes.InvalidArguments, "%s", err.Error())
	case errors.Is(err, api.ErrPermissionDenied):
		return commonerrors.NewRPCErrorf(codes.PermissionDenied, "%s", err.Error())
	case errors.Is(err, api.ErrUnauthenticated):
		return commonerrors.NewRPCErrorf(codes.Unauthenticated, "%s", err.Error())
	case errors.Is(err, api.ErrAlreadyExists):
		return commonerrors.NewRPCErrorf(codes.TicketAlreadyExists, "%s", err.Error())
	case errors.Is(err, api.ErrInternal):
		return commonerrors.NewRPCErrorf(codes.UnknownInternalError, "internal server error")
	default:
		// For unknown errors, return as internal error without exposing details
		return commonerrors.NewRPCErrorf(codes.UnknownInternalError, "internal server error")
	}
}

// datasetVersionNames holds dataset and version names
type datasetVersionNames struct {
	datasetName string
	versionName string
}

// fetchDatasetVersionNames fetches dataset and version names from dataset service
func (s *TicketManagerService) fetchDatasetVersionNames(
	ctx context.Context,
	header *pbcommon.Header,
	bizTicketDetail *business.BizTicketDetail,
) (*datasetVersionNames, error) {
	logger := trace.GetLogger(ctx)

	// Extract dataset and version IDs from extra info using protojson
	var dataImportInfo pb.DataImportCreateInfo
	if err := protojson.Unmarshal(bizTicketDetail.ExtraInfo, &dataImportInfo); err != nil {
		return nil, fmt.Errorf("failed to unmarshal extra_info: %w", err)
	}

	if dataImportInfo.DatasetId == "" || dataImportInfo.VersionId == "" {
		logger.Warnf("Missing dataset or version ID in extra_info")
		return &datasetVersionNames{}, nil
	}

	// Call BatchGetDatasetVersionInfo to fetch names
	items := []*pbdataset.DatasetVersionPair{
		{
			DatasetId: dataImportInfo.DatasetId,
			VersionId: dataImportInfo.VersionId,
		},
	}

	logger.Infof(
		"Calling BatchGetDatasetVersionInfo for dataset_id=%s, version_id=%s",
		dataImportInfo.DatasetId,
		dataImportInfo.VersionId,
	)

	versionInfos, err := dmclient.BatchGetDatasetVersionInfo(ctx, header, items, s.datasetClient)
	if err != nil {
		return nil, fmt.Errorf("failed to get dataset version info: %w", err)
	}

	// Return the names
	if len(versionInfos.Items) > 0 {
		logger.Infof(
			"Fetched dataset name: %s, version name: %s",
			versionInfos.Items[0].DatasetName,
			versionInfos.Items[0].VersionName,
		)
		return &datasetVersionNames{
			datasetName: versionInfos.Items[0].DatasetName,
			versionName: versionInfos.Items[0].VersionName,
		}, nil
	}

	return &datasetVersionNames{}, nil
}

// fetchModelRevisionDetails fetches model and revision details
func (s *TicketManagerService) fetchModelRevisionDetails(
	ctx context.Context,
	bizTicketDetail *business.BizTicketDetail,
) (*modelinternalapi.GetModelRevisionDetailsResponse, error) {
	logger := trace.GetLogger(ctx)

	// Extract model and version IDs from extra info using protojson
	var modelImportInfo pb.ModelImportCreateInfo
	if err := protojson.Unmarshal(bizTicketDetail.ExtraInfo, &modelImportInfo); err != nil {
		return nil, fmt.Errorf("failed to unmarshal extra_info: %w", err)
	}

	if modelImportInfo.ModelId == "" || modelImportInfo.VersionId == "" {
		logger.Warnf("Missing model or version ID in extra_info")
		return nil, nil
	}

	modelID := types.MustParseUUID(modelImportInfo.ModelId)
	revisionID := types.MustParseUUID(modelImportInfo.VersionId)

	logger.Infof(
		"Calling GetModelRevisionDetails for model_id=%s, revision_id=%s",
		modelImportInfo.ModelId,
		modelImportInfo.VersionId,
	)

	req := &modelinternalapi.GetModelRevisionDetailsRequest{
		ModelID:    modelID,
		RevisionID: revisionID,
	}

	return modelinternalapi.GetModelRevisionDetails(ctx, s.db, req)
}

// checkProjectAndOrgActive checks if the project and its parent organization are both active
func (s *TicketManagerService) checkProjectAndOrgActive(
	ctx context.Context,
	projectID types.UUID,
) error {
	logger := trace.GetLogger(ctx)
	orgUnits := []*projectAPI.OrgUnit{
		{
			Type: types.ProjectLevel,
			ID:   projectID,
		},
	}

	orgUnitMap, err := iam.GetOrgUnitNamesAndStatuses(ctx, s.db, orgUnits)
	if err != nil {
		logger.Errorf(
			"Failed to get project and organization status for project %s: %v",
			projectID.String(),
			err,
		)
		return commonerrors.NewRPCErrorf(codes.PermissionDenied, "failed to verify project status")
	}

	projectInfo, exists := orgUnitMap[projectID.String()]
	if !exists || projectInfo == nil {
		logger.Errorf("Project %s not found", projectID.String())
		return commonerrors.NewRPCErrorf(codes.PermissionDenied, "project not found")
	}

	if projectInfo.Status != platformapi.ACTIVE {
		logger.Errorf("Project %s is not active, status: %s", projectID.String(), projectInfo.Status)
		return commonerrors.NewRPCErrorf(codes.PermissionDenied, "project is not active")
	}

	if projectInfo.Parent != nil && projectInfo.Parent.Status != platformapi.ACTIVE {
		logger.Errorf(
			"Organization for project %s is not active, status: %s",
			projectID.String(),
			projectInfo.Parent.Status,
		)
		return commonerrors.NewRPCErrorf(codes.PermissionDenied, "organization is not active")
	}

	logger.Infof("Project %s and its organization are both active", projectID.String())
	return nil
}
