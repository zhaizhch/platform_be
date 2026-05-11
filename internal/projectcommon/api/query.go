package api

import (
	"gitlab.bjuci.io/platform-be/internal/common/types"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/projectmanager"
)

// CommonQueryParam query params used by organization/project/queue query
type CommonQueryParam struct {
	IDs    []types.UUID
	Name   string
	Status []string
}

// OrganizationQuery query used by organization query
type OrganizationQuery struct {
	types.Paging
	CommonQueryParam
}

// ProjectQuery query used by project query
type ProjectQuery struct {
	types.Paging
	CommonQueryParam

	// query projects with organization id
	OrganizationID types.UUID
}

// QueueQuery query struct used by queue query
type QueueQuery struct {
	types.Paging
	CommonQueryParam

	// query queues with project id
	ProjectID types.UUID
}

// GetCommonQueryParam generate common query param for organization/project query based on request
func GetCommonQueryParam(request *pb.GetOrgUnitListRequest) CommonQueryParam {
	if request != nil {
		param := CommonQueryParam{
			IDs:    []types.UUID{},
			Name:   request.Name,
			Status: request.Status,
		}
		if request.OrgUnitId != "" {
			param.IDs = []types.UUID{types.MustParseUUID(request.OrgUnitId)}
		}
		return param
	}

	return CommonQueryParam{}
}

// MemberQuery used to query members in organization / project / queue
type MemberQuery struct {
	types.Paging
	UserID   int64
	UserName string
}

// UserInOrgUnitQuery used to query user's org-units filtered by roles / parents
type UserInOrgUnitQuery struct {
	types.Paging
	UserAsRoles []int64
	Parents     []types.UUID
	OrgUnitID   types.UUID
}

// UserRecentJoinedProjectsQuery lists projects the user belongs to, ordered by membership time.
type UserRecentJoinedProjectsQuery struct {
	types.Paging
}

// QueryMemberRelationParam the query params for member relation query
type QueryMemberRelationParam struct {
	types.Paging
	Status              string
	KeepStorageOnDelete bool
	MemberDeleted       bool
	PeerIDs             []types.UUID
	UserIDs             []int64
}

// QueryOrgUnitsParam the query params for org-units query
type QueryOrgUnitsParam struct {
	types.Paging
	IDs                 []types.UUID
	Name                string
	Status              string
	KeepStorageOnDelete bool
	Deleted             bool
	OwnerIDs            []int64
}
