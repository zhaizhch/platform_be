package api

import (
	"gitlab.bjuci.io/platform-be/internal/common/types"
)

// Organization 对应组织表
type Organization struct {
	types.BaseModel

	Name                string `gorm:"type:varchar(255);not null" json:"name"`
	Creator             int64  `gorm:"type:bigint;not null" json:"creator"`
	Owner               int64  `gorm:"type:bigint;not null" json:"owner"`
	KeepStorageOnDelete bool   `gorm:"type:boolean;not null;default:false" json:"keepStorageOnDelete"`
	Description         string `gorm:"type:text" json:"description,omitempty"`
	Status              string `gorm:"type:varchar(63);not null" json:"status"`
}

func (*Organization) TableName() string {
	return "organizations"
}

// Project 对应项目表
type Project struct {
	types.BaseModel

	Name                string `gorm:"type:varchar(255);not null" json:"name"`
	Creator             int64  `gorm:"type:bigint;not null" json:"creator"`
	Owner               int64  `gorm:"type:bigint;not null" json:"owner"`
	KeepStorageOnDelete bool   `gorm:"type:boolean;not null;default:false" json:"keepStorageOnDelete"`
	Description         string `gorm:"type:text" json:"description,omitempty"`
	Status              string `gorm:"type:varchar(63);not null" json:"status"`
}

func (*Project) TableName() string {
	return "projects"
}

// Queue 对应队列表
type Queue struct {
	types.BaseModel

	Name        string `gorm:"type:varchar(255);not null" json:"name"`
	Creator     int64  `gorm:"type:bigint;not null" json:"creator"`
	Description string `gorm:"type:text" json:"description,omitempty"`
	Status      string `gorm:"type:varchar(63);not null" json:"status"`
}

func (*Queue) TableName() string {
	return "queues"
}

// OrganizationProject 对应组织项目关系表
type OrganizationProject struct {
	types.BaseModel

	OrganizationID types.UUID `gorm:"type:uuid;not null" json:"organizationId"`
	ProjectID      types.UUID `gorm:"type:uuid;not null" json:"projectId"`
}

func (*OrganizationProject) TableName() string {
	return "organization_projects"
}

// ProjectQueue 对应项目队列关系表
type ProjectQueue struct {
	types.BaseModel

	ProjectID types.UUID `gorm:"type:uuid;not null" json:"projectId"`
	QueueID   types.UUID `gorm:"type:uuid;not null" json:"queueId"`
}

func (*ProjectQueue) TableName() string {
	return "project_queues"
}

// UserPeerRelation 对应用户与所在组织/项目/队列关系表
type UserPeerRelation struct {
	types.BaseModel

	UserID              int64      `gorm:"not null" json:"userId"`
	PeerType            string     `gorm:"type:varchar(127);not null" json:"peerType"`
	PeerID              types.UUID `gorm:"type:uuid;not null" json:"peerId"`
	Status              string     `gorm:"type:varchar(63);not null" json:"status"`
	KeepStorageOnDelete bool       `gorm:"type:boolean;not null;default:false" json:"keepStorageOnDelete"`
}

func (*UserPeerRelation) TableName() string {
	return "user_peer_relations"
}

// UserRelationRoles 对应用户在关系中的角色表
type UserRelationRoles struct {
	types.BaseModel

	UserPeerRelationID types.UUID `gorm:"type:uuid;not null" json:"userPeerRelationId"`
	RoleId             int64      `gorm:"not null" json:"roleId"`
}

func (*UserRelationRoles) TableName() string {
	return "user_relation_roles"
}
