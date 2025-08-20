package codes

import (
	"net/http"

	"google.golang.org/grpc/codes"
)

var (
	/* job manager related */

	// CreateQueueFailed create queue failed
	CreateQueueFailed = Factory.RegisterCode("060101", "CreateQueueFailed", codes.Internal, http.StatusInternalServerError)
	CreateJobFailed   = Factory.RegisterCode("060102", "CreateJobFailed", codes.Internal, http.StatusInternalServerError)
	GetJobFailed      = Factory.RegisterCode("060103", "GetJobFailed", codes.Internal, http.StatusInternalServerError)
	JobSpecInvalid    = Factory.RegisterCode("060104", "JobSpecInvalid", codes.InvalidArgument, http.StatusBadRequest)
	ListJobsFailed    = Factory.RegisterCode("060105", "ListJobsFailed", codes.Internal, http.StatusInternalServerError)
	JobNotFound       = Factory.RegisterCode("060106", "JobNotFound", codes.NotFound, http.StatusNotFound)
)
