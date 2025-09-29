package api

import "gitlab.bjuci.io/platform-be/internal/common/types"

// RoleQuery used for role query
type RoleQuery struct {
	Paging types.Paging

	RoleName string
	RoleType string
}

// PermissionQuery used for permission query
type PermissionQuery struct {
	PermissionIDs  []int64
	PermissionName string
	RoleID         int64
}
