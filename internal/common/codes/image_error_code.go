package codes

import (
	"net/http"

	"google.golang.org/grpc/codes"
)

var (
	// ImageNotFound image not found
	ImageNotFound = Factory.RegisterCode(
		"090101",
		"ImageNotFound",
		codes.NotFound,
		http.StatusNotFound,
	)
	// GetImageFailed failed to get image details
	GetImageFailed = Factory.RegisterCode(
		"090102",
		"GetImageFailed",
		codes.Internal,
		http.StatusInternalServerError,
	)
	// ImagePermissionDenied permission denied to access image
	ImagePermissionDenied = Factory.RegisterCode(
		"090103",
		"ImagePermissionDenied",
		codes.PermissionDenied,
		http.StatusForbidden,
	)
	// ImageOperationFailed failed to operate image
	ImageOperationFailed = Factory.RegisterCode(
		"090104",
		"ImageOperationFailed",
		codes.Internal,
		http.StatusInternalServerError,
	)
	// ImageOperationTimeout operation timeout
	ImageOperationTimeout = Factory.RegisterCode(
		"090105",
		"ImageOperationTimeout",
		codes.DeadlineExceeded,
		http.StatusRequestTimeout,
	)
	// GetFQINFailed failed to get image FQIN
	GetFQINFailed = Factory.RegisterCode(
		"090106",
		"GetFQINFailed",
		codes.Internal,
		http.StatusInternalServerError,
	)
)
