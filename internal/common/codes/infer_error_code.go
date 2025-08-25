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
)
