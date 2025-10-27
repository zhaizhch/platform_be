package codes

import (
	"net/http"

	"google.golang.org/grpc/codes"
)

var (
	/* iam related */
	/*
	* To maintain security around authentication failures, specific error details will be concealed.
	* The reason field will provide only a high-level, generic cause (e.g., "Unauthenticated")
	* applicable to multiple error scenarios.
	* Detailed diagnostics will instead appear in the error_message field.
	* While distinct HTTP status codes will differentiate error types, note that
	* certain errors — even with different names — may share identical reason, RPC code (rpcCode),
	* and HTTP status code (httpCode) values for consistency and clarity.
	 */

	// BadValidPeriod bad valid time period specified
	BadValidPeriod = Factory.RegisterCode("070101", "BadValidPeriod", codes.InvalidArgument, http.StatusBadRequest)
	// FailGenerateJWT fail to generate JWT
	FailGenerateJWT = Factory.RegisterCode("070102", "FailGenerateJWT", codes.Internal, http.StatusInternalServerError)
	// AuthFailOnDBOpsFail fail on DB operations
	AuthFailOnDBOpsFail = Factory.RegisterCode(
		"070103",
		"Unauthenticated",
		codes.Internal,
		http.StatusInternalServerError,
	)
	// InvalidPassword password is invalid
	InvalidPassword = Factory.RegisterCode("070105", "Unauthenticated", codes.Unauthenticated, http.StatusUnauthorized)
	// AuthFailOnUserNotExist user not exist leaded auth fail
	AuthFailOnUserNotExist = Factory.RegisterCode(
		"070106",
		"Unauthenticated",
		codes.Unauthenticated,
		http.StatusUnauthorized,
	)
	// InvalidBasicToken the provide basic format token is not valid
	InvalidBasicToken = Factory.RegisterCode(
		"070107",
		"Unauthenticated",
		codes.Unauthenticated,
		http.StatusUnauthorized,
	)
	// InvalidJWT the provide basic JWT token is not valid
	InvalidJWT = Factory.RegisterCode("070108", "Unauthenticated", codes.Unauthenticated, http.StatusUnauthorized)
	// InvalidAuthorizationType the token is not valid or not supported
	InvalidAuthorizationType = Factory.RegisterCode(
		"070109",
		"Unauthenticated",
		codes.InvalidArgument,
		http.StatusBadRequest,
	)

	// FailCheckPermissions failed to check user permissions due to internal error
	FailCheckPermissions = Factory.RegisterCode(
		"070130",
		"Unauthorized",
		codes.Internal,
		http.StatusInternalServerError,
	)
	// NoPermission user does not have enough permissions
	NoPermission = Factory.RegisterCode("070131", "Unauthorized", codes.PermissionDenied, http.StatusForbidden)

	// UserNotExist user does not exist
	UserNotExist = Factory.RegisterCode("070150", "UserNotExist", codes.NotFound, http.StatusNotFound)

	// FailedQueryPermissions failed to query permissions
	FailedQueryPermissions = Factory.RegisterCode("070151", "FailedQueryPermissions",
		codes.Internal, http.StatusInternalServerError)

	// FailedQueryRoles failed to query roles
	FailedQueryRoles = Factory.RegisterCode("070152", "FailedQueryRoles",
		codes.Internal, http.StatusInternalServerError)
)
