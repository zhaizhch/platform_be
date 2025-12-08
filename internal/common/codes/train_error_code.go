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

	// TrainTaskUnDeletable means the train task is not in a deletable state
	TrainTaskUnDeletable = Factory.RegisterCode(
		"890002",
		"TrainTaskUnDeletable",
		codes.FailedPrecondition,
		http.StatusConflict)

	// TrainTaskUnCancellable means the train task is not in a cancellable state
	TrainTaskUnCancellable = Factory.RegisterCode(
		"890003",
		"TrainTaskUnCancellable",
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
	// TrainTaskUnDeleted means the train task is not in a cancellable state
	TrainTaskUnDeleted = Factory.RegisterCode(
		"890003",
		"TrainTaskUnDeleted",
		codes.FailedPrecondition,
		http.StatusConflict)
	// TrainResourceAlreadyExists 资源已经存在
	TrainResourceAlreadyExists = Factory.RegisterCode(
		"890012",
		"TrainResourceAlreadyExists",
		codes.AlreadyExists,
		http.StatusConflict)
)
