package api

import (
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/projectmanager"
)

type PageOrderQueryParam struct {
	// paging query params
	PageSize int
	PageNo   int

	// order params
	Sort  string
	Order string
}

// CommonQueryParam query params used by organization/project/queue query
type CommonQueryParam struct {
	Id     types.UUID
	Name   string
	Status []string
}

// OrganizationQuery query used by organization query
type OrganizationQuery struct {
	PageOrderQueryParam
	CommonQueryParam
}

// ProjectQuery query used by project query
type ProjectQuery struct {
	PageOrderQueryParam
	CommonQueryParam

	//query projects with organization id
	OrganizationId types.UUID
}

type QueueQuery struct {
	PageOrderQueryParam
	CommonQueryParam

	//query queues with project id
	ProjectId types.UUID
}

// GetPageOrderQuery convert paging in header to PageOrderQueryParam
func GetPageOrderQuery(request *common.PagingRequest) PageOrderQueryParam {
	if request != nil {
		return PageOrderQueryParam{
			PageSize: int(request.PageSize),
			PageNo:   int(request.Page),
			Sort:     request.Sort,
			Order:    request.Order,
		}
	}

	return PageOrderQueryParam{}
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
