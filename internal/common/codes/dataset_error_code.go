// Package codes defines error codes for dataset manager
package codes

import (
	"net/http"

	"google.golang.org/grpc/codes"
)

// dataset manager related
var (
	// GetPreprocessJobFailed means failed to get preprocess job details
	GetPreprocessJobFailed = Factory.RegisterCode(
		"080001",
		"GetPreprocessJobFailed",
		codes.Unknown,
		http.StatusInternalServerError)

	// PreprocessJobNotFound means preprocess job not found
	PreprocessJobNotFound = Factory.RegisterCode(
		"080002",
		"PreprocessJobNotFound",
		codes.NotFound,
		http.StatusNotFound)
)
