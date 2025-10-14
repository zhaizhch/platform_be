package api

import (
	"gitlab.bjuci.io/platform-be/internal/common/types"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/projectmanager"
)

// CommonQueryParam query params used by organization/project/queue query
type CommonQueryParam struct {
	Id     types.UUID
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
	OrganizationId types.UUID
}

type QueueQuery struct {
	types.Paging
	CommonQueryParam

	// query queues with project id
	ProjectId types.UUID
}

// GetCommonQueryParam generate common query param for organization/project query based on request
func GetCommonQueryParam(request *pb.GetOrgUnitListRequest) CommonQueryParam {
	if request != nil {
		param := CommonQueryParam{
			Id:     types.MustParseUUIDContainEmptyStr(request.OrgUnitId),
			Name:   request.Name,
			Status: request.Status,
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
}
