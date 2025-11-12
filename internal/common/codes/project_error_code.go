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
	// FailDeleteOnStatusFailure the org-unit is on status that cannot be deleted
	FailDeleteOnStatusFailure = Factory.RegisterCode(
		"120108", "FailDeleteOnStatusFailure", codes.InvalidArgument, http.StatusBadRequest)
	// FailDeleteOrganizationWithProjects queue is on status that cannot be deleted
	FailDeleteOrganizationWithProjects = Factory.RegisterCode(
		"120109", "FailDeleteOrganizationWithProjects", codes.InvalidArgument, http.StatusBadRequest)
	// FailFreezeOnStatusFailure failed to do freeze operation due to the current org-unit's status is not satisfied
	FailFreezeOnStatusFailure = Factory.RegisterCode(
		"120110", "FailFreezeOnStatusFailure", codes.InvalidArgument, http.StatusBadRequest)
	// FailUnFreezeOnStatusFailure failed to do unfreeze operation due to the current org-unit's status is not satisfied
	FailUnFreezeOnStatusFailure = Factory.RegisterCode(
		"120111", "FailUnFreezeOnStatusFailure", codes.InvalidArgument, http.StatusBadRequest)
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
	// FailAddMemberOnStatusFailure failed to do add member operation due to the current org-unit's status is not satisfied
	FailAddMemberOnStatusFailure = Factory.RegisterCode(
		"120120", "FailAddMemberOnStatusFailure", codes.InvalidArgument, http.StatusBadRequest)
	// FailRemoveMemberOnStatusFailure failed to do remove member operation due to the current status is not satisfied
	FailRemoveMemberOnStatusFailure = Factory.RegisterCode(
		"120121", "FailRemoveMemberOnStatusFailure", codes.InvalidArgument, http.StatusBadRequest)
	// FailModifyMemberOnStatusFailure failed to do update member operation due to the current status is not satisfied
	FailModifyMemberOnStatusFailure = Factory.RegisterCode(
		"120122", "FailModifyMemberOnStatusFailure", codes.InvalidArgument, http.StatusBadRequest)
	// FailDeleteProjectWithActiveJob project has active jobs and cannot be deleted
	FailDeleteProjectWithActiveJob = Factory.RegisterCode(
		"120123", "FailDeleteProjectWithActiveJob", codes.InvalidArgument, http.StatusBadRequest)
	// FailDeleteProject failed to delete project
	FailDeleteProject = Factory.RegisterCode(
		"120124", "FailDeleteProject", codes.Internal, http.StatusInternalServerError)
	// FailDeleteQueueWithActiveJob queue has active jobs and cannot be deleted
	FailDeleteQueueWithActiveJob = Factory.RegisterCode(
		"120125", "FailDeleteQueueWithActiveJob", codes.InvalidArgument, http.StatusBadRequest)
	// FailDeleteQueue  failed to delete queue
	FailDeleteQueue = Factory.RegisterCode(
		"120126", "FailDeleteQueue", codes.Internal, http.StatusInternalServerError)
	// QueueNotExist specified queue does not exist
	QueueNotExist = Factory.RegisterCode(
		"120127", "QueueNotExist", codes.NotFound, http.StatusNotFound)
	// FailGetMembers failed to get members
	FailGetMembers = Factory.RegisterCode(
		"120128", "FailGetMembers", codes.Internal, http.StatusInternalServerError)
	// FailDeleteStorageQuota failed to delete storage quota
	FailDeleteStorageQuota = Factory.RegisterCode(
		"120129", "FailDeleteStorageQuota", codes.Internal, http.StatusInternalServerError)
)
