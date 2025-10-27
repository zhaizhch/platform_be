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
	// ImageNotInActiveOrFailedState image not in active or failed state
	ImageNotInActiveOrFailedState = Factory.RegisterCode(
		"090106",
		"ImageNotInActiveOrFailedState",
		codes.InvalidArgument,
		http.StatusBadRequest,
	)
	// ImageNotCustom image not custom type
	ImageNotCustom = Factory.RegisterCode(
		"090107",
		"ImageNotCustom",
		codes.InvalidArgument,
		http.StatusBadRequest,
	)
	// ImageLabelDeleteFailed failed to delete image labels
	ImageLabelDeleteFailed = Factory.RegisterCode(
		"090108",
		"ImageLabelDeleteFailed",
		codes.Internal,
		http.StatusInternalServerError,
	)
	// ImageOperationCreateFailed failed to create image operation
	ImageOperationCreateFailed = Factory.RegisterCode(
		"090109",
		"ImageOperationCreateFailed",
		codes.Internal,
		http.StatusInternalServerError,
	)
	// ImageStatusUpdateFailed failed to update image status
	ImageStatusUpdateFailed = Factory.RegisterCode(
		"090110",
		"ImageStatusUpdateFailed",
		codes.Internal,
		http.StatusInternalServerError,
	)
	// GetFQINFailed failed to get image FQIN
	GetFQINFailed = Factory.RegisterCode(
		"090112",
		"GetFQINFailed",
		codes.Internal,
		http.StatusInternalServerError,
	)
	// ImageShareFailed failed to share image
	ImageShareFailed = Factory.RegisterCode(
		"090112",
		"ImageShareFailed",
		codes.Internal,
		http.StatusInternalServerError,
	)
	// ImageAlreadyExists image already exists
	ImageAlreadyExists = Factory.RegisterCode(
		"090113",
		"ImageAlreadyExists",
		codes.AlreadyExists,
		http.StatusConflict,
	)
	// GetImageListFailed failed to get image list
	GetImageListFailed = Factory.RegisterCode(
		"090114",
		"GetImageListFailed",
		codes.Internal,
		http.StatusInternalServerError,
	)
)
