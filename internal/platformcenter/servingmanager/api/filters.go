package api

import (
	"gitlab.bjuci.io/platform-be/internal/common/types"
)

// BaseQueryParams base parameters for querying items
type BaseQueryParams struct {
	types.Paging

	// Common Filtering parameters
	Name           string
	OrganizationID types.UUID
	ProjectID      types.UUID
	CreatorID      int64
	States         []ServingTaskState
}

// ServingTaskQueryParams parameters for querying servingtask items
type ServingTaskQueryParams struct {
	BaseQueryParams
	QueueID      types.UUID
	DeployMode   string
	MachineModel string
	// TODO add more filter
}

// ServingTaskPublishParams parameters for publishing servingtask
type ServingTaskPublishParams struct {
	Name           string
	Description    string
	ScopeType      types.OwnerType
	OrganizationID types.UUID
	ProjectID      types.UUID
	// OwnerID        int64 // not supported now
}

// InferServiceQueryParams parameters for querying inferservice items
type InferServiceQueryParams struct {
	BaseQueryParams

	ModelID             string // 不是UUID，而是served name
	ScopeType           int32
	ScopeID             string
	IncludeSubordinates bool
	// TODO add more filter
}

// InferServiceUpdateParams parameters for updating inferservice
type InferServiceUpdateParams struct {
	Name        string
	Description *string // 如果是nil, 说明不去更新描述
}

// BaseReportParams base parameters for reporting items
type BaseReportParams struct {
	OrgIDs  []types.UUID
	OrgAll  bool
	ProjIDs []types.UUID
	ProjAll bool
	OwnerID int64
}

// InferServiceReportParams parameters for reporting inferservice items
type InferServiceReportParams struct {
	BaseReportParams

	ScopeType types.OwnerType
}

// ServingTaskReportParams parameters for reporting servingtask items
type ServingTaskReportParams struct {
	BaseReportParams

	ScopeType types.OwnerType
	States    []ServingTaskState
}
