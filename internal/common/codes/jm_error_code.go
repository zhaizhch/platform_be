package codes

import (
	"net/http"

	"google.golang.org/grpc/codes"
)

var (
	/* job manager related */

	// CreateQueueFailed create queue failed
	CreateQueueFailed    = Factory.RegisterCode("060101", "CreateQueueFailed", codes.Internal, http.StatusInternalServerError)
	CreateJobFailed      = Factory.RegisterCode("060102", "CreateJobFailed", codes.Internal, http.StatusInternalServerError)
	GetJobFailed         = Factory.RegisterCode("060103", "GetJobFailed", codes.Internal, http.StatusInternalServerError)
	JobSpecInvalid       = Factory.RegisterCode("060104", "JobSpecInvalid", codes.InvalidArgument, http.StatusBadRequest)
	ListJobsFailed       = Factory.RegisterCode("060105", "ListJobsFailed", codes.Internal, http.StatusInternalServerError)
	JobNotFound          = Factory.RegisterCode("060106", "JobNotFound", codes.NotFound, http.StatusNotFound)
	ScaleJobFailed       = Factory.RegisterCode("060107", "ScaleJobFailed", codes.Internal, http.StatusInternalServerError)
	InvalidJobTransition = Factory.RegisterCode("060108", "InvalidJobTransition", codes.FailedPrecondition, http.StatusPreconditionFailed)
	ScaleJobNotAllowed   = Factory.RegisterCode("060109", "ScaleJobNotAllowed", codes.FailedPrecondition, http.StatusMethodNotAllowed)
	StopJobFailed        = Factory.RegisterCode("060110", "StopJobFailed", codes.Internal, http.StatusInternalServerError)
	DeleteJobsFailed     = Factory.RegisterCode("060111", "DeleteJobsFailed", codes.Internal, http.StatusInternalServerError)
	DeleteUncompletedJob = Factory.RegisterCode("060112", "DeleteUncompletedJob", codes.FailedPrecondition, http.StatusPreconditionFailed)
	ListPodsFailed       = Factory.RegisterCode("060113", "ListPodsFailed", codes.Internal, http.StatusInternalServerError)
	PodNotFound          = Factory.RegisterCode("060114", "PodNotFound", codes.NotFound, http.StatusNotFound)
	GetPodLogFailed      = Factory.RegisterCode("060115", "GetPodLogFailed", codes.Internal, http.StatusInternalServerError)
)
