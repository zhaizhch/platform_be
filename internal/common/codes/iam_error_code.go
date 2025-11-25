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
	// InvalidAuthorizationFormat the authorization header format is invalid
	InvalidAuthorizationFormat = Factory.RegisterCode(
		"070110",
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

	// UserNotExist user does not exist
	UserNotExist = Factory.RegisterCode("070150", "UserNotExist", codes.NotFound, http.StatusNotFound)

	// FailedQueryPermissions failed to query permissions
	FailedQueryPermissions = Factory.RegisterCode("070151", "FailedQueryPermissions",
		codes.Internal, http.StatusInternalServerError)

	// FailedQueryRoles failed to query roles
	FailedQueryRoles = Factory.RegisterCode("070152", "FailedQueryRoles",
		codes.Internal, http.StatusInternalServerError)
	// FailedValidateKey failed to validate the provided key
	FailedValidateKey = Factory.RegisterCode("070153", "FailedValidateKey",
		codes.InvalidArgument, http.StatusBadRequest)
	// ExpiredKey the provided key is expired
	ExpiredKey = Factory.RegisterCode("070154", "ExpiredKey",
		codes.InvalidArgument, http.StatusBadRequest)
	// FailedGenerateAPIKey fail to generate API key
	FailedGenerateAPIKey = Factory.RegisterCode("070155", "FailedGenerateAPIKey",
		codes.Internal, http.StatusInternalServerError)
	// FailedQueryAPIKey  failed to query API key
	FailedQueryAPIKey = Factory.RegisterCode("070156", "FailedQueryAPIKey",
		codes.Internal, http.StatusInternalServerError)
	// FailedDeleteAPIKey failed to delete API key
	FailedDeleteAPIKey = Factory.RegisterCode("070157", "FailedDeleteAPIKey",
		codes.Internal, http.StatusInternalServerError)
	// TaskKeyExistForOtherUser the task key already exists for other user
	TaskKeyExistForOtherUser = Factory.RegisterCode("070158", "TaskKeyExistForOtherUser",
		codes.AlreadyExists, http.StatusConflict)
	// FailedGenerateTaskAPIKey fail to generate task API key
	FailedGenerateTaskAPIKey = Factory.RegisterCode("070159", "FailedGenerateTaskAPIKey",
		codes.Internal, http.StatusInternalServerError)
	// FailedGetTaskAPIKey fail to get task API key
	FailedGetTaskAPIKey = Factory.RegisterCode("070160", "FailedGetTaskAPIKey",
		codes.Internal, http.StatusInternalServerError)
	// FailedDeleteTaskAPIKey fail to delete task API key
	FailedDeleteTaskAPIKey = Factory.RegisterCode("070161", "FailedDeleteTaskAPIKey",
		codes.Internal, http.StatusInternalServerError)
	// InvalidAPIKey the provided API key is invalid
	InvalidAPIKey = Factory.RegisterCode("070162", "Unauthenticated",
		codes.Unauthenticated, http.StatusUnauthorized)
	// InvalidBearerToken the provided bearer token is invalid
	InvalidBearerToken = Factory.RegisterCode("070163", "Unauthenticated",
		codes.Unauthenticated, http.StatusUnauthorized)
	// FailedRefreshAPIKey failed to refresh API key
	FailedRefreshAPIKey = Factory.RegisterCode("070164", "FailedRefreshAPIKey",
		codes.Internal, http.StatusInternalServerError)
	// FailedRefreshJWT failed to refresh JWT token
	FailedRefreshJWT = Factory.RegisterCode("070165", "FailedRefreshJWT",
		codes.Internal, http.StatusInternalServerError)
	// InvalidAuthType the provided auth type is invalid
	InvalidAuthType = Factory.RegisterCode("070166", "InvalidAuthType",
		codes.InvalidArgument, http.StatusBadRequest)

	// UserAlreadyExist user already exists
	UserAlreadyExist = Factory.RegisterCode("070167", "UserAlreadyExist", codes.AlreadyExists, http.StatusConflict)

	// FailedHashPassword failed to hash password
	FailedHashPassword = Factory.RegisterCode(
		"070168",
		"FailedHashPassword",
		codes.Internal,
		http.StatusInternalServerError,
	)

	// FailedPrecondition failed to meet preconditions
	FailedPrecondition = Factory.RegisterCode(
		"070169",
		"FailedPrecondition",
		codes.FailedPrecondition,
		http.StatusPreconditionFailed,
	)

	// FailedDeleteUser fail to delete the user
	FailedDeleteUser = Factory.RegisterCode("070170", "FailedDeleteUser",
		codes.Internal, http.StatusInternalServerError)
)
