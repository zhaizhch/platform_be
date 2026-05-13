package api

import (
	"time"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
)

// QueueInfo queue's info with creator, project and organization basic info
type QueueInfo struct {
	Queue
	CreatorInfo
	OrganizationID   types.UUID
	OrganizationName string
	ProjectID        types.UUID
	ProjectName      string
}

// CreatorInfo creator user's basic info
type CreatorInfo struct {
	CreatorID          int64
	CreatorName        string
	CreatorDisplayName string
	CreatorEmail       string
	CreatorDeleted     bool
}

// OwnerInfo owner user's basic info
type OwnerInfo struct {
	OwnerID          int64
	OwnerName        string
	OwnerDisplayName string
	OwnerEmail       string
}

// OrganizationInfo organization info returned from DB query, including the creator and owner info
type OrganizationInfo struct {
	Organization
	CreatorInfo
	OwnerInfo
}

// ProjectInfo project info returned from DB query, including the creator and owner info
type ProjectInfo struct {
	Project
	CreatorInfo
	OwnerInfo
}

// SimplifiedOrgUnitInfo the simplified org-unit info
type SimplifiedOrgUnitInfo struct {
	ID       types.UUID
	Name     string
	Status   string
	ParentID types.UUID
	OwnerID  int64
}

// MemberInfo member info with role ids
type MemberInfo struct {
	api.SimplifiedUserInfo
	Status  string
	RoleIDs []int64
}

// MemberInfoRaw member info with role ids, used for scan DB query result
type MemberInfoRaw struct {
	api.SimplifiedUserInfo
	Status     string
	RoleIDsStr string `gorm:"column:role_ids_str"`
}

// UserQueue queue info and user's role ids
type UserQueue struct {
	Queue
	RoleIDs []int64
}

// UserProject project info and user's role ids
type UserProject struct {
	Project
	RoleIDs []int64
}

// UserRecentJoinedProject is a project the user belongs to with membership join time.
type UserRecentJoinedProject struct {
	Project
	JoinedAt time.Time `gorm:"column:joined_at"`
}

// UserOrganization organization info and user's role ids
type UserOrganization struct {
	Organization
	RoleIDs []int64
}
