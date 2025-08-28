package codes

import (
	"net/http"

	"google.golang.org/grpc/codes"
)

var (
	/* project related error codes */

	// FailOnDBOperations failed on DB operations
	FailOnDBOperations = Factory.RegisterCode("120101", "FailOnDBOperations", codes.Internal, http.StatusInternalServerError)
	// FailGetOrganizations failed to get organizations
	FailGetOrganizations = Factory.RegisterCode("120102", "FailGetOrganizations", codes.InvalidArgument, http.StatusBadRequest)
	// OrganizationNotExist specified organization does not exist
	OrganizationNotExist = Factory.RegisterCode("120103", "OrganizationNotExist", codes.NotFound, http.StatusNotFound)
	// FailGetProjects failed to get projects
	FailGetProjects = Factory.RegisterCode("120104", "FailGetProjects", codes.InvalidArgument, http.StatusBadRequest)
	// ProjectNotExist specified project does not exist
	ProjectNotExist = Factory.RegisterCode("120105", "ProjectNotExist", codes.NotFound, http.StatusNotFound)
)
