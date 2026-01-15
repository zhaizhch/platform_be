// Package api the apis and structs to interact with db layer
package api

import (
	"gitlab.bjuci.io/platform-be/internal/common/types"
)

// Organization 对应组织表
type Organization struct {
	types.BaseModel

	Name                string `gorm:"type:varchar(255);unique;not null"   json:"name"`
	Creator             int64  `gorm:"type:bigint;not null"                json:"creator"`
	Owner               int64  `gorm:"type:bigint;not null"                json:"owner"`
	KeepStorageOnDelete bool   `gorm:"type:boolean;not null;default:false" json:"keepStorageOnDelete"`
	Description         string `gorm:"type:text"                           json:"description,omitempty"`
	Status              string `gorm:"type:varchar(63);not null"           json:"status"`
}

// TableName API
func (*Organization) TableName() string {
	return "organizations"
}

// Project 对应项目表
type Project struct {
	types.BaseModel

	Name                string     `gorm:"type:varchar(255);not null"          json:"name"`
	Creator             int64      `gorm:"type:bigint;not null"                json:"creator"`
	Owner               int64      `gorm:"type:bigint;not null"                json:"owner"`
	KeepStorageOnDelete bool       `gorm:"type:boolean;not null;default:false" json:"keepStorageOnDelete"`
	Description         string     `gorm:"type:text"                           json:"description,omitempty"`
	Status              string     `gorm:"type:varchar(63);not null"           json:"status"`
	OrganizationID      types.UUID `gorm:"type:uuid;not null"                  json:"organizationId"`
}

// TableName API
func (*Project) TableName() string {
	return "projects"
}

// Queue 对应队列表
type Queue struct {
	types.BaseModel

	Name        string     `gorm:"type:varchar(255);not null" json:"name"`
	Creator     int64      `gorm:"type:bigint;not null"       json:"creator"`
	Description string     `gorm:"type:text"                  json:"description,omitempty"`
	Status      string     `gorm:"type:varchar(63);not null"  json:"status"`
	ProjectID   types.UUID `gorm:"type:uuid;not null"         json:"projectId"`
}

// TableName API
func (*Queue) TableName() string {
	return "queues"
}

// UserPeerRelation 对应用户与所在组织/项目/队列关系表
type UserPeerRelation struct {
	types.BaseModel

	UserID              int64      `gorm:"uniqueIndex:idx_user_peer_unique;not null"                   json:"userId"`
	PeerType            string     `gorm:"type:varchar(127);uniqueIndex:idx_user_peer_unique;not null" json:"peerType"`
	PeerID              types.UUID `gorm:"type:uuid;uniqueIndex:idx_user_peer_unique;not null"         json:"peerId"`
	Status              string     `gorm:"type:varchar(63);not null"                                   json:"status"`
	KeepStorageOnDelete bool       `gorm:"type:boolean;not null;default:false"                         json:"keepStorageOnDelete"`
}

// TableName API
func (*UserPeerRelation) TableName() string {
	return "user_peer_relations"
}

// UserRelationRoles 对应用户在关系中的角色表
type UserRelationRoles struct {
	types.BaseModel

	UserPeerRelationID types.UUID `gorm:"type:uuid;uniqueIndex:idx_user_peer_role_unique;not null" json:"userPeerRelationId"`
	RoleID             int64      `gorm:"uniqueIndex:idx_user_peer_role_unique;not null"           json:"roleId"`
}

// TableName API
func (*UserRelationRoles) TableName() string {
	return "user_relation_roles"
}

const (
	// OrgUnitTypeOrganizations the "organizations" in URL
	OrgUnitTypeOrganizations = "organizations"
	// OrgUnitTypeProjects the "projects" in REST URL
	OrgUnitTypeProjects = "projects"
	// OrgUnitTypeQueues the "queues" in REST URL
	OrgUnitTypeQueues = "queues"
)
