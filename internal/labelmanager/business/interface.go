// Package business defines the business interface for the Label Manager Controller.
package business

import (
	"context"

	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/labelmanager"
)

// LabelTaskManagerInterface defines all write operations handled by the Controller.
type LabelTaskManagerInterface interface {
	// CreateLabelTask creates a new label task in INIT state.
	CreateLabelTask(ctx context.Context, req *pb.CreateLabelTaskRequest) (*pbcommon.SuccessResponse, error)

	// UpdateLabelTask updates a label task's name/description/config (INIT or STOPPED only).
	UpdateLabelTask(ctx context.Context, req *pb.UpdateLabelTaskRequest) (*pbcommon.SuccessResponse, error)

	// DeleteLabelTask soft-deletes a label task (STOPPED or FAILED only).
	DeleteLabelTask(ctx context.Context, req *pb.QueryLabelTaskRequest) (*pbcommon.SuccessResponse, error)

	// StartLabelTask triggers deployment: INIT/STOPPED → PENDING.
	StartLabelTask(ctx context.Context, req *pb.QueryLabelTaskRequest) (*pbcommon.SuccessResponse, error)

	// StopLabelTask requests teardown: any non-STOPPED state → STOPPING.
	StopLabelTask(ctx context.Context, req *pb.QueryLabelTaskRequest) (*pbcommon.SuccessResponse, error)

	// BatchStopLabelTask stops multiple label tasks.
	BatchStopLabelTask(ctx context.Context, req *pb.BatchLabelTaskRequest) (*pb.BatchLabelTaskResponse, error)

	// BatchDeleteLabelTask soft-deletes multiple label tasks.
	BatchDeleteLabelTask(ctx context.Context, req *pb.BatchLabelTaskRequest) (*pb.BatchLabelTaskResponse, error)
}
