package codes

import (
	"net/http"

	"google.golang.org/grpc/codes"
)

var (
	// UnknownIntervalError means unexpected error
	UnknownIntervalError = Factory.RegisterCode("990001", "UnknownIntervalError", codes.Unknown, http.StatusInternalServerError)
	// Unauthenticated means the request is unauthenticated
	Unauthenticated = Factory.RegisterCode("990002", "Unauthenticated", codes.Unauthenticated, http.StatusUnauthorized)
	// InvalidArguments is a bad request
	InvalidArguments = Factory.RegisterCode("990010", "InvalidArguments", codes.InvalidArgument, http.StatusBadRequest)
	// DBConnectionFailed DB connection failed.
	DBConnectionFailed = Factory.RegisterCode("990020", "DBConnectionFailed", codes.Internal, http.StatusInternalServerError)
	// MissProjOrProjsetID miss proj/projset id
	MissProjOrProjsetID = Factory.RegisterCode("990021", "MissProjOrProjsetID", codes.InvalidArgument, http.StatusBadRequest)
	// InvalidHeaders invalid headers
	InvalidHeaders = Factory.RegisterCode("990030", "InvalidHeaders", codes.InvalidArgument, http.StatusBadRequest)
	// InvalidClusterID invalid headers
	InvalidClusterID = Factory.RegisterCode("990040", "InvalidClusterID", codes.InvalidArgument, http.StatusBadRequest)
	// ConnectError connection error
	ConnectError = Factory.RegisterCode("990050", "connection error", codes.Unavailable, http.StatusServiceUnavailable)
	// ForwardError forward error
	ForwardError = Factory.RegisterCode("990060", "ForwardError", codes.Internal, http.StatusInternalServerError)
)
