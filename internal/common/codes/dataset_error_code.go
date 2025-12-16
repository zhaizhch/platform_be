// Package codes defines error codes for dataset manager
package codes

import (
	"net/http"

	"google.golang.org/grpc/codes"
)

// dataset manager related
var (
	// CreateDatasetFailed means failed to create dataset
	CreateDatasetFailed = Factory.RegisterCode(
		"080001",
		"CreateDatasetFailed",
		codes.Unknown,
		http.StatusInternalServerError)

	// UpdateDatasetFailed means failed to update dataset
	UpdateDatasetFailed = Factory.RegisterCode(
		"080002",
		"UpdateDatasetFailed",
		codes.Unknown,
		http.StatusInternalServerError)

	// InsufficientStorageQuota means insufficient storage quota
	InsufficientStorageQuota = Factory.RegisterCode(
		"080003",
		"InsufficientStorageQuota",
		codes.ResourceExhausted,
		http.StatusInsufficientStorage)

	// GetPreprocessJobFailed means failed to get preprocess job details
	GetPreprocessJobFailed = Factory.RegisterCode(
		"080004",
		"GetPreprocessJobFailed",
		codes.Unknown,
		http.StatusInternalServerError)

	// PreprocessJobNotFound means preprocess job not found
	PreprocessJobNotFound = Factory.RegisterCode(
		"080005",
		"PreprocessJobNotFound",
		codes.NotFound,
		http.StatusNotFound)

	// CreateDirectoryFailed means dierctory create failed
	CreateDirectoryFailed = Factory.RegisterCode(
		"080006",
		"CreateDirectoryFailed",
		codes.NotFound,
		http.StatusInternalServerError)

	// DatasetAlreadyExists dataset already exists
	DatasetAlreadyExists = Factory.RegisterCode(
		"080007",
		"DatasetAlreadyExists",
		codes.AlreadyExists,
		http.StatusConflict,
	)

	// DatasetNotFound dataset not found
	DatasetNotFound = Factory.RegisterCode(
		"080008",
		"DatasetNotFound",
		codes.NotFound,
		http.StatusNotFound,
	)

	// GetDatasetFailed means failed to get dataset
	GetDatasetFailed = Factory.RegisterCode(
		"080009",
		"GetDatasetFailed",
		codes.Unknown,
		http.StatusInternalServerError)

	// VersionNotFound dataset not found
	VersionNotFound = Factory.RegisterCode(
		"080010",
		"VersionNotFound",
		codes.NotFound,
		http.StatusNotFound,
	)

	// GetVersionFailed means failed to get dataset
	GetVersionFailed = Factory.RegisterCode(
		"080011",
		"GetVersionFailed",
		codes.Unknown,
		http.StatusInternalServerError)

	// UploadVersionFileFailed means failed to get dataset
	UploadVersionFileFailed = Factory.RegisterCode(
		"080012",
		"UploadVersionFileFailed",
		codes.Unknown,
		http.StatusInternalServerError)

	PreprocessJobExternalServiceError = Factory.RegisterCode(
		"080013",
		"ExternalServiceError",
		codes.Unknown,
		http.StatusServiceUnavailable,
	)

	PreprocessFailedWithQueue = Factory.RegisterCode(
		"080014",
		"PreprocessFailedWithQueue",
		codes.InvalidArgument,
		http.StatusUnprocessableEntity,
	)

	DatasetExternalServiceError = Factory.RegisterCode(
		"080015",
		"ExternalServiceError",
		codes.Unknown,
		http.StatusServiceUnavailable,
	)

	// DatasetInUse means dataset is referenced by other resources
	DatasetInUse = Factory.RegisterCode(
		"080016",
		"DatasetInUse",
		codes.FailedPrecondition,
		http.StatusConflict,
	)

	// VersionInUse means version is referenced by other resources
	VersionInUse = Factory.RegisterCode(
		"080017",
		"VersionInUse",
		codes.FailedPrecondition,
		http.StatusConflict,
	)
)
