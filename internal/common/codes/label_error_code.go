// Package codes contains error codes for label manager
package codes

import (
	"net/http"

	"google.golang.org/grpc/codes"
)

// Label manager related error codes
var (
	// CreateLabelTaskFailed means unexpected error when creating label task
	CreateLabelTaskFailed = Factory.RegisterCode(
		"140001",
		"CreateLabelTaskFailed",
		codes.Unknown,
		http.StatusInternalServerError)

	// BuildServingTaskRequestFailed means failed to build serving task request
	BuildServingTaskRequestFailed = Factory.RegisterCode(
		"140002",
		"BuildServingTaskRequestFailed",
		codes.InvalidArgument,
		http.StatusBadRequest)

	// CreateServingTaskForLabelFailed means failed to create serving task for label studio
	CreateServingTaskForLabelFailed = Factory.RegisterCode(
		"140003",
		"CreateServingTaskForLabelFailed",
		codes.Internal,
		http.StatusInternalServerError)

	// SaveLabelTaskToDBFailed means failed to save label task to database
	SaveLabelTaskToDBFailed = Factory.RegisterCode(
		"140004",
		"SaveLabelTaskToDBFailed",
		codes.Internal,
		http.StatusInternalServerError)

	// GetLabelTaskFailed means unexpected error when getting label task detail
	GetLabelTaskFailed = Factory.RegisterCode(
		"140005",
		"GetLabelTaskFailed",
		codes.Unknown,
		http.StatusInternalServerError)

	// UpdateLabelTaskFailed means unexpected error when updating label task
	UpdateLabelTaskFailed = Factory.RegisterCode(
		"140006",
		"UpdateLabelTaskFailed",
		codes.Unknown,
		http.StatusInternalServerError)

	// DeleteLabelTaskFailed means unexpected error when deleting label task
	DeleteLabelTaskFailed = Factory.RegisterCode(
		"140007",
		"DeleteLabelTaskFailed",
		codes.Unknown,
		http.StatusInternalServerError)

	// ListLabelTasksFailed means unexpected error when listing label tasks
	ListLabelTasksFailed = Factory.RegisterCode(
		"140008",
		"ListLabelTasksFailed",
		codes.Unknown,
		http.StatusInternalServerError)

	// StartLabelTaskFailed means unexpected error when starting label task
	StartLabelTaskFailed = Factory.RegisterCode(
		"140009",
		"StartLabelTaskFailed",
		codes.Unknown,
		http.StatusInternalServerError)

	// StopLabelTaskFailed means unexpected error when stopping label task
	StopLabelTaskFailed = Factory.RegisterCode(
		"140010",
		"StopLabelTaskFailed",
		codes.Unknown,
		http.StatusInternalServerError)

	// LabelTaskNotFound means label task not found
	LabelTaskNotFound = Factory.RegisterCode(
		"140011",
		"LabelTaskNotFound",
		codes.NotFound,
		http.StatusNotFound)

	// LabelTaskStateConflict means label task state conflict for the requested operation
	LabelTaskStateConflict = Factory.RegisterCode(
		"140012",
		"LabelTaskStateConflict",
		codes.FailedPrecondition,
		http.StatusConflict)

	// LabelTaskFailedWithQueue means failed to create label task due to queue validation failure
	LabelTaskFailedWithQueue = Factory.RegisterCode(
		"140013",
		"LabelTaskFailedWithQueue",
		codes.InvalidArgument,
		http.StatusUnprocessableEntity)

	// LabelTaskExternalServiceError means external service error during label task operation
	LabelTaskExternalServiceError = Factory.RegisterCode(
		"140014",
		"LabelTaskExternalServiceError",
		codes.Internal,
		http.StatusInternalServerError)

	// LabelTaskDBInternalError means database internal error during label task operation
	LabelTaskDBInternalError = Factory.RegisterCode(
		"140015",
		"LabelTaskDBInternalError",
		codes.Internal,
		http.StatusInternalServerError)
)
