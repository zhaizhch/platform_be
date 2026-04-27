// Package service exposes the storage manager grpc service. All write
// operations (create / delete directory) are accepted asynchronously: the
// service persists a DirectoryTask row, enqueues it into the manager's
// workqueue and returns the task id immediately. Callers poll the status
// via GetDirectoryTask.
package service

import (
	"context"
	"errors"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	commonerrors "gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/server"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/storagemanager/manager"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/storagemanager"

	"github.com/prometheus/client_golang/prometheus"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/emptypb"
	"gorm.io/gorm"
)

// Service implements pb.StorageManagerServiceServer.
type Service struct {
	server.PlatformServiceBase
	pb.UnimplementedStorageManagerServiceServer

	mgr *manager.Manager
}

// NewService constructs the grpc service. The manager is owned by the
// caller (so they can also plug it into server.AddRunner for lifecycle
// management); we only hold a reference.
func NewService(mgr *manager.Manager) *Service {
	return &Service{mgr: mgr}
}

// AttachToServer registers this service on the supplied grpc.Server.
func (s *Service) AttachToServer(grpcServer *grpc.Server) {
	pb.RegisterStorageManagerServiceServer(grpcServer, s)
}

// ServiceName returns the human readable name used by the platform server.
func (*Service) ServiceName() string { return "StorageManagerService" }

// CollectMetrics is a no-op placeholder; add prometheus collectors here
// when the storage manager module grows operational metrics.
func (*Service) CollectMetrics() []prometheus.Collector { return nil }

// CreateDirectoryAsync persists a CREATE task and enqueues it.
func (s *Service) CreateDirectoryAsync(ctx context.Context,
	req *pb.CreateDirectoryAsyncRequest,
) (*pb.CreateDirectoryAsyncResponse, error) {
	if req.GetPath() == "" {
		return nil, commonerrors.NewRPCError(codes.StorageInvalidArguments, "path is required")
	}
	taskID, err := s.mgr.EnqueueCreate(ctx, req.GetPath(), requesterFromHeader(req.GetHeader()))
	if err != nil {
		zap.S().Errorw("enqueue create directory task failed",
			"path", req.GetPath(), "error", err)
		return nil, commonerrors.NewRPCErrorf(codes.DirectoryTaskEnqueueFailed,
			"enqueue create directory task failed: %v", err)
	}
	return &pb.CreateDirectoryAsyncResponse{TaskId: taskID.String()}, nil
}

// RemoveDirectoryAsync persists a DELETE task and enqueues it.
func (s *Service) RemoveDirectoryAsync(ctx context.Context,
	req *pb.RemoveDirectoryAsyncRequest,
) (*pb.RemoveDirectoryAsyncResponse, error) {
	if req.GetPath() == "" {
		return nil, commonerrors.NewRPCError(codes.StorageInvalidArguments, "path is required")
	}
	taskID, err := s.mgr.EnqueueDelete(ctx, req.GetPath(), requesterFromHeader(req.GetHeader()))
	if err != nil {
		zap.S().Errorw("enqueue remove directory task failed",
			"path", req.GetPath(), "error", err)
		return nil, commonerrors.NewRPCErrorf(codes.DirectoryTaskEnqueueFailed,
			"enqueue remove directory task failed: %v", err)
	}
	return &pb.RemoveDirectoryAsyncResponse{TaskId: taskID.String()}, nil
}

// GetDirectoryTask returns the latest persisted state of an async task.
func (s *Service) GetDirectoryTask(ctx context.Context,
	req *pb.GetDirectoryTaskRequest,
) (*pb.GetDirectoryTaskResponse, error) {
	id, err := types.ParseUUID(req.GetTaskId())
	if err != nil {
		return nil, commonerrors.NewRPCErrorf(codes.StorageInvalidArguments,
			"invalid task_id: %v", err)
	}
	task, err := s.mgr.GetTask(ctx, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, commonerrors.NewRPCErrorf(codes.DirectoryTaskNotFound,
				"directory task %s not found", req.GetTaskId())
		}
		return nil, commonerrors.NewRPCErrorf(codes.DirectoryTaskQueryFailed,
			"query directory task failed: %v", err)
	}
	return toPBResponse(task), nil
}

// CancelDirectoryTask flips a non-terminal task to the cancelled state.
func (s *Service) CancelDirectoryTask(ctx context.Context,
	req *pb.CancelDirectoryTaskRequest,
) (*emptypb.Empty, error) {
	id, err := types.ParseUUID(req.GetTaskId())
	if err != nil {
		return nil, commonerrors.NewRPCErrorf(codes.StorageInvalidArguments,
			"invalid task_id: %v", err)
	}
	if err := s.mgr.CancelTask(ctx, id); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, commonerrors.NewRPCErrorf(codes.DirectoryTaskNotFound,
				"directory task %s not found", req.GetTaskId())
		}
		return nil, commonerrors.NewRPCErrorf(codes.DirectoryTaskQueryFailed,
			"cancel directory task failed: %v", err)
	}
	return &emptypb.Empty{}, nil
}

var _ pb.StorageManagerServiceServer = (*Service)(nil)
