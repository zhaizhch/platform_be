package api

// UserDetailResponse user info with role ids
type UserDetailResponse struct {
	UserBasicInfo User
	UserRoleIDs   []int64
}

// RoleSimplifiedInfo simplified role info
type RoleSimplifiedInfo struct {
	RoleID          int64
	RoleName        string
	RoleDisplayName string
}
