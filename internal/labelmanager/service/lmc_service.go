// Package service implements the Label Manager Controller gRPC service.
// This service is deployed as a single pod and only accepts calls from the APIServer.
// It delegates all operations to the manager layer which serializes writes per label task.
package service

import (
	"context"
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/components"
	"gitlab.bjuci.io/platform-be/internal/common/grpcdial"
	"gitlab.bjuci.io/platform-be/internal/common/interceptor/timeout"
	"gitlab.bjuci.io/platform-be/internal/common/server"
	"gitlab.bjuci.io/platform-be/internal/labelmanager/business"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pblmc "gitlab.bjuci.io/platform-be/proto/aipilot/v2/labelmanager"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/labelmanager"
	pbquota "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/quotamanager"
	pbserving "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/serving"
	pbstorage "gitlab.bjuci.io/platform-be/proto/aipilot/v2/storagemanager"

	"github.com/prometheus/client_golang/prometheus"
	"google.golang.org/grpc"
)

// LMCService is the Label Manager Controller gRPC service.
// Single-pod deployment. Handles all label task write operations.
type LMCService struct {
	server.PlatformServiceBase
	pblmc.UnimplementedLMCServiceServer

	mgr           business.LabelTaskManagerInterface
	servingClient pbserving.OnlineInferenceServiceClient
	quotaClient   pbquota.QuotaManagerServiceClient
}

// NewLMCService creates and initializes the controller service.
func NewLMCService(
	comp components.PlatformComponents,
	infercenterEndpoint string,
	platformConn *grpc.ClientConn,
	storageManagerEndpoint string,
) (server.PlatformService, error) {
	if comp.GetDB() == nil {
		return nil, fmt.Errorf("DB instance is nil")
	}

	// Create gRPC connection to infercenter
	servingConn, err := grpc.NewClient(
		infercenterEndpoint,
		grpcdial.Options(grpcdial.SetOptionParams(timeout.InfinityTimeout))...,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to infercenter: %w", err)
	}

	servingClient := pbserving.NewOnlineInferenceServiceClient(servingConn)

	// Use platform connection to access QuotaManager service (same as servingmanager and traincenter)
	if platformConn == nil {
		return nil, fmt.Errorf("platform connection is required for quota access")
	}
	quotaClient := pbquota.NewQuotaManagerServiceClient(platformConn)

	// Create gRPC connection to StorageManager
	storageConn, err := grpc.NewClient(
		storageManagerEndpoint,
		grpcdial.Options(grpcdial.SetOptionParams(timeout.InfinityTimeout))...,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to storagemanager: %w", err)
	}
	storageClient := pbstorage.NewStorageManagerServiceClient(storageConn)

	mgr := business.NewLabelTaskManager(
		comp.GetDB(),
		servingClient,
		quotaClient,
		storageClient,
		&comp.GetConfig().Common,
	)

	svc := &LMCService{
		mgr:           mgr,
		servingClient: servingClient,
		quotaClient:   quotaClient,
	}
	svc.AddDownwardClientConn("infercenter", servingConn)
	svc.AddDownwardClientConn("quotamanager", platformConn)
	svc.AddDownwardClientConn("storagemanager", storageConn)
	return svc, nil
}

// CollectMetrics returns Prometheus metrics for this service.
func (s *LMCService) CollectMetrics() []prometheus.Collector {
	return []prometheus.Collector{}
}

// AttachToServer registers this service with the gRPC server.
func (s *LMCService) AttachToServer(srv *grpc.Server) {
	pblmc.RegisterLMCServiceServer(srv, s)
}

// ServiceName returns the service name.
func (s *LMCService) ServiceName() string {
	return "LMCService"
}

// --- Write RPCs ---

// CreateLabelTask creates a new label task record and initializes its state to INIT.
func (s *LMCService) CreateLabelTask(
	ctx context.Context,
	req *pb.CreateLabelTaskRequest,
) (*pbcommon.SuccessResponse, error) {
	return s.mgr.CreateLabelTask(ctx, req)
}

// UpdateLabelTask updates an existing label task (only allowed in INIT or STOPPED state).
func (s *LMCService) UpdateLabelTask(
	ctx context.Context,
	req *pb.UpdateLabelTaskRequest,
) (*pbcommon.SuccessResponse, error) {
	return s.mgr.UpdateLabelTask(ctx, req)
}

// DeleteLabelTask soft-deletes a label task (only allowed in STOPPED or FAILED state).
func (s *LMCService) DeleteLabelTask(
	ctx context.Context,
	req *pb.QueryLabelTaskRequest,
) (*pbcommon.SuccessResponse, error) {
	return s.mgr.DeleteLabelTask(ctx, req)
}

// StartLabelTask transitions a task from INIT/STOPPED → PENDING and triggers deployment.
func (s *LMCService) StartLabelTask(
	ctx context.Context,
	req *pb.QueryLabelTaskRequest,
) (*pbcommon.SuccessResponse, error) {
	return s.mgr.StartLabelTask(ctx, req)
}

// StopLabelTask transitions a task to STOPPING and requests teardown.
func (s *LMCService) StopLabelTask(
	ctx context.Context,
	req *pb.QueryLabelTaskRequest,
) (*pbcommon.SuccessResponse, error) {
	return s.mgr.StopLabelTask(ctx, req)
}

// BatchStopLabelTask stops multiple label tasks.
func (s *LMCService) BatchStopLabelTask(
	ctx context.Context,
	req *pb.BatchLabelTaskRequest,
) (*pb.BatchLabelTaskResponse, error) {
	return s.mgr.BatchStopLabelTask(ctx, req)
}

// BatchDeleteLabelTask deletes multiple label tasks.
func (s *LMCService) BatchDeleteLabelTask(
	ctx context.Context,
	req *pb.BatchLabelTaskRequest,
) (*pb.BatchLabelTaskResponse, error) {
	return s.mgr.BatchDeleteLabelTask(ctx, req)
}
