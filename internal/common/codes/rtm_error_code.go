package codes

import (
	"net/http"

	"google.golang.org/grpc/codes"
)

var (
	/* runtime manager related */

	// RuntimeNotFound runtime not found
	RuntimeNotFound = Factory.RegisterCode("080101", "RuntimeNotFound", codes.NotFound, http.StatusNotFound)
	// RuntimeAlreadyExists runtime already exists
	RuntimeAlreadyExists = Factory.RegisterCode(
		"080102",
		"RuntimeAlreadyExists",
		codes.AlreadyExists,
		http.StatusConflict,
	)
	// RuntimeInvalidName runtime name is invalid
	RuntimeInvalidName = Factory.RegisterCode(
		"080103",
		"RuntimeInvalidName",
		codes.InvalidArgument,
		http.StatusBadRequest,
	)
	// RuntimeInvalidType runtime type is invalid
	RuntimeInvalidType = Factory.RegisterCode(
		"080104",
		"RuntimeInvalidType",
		codes.InvalidArgument,
		http.StatusBadRequest,
	)
	// RuntimeBuiltinFailed operate built-in runtime failed
	RuntimeBuiltinFailed = Factory.RegisterCode(
		"080105",
		"RuntimeBuiltinFailed",
		codes.InvalidArgument,
		http.StatusBadRequest,
	)
	// CreateRuntimeFailed create runtime definition failed
	CreateRuntimeFailed = Factory.RegisterCode(
		"080106",
		"CreateRuntimeFailed",
		codes.Internal,
		http.StatusInternalServerError,
	)
	// DeleteRuntimeFailed delete runtime failed
	DeleteRuntimeFailed = Factory.RegisterCode(
		"080107",
		"DeleteRuntimeFailed",
		codes.Internal,
		http.StatusInternalServerError,
	)
	// UpdateRuntimeFailed update runtime failed
	UpdateRuntimeFailed = Factory.RegisterCode(
		"080108",
		"UpdateRuntimeFailed",
		codes.Internal,
		http.StatusInternalServerError,
	)
	// GetRuntimeFailed get runtime failed
	GetRuntimeFailed = Factory.RegisterCode(
		"080109",
		"GetRuntimeFailed",
		codes.Internal,
		http.StatusInternalServerError,
	)
)
