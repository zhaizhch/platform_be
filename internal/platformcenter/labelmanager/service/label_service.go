// Package service implements the LabelManager gRPC service for the APIServer side.
// It serves as the single entry point for all label task operations:
//   - Read RPCs (GetLabelTask, ListLabelTasks, AuthLabelStudio) are handled locally
//     by calling the business layer.
//   - Write RPCs (Create/Update/Delete/Start/Stop) are authenticated and validated here,
//     then forwarded to the LMC (Label Manager Controller) via gRPC.
package service

import (
	"context"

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
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pblmc "gitlab.bjuci.io/platform-be/proto/aipilot/v2/labelmanager"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/labelmanager"

	"github.com/prometheus/client_golang/prometheus"
	"google.golang.org/grpc"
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
}

// NewLabelManagerService creates a new LabelManagerService.
// lmcEndpoint is the gRPC address of the Label Manager Controller.
// The components parameter is reserved for future use (e.g. DB access for read RPCs).
func NewLabelManagerService(
	lmcEndpoint string,
	comps components.PlatformComponents,
) (server.PlatformServiceWithGateway, error) {
	conn, err := grpc.NewClient(
		lmcEndpoint,
		grpcdial.Options(grpcdial.SetOptionParams(timeout.InfinityTimeout))...,
	)
	if err != nil {
		return nil, err
	}

	svc := &LabelManagerService{
		lmcClient:  pblmc.NewLMCServiceClient(conn),
		components: comps,
	}
	svc.AddDownwardClientConn("label-manager-controller", conn)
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
// TODO: implement read logic (auth header validation, query DB via business layer)

// GetLabelTask returns the detail of a single label task.
func (s *LabelManagerService) GetLabelTask(
	_ context.Context,
	_ *pb.QueryLabelTaskRequest,
) (*pb.GetLabelTaskDetailResponse, error) {
	return &pb.GetLabelTaskDetailResponse{}, nil
}

// ListLabelTasks returns a paginated list of label tasks.
func (s *LabelManagerService) ListLabelTasks(
	_ context.Context,
	_ *pb.ListLabelTasksRequest,
) (*pb.ListLabelTasksResponse, error) {
	return &pb.ListLabelTasksResponse{}, nil
}

// AuthLabelStudio returns the LabelStudio authentication credentials for a task.
func (s *LabelManagerService) AuthLabelStudio(
	_ context.Context,
	_ *pb.AuthLabelStudioRequest,
) (*pb.AuthLabelStudioResponse, error) {
	return &pb.AuthLabelStudioResponse{}, nil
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

// DeleteLabelTask forwards the delete request to the Controller.
func (s *LabelManagerService) DeleteLabelTask(
	ctx context.Context,
	req *pb.QueryLabelTaskRequest,
) (*pbcommon.SuccessResponse, error) {
	return s.lmcClient.DeleteLabelTask(ctx, req)
}

// StartLabelTask forwards the start request to the Controller.
func (s *LabelManagerService) StartLabelTask(
	ctx context.Context,
	req *pb.QueryLabelTaskRequest,
) (*pbcommon.SuccessResponse, error) {
	return s.lmcClient.StartLabelTask(ctx, req)
}

// StopLabelTask forwards the stop request to the Controller.
func (s *LabelManagerService) StopLabelTask(
	ctx context.Context,
	req *pb.QueryLabelTaskRequest,
) (*pbcommon.SuccessResponse, error) {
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
