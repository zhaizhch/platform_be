package api

import "gitlab.bjuci.io/platform-be/internal/common/types"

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
	ProjectId string
}
