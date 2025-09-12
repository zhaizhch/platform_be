package api

import pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/authmanager"

type PlatformRole int

const (
	RoleUnspecified PlatformRole = iota
	PlatformRoleAdmin
	PlatformRoleAnalyst
	OrganizationRoleAdmin
	OrganizationRoleUser
	OrganizationRoleAnalyst
	ProjectRoleAdmin
	ProjectRoleUser
	ProjectRoleAnalyst
	QueueUser
	QueuePrivilegedUser
)

func (r PlatformRole) String() string {
	switch r {
	case PlatformRoleAdmin:
		return "Admin"
	case PlatformRoleAnalyst:
		return "PlatformReportingAnalyst"
	case OrganizationRoleAdmin:
		return "OrganizationAdmin"
	case OrganizationRoleUser:
		return "OrganizationNormalUser"
	case OrganizationRoleAnalyst:
		return "OrganizationReportingAnalyst"
	case ProjectRoleAdmin:
		return "ProjectAdmin"
	case ProjectRoleUser:
		return "ProjectNormalUser"
	case ProjectRoleAnalyst:
		return "ProjectReportingAnalyst"
	case QueueUser:
		return "QueueUser"
	case QueuePrivilegedUser:
		return "QueuePrivilegedUser"
	default:
		return "Unknown"
	}
}

// RoleIdMap the map to role's actual id in DB
// this data is updated during api server starting up stage
var RoleIdMap = map[PlatformRole]int64{
	PlatformRoleAdmin:       1,
	PlatformRoleAnalyst:     2,
	OrganizationRoleAdmin:   3,
	OrganizationRoleUser:    4,
	OrganizationRoleAnalyst: 5,
	ProjectRoleAdmin:        6,
	ProjectRoleUser:         7,
	ProjectRoleAnalyst:      8,
	QueueUser:               9,
	QueuePrivilegedUser:     10,
}

// RoleInfoMap the map to role's info, loaded by IAM service
// this data is generated during platform-center start-up stage and can ONLY be used in platform-center not controller
var RoleInfoMap = map[int64]*pb.RoleBasicInfo{}
