// Package business implements the write-side business logic for the LabelManager Controller.
// It is responsible for all state-mutating operations on label tasks and is only used by the
// Controller (single-pod). Read operations are NOT handled here; they are served by the APIServer.
package business

import (
	"context"

	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/labelmanager"

	"gorm.io/gorm"
)

// LabelTaskManager is the singleton controller manager for label tasks.
// TODO: implement real business logic, state machine, and reconciler.
type LabelTaskManager struct {
	db *gorm.DB
}

// NewLabelTaskManager returns the singleton LabelTaskManager instance.
func NewLabelTaskManager(db *gorm.DB) *LabelTaskManager {
	return &LabelTaskManager{db: db}
}

// --- LabelTaskManagerInterface stubs ---
// TODO: implement real write logic with DB transactions and state validation.

// CreateLabelTask creates a new label task record and initializes its state to INIT.
func (m *LabelTaskManager) CreateLabelTask(
	_ context.Context,
	_ *pb.CreateLabelTaskRequest,
) (*pbcommon.SuccessResponse, error) {
	return &pbcommon.SuccessResponse{}, nil
}

// UpdateLabelTask updates an existing label task (only allowed in INIT or STOPPED state).
func (m *LabelTaskManager) UpdateLabelTask(
	_ context.Context,
	_ *pb.UpdateLabelTaskRequest,
) (*pbcommon.SuccessResponse, error) {
	return &pbcommon.SuccessResponse{}, nil
}

// DeleteLabelTask soft-deletes a label task (only allowed in STOPPED or FAILED state).
func (m *LabelTaskManager) DeleteLabelTask(
	_ context.Context,
	_ *pb.QueryLabelTaskRequest,
) (*pbcommon.SuccessResponse, error) {
	return &pbcommon.SuccessResponse{}, nil
}

// StartLabelTask transitions a task from INIT/STOPPED to PENDING and triggers deployment.
func (m *LabelTaskManager) StartLabelTask(
	_ context.Context,
	_ *pb.QueryLabelTaskRequest,
) (*pbcommon.SuccessResponse, error) {
	return &pbcommon.SuccessResponse{}, nil
}

// StopLabelTask requests teardown: any non-STOPPED state → STOPPING.
func (m *LabelTaskManager) StopLabelTask(
	_ context.Context,
	_ *pb.QueryLabelTaskRequest,
) (*pbcommon.SuccessResponse, error) {
	return &pbcommon.SuccessResponse{}, nil
}

// BatchStopLabelTask stops multiple label tasks.
func (m *LabelTaskManager) BatchStopLabelTask(
	_ context.Context,
	_ *pb.BatchLabelTaskRequest,
) (*pb.BatchLabelTaskResponse, error) {
	return &pb.BatchLabelTaskResponse{}, nil
}

// BatchDeleteLabelTask soft-deletes multiple label tasks.
func (m *LabelTaskManager) BatchDeleteLabelTask(
	_ context.Context,
	_ *pb.BatchLabelTaskRequest,
) (*pb.BatchLabelTaskResponse, error) {
	return &pb.BatchLabelTaskResponse{}, nil
}
