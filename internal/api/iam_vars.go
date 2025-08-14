package api

type PlatformRole int

const (
	RoleUnspecified PlatformRole = iota
	PLATFORM_ROLE_ADMIN
	PLATFORM_ROLE_REPORTER
	ORGANIZATION_ROLE_ADMIN
	ORGANIZATION_ROLE_USER
	ORGANIZATION_ROLE_REPORTER
	PROJECT_ROLE_ADMIN
	PROJECT_ROLE_USER
	PROJECT_ROLE_REPORTER
)

func (r PlatformRole) String() string {
	switch r {
	case PLATFORM_ROLE_ADMIN:
		return "Admin"
	case PLATFORM_ROLE_REPORTER:
		return "Reporter"
	case ORGANIZATION_ROLE_ADMIN:
		return "OrganizationAdmin"
	case ORGANIZATION_ROLE_USER:
		return "OrganizationUser"
	case ORGANIZATION_ROLE_REPORTER:
		return "OrganizationReporter"
	case PROJECT_ROLE_ADMIN:
		return "ProjectAdmin"
	case PROJECT_ROLE_USER:
		return "ProjectUser"
	case PROJECT_ROLE_REPORTER:
		return "ProjectReporter"
	default:
		return "Unknown"
	}
}

// TODO lxj - replace with values read from DB
var RoleIdMap = map[PlatformRole]int64{
	PLATFORM_ROLE_ADMIN:        1,
	PLATFORM_ROLE_REPORTER:     2,
	ORGANIZATION_ROLE_ADMIN:    3,
	ORGANIZATION_ROLE_USER:     4,
	ORGANIZATION_ROLE_REPORTER: 5,
	PROJECT_ROLE_ADMIN:         6,
	PROJECT_ROLE_USER:          7,
	PROJECT_ROLE_REPORTER:      8,
}
