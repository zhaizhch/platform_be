// Package codes defines error codes for train manager
package codes

import (
	"net/http"

	"google.golang.org/grpc/codes"
)

// train manager related
var (
	// GetTrainDetailFailed means unexpected error
	GetTrainDetailFailed = Factory.RegisterCode(
		"890001",
		"GetTrainDetailFailed",
		codes.NotFound,
		http.StatusNotFound)

	// TrainTaskNotDeletable means the train task is not in a deletable state
	TrainTaskNotDeletable = Factory.RegisterCode(
		"890002",
		"TrainTaskNotDeletable",
		codes.FailedPrecondition,
		http.StatusConflict)

	// TrainTaskNotCancellable means the train task is not in a cancellable state
	TrainTaskNotCancellable = Factory.RegisterCode(
		"890003",
		"TrainTaskNotCancellable",
		codes.FailedPrecondition,
		http.StatusConflict)

	// CreateMetricsFailed means unexpected error when creating metrics
	CreateMetricsFailed = Factory.RegisterCode(
		"890004",
		"CreateMetricsFailed",
		codes.Unknown,
		http.StatusInternalServerError)

	// GetTrainMetricsFailed means unexpected error when getting train metrics
	GetTrainMetricsFailed = Factory.RegisterCode(
		"890005",
		"GetTrainMetricsFailed",
		codes.Unknown,
		http.StatusInternalServerError)

	// CreateTrainParamError means error in creating train parameters
	CreateTrainParamError = Factory.RegisterCode(
		"890006",
		"CreateTrainParamError",
		codes.InvalidArgument,
		http.StatusBadRequest)
	// CreateTrainTaskFailed means unexpected error when creating train task
	CreateTrainTaskFailed = Factory.RegisterCode(
		"890007",
		"CreateTrainTaskFailed",
		codes.Unknown,
		http.StatusInternalServerError)
	// GetTrainListFailed means unexpected error when getting train list
	GetTrainListFailed = Factory.RegisterCode(
		"890008",
		"GetTrainListFailed",
		codes.NotFound,
		http.StatusBadRequest,
	)
	TrainExternalServiceError = Factory.RegisterCode(
		"890009",
		"ExternalServiceError",
		codes.Unknown,
		http.StatusServiceUnavailable,
	)
	TrainNotInManagementMode = Factory.RegisterCode(
		"890010",
		"TrainNotInManagementMode",
		codes.PermissionDenied,
		http.StatusForbidden,
	)
	TrainFailedWithQueue = Factory.RegisterCode(
		"890011",
		"TrainFailedWithQueue",
		codes.InvalidArgument,
		http.StatusUnprocessableEntity,
	)
)
