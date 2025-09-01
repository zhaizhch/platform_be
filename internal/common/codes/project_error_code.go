package codes

import (
	"net/http"

	"google.golang.org/grpc/codes"
)

/* project related error codes */

var (
	// FailOnDBOperations failed on DB operations
	FailOnDBOperations = Factory.RegisterCode(
		"120101", "FailOnDBOperations", codes.Internal, http.StatusInternalServerError)
	// FailGetOrganizations failed to get organizations
	FailGetOrganizations = Factory.RegisterCode(
		"120102", "FailGetOrganizations", codes.InvalidArgument, http.StatusBadRequest)
	// OrganizationNotExist specified organization does not exist
	OrganizationNotExist = Factory.RegisterCode(
		"120103", "OrganizationNotExist", codes.NotFound, http.StatusNotFound)
	// FailGetProjects failed to get projects
	FailGetProjects = Factory.RegisterCode(
		"120104", "FailGetProjects", codes.InvalidArgument, http.StatusBadRequest)
	// ProjectNotExist specified project does not exist
	ProjectNotExist = Factory.RegisterCode(
		"120105", "ProjectNotExist", codes.NotFound, http.StatusNotFound)
	// FailCreateProject failed to create a project
	FailCreateProject = Factory.RegisterCode(
		"120106", "FailCreateProject", codes.InvalidArgument, http.StatusBadRequest)
	// FailDeleteOrganizationOnStatusFailure organization is on status that cannot be deleted
	FailDeleteOrganizationOnStatusFailure = Factory.RegisterCode(
		"120107", "FailDeleteOrganizationOnStatusFailure", codes.InvalidArgument, http.StatusBadRequest)
	// FailDeleteOrganizationWithProjects queue is on status that cannot be deleted
	FailDeleteOrganizationWithProjects = Factory.RegisterCode(
		"120108", "FailDeleteOrganizationWithProjects", codes.InvalidArgument, http.StatusBadRequest)
	// FailDeleteProjectOnStatusFailure queue is on status that cannot be deleted
	FailDeleteProjectOnStatusFailure = Factory.RegisterCode(
		"120109", "FailDeleteProjectOnStatusFailure", codes.InvalidArgument, http.StatusBadRequest)
	// FailDeleteQueueOnStatusFailure queue is on status that cannot be deleted
	FailDeleteQueueOnStatusFailure = Factory.RegisterCode(
		"120110", "FailDeleteQueueOnStatusFailure", codes.InvalidArgument, http.StatusBadRequest)
	// InactiveUserOrOrgUnit the user is inactive or is operating an inactive organization/project/queue
	InactiveUserOrOrgUnit = Factory.RegisterCode(
		"120111", "InactiveUserOrOrgUnit", codes.InvalidArgument, http.StatusBadRequest)
)
