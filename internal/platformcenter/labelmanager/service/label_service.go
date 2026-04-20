// Package service implements the LabelManager gRPC service for the APIServer side.
// It serves as the single entry point for all label task operations:
//   - Read RPCs (GetLabelTask, ListLabelTasks, AuthLabelStudio) are handled locally
//     by calling the business layer.
//   - Write RPCs (Create/Update/Delete/Start/Stop) are authenticated and validated here,
//     then forwarded to the LMC (Label Manager Controller) via gRPC.
package service

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/components"
	"gitlab.bjuci.io/platform-be/internal/common/grpcdial"
	"gitlab.bjuci.io/platform-be/internal/common/interceptor/timeout"
	"gitlab.bjuci.io/platform-be/internal/common/server"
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
}

// NewLabelManagerService creates a new LabelManagerService.
// lmcEndpoint is the gRPC address of the Label Manager Controller.
// The components parameter is reserved for future use (e.g. DB access for read RPCs).
func NewLabelManagerService(
	lmcEndpoint string,
	_ components.PlatformComponents,
) (server.PlatformServiceWithGateway, error) {
	conn, err := grpc.NewClient(
		lmcEndpoint,
		grpcdial.Options(grpcdial.SetOptionParams(timeout.InfinityTimeout))...,
	)
	if err != nil {
		return nil, err
	}

	svc := &LabelManagerService{
		lmcClient: pblmc.NewLMCServiceClient(conn),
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
// TODO: add auth header validation and pre-checks before forwarding

// CreateLabelTask forwards the create request to the Controller.
func (s *LabelManagerService) CreateLabelTask(
	ctx context.Context,
	req *pb.CreateLabelTaskRequest,
) (*pbcommon.SuccessResponse, error) {
	return s.lmcClient.CreateLabelTask(ctx, req)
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
