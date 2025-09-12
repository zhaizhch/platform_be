package api

import (
	"gitlab.bjuci.io/platform-be/internal/common/types"
)

type QueueInfo struct {
	Queue
	CreatorInfo
	OrganizationId   types.UUID
	OrganizationName string
	ProjectId        types.UUID
	ProjectName      string
}

type CreatorInfo struct {
	CreatorID          int64
	CreatorName        string
	CreatorDisplayName string
	CreatorEmail       string
	CreatorDeleted     bool
}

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

type SimplifiedOrgUnitInfo struct {
	ID       types.UUID
	Name     string
	Status   string
	ParentID types.UUID
	OwnerID  int64
}

// SimplifiedUserInfo simplified user info
type SimplifiedUserInfo struct {
	ID          int64
	Username    string
	DisplayName string
	Email       string
	Deleted     bool
}

// MemberInfo member info with role ids
type MemberInfo struct {
	SimplifiedUserInfo
	Status  string
	RoleIDs []int64
}

// MemberInfoRaw member info with role ids, used for scan DB query result
type MemberInfoRaw struct {
	SimplifiedUserInfo
	Status     string
	RoleIDsStr string `gorm:"column:role_ids_str"`
}
