package codes

import (
	"net/http"

	"google.golang.org/grpc/codes"
)

var (
	/* serving task manager related */

	// ServingTaskNotFound serving task not found
	ServingTaskNotFound = Factory.RegisterCode("100101", "ServingTaskNotFound", codes.NotFound, http.StatusNotFound)
	// ServingDeletionConflict failed to delete serving task which in wrong state
	ServingDeletionConflict = Factory.RegisterCode("100102", "ServingDeletionConflict", codes.FailedPrecondition, http.StatusConflict)
	// GetServingTaskFailed failed to get serving task
	GetServingTaskFailed = Factory.RegisterCode("100103", "GetServingTaskFailed", codes.Internal, http.StatusInternalServerError)
	// DeleteServingTaskFailed failed to delete serving task
	DeleteServingTaskFailed = Factory.RegisterCode("100104", "DeleteServingTaskFailed", codes.Internal, http.StatusInternalServerError)
	// ListServingTaskFailed failed to list serving tasks
	ListServingTaskFailed = Factory.RegisterCode("100105", "ListServingTaskFailed", codes.Internal, http.StatusInternalServerError)

	// CreateServingTaskFailed failed to create serving task
	CreateServingTaskFailed = Factory.RegisterCode("100110", "CreateServingTaskFailed", codes.Internal, http.StatusInternalServerError)
	// CreateFailedByValidation failed to create serving task without passing validation
	CreateFailedByValidation = Factory.RegisterCode("100111", "CreateFailedByValidation", codes.InvalidArgument, http.StatusBadRequest)
	// CreateFailedByConflict failed to create serving task as duplicate contraints
	CreateFailedByConflict = Factory.RegisterCode("100112", "CreateFailedByConflict", codes.FailedPrecondition, http.StatusConflict)

	// UpdateServingTaskFailed failed to update serving task
	UpdateServingTaskFailed = Factory.RegisterCode("100120", "UpdateServingTaskFailed", codes.Internal, http.StatusInternalServerError)
	// UpdateFailedByValidation failed to update serving task without passing validation
	UpdateFailedByValidation = Factory.RegisterCode("100121", "UpdateFailedByValidation", codes.InvalidArgument, http.StatusBadRequest)
	// UpdateFailedByConflict failed to update serving task as duplicate contraints
	UpdateFailedByConflict = Factory.RegisterCode("100122", "UpdateFailedByConflict", codes.FailedPrecondition, http.StatusConflict)
)
