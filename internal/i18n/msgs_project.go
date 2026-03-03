package i18n

import "github.com/nicksnyder/go-i18n/v2/i18n"

// project manager error message
var (
	MandatoryParamNotSpecified = i18n.Message{
		ID:    "pm.mandatory.param.not.specified",
		Other: "mandatory parameter {{.param}} must be specified",
	}
	InvalidParams = i18n.Message{
		ID:    "pm.params.invalid",
		Other: "invalid parameters: {{.err}}",
	}
	InvalidParamValue = i18n.Message{
		ID:    "pm.param.value.invalid",
		Other: "invalid value for parameter {{.param}}",
	}
	InternalServerErr = i18n.Message{
		ID:    "pm.internal.server.err",
		Other: "internal server error",
	}
	ProjectDBOperationFail = i18n.Message{
		ID:    "pm.db.operation.fail",
		Other: "database operation failed: {{.err}}",
	}
	NonManagementModeDenied = i18n.Message{
		ID:    "pm.permission.denied.non-management.mode",
		Other: "operation not allowed in non-management mode",
	}
	PermissionsLackedForOperations = i18n.Message{
		ID:    "pm.user.permission.denied.for.operations",
		Other: "user {{.uid}} lacks permissions {{.names}} to perform this operation",
	}
	GetScopedUsersDenied = i18n.Message{
		ID:    "pm.get.scoped.users.denied",
		Other: "permission denied to retrieve scoped users",
	}
	GetPlatformStatisticsDenied = i18n.Message{
		ID:    "pm.get.platform.statistics.denied",
		Other: "permission denied to access platform-level organizational unit statistics",
	}
	FailCreateQueueInInactiveProject = i18n.Message{
		ID:    "pm.fail.create.queue",
		Other: "failed to create queue because project {{.id}} (or any of its ancestors) is inactive",
	}
	FailCreateProjectInInactiveOrganization = i18n.Message{
		ID:    "pm.organization.status.inactive",
		Other: "failed to create project because organization {{.id}} is inactive",
	}
	NoMemberInQueue = i18n.Message{
		ID:    "pm.no.member.in.queue",
		Other: "no member found in queue {{.id}}",
	}
	OneMemberAddedOnce = i18n.Message{
		ID:    "pm.one.member.added.once",
		Other: "only one member can be added at a time",
	}
	OneMemberUpdatedOnce = i18n.Message{
		ID:    "pm.one.member.updated.once",
		Other: "only one member can be updated at a time",
	}
	MemberWithInvalidRoles = i18n.Message{
		ID:    "pm.member.with.invalid.roles",
		Other: "member is added with invalid roles",
	}
	InvalidMemberID = i18n.Message{
		ID:    "pm.invalid.member.id",
		Other: "the requested member ID {{.id}} is invalid or does not exist",
	}
	MemberUpdatedAnalystDenied = i18n.Message{
		ID:    "pm.member.updated.analyst.denied",
		Other: "a member cannot be updated to analyst role while existing in underlying organizational units",
	}
	FailAddMembers = i18n.Message{
		ID: "pm.fail.add.members",
		Other: "failed to add members {{.ids}}: some members already exist or are inactive, " +
			"or cannot be added at this level due to its analyst role in parent-level organizational unit, " +
			"or still have kept storage",
	}
	FailAddMembersOnDBFail = i18n.Message{
		ID:    "pm.fail.add.members.on.db",
		Other: "failed to add members {{.ids}} due to database operation failure",
	}
	FailRemoveMembers = i18n.Message{
		ID:    "pm.fail.remove.members",
		Other: "failed to remove members {{.ids}}: some members do not exist or cannot be removed because they are owners of this or lower-level organizational units",
	}
	FailRemoveMembersOnDBFail = i18n.Message{
		ID:    "pm.fail.remove.members.on.db",
		Other: "failed to remove members {{.ids}} due to database operation failure",
	}
	OwnerNotExistInParent = i18n.Message{
		ID:    "pm.owner.not.exist.in.parent",
		Other: "the owner is not a member of the parent organizational unit",
	}
	OwnerRoleUpdateDenied = i18n.Message{
		ID:    "pm.owner.role.update.denied",
		Other: "the owner's role(s) cannot be updated",
	}
	NonEmptyOrgUnitIDRequired = i18n.Message{
		ID:    "pm.nonempty.org-unit.id.required",
		Other: "organization or project ID must be specified",
	}
	InvalidOrgUnitType = i18n.Message{
		ID:    "pm.invalid.org-unit.type",
		Other: "invalid organizational unit type: {{.type}}",
	}
	OrganizationNotFound = i18n.Message{
		ID:    "pm.organization.not.found",
		Other: "no organization found matching the query criteria",
	}
	ProjectNotFound = i18n.Message{
		ID:    "pm.project.not.found",
		Other: "no project found matching the query criteria",
	}
	QueueNotFound = i18n.Message{
		ID:    "pm.queue.not.found",
		Other: "no queue found matching the query criteria",
	}
	UnexpectedOrgUnitStatus = i18n.Message{
		ID:    "pm.unexpected.org-unit.status",
		Other: "organizational unit or its ancestor has unexpected status: {{.status}}",
	}
	InvalidUser = i18n.Message{
		ID:    "pm.invalid.user",
		Other: "user {{.uid}} is invalid",
	}
	QueryProjectMemberQuotaFail = i18n.Message{
		ID:    "pm.query.project.member.quota.fail",
		Other: "failed to query member quota in project {{.id}}",
	}
	DuplicatedOrganizationName = i18n.Message{
		ID:    "pm.duplicated.organization.name",
		Other: "an organization with the same name already exists",
	}
	DuplicatedProjectName = i18n.Message{
		ID:    "pm.duplicated.project.name",
		Other: "a project with the same name already exists in the organization",
	}
	DuplicatedQueueName = i18n.Message{
		ID:    "pm.duplicated.queue.name",
		Other: "a queue with the same name already exists in the project",
	}
	OrganizationCannotBeDeleted = i18n.Message{
		ID:    "pm.organization.cannot.be.deleted",
		Other: "organization does not exist or is with status that prevents deletion",
	}
	ProjectCannotBeDeleted = i18n.Message{
		ID:    "pm.project.cannot.be.deleted",
		Other: "project does not exist or is with status that prevents deletion",
	}
	QueueCannotBeDeleted = i18n.Message{
		ID:    "pm.queue.cannot.be.deleted",
		Other: "queue does not exist or is with status that prevents deletion",
	}
	OrganizationCannotBeFrozen = i18n.Message{
		ID:    "pm.organization.cannot.be.frozen",
		Other: "organization does not exist or is with status that prevents freezing",
	}
	ProjectCannotBeFrozen = i18n.Message{
		ID:    "pm.project.cannot.be.frozen",
		Other: "project does not exist or is with status that prevents freezing",
	}
	QueueCannotBeFrozen = i18n.Message{
		ID:    "pm.queue.cannot.be.frozen",
		Other: "queue does not exist or is with status that prevents freezing",
	}
	OrganizationCannotBeUnfrozen = i18n.Message{
		ID:    "pm.organization.cannot.be.unfrozen",
		Other: "organization does not exist or is with status that prevents unfreezing",
	}
	ProjectCannotBeUnfrozen = i18n.Message{
		ID:    "pm.project.cannot.be.unfrozen",
		Other: "project does not exist or is with status that prevents unfreezing",
	}
	QueueCannotBeUnfrozen = i18n.Message{
		ID:    "pm.queue.cannot.be.unfrozen",
		Other: "queue does not exist or is with status that prevents unfreezing",
	}
	NonEmptyOrganizationCannotBeDeleted = i18n.Message{
		ID:    "pm.nonempty.organization.cannot.be.deleted",
		Other: "organization containing projects cannot be deleted",
	}
	FailQueryJobsInProject = i18n.Message{
		ID:    "pm.fail.query.jobs.in.project",
		Other: "failed to query jobs in project: {{.err}}",
	}
	ProjectWithActiveJobsCannotBeDeleted = i18n.Message{
		ID:    "pm.project.with.active.jobs.cannot.be.deleted",
		Other: "project with active jobs cannot be deleted",
	}
	FailQueryJobsInQueue = i18n.Message{
		ID:    "pm.fail.query.jobs.in.queue",
		Other: "failed to query jobs in queue: {{.err}}",
	}
	QueueWithActiveJobsCannotBeDeleted = i18n.Message{
		ID:    "pm.queue.with.active.jobs.cannot.be.deleted",
		Other: "queue with active jobs cannot be deleted",
	}
	FailDeleteOrganizationStorageQuota = i18n.Message{
		ID:    "pm.fail.delete.organization.storage.quota",
		Other: "failed to delete storage quota of organization {{.id}}",
	}
	FailDeleteProjectStorageQuota = i18n.Message{
		ID:    "pm.fail.delete.project.storage.quota",
		Other: "failed to delete storage quota of project {{.id}}",
	}
	FailDeleteMemberStorageQuota = i18n.Message{
		ID:    "pm.fail.delete.member.storage.quota",
		Other: "failed to delete storage quota for member of {{.id}}",
	}
)
