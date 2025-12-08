// Package codes contains error codes for train manager
package codes

import (
	"net/http"

	"google.golang.org/grpc/codes"
)

// batch job manager related
var (
	// GetBatchJobDetailFailed means unexpected error
	GetBatchJobDetailFailed = Factory.RegisterCode(
		"880001",
		"GetBatchJobDetailFailed",
		codes.Unknown,
		http.StatusInternalServerError)

	// CreateBatchJobFailed means unexpected error
	CreateBatchJobFailed = Factory.RegisterCode(
		"880002",
		"CreateBatchJobFailed",
		codes.Unknown,
		http.StatusInternalServerError)

	// UpdateBatchJobFailed means unexpected error
	UpdateBatchJobFailed = Factory.RegisterCode(
		"880003",
		"UpdateBatchJobFailed",
		codes.Unknown,
		http.StatusInternalServerError)

	// DeleteBatchJobFailed means unexpected error
	DeleteBatchJobFailed = Factory.RegisterCode(
		"880004",
		"DeleteBatchJobFailed",
		codes.Unknown,
		http.StatusInternalServerError)

	// BatchDeleteBatchJobsFailed means unexpected error
	BatchDeleteBatchJobsFailed = Factory.RegisterCode(
		"880005",
		"BatchDeleteBatchJobsFailed",
		codes.Unknown,
		http.StatusInternalServerError)

	// ListBatchJobsFailed means unexpected error
	ListBatchJobsFailed = Factory.RegisterCode(
		"880006",
		"ListBatchJobsFailed",
		codes.Unknown,
		http.StatusInternalServerError)

	// BatchUpdateBatchJobsFailed means unexpected error
	BatchUpdateBatchJobsFailed = Factory.RegisterCode(
		"880007",
		"BatchUpdateBatchJobsFailed",
		codes.Unknown,
		http.StatusInternalServerError)

	// CancelBatchJobFailed means unexpected error
	CancelBatchJobFailed = Factory.RegisterCode(
		"880008",
		"CancelBatchJobFailed",
		codes.Unknown,
		http.StatusInternalServerError)

	// BatchCancelBatchJobsFailed means unexpected error
	BatchCancelBatchJobsFailed = Factory.RegisterCode(
		"880009",
		"BatchCancelBatchJobsFailed",
		codes.Unknown,
		http.StatusInternalServerError)

	BatchJobNotFound = Factory.RegisterCode(
		"880010",
		"BatchJobNotFound",
		codes.NotFound,
		http.StatusNotFound)

	BatchJobDBInternalError = Factory.RegisterCode(
		"880011",
		"BatchJobDBInternalError",
		codes.Internal,
		http.StatusInternalServerError)

	BatchJobStatusConflict = Factory.RegisterCode(
		"880012",
		"BatchJobStatusConflict",
		codes.InvalidArgument,
		http.StatusConflict)

	BatchJobExternalServiceError = Factory.RegisterCode(
		"880013",
		"ExternalServiceError",
		codes.Unknown,
		http.StatusServiceUnavailable,
	)

	BatchJobAlreadyExists = Factory.RegisterCode(
		"880014",
		"BatchJobAlreadyExists",
		codes.AlreadyExists,
		http.StatusConflict,
	)
)
