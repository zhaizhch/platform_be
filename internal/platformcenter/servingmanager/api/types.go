package api

import "gitlab.bjuci.io/platform-be/internal/common/types"

// BaseQueryParams base parameters for querying items
type BaseQueryParams struct {
	// Filtering parameters
	Name           string
	OrganizationID types.UUID
	ProjectID      types.UUID
	CreatorID      int64
	States         []int

	// Paging parameters
	PageSize int
	PageNo   int

	// Ordering parameters
	Sort  string // 按照哪个字段排序，默认按created_at
	Order string // DESC, ASC，默认DESC
}

// ServingTaskQueryParams parameters for querying servingtask items
type ServingTaskQueryParams struct {
	BaseQueryParams
	QueueID         types.UUID
	AcceleratorType string
	MachineModel    string
	//TODO add more filter
}

// InferServiceQueryParams parameters for querying inferservice items
type InferServiceQueryParams struct {
	BaseQueryParams
	ServingID types.UUID
	ScopeType int
	ScopeID   string
	//TODO add more filter
}
