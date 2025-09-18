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
	// FailCreateOrganization failed to create a queue
	FailCreateOrganization = Factory.RegisterCode(
		"120104", "FailCreateOrganization", codes.InvalidArgument, http.StatusBadRequest)
	// FailGetProjects failed to get projects
	FailGetProjects = Factory.RegisterCode(
		"120105", "FailGetProjects", codes.InvalidArgument, http.StatusBadRequest)
	// ProjectNotExist specified project does not exist
	ProjectNotExist = Factory.RegisterCode(
		"120106", "ProjectNotExist", codes.NotFound, http.StatusNotFound)
	// FailCreateProject failed to create a project
	FailCreateProject = Factory.RegisterCode(
		"120107", "FailCreateProject", codes.InvalidArgument, http.StatusBadRequest)
	// FailDeleteOrganizationOnStatusFailure organization is on status that cannot be deleted
	FailDeleteOrganizationOnStatusFailure = Factory.RegisterCode(
		"120108", "FailDeleteOrganizationOnStatusFailure", codes.InvalidArgument, http.StatusBadRequest)
	// FailDeleteOrganizationWithProjects queue is on status that cannot be deleted
	FailDeleteOrganizationWithProjects = Factory.RegisterCode(
		"120109", "FailDeleteOrganizationWithProjects", codes.InvalidArgument, http.StatusBadRequest)
	// FailDeleteProjectOnStatusFailure queue is on status that cannot be deleted
	FailDeleteProjectOnStatusFailure = Factory.RegisterCode(
		"120110", "FailDeleteProjectOnStatusFailure", codes.InvalidArgument, http.StatusBadRequest)
	// FailDeleteQueueOnStatusFailure queue is on status that cannot be deleted
	FailDeleteQueueOnStatusFailure = Factory.RegisterCode(
		"120111", "FailDeleteQueueOnStatusFailure", codes.InvalidArgument, http.StatusBadRequest)
	// InactiveUserOrOrgUnit the user is inactive or is operating an inactive organization/project/queue
	InactiveUserOrOrgUnit = Factory.RegisterCode(
		"120112", "InactiveUserOrOrgUnit", codes.InvalidArgument, http.StatusBadRequest)
	// FailCreateQueue failed to create a queue
	FailCreateQueue = Factory.RegisterCode(
		"120113", "FailCreateQueue", codes.InvalidArgument, http.StatusBadRequest)
	// NoMemberFound no member is found in the organization / project / queue
	NoMemberFound = Factory.RegisterCode(
		"120114", "NoMemberFound", codes.NotFound, http.StatusNotFound)
	// InvalidParams invalid params
	InvalidParams = Factory.RegisterCode(
		"120115", "InvalidParams", codes.InvalidArgument, http.StatusBadRequest)
	// FailAddSomeMembers failed to add some members
	FailAddSomeMembers = Factory.RegisterCode(
		"120116", "FailAddSomeMembers", codes.InvalidArgument, http.StatusBadRequest)
	// FailAddAllMembers failed to add all members
	FailAddAllMembers = Factory.RegisterCode(
		"120117", "FailAddAllMembers", codes.InvalidArgument, http.StatusBadRequest)
	// FailRemoveSomeMembers failed to remove some members
	FailRemoveSomeMembers = Factory.RegisterCode(
		"120118", "FailRemoveSomeMembers", codes.InvalidArgument, http.StatusBadRequest)
	// FailRemoveAllMembers failed to add all members
	FailRemoveAllMembers = Factory.RegisterCode(
		"120119", "FailRemoveAllMembers", codes.InvalidArgument, http.StatusBadRequest)
)
