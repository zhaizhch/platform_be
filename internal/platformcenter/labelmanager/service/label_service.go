// Package service implements the LabelManager gRPC service for the APIServer side.
// It serves as the single entry point for all label task operations:
//   - Read RPCs (GetLabelTask, ListLabelTasks, Login) are handled locally
//     by calling the business layer.
//   - Write RPCs (Create/Update/Delete/Start/Stop) are authenticated and validated here,
//     then forwarded to the LMC (Label Manager Controller) via gRPC.
package service

import (
	"context"
	"fmt"
	"strconv"

	"gitlab.bjuci.io/platform-be/internal/api" // global api package
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/components"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/grpcdial"
	"gitlab.bjuci.io/platform-be/internal/common/interceptor/timeout"
	"gitlab.bjuci.io/platform-be/internal/common/server"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/infra/client/auth"
	labelmanagerapi "gitlab.bjuci.io/platform-be/internal/platformcenter/labelmanager/api"
	labelbusiness "gitlab.bjuci.io/platform-be/internal/platformcenter/labelmanager/business"
	repox "gitlab.bjuci.io/platform-be/internal/platformcenter/labelmanager/repo"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pblmc "gitlab.bjuci.io/platform-be/proto/aipilot/v2/labelmanager"
	pbdataset "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/datasetmanager"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/labelmanager"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/samber/lo"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"gorm.io/gorm"
)

// LabelManagerService is the APIServer-side gRPC service implementation for label task management.
// Multi-pod deployable. Read operations execute locally; write operations are forwarded to the LMC.
type LabelManagerService struct {
	server.PlatformServiceBase
	pb.UnimplementedLabelManagerServiceServer

	// lmcClient forwards all write RPCs to the single-pod Controller.
	lmcClient pblmc.LMCServiceClient

	// components provides access to shared platform components like DB.
	components components.PlatformComponents
	// business handles read operations locally
	business labelbusiness.LabelTaskBusiness

	datasetClient pbdataset.DatasetManagerServiceClient
	// db provides read access for permission checking.
	db *gorm.DB

	// taskRepo provides read access for task validation before forwarding write RPCs.
	taskRepo repox.LabelTaskRepoInterface
}

// NewLabelManagerService creates a new LabelManagerService.
// lmcEndpoint is the gRPC address of the Label Manager Controller.
// port is the platformcenter service port for internal gRPC connections.
func NewLabelManagerService(
	lmcEndpoint string,
	comps components.PlatformComponents,
	port int,
) (server.PlatformServiceWithGateway, error) {
	conn, err := grpc.NewClient(
		lmcEndpoint,
		grpcdial.Options(grpcdial.SetOptionParams(timeout.InfinityTimeout))...,
	)
	if err != nil {
		return nil, err
	}

	// Initialize business layer
	db := comps.GetDB()
	labelTaskRepo := repox.NewLabelTaskRepo()

	// Create dataset manager client using self connection (same as ticketmanager pattern)
	commonEndpoint := "localhost:" + strconv.Itoa(port)
	commonConn, err := grpc.NewClient(
		commonEndpoint,
		grpcdial.Options(grpcdial.SetOptionParams(timeout.InfinityTimeout))...,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create common gRPC connection: %w", err)
	}
	datasetClient := pbdataset.NewDatasetManagerServiceClient(commonConn)

	businessLayer := labelbusiness.NewLabelTaskBusiness(db, labelTaskRepo, datasetClient)

	svc := &LabelManagerService{
		lmcClient:     pblmc.NewLMCServiceClient(conn),
		components:    comps,
		business:      businessLayer,
		db:            db,
		datasetClient: datasetClient,
		taskRepo:      repox.NewLabelTaskRepo(),
	}
	svc.AddDownwardClientConn("label-manager-controller", conn)
	svc.AddDownwardClientConn("dataset-manager", commonConn)
	return svc, nil
}

// CollectMetrics returns Prometheus metrics for this service.
func (s *LabelManagerService) CollectMetrics() []prometheus.Collector {
	return []prometheus.Collector{}
}

// AttachToServer registers this service with the gRPC server.
func (s *LabelManagerService) AttachToServer(srv *grpc.Server) {
	pb.RegisterLabelManagerServiceServer(srv, s)
}

// ServiceName returns the service name.
func (s *LabelManagerService) ServiceName() string {
	return "LabelManagerService"
}

// GetServiceHandlerRegisterFn returns the gateway registration function.
func (s *LabelManagerService) GetServiceHandlerRegisterFn() server.ServiceHandlerRegisterFn {
	return pb.RegisterLabelManagerServiceHandler
}

// --- Read RPCs ---

// GetLabelTask returns the detail of a single label task.
func (s *LabelManagerService) GetLabelTask(
	ctx context.Context,
	req *pb.QueryLabelTaskRequest,
) (*pb.GetLabelTaskDetailResponse, error) {
	userID, _, projectID, traceID := types.GetHeaderInfo(req.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)

	// Check request
	if req == nil || req.LabelTaskId == "" {
		logger.Error("invalid request")
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "invalid request")
	}

	// Validate header
	if err := types.ValidateHeader(req.Header, true, true, false, true); err != nil {
		return nil, err
	}

	mgmtMode := false
	permissionCode := api.PermissionViewProjectMeta
	if req.Header.Context != nil {
		mgmtMode = req.Header.Context.InManagementMode
	}

	if mgmtMode {
		permissionCode = api.PermissionViewUserTask
	}
	allowManage, err := auth.CheckPreprocessPermission(ctx, s.db, userID, projectID, mgmtMode, permissionCode, false)
	if err != nil {
		logger.Errorf("check auth failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.LabelTaskExternalServiceError, "auth service occurs error")
	}
	if !allowManage {
		logger.Errorf("check auth failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.PermissionDenied, "permission denied")
	}

	// Parse UUID
	taskID, err := types.ParseUUID(req.GetLabelTaskId())
	if err != nil {
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "invalid label task id")
	}

	// Call business layer
	response, err := s.business.GetLabelTask(ctx, taskID)
	if err != nil {
		logger.Error(err)
		return nil, errors.NewRPCErrorf(codes.GetLabelTaskFailed, "failed to get label task: %v", err)
	}

	return response, nil
}

// ListLabelTasks returns a paginated list of label tasks.
func (s *LabelManagerService) ListLabelTasks(
	ctx context.Context,
	req *pb.ListLabelTasksRequest,
) (*pb.ListLabelTasksResponse, error) {
	userID, _, projectID, traceID := types.GetHeaderInfo(req.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)

	if req == nil {
		logger.Error("invalid request")
		return nil, errors.NewRPCErrorf(codes.InvalidArguments, "invalid request")
	}

	projectIDs, err := s.checkUserProjectPermissions(ctx, req.Header, userID, projectID, logger)
	if err != nil {
		return nil, err
	}

	params, err := s.buildListLabelTaskParams(ctx, req, projectIDs)
	if err != nil {
		logger.Errorf("failed to build list label task params: %v", err)
		return nil, err
	}

	// Call business layer
	response, err := s.business.ListLabelTasks(ctx, params)
	if err != nil {
		logger.Error(err)
		return nil, errors.NewRPCErrorf(codes.ListLabelTasksFailed, "failed to list label tasks: %v", err)
	}

	return response, nil
}

// checkUserProjectPermissions checks user permissions for label task operations
// Returns the list of project IDs the user has access to and any error encountered
func (s *LabelManagerService) checkUserProjectPermissions(
	ctx context.Context,
	header *pbcommon.Header,
	userID int64,
	projectID types.UUID,
	logger *zap.SugaredLogger,
) ([]types.UUID, error) {
	// 1. Determine management mode and permission code
	mgmtMode := false
	permissionCode := api.PermissionViewProjectMeta
	if header.Context != nil {
		mgmtMode = header.Context.InManagementMode
	}

	if mgmtMode {
		permissionCode = api.PermissionViewUserTask
	}

	// 2. Get user's accessible projects
	projectIDs, err := auth.GetUserVisibleProjects(ctx, s.db, userID, permissionCode, mgmtMode)
	if err != nil {
		logger.Errorf("failed to get user projects: %v", err)
		return nil, errors.NewRPCErrorf(codes.PermissionDenied, "failed to retrieve user projects")
	}
	logger.Infof("User has access to %d projects", len(projectIDs))

	// 3. If a specific projectID is provided,
	// check if user has access to this project
	if !projectID.IsEmpty() {
		hasAccess := false
		for _, id := range projectIDs {
			if id == projectID {
				hasAccess = true
				break
			}
		}
		if !hasAccess {
			logger.Errorf("User does not have access to project %s", projectID.String())
			return nil, errors.NewRPCErrorf(codes.PermissionDenied, "insufficient permissions to view project")
		}
	}

	return projectIDs, nil
}

func (s *LabelManagerService) buildListLabelTaskParams(
	ctx context.Context,
	req *pb.ListLabelTasksRequest,
	projectIDs []types.UUID,
) (*labelmanagerapi.LabelTaskQueryParams, error) {
	userID, orgID, projectID, traceID := types.GetHeaderInfo(req.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)

	// Convert string status to LabelTaskStatus values
	statusValues := make([]labelmanagerapi.LabelTaskStatus, 0, len(req.Status))
	for _, statusStr := range req.Status {
		// Convert string to LabelTaskStatus enum
		statusValues = append(statusValues, labelmanagerapi.ParseLabelTaskStatus(statusStr))
	}

	params := &labelmanagerapi.LabelTaskQueryParams{
		OrganizationID: orgID,
		Statuses:       statusValues,
		Paging:         types.NewPagingFromRequest(req.Paging),
	}

	inManagementMode := false
	if req.Header.Context != nil {
		inManagementMode = req.Header.Context.InManagementMode
	}
	if !inManagementMode {
		params.UserID = userID
	}

	// Apply filters
	if req.DatasetId != "" {
		datasetID, err := types.ParseUUID(req.DatasetId)
		if err == nil {
			params.DatasetID = datasetID
		}
	}
	if req.DatasetVersionId != "" {
		versionID, err := types.ParseUUID(req.DatasetVersionId)
		if err == nil {
			params.DatasetVersionID = versionID
		}
	}
	// Convert queue_id strings to UUID list
	if len(req.QueueId) > 0 {
		queueIDs := make([]types.UUID, 0, len(req.QueueId))
		for _, queueIDStr := range req.QueueId {
			queueID, err := types.ParseUUID(queueIDStr)
			if err == nil {
				queueIDs = append(queueIDs, queueID)
			}
		}
		params.QueueIDs = queueIDs
	}
	if len(req.Priority) > 0 {
		params.Priorities = req.Priority
	}
	if req.Name != "" {
		params.Name = req.Name
	}
	if len(req.LabelMode) > 0 {
		params.LabelModes = req.LabelMode
	}

	// 如果header没有组织、项目id，说明是平台范围，
	// 如果header有组织、没有项目，说明是组织范围，
	// 如果header有项目，说明是项目范围
	orgID, projectID, err := types.ExtractOrgAndProjectIDs(req.Header)
	if err != nil {
		return nil, err
	}

	if !projectID.IsEmpty() {
		// 如果header有项目，只过滤项目
		params.ProjectIDs = append(params.ProjectIDs, projectID)
	} else if !orgID.IsEmpty() {
		// 如果header没有项目但有组织，获取组织下的所有项目，并与用户有权限访问的项目取交集
		intersection, err := s.getAccessibleProjectsInOrg(ctx, orgID, projectIDs)
		if err != nil {
			return nil, err
		}

		params.OrganizationID = orgID
		params.ProjectIDs = intersection
	} else {
		// header 没有提供组织和项目，默认展示用户可以访问的所有项目
		params.ProjectIDs = projectIDs
	}

	return params, nil
}

// getAccessibleProjectsInOrg gets the intersection of projects in an organization and user's accessible projects
// Returns the list of project IDs that the user can access within the specified organization
func (s *LabelManagerService) getAccessibleProjectsInOrg(
	ctx context.Context,
	orgID types.UUID,
	userAccessibleProjects []types.UUID,
) ([]types.UUID, error) {
	logger := trace.GetLogger(ctx)

	// Get all projects in the organization
	orgProjectIDs, err := auth.GetProjectIDsByOrganization(ctx, s.db, orgID)
	if err != nil {
		logger.Errorf("failed to get projects for organization %s: %v", orgID.String(), err)
		return nil, errors.NewRPCErrorf(
			codes.LabelTaskExternalServiceError,
			"failed to get projects for organization",
		)
	}
	logger.Debugf("Found %d projects in organization %s", len(orgProjectIDs), orgID.String())

	// Calculate intersection: organization projects ∩ user accessible projects
	intersection := lo.Intersect(orgProjectIDs, userAccessibleProjects)
	logger.Infof(
		"User has access to %d projects in organization %s, IDs: %v",
		len(intersection),
		orgID.String(),
		intersection,
	)

	return intersection, nil
}

// Login returns the LabelStudio authentication credentials for a task.
func (s *LabelManagerService) Login(
	ctx context.Context,
	req *pb.LoginRequest,
) (*pb.LoginResponse, error) {
	// Validate header
	if err := types.ValidateHeader(req.GetHeader(), true, true, false, true); err != nil {
		return nil, err
	}

	// Parse label task ID
	taskID, err := types.ParseUUID(req.GetLabelTaskId())
	if err != nil {
		return nil, errors.NewRPCError(codes.InvalidParams, "invalid label task id")
	}

	// Call business layer to handle authentication
	return s.business.Login(ctx, taskID)
}

// --- Write RPCs (forward to Controller) ---

// CreateLabelTask validates the request and forwards it to the Controller.
func (s *LabelManagerService) CreateLabelTask(
	ctx context.Context,
	req *pb.CreateLabelTaskRequest,
) (*pbcommon.SuccessResponse, error) {
	// 1. Validate header
	if err := types.ValidateHeader(req.GetHeader(), true, true, false, true); err != nil {
		return nil, err
	}

	// 2. Validate request parameters and extract auth context
	authCtx, err := s.extractCreateLabelTaskAuthContext(req)
	if err != nil {
		return nil, err // Returns InvalidParams or other validation errors
	}

	// 3. Check project and queue quota permissions
	// Validates: (1) management mode is not allowed, (2) user has project view permission,
	// (3) user has queue quota permission based on priority
	if err := s.checkCreateLabelTaskPermissions(ctx, authCtx); err != nil {
		return nil, err
	}

	// 4. Check queue access (validate queue exists and belongs to project)
	if err := s.checkQueueAccess(ctx, authCtx); err != nil {
		return nil, err
	}

	// 5. Forward to Controller (proto PGV validation already handled by interceptor)
	return s.lmcClient.CreateLabelTask(ctx, req)
}

// extractCreateLabelTaskAuthContext validates request parameters and extracts auth context.
// Returns InvalidParams error if validation fails.
func (s *LabelManagerService) extractCreateLabelTaskAuthContext(
	req *pb.CreateLabelTaskRequest,
) (*labelmanagerapi.CreateLabelTaskAuthContext, error) {
	// Validate request and extract queue ID
	config := req.GetConfig()
	if config == nil {
		return nil, errors.NewRPCError(codes.InvalidParams, "config is required")
	}
	quotaConfig := config.GetComputeQuotaConfig()
	if quotaConfig == nil {
		return nil, errors.NewRPCError(codes.InvalidParams, "compute_quota_config is required")
	}

	userID, _, projID, _ := types.GetHeaderInfo(req.GetHeader())
	queueID := types.MustParseUUID(config.GetQueueId())

	// Extract priority from quota config
	priority := quotaConfig.GetPriority()

	// Extract management mode
	mgmtMode := false
	if req.GetHeader().Context != nil {
		mgmtMode = req.GetHeader().Context.InManagementMode
	}

	return &labelmanagerapi.CreateLabelTaskAuthContext{
		Header:   req.GetHeader(),
		UserID:   userID,
		ProjID:   projID,
		QueueID:  queueID,
		MgmtMode: mgmtMode,
		Priority: priority,
	}, nil
}

// checkCreateLabelTaskPermissions validates permissions for creating a label task.
// It checks:
//  1. Management mode is not allowed for label task creation
//  2. User has project view permission (PermissionViewProjectMeta)
//  3. User has queue quota permission based on priority (high priority vs normal)
func (s *LabelManagerService) checkCreateLabelTaskPermissions(
	ctx context.Context,
	authCtx *labelmanagerapi.CreateLabelTaskAuthContext,
) error {
	logger := trace.GetLogger(ctx)

	// Management mode is not allowed for creating label tasks
	if authCtx.MgmtMode {
		logger.Warnf("[label-service] management mode is not allowed for creating label tasks")
		return errors.NewRPCError(codes.PermissionDenied, "management mode is not supported for label task creation")
	}

	// Build queue quota permission item based on priority
	queuePermission := auth.BuildQueuePermissionItem(authCtx.QueueID, authCtx.Priority)

	// Check project/user permission including queue quota permission
	allowManage, err := auth.CheckManagementPermissions(
		s.components.GetDB(),
		authCtx.Header,
		api.PermissionViewProjectMeta,
		&queuePermission,
		true,
	)
	if err != nil {
		logger.Errorf("[label-service] check management permission failed: %v", err)
		return errors.NewRPCError(codes.PermissionDenied, "auth service occurs error")
	}
	if !allowManage {
		logger.Errorf("[label-service] permission denied or project is frozen for user %d, project %s, queue %s",
			authCtx.UserID, authCtx.ProjID.String(), authCtx.QueueID.String())
		return errors.NewRPCError(codes.PermissionDenied, "permission denied or project is frozen")
	}

	return nil
}

// checkDeleteLabelTaskPermissions validates permissions for deleting label tasks.
// Management mode is not allowed for deleting label tasks.
func (s *LabelManagerService) checkDeleteLabelTaskPermissions(
	ctx context.Context,
	authCtx *labelmanagerapi.DeleteLabelTaskAuthContext,
) error {
	logger := trace.GetLogger(ctx)

	// Management mode is not allowed for deleting label tasks
	if authCtx.MgmtMode {
		logger.Warnf("[label-service] management mode is not allowed for deleting label tasks")
		return errors.NewRPCError(codes.PermissionDenied, "management mode is not supported for label task deletion")
	}

	// Check project/user permission (view permission only)
	allowManage, err := auth.CheckManagementPermissions(
		s.components.GetDB(),
		authCtx.Header,
		api.PermissionViewProjectMeta,
		nil, // no additional permission needed
		false,
	)
	if err != nil {
		logger.Errorf("[label-service] check management permission failed: %v", err)
		return errors.NewRPCError(codes.PermissionDenied, "auth service occurs error")
	}
	if !allowManage {
		logger.Errorf("[label-service] permission denied for user %d, project %s",
			authCtx.UserID, authCtx.ProjID.String())
		return errors.NewRPCError(codes.PermissionDenied, "permission denied")
	}

	return nil
}

// extractQueryLabelTaskAuthContext extracts common authentication context from query requests.
// Used by DeleteLabelTask, StartLabelTask, and StopLabelTask.
func (s *LabelManagerService) extractQueryLabelTaskAuthContext(
	header *pbcommon.Header,
	taskID string,
) (userID int64, projID, parsedTaskID types.UUID, mgmtMode bool) {
	userID = header.GetUser().GetId()
	projID = types.MustParseUUID(header.GetContext().GetProjectId())
	parsedTaskID = types.MustParseUUID(taskID)
	mgmtMode = header.GetContext().GetInManagementMode()
	return userID, projID, parsedTaskID, mgmtMode
}

// extractDeleteLabelTaskAuthContext extracts the authentication context from delete request.
func (s *LabelManagerService) extractDeleteLabelTaskAuthContext(
	req *pb.QueryLabelTaskRequest,
) *labelmanagerapi.DeleteLabelTaskAuthContext {
	userID, projID, taskID, mgmtMode := s.extractQueryLabelTaskAuthContext(
		req.GetHeader(),
		req.GetLabelTaskId(),
	)

	return &labelmanagerapi.DeleteLabelTaskAuthContext{
		Header:   req.GetHeader(),
		UserID:   userID,
		ProjID:   projID,
		TaskID:   taskID,
		MgmtMode: mgmtMode,
	}
}

// extractStartLabelTaskAuthContext extracts the authentication context from start request.
func (s *LabelManagerService) extractStartLabelTaskAuthContext(
	req *pb.QueryLabelTaskRequest,
) *labelmanagerapi.StartLabelTaskAuthContext {
	userID, projID, taskID, mgmtMode := s.extractQueryLabelTaskAuthContext(
		req.GetHeader(),
		req.GetLabelTaskId(),
	)

	return &labelmanagerapi.StartLabelTaskAuthContext{
		Header:   req.GetHeader(),
		UserID:   userID,
		ProjID:   projID,
		TaskID:   taskID,
		MgmtMode: mgmtMode,
	}
}

// extractStopLabelTaskAuthContext extracts the authentication context from stop request.
func (s *LabelManagerService) extractStopLabelTaskAuthContext(
	req *pb.QueryLabelTaskRequest,
) *labelmanagerapi.StopLabelTaskAuthContext {
	userID, projID, taskID, mgmtMode := s.extractQueryLabelTaskAuthContext(
		req.GetHeader(),
		req.GetLabelTaskId(),
	)

	return &labelmanagerapi.StopLabelTaskAuthContext{
		Header:   req.GetHeader(),
		UserID:   userID,
		ProjID:   projID,
		TaskID:   taskID,
		MgmtMode: mgmtMode,
	}
}

// checkStartLabelTaskPermissions validates permissions for starting label tasks.
// Management mode is not allowed for starting label tasks.
func (s *LabelManagerService) checkStartLabelTaskPermissions(
	ctx context.Context,
	authCtx *labelmanagerapi.StartLabelTaskAuthContext,
) error {
	logger := trace.GetLogger(ctx)

	// Management mode is not allowed for starting label tasks
	if authCtx.MgmtMode {
		logger.Warnf("[label-service] management mode is not allowed for starting label tasks")
		return errors.NewRPCError(codes.PermissionDenied, "management mode is not supported for label task start")
	}

	// Check project/user permission (view permission only)
	allowManage, err := auth.CheckManagementPermissions(
		s.components.GetDB(),
		authCtx.Header,
		api.PermissionViewProjectMeta,
		nil, // no additional permission needed
		true,
	)
	if err != nil {
		logger.Errorf("[label-service] check management permission failed: %v", err)
		return errors.NewRPCError(codes.PermissionDenied, "auth service occurs error")
	}
	if !allowManage {
		logger.Errorf("[label-service] permission denied for user %d, project %s",
			authCtx.UserID, authCtx.ProjID.String())
		return errors.NewRPCError(codes.PermissionDenied, "permission denied")
	}

	return nil
}

// checkStopLabelTaskPermissions validates permissions for stopping label tasks.
// Management mode is allowed for stopping label tasks.
func (s *LabelManagerService) checkStopLabelTaskPermissions(
	ctx context.Context,
	authCtx *labelmanagerapi.StopLabelTaskAuthContext,
) error {
	logger := trace.GetLogger(ctx)

	// Determine permission code based on management mode
	permissionCode := api.PermissionViewProjectMeta
	if authCtx.MgmtMode {
		permissionCode = api.PermissionViewUserTask
	}

	// Check project/user permission
	allowManage, err := auth.CheckManagementPermissions(
		s.components.GetDB(),
		authCtx.Header,
		permissionCode,
		nil, // no additional permission needed
		false,
	)
	if err != nil {
		logger.Errorf("[label-service] check management permission failed: %v", err)
		return errors.NewRPCError(codes.PermissionDenied, "auth service occurs error")
	}
	if !allowManage {
		logger.Errorf("[label-service] permission denied for user %d, project %s",
			authCtx.UserID, authCtx.ProjID.String())
		return errors.NewRPCError(codes.PermissionDenied, "permission denied")
	}

	return nil
}

// checkQueueAccess validates that the queue exists and belongs to the specified project.
func (s *LabelManagerService) checkQueueAccess(
	ctx context.Context,
	authCtx *labelmanagerapi.CreateLabelTaskAuthContext,
) error {
	logger := trace.GetLogger(ctx)

	_, err := auth.CheckQueueWithParentID(ctx, s.components.GetDB(),
		authCtx.ProjID,
		authCtx.QueueID)
	if err != nil {
		logger.Warnf("[label-service] queue access check failed: %v", err)
		return errors.NewRPCError(codes.LabelTaskFailedWithQueue, "queue access denied")
	}

	return nil
}

// UpdateLabelTask forwards the update request to the Controller.
func (s *LabelManagerService) UpdateLabelTask(
	ctx context.Context,
	req *pb.UpdateLabelTaskRequest,
) (*pbcommon.SuccessResponse, error) {
	return s.lmcClient.UpdateLabelTask(ctx, req)
}

// DeleteLabelTask validates the request and forwards the delete request to the Controller.
func (s *LabelManagerService) DeleteLabelTask(
	ctx context.Context,
	req *pb.QueryLabelTaskRequest,
) (*pbcommon.SuccessResponse, error) {
	// 1. Validate header
	if err := types.ValidateHeader(req.GetHeader(), true, true, false, true); err != nil {
		return nil, err
	}

	// 2. Extract auth context
	authCtx := s.extractDeleteLabelTaskAuthContext(req)

	// 3. Check permissions (delete operation does NOT allow management privilege)
	if err := s.checkDeleteLabelTaskPermissions(ctx, authCtx); err != nil {
		return nil, err
	}

	// 4. Validate task ownership and project (no management privilege for delete)
	task, err := labelbusiness.ValidateLabelTaskOwnershipAndProject(
		ctx,
		s.taskRepo,
		s.components.GetDB(),
		authCtx.TaskID,
		authCtx.UserID,
		authCtx.ProjID,
		false, // delete operation does not allow management privilege
	)
	if err != nil {
		return nil, err
	}

	// 5. Pre-check state: only allow delete in Init, Stopped, or Failed state
	if task.Status != int32(labelmanagerapi.LabelTaskStatusInit) &&
		task.Status != int32(labelmanagerapi.LabelTaskStatusStopped) &&
		task.Status != int32(labelmanagerapi.LabelTaskStatusFailed) {
		zap.S().Warnf("Label task %s is in state %d, not allowed to delete", authCtx.TaskID, task.Status)
		return nil, errors.NewRPCErrorf(
			codes.LabelTaskStateConflict,
			"label task is in state %d, not allowed to delete (only Init, Stopped, or Failed allowed)",
			task.Status)
	}

	zap.S().Infow("Forwarding delete label task request to Controller",
		"taskID", authCtx.TaskID,
		"currentState", task.Status,
		"servingTaskID", task.ServingTaskID)

	// 6. Forward to Controller
	return s.lmcClient.DeleteLabelTask(ctx, req)
}

// StartLabelTask validates the request and forwards the start request to the Controller.
func (s *LabelManagerService) StartLabelTask(
	ctx context.Context,
	req *pb.QueryLabelTaskRequest,
) (*pbcommon.SuccessResponse, error) {
	// 1. Validate header
	if err := types.ValidateHeader(req.GetHeader(), true, true, false, true); err != nil {
		return nil, err
	}

	// 2. Extract auth context
	authCtx := s.extractStartLabelTaskAuthContext(req)

	// 3. Check permissions (start operation does NOT allow management privilege)
	if err := s.checkStartLabelTaskPermissions(ctx, authCtx); err != nil {
		return nil, err
	}

	// 4. Validate task ownership and project (no management privilege for start)
	task, err := labelbusiness.ValidateLabelTaskOwnershipAndProject(
		ctx,
		s.taskRepo,
		s.components.GetDB(),
		authCtx.TaskID,
		authCtx.UserID,
		authCtx.ProjID,
		false, // start operation does not allow management privilege
	)
	if err != nil {
		return nil, err
	}

	// 5. Pre-check state: only allow Init or Stopped
	if task.Status != int32(labelmanagerapi.LabelTaskStatusInit) &&
		task.Status != int32(labelmanagerapi.LabelTaskStatusStopped) {
		zap.S().Warnf("Label task %s is in state %d, not allowed to start",
			authCtx.TaskID, task.Status)
		return nil, errors.NewRPCErrorf(
			codes.LabelTaskStateConflict,
			"label task is in state %d, not allowed to start (only Init or Stopped allowed)",
			task.Status)
	}

	zap.S().Infow("Forwarding start label task request to Controller",
		"taskID", authCtx.TaskID,
		"currentState", task.Status,
		"servingTaskID", task.ServingTaskID)

	// 6. Forward to Controller
	return s.lmcClient.StartLabelTask(ctx, req)
}

// StopLabelTask validates the request and forwards the stop request to the Controller.
func (s *LabelManagerService) StopLabelTask(
	ctx context.Context,
	req *pb.QueryLabelTaskRequest,
) (*pbcommon.SuccessResponse, error) {
	// 1. Validate header
	if err := types.ValidateHeader(req.GetHeader(), true, true, false, true); err != nil {
		return nil, err
	}

	// 2. Extract auth context
	authCtx := s.extractStopLabelTaskAuthContext(req)

	// 3. Check permissions (stop operation allows management privilege)
	if err := s.checkStopLabelTaskPermissions(ctx, authCtx); err != nil {
		return nil, err
	}

	// 4. Validate task ownership and project (with management privilege)
	task, err := labelbusiness.ValidateLabelTaskOwnershipAndProject(
		ctx,
		s.taskRepo,
		s.components.GetDB(),
		authCtx.TaskID,
		authCtx.UserID,
		authCtx.ProjID,
		authCtx.MgmtMode, // stop operation allows management privilege
	)
	if err != nil {
		return nil, err
	}

	// 5. Pre-check state: cannot stop if task is in Init, Stopping, or Failed state
	// Note: Failover and scheduled tasks handle Stopping state, no need for idempotency
	if task.Status == int32(labelmanagerapi.LabelTaskStatusInit) ||
		task.Status == int32(labelmanagerapi.LabelTaskStatusStopping) ||
		task.Status == int32(labelmanagerapi.LabelTaskStatusFailed) {
		zap.S().Warnf("Label task %s is in state %d, not allowed to stop", authCtx.TaskID, task.Status)
		return nil, errors.NewRPCErrorf(
			codes.LabelTaskStateConflict,
			"label task is in state %d, not allowed to stop (Init, Stopping, or Failed)",
			task.Status)
	}

	zap.S().Infow("Forwarding stop label task request to Controller",
		"taskID", authCtx.TaskID,
		"currentState", task.Status,
		"servingTaskID", task.ServingTaskID)

	// 6. Forward to Controller
	return s.lmcClient.StopLabelTask(ctx, req)
}

// BatchStopLabelTask forwards the batch stop request to the Controller.
func (s *LabelManagerService) BatchStopLabelTask(
	ctx context.Context,
	req *pb.BatchLabelTaskRequest,
) (*pb.BatchLabelTaskResponse, error) {
	return s.lmcClient.BatchStopLabelTask(ctx, req)
}

// BatchDeleteLabelTask forwards the batch delete request to the Controller.
func (s *LabelManagerService) BatchDeleteLabelTask(
	ctx context.Context,
	req *pb.BatchLabelTaskRequest,
) (*pb.BatchLabelTaskResponse, error) {
	return s.lmcClient.BatchDeleteLabelTask(ctx, req)
}
