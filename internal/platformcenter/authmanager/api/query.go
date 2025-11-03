package api

import "gitlab.bjuci.io/platform-be/internal/common/types"

// RoleQuery used for role query
type RoleQuery struct {
	Paging types.Paging

	RoleName        string
	RoleType        string
	RoleID          int64
	ListPermissions bool
}

// PermissionQuery used for permission query
type PermissionQuery struct {
	PermissionIDs  []int64
	PermissionName string
	RoleID         int64
}

// UserQuery used for user query
type UserQuery struct {
	Paging   *types.Paging
	UserName string
	Userids  []int64
}
