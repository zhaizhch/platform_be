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
)
