package api

import pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/authmanager"

const (
	// AdminUsername is the username of the platform admin user
	AdminUsername = "admin"
	// ServiceTokenUserName is the username bind with service token
	ServiceTokenUserName = "service-user"
)

// BuildInUserIDMap map of build-in username to id
var BuildInUserIDMap = map[string]int64{
	AdminUsername:        1,
	ServiceTokenUserName: 2,
}

// PlatformRole is the role of the platform
type PlatformRole int

const (
	// RoleUnspecified is the unspecified role
	RoleUnspecified PlatformRole = iota
	// PlatformRoleAdmin is the admin role of the platform
	PlatformRoleAdmin
	// PlatformRoleAnalyst is the analyst role of the platform
	PlatformRoleAnalyst
	// OrganizationRoleAdmin is the admin role of the organization
	OrganizationRoleAdmin
	// OrganizationRoleUser is the user role of the organization
	OrganizationRoleUser
	// OrganizationRoleAnalyst is the analyst role of the organization
	OrganizationRoleAnalyst
	// ProjectRoleAdmin is the admin role of the project
	ProjectRoleAdmin
	// ProjectRoleUser is the user role of the project
	ProjectRoleUser
	// ProjectRoleAnalyst is the analyst role of the project
	ProjectRoleAnalyst
	// QueueUser is the user role of the queue
	QueueUser
	// QueuePrivilegedUser is the privileged user role of the queue
	QueuePrivilegedUser
	// PlatformRoleUser the platform user, default role of user
	PlatformRoleUser
)

func (r PlatformRole) String() string {
	switch r {
	case PlatformRoleAdmin:
		return "Admin"
	case PlatformRoleUser:
		return "User"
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

// RoleIDMap the map to role's actual id in DB
// this data is updated during api server starting up stage
var RoleIDMap = map[PlatformRole]int64{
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
	PlatformRoleUser:        11,
}

// RoleInfoMap the map to role's info, loaded by IAM service
// this data is generated during platform-center start-up stage and can ONLY be used in platform-center not controller
var RoleInfoMap = map[int64]*pb.RoleBasicInfo{}

// PlatformPermission enum type defined for permissions and can be used by other modules
type PlatformPermission int

const (
	// PermissionUnspecified zero placeholder
	PermissionUnspecified PlatformPermission = iota
	// PermissionViewUser permission to list and view users
	PermissionViewUser
	// PermissionCreateUser permission to create user on the platform
	PermissionCreateUser
	// PermissionModifyUser permission to modify other users
	PermissionModifyUser
	// PermissionDeleteUser permission to delete users
	PermissionDeleteUser
	// PermissionViewRole permission to view roles
	PermissionViewRole
	// PermissionManageUserRole permission to change users' roles on the platform
	PermissionManageUserRole

	// PermissionViewPlatform permission to view platform's data like quota and physical resources
	PermissionViewPlatform
	// PermissionModifyPlatform permission to modify platform's data like quota and physical resources
	PermissionModifyPlatform

	// PermissionViewSharedModel permission to view shared models
	PermissionViewSharedModel
	// PermissionCreateSharedModel permission to publish a model into shared scope
	PermissionCreateSharedModel
	// PermissionModifySharedModelMeta permission to modify shared model's metadata
	PermissionModifySharedModelMeta
	// PermissionDeleteSharedModel permission to delete a model from a shared scope
	PermissionDeleteSharedModel
	// PermissionViewUserModel permission to view other users' model in project scope
	PermissionViewUserModel
	// PermissionDeleteUserModel permission to delete other users' model in project scope
	PermissionDeleteUserModel

	// PermissionViewSharedDataset permission to view shared dataset
	PermissionViewSharedDataset
	// PermissionCreateSharedDataset permission to publish a dataset into shared scope
	PermissionCreateSharedDataset
	// PermissionModifySharedDatasetMeta permission to modify shared dataset's metadata
	PermissionModifySharedDatasetMeta
	// PermissionDeleteSharedDataset permission to delete a dataset from a shared scope
	PermissionDeleteSharedDataset
	// PermissionViewUserDataset permission to view other users' dataset in project scope
	PermissionViewUserDataset
	// PermissionDeleteUserDataset permission to delete other users' dataset in project scope
	PermissionDeleteUserDataset

	// PermissionViewSharedImage permission to view shared image
	PermissionViewSharedImage
	// PermissionCreateSharedImage permission to publish an image into shared scope
	PermissionCreateSharedImage
	// PermissionModifySharedImageMeta permission to modify shared image's metadata
	PermissionModifySharedImageMeta
	// PermissionDeleteSharedImage permission to delete an image from a shared scope
	PermissionDeleteSharedImage
	// PermissionViewUserImage permission to view other users' image in project scope
	PermissionViewUserImage
	// PermissionDeleteUserImage permission to delete other users' image in project scope
	PermissionDeleteUserImage

	// PermissionViewSharedInferenceService permission to view shared inference service
	PermissionViewSharedInferenceService
	// PermissionCreateSharedInferenceService permission to publish an inference service into shared scope
	PermissionCreateSharedInferenceService
	// PermissionModifySharedInferenceServiceMeta permission to modify shared inference service's metadata
	PermissionModifySharedInferenceServiceMeta
	// PermissionDeleteSharedInferenceService permission to delete an inference service from a shared scope
	PermissionDeleteSharedInferenceService

	// PermissionViewUserTask permission to view other users' tasks in project scope
	PermissionViewUserTask
	// PermissionOperateUserTask permission to operate (like stop) other users' tasks in project scope
	PermissionOperateUserTask
	// PermissionDeleteUserTask permission to delete other users' tasks in project scope
	PermissionDeleteUserTask

	// PermissionManageRuntime permission to manage runtime on platform
	PermissionManageRuntime
	// PermissionViewMember permission to view members
	PermissionViewMember
	// PermissionManageMember permission to manage members (add/remove/modify)
	PermissionManageMember

	// PermissionViewOrganizationMeta permission to view organization's metadata (do not include quota)
	PermissionViewOrganizationMeta
	// PermissionViewOrganization permission to view organization's info including quota
	PermissionViewOrganization
	// PermissionCreateOrganization permission to create an organization
	PermissionCreateOrganization
	// PermissionModifyOrganizationMeta permission to modify an organization (do not include quota)
	PermissionModifyOrganizationMeta
	// PermissionModifyOrganizationQuota permission to modify an organization's quota
	PermissionModifyOrganizationQuota
	// PermissionFreezeOrganization permission to freeze an organization
	PermissionFreezeOrganization
	// PermissionUnfreezeOrganization permission to unfreeze an organization
	PermissionUnfreezeOrganization
	// PermissionDeleteOrganization permission to delete an organization
	PermissionDeleteOrganization

	// PermissionViewProjectMeta permission to view project's metadata (do not include quota)
	PermissionViewProjectMeta
	// PermissionViewProject permission to view project's info including quota
	PermissionViewProject
	// PermissionCreateProject permission to create a project
	PermissionCreateProject
	// PermissionModifyProjectMeta permission to modify a project (do not include quota)
	PermissionModifyProjectMeta
	// PermissionFreezeProject permission to freeze a project
	PermissionFreezeProject
	// PermissionUnfreezeProject permission to unfreeze a project
	PermissionUnfreezeProject
	// PermissionDeleteProject permission to delete a project
	PermissionDeleteProject
	// PermissionModifyProjectQuota permission to modify a project's quota
	PermissionModifyProjectQuota

	// PermissionViewQueue permission to view queue
	PermissionViewQueue
	// PermissionCreateQueue permission to create a queue
	PermissionCreateQueue
	// PermissionModifyQueue permission to modify a queue
	PermissionModifyQueue
	// PermissionFreezeQueue permission to freeze a queue
	PermissionFreezeQueue
	// PermissionUnfreezeQueue permission to unfreeze a queue
	PermissionUnfreezeQueue
	// PermissionDeleteQueue permission to delete a queue
	PermissionDeleteQueue
	// PermissionModifyQueueQuota permission to modify a queue's quota
	PermissionModifyQueueQuota

	// PermissionUseQueueQuota permission to use a queue's mid-low quota
	PermissionUseQueueQuota
	// PermissionUseQueueHighPriorityQuota permission to use a queue's high-priority quota
	PermissionUseQueueHighPriorityQuota

	// PermissionViewAnalytics permission to view analytics
	PermissionViewAnalytics
	// PermissionProcessTicket permission to process tickets
	PermissionProcessTicket
	// PermissionViewMetrics permission to view metrics
	PermissionViewMetrics
)

// PermissionNameMap the map from PlatformPermission enum to its corresponded permission name
var PermissionNameMap = map[PlatformPermission]string{
	PermissionViewUser:                         "ViewUser",
	PermissionCreateUser:                       "CreateUser",
	PermissionModifyUser:                       "ModifyUser",
	PermissionDeleteUser:                       "DeleteUser",
	PermissionViewRole:                         "ViewRole",
	PermissionManageUserRole:                   "ManageUserRole",
	PermissionViewPlatform:                     "ViewPlatform",
	PermissionModifyPlatform:                   "ModifyPlatform",
	PermissionViewSharedModel:                  "ViewSharedModel",
	PermissionCreateSharedModel:                "CreateSharedModel",
	PermissionModifySharedModelMeta:            "ModifySharedModelMeta",
	PermissionDeleteSharedModel:                "DeleteSharedModel",
	PermissionViewUserModel:                    "ViewUserModel",
	PermissionDeleteUserModel:                  "DeleteUserModel",
	PermissionViewSharedDataset:                "ViewSharedDataset",
	PermissionCreateSharedDataset:              "CreateSharedDataset",
	PermissionModifySharedDatasetMeta:          "ModifySharedDatasetMeta",
	PermissionDeleteSharedDataset:              "DeleteSharedDataset",
	PermissionViewUserDataset:                  "ViewUserDataset",
	PermissionDeleteUserDataset:                "DeleteUserDataset",
	PermissionViewSharedImage:                  "ViewSharedImage",
	PermissionCreateSharedImage:                "CreateSharedImage",
	PermissionModifySharedImageMeta:            "ModifySharedImageMeta",
	PermissionDeleteSharedImage:                "DeleteSharedImage",
	PermissionViewUserImage:                    "ViewUserImage",
	PermissionDeleteUserImage:                  "DeleteUserImage",
	PermissionViewSharedInferenceService:       "ViewSharedInferenceService",
	PermissionCreateSharedInferenceService:     "CreateSharedInferenceService",
	PermissionModifySharedInferenceServiceMeta: "ModifySharedInferenceServiceMeta",
	PermissionDeleteSharedInferenceService:     "DeleteSharedInferenceService",
	PermissionViewUserTask:                     "ViewUserTask",
	PermissionOperateUserTask:                  "OperateUserTask",
	PermissionDeleteUserTask:                   "DeleteUserTask",
	PermissionManageRuntime:                    "ManageRuntime",
	PermissionViewMember:                       "ViewMember",
	PermissionManageMember:                     "ManageMember",
	PermissionViewOrganizationMeta:             "ViewOrganizationMeta",
	PermissionViewOrganization:                 "ViewOrganization",
	PermissionCreateOrganization:               "CreateOrganization",
	PermissionModifyOrganizationMeta:           "ModifyOrganizationMeta",
	PermissionModifyOrganizationQuota:          "ModifyOrganizationQuota",
	PermissionFreezeOrganization:               "FreezeOrganization",
	PermissionUnfreezeOrganization:             "UnfreezeOrganization",
	PermissionDeleteOrganization:               "DeleteOrganization",
	PermissionViewProjectMeta:                  "ViewProjectMeta",
	PermissionViewProject:                      "ViewProject",
	PermissionCreateProject:                    "CreateProject",
	PermissionModifyProjectMeta:                "ModifyProjectMeta",
	PermissionFreezeProject:                    "FreezeProject",
	PermissionUnfreezeProject:                  "UnfreezeProject",
	PermissionDeleteProject:                    "DeleteProject",
	PermissionModifyProjectQuota:               "ModifyProjectQuota",
	PermissionViewQueue:                        "ViewQueue",
	PermissionCreateQueue:                      "CreateQueue",
	PermissionModifyQueue:                      "ModifyQueue",
	PermissionFreezeQueue:                      "FreezeQueue",
	PermissionUnfreezeQueue:                    "UnfreezeQueue",
	PermissionDeleteQueue:                      "DeleteQueue",
	PermissionModifyQueueQuota:                 "ModifyQueueQuota",
	PermissionUseQueueQuota:                    "UseQueueQuota",
	PermissionUseQueueHighPriorityQuota:        "UseQueueHighPriorityQuota",
	PermissionViewAnalytics:                    "ViewAnalytics",
	PermissionProcessTicket:                    "ProcessTicket",
	PermissionViewMetrics:                      "ViewMetrics",
}

// String gets the enum PlatformPermission's permission name
func (r PlatformPermission) String() string {
	if name, exists := PermissionNameMap[r]; exists {
		return name
	}
	return ""
}

// GetPermissionFromID get PlatformPerssion of specified id
func GetPermissionFromID(id int64) PlatformPermission {
	for permission, pid := range PermissionIDMap {
		if id == pid {
			return permission
		}
	}

	return PermissionUnspecified
}

// PermissionIDMap the map to permission's actual id in DB
var PermissionIDMap = map[PlatformPermission]int64{}

// RolePermissionsMap the map of role id to permission id
var RolePermissionsMap = map[int64][]int64{}

// PermissionInfoMap the map of permission id to permission info
var PermissionInfoMap = map[int64]*pb.PermissionInfo{}
