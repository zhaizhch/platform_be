package codes

import (
	"net/http"

	"google.golang.org/grpc/codes"
)

var (
	// UnknownInternalError means unexpected error
	UnknownInternalError = Factory.RegisterCode(
		"990001",
		"UnknownInternalError",
		codes.Unknown,
		http.StatusInternalServerError,
	)
	// Unauthenticated means the request is unauthenticated
	Unauthenticated = Factory.RegisterCode("990002", "Unauthenticated", codes.Unauthenticated, http.StatusUnauthorized)
	// InvalidArguments is a bad request
	InvalidArguments = Factory.RegisterCode("990003", "InvalidArguments", codes.InvalidArgument, http.StatusBadRequest)
	// DBConnectionFailed DB connection failed.
	DBConnectionFailed = Factory.RegisterCode(
		"990004",
		"DBConnectionFailed",
		codes.Internal,
		http.StatusInternalServerError,
	)
	// MissProjectOrOrganizationID miss project/organization id
	MissProjectOrOrganizationID = Factory.RegisterCode(
		"990005",
		"MissProjectOrOrganizationID",
		codes.InvalidArgument,
		http.StatusBadRequest,
	)
	// InvalidHeaders invalid headers
	InvalidHeaders = Factory.RegisterCode("990006", "InvalidHeaders", codes.InvalidArgument, http.StatusBadRequest)
	// ConnectError connection error
	ConnectError = Factory.RegisterCode("990007", "connection error", codes.Unavailable, http.StatusServiceUnavailable)
	// ForwardError forward error
	ForwardError = Factory.RegisterCode("990008", "ForwardError", codes.Internal, http.StatusInternalServerError)
	// CreateServiceError create service error
	CreateServiceError = Factory.RegisterCode(
		"990009",
		"CreateServiceError",
		codes.Internal,
		http.StatusInternalServerError,
	)
	// PermissionDenied means the request is denied without required permissions
	PermissionDenied = Factory.RegisterCode("990010", "PermissionDenied", codes.PermissionDenied, http.StatusForbidden)
	// Unimplemented means the method is not implemented by now
	Unimplemented = Factory.RegisterCode("990011", "Unimplemented", codes.Internal, http.StatusInternalServerError)
	// FailGetProjectOrOrganization failed to get the organization or project info in the inceptor
	FailGetProjectOrOrganization = Factory.RegisterCode(
		"990012",
		"FailGetProjectOrOrganization",
		codes.Internal,
		http.StatusInternalServerError)
	// BadProjectOrOrganizationID means the project or organization id is invalid
	BadProjectOrOrganizationID = Factory.RegisterCode(
		"990013",
		"BadProjectOrOrganizationID",
		codes.InvalidArgument,
		http.StatusBadRequest)
	// PublishMQEventFailed failed to publish event to MQ
	PublishMQEventFailed = Factory.RegisterCode(
		"990014",
		"PublishMQEventFailed",
		codes.Internal,
		http.StatusInternalServerError,
	)
)
