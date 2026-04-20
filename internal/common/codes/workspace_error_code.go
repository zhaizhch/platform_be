// Package codes contains error codes for workspace manager
package codes

import (
	"net/http"

	"google.golang.org/grpc/codes"
)

// workspace manager related
var (
	// GetWorkspaceDetailFailed means unexpected error when getting workspace detail
	GetWorkspaceDetailFailed = Factory.RegisterCode(
		"900001",
		"GetWorkspaceDetailFailed",
		codes.Unknown,
		http.StatusInternalServerError)

	// CreateWorkspaceFailed means unexpected error when creating workspace
	CreateWorkspaceFailed = Factory.RegisterCode(
		"900002",
		"CreateWorkspaceFailed",
		codes.Unknown,
		http.StatusInternalServerError)

	// UpdateWorkspaceFailed means unexpected error when updating workspace
	UpdateWorkspaceFailed = Factory.RegisterCode(
		"900003",
		"UpdateWorkspaceFailed",
		codes.Unknown,
		http.StatusInternalServerError)

	// DeleteWorkspaceFailed means unexpected error when deleting workspace
	DeleteWorkspaceFailed = Factory.RegisterCode(
		"900004",
		"DeleteWorkspaceFailed",
		codes.Unknown,
		http.StatusInternalServerError)

	// BatchDeleteWorkspacesFailed means unexpected error when batch deleting workspaces
	BatchDeleteWorkspacesFailed = Factory.RegisterCode(
		"900005",
		"BatchDeleteWorkspacesFailed",
		codes.Unknown,
		http.StatusInternalServerError)

	// ListWorkspacesFailed means unexpected error when listing workspaces
	ListWorkspacesFailed = Factory.RegisterCode(
		"900006",
		"ListWorkspacesFailed",
		codes.Unknown,
		http.StatusInternalServerError)

	// StartWorkspaceFailed means unexpected error when starting workspace
	StartWorkspaceFailed = Factory.RegisterCode(
		"900007",
		"StartWorkspaceFailed",
		codes.Unknown,
		http.StatusInternalServerError)

	// StopWorkspaceFailed means unexpected error when stopping workspace
	StopWorkspaceFailed = Factory.RegisterCode(
		"900008",
		"StopWorkspaceFailed",
		codes.Unknown,
		http.StatusInternalServerError)

	// BatchStopWorkspacesFailed means unexpected error when batch stopping workspaces
	BatchStopWorkspacesFailed = Factory.RegisterCode(
		"900009",
		"BatchStopWorkspacesFailed",
		codes.Unknown,
		http.StatusInternalServerError)

	// WorkspaceNotFound means workspace not found
	WorkspaceNotFound = Factory.RegisterCode(
		"900010",
		"WorkspaceNotFound",
		codes.NotFound,
		http.StatusNotFound)

	// WorkspaceDBInternalError means database internal error
	WorkspaceDBInternalError = Factory.RegisterCode(
		"900011",
		"WorkspaceDBInternalError",
		codes.Internal,
		http.StatusInternalServerError)

	// WorkspaceStatusConflict means workspace status conflict
	WorkspaceStatusConflict = Factory.RegisterCode(
		"900012",
		"WorkspaceStatusConflict",
		codes.InvalidArgument,
		http.StatusConflict)

	// WorkspaceExternalServiceError means external service error
	WorkspaceExternalServiceError = Factory.RegisterCode(
		"900013",
		"WorkspaceExternalServiceError",
		codes.Unknown,
		http.StatusServiceUnavailable,
	)

	// WorkspaceAlreadyExists means workspace already exists
	WorkspaceAlreadyExists = Factory.RegisterCode(
		"900014",
		"WorkspaceAlreadyExists",
		codes.AlreadyExists,
		http.StatusConflict,
	)

	// ExtendWorkspaceFailed means unexpected error when extending workspace TTL
	ExtendWorkspaceFailed = Factory.RegisterCode(
		"900015",
		"ExtendWorkspaceFailed",
		codes.Unknown,
		http.StatusInternalServerError)

	// WebLoginWorkspaceFailed means unexpected error when logging in to workspace via web
	WebLoginWorkspaceFailed = Factory.RegisterCode(
		"900016",
		"WebLoginWorkspaceFailed",
		codes.Unknown,
		http.StatusInternalServerError)

	// WorkspaceInvalidParams means invalid workspace params
	WorkspaceInvalidParams = Factory.RegisterCode(
		"900017",
		"WorkspaceInvalidParams",
		codes.InvalidArgument,
		http.StatusBadRequest)

	WorkspaceFailedWithQueue = Factory.RegisterCode(
		"900018",
		"WorkspaceFailedWithQueue",
		codes.InvalidArgument,
		http.StatusUnprocessableEntity,
	)

	// WorkspaceOperateStatusConflict means workspace operate status conflict
	WorkspaceOperateStatusConflict = Factory.RegisterCode(
		"900019",
		"WorkspaceOperateStatusConflict",
		codes.FailedPrecondition,
		http.StatusConflict,
	)
)
