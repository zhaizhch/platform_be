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
}

// ServingTaskQueryParams parameters for querying servingtask items
type ServingTaskQueryParams struct {
	BaseQueryParams
	QueueID        types.UUID
	States         []ServingTaskState
	DeployModes    []ServingDeployMode
	HealthStatuses []ServingHealthStatus
	Priorities     []string

	// 当前的查询范围（平台，组织或项目）
	ScopeType types.OwnerType
	// 普通用户因为增加了用户过滤，所以为了简化可以不需要设置此参数
	VisibleProjects []types.UUID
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

	OwnerTypes     []types.OwnerType     // 归属类型（平台，组织或项目）
	States         []InferServiceState   // 状态
	HealthStatuses []ServingHealthStatus // 健康状态
	ModelID        string                // 模型ID（不是UUID，而是served name）

	IncludeAncestorShared bool            // 仅用于项目级别，同时返回组织和平台共享
	ScopeType             types.OwnerType // 当前的查询范围（平台，组织或项目）
	// 下面是根据当前查询范围，并通过项目管理获取的实际有访问权限的组织和项目
	VisibleOrgs     []types.UUID
	VisibleProjects []types.UUID
}

// InferServiceUpdateParams parameters for updating inferservice
type InferServiceUpdateParams struct {
	Name        string
	Description *string // 如果是nil, 说明不去更新描述
}

// BaseReportParams base parameters for reporting items
type BaseReportParams struct {
	OrgAll          bool
	VisibleOrgs     []types.UUID
	ProjAll         bool
	VisibleProjects []types.UUID
	OwnerID         int64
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

// VisibilityParams 可见性参数接口，用于统一处理不同参数类型的可见性逻辑
type VisibilityParams interface {
	GetScopeType() types.OwnerType
	GetVisibleOrgs() []types.UUID
	GetVisibleProjects() []types.UUID
	GetOwnerID() int64
	GetProjectID() types.UUID
}

// GetScopeType 实现 VisibilityParams 接口
func (p *InferServiceQueryParams) GetScopeType() types.OwnerType {
	return p.ScopeType
}

// GetVisibleOrgs 实现 VisibilityParams 接口
func (p *InferServiceQueryParams) GetVisibleOrgs() []types.UUID {
	return p.VisibleOrgs
}

// GetVisibleProjects 实现 VisibilityParams 接口
func (p *InferServiceQueryParams) GetVisibleProjects() []types.UUID {
	return p.VisibleProjects
}

// GetOwnerID 实现 VisibilityParams 接口
func (p *InferServiceQueryParams) GetOwnerID() int64 {
	return p.CreatorID
}

// GetProjectID 实现 VisibilityParams 接口
func (p *InferServiceQueryParams) GetProjectID() types.UUID {
	return p.ProjectID
}

// GetScopeType 实现 VisibilityParams 接口
func (p *InferServiceReportParams) GetScopeType() types.OwnerType {
	return p.ScopeType
}

// GetVisibleOrgs 实现 VisibilityParams 接口
func (p *InferServiceReportParams) GetVisibleOrgs() []types.UUID {
	return p.VisibleOrgs
}

// GetVisibleProjects 实现 VisibilityParams 接口
func (p *InferServiceReportParams) GetVisibleProjects() []types.UUID {
	return p.VisibleProjects
}

// GetOwnerID 实现 VisibilityParams 接口
func (p *InferServiceReportParams) GetOwnerID() int64 {
	return p.OwnerID
}

// GetProjectID 实现 VisibilityParams 接口
func (p *InferServiceReportParams) GetProjectID() types.UUID {
	return types.UUID{} // ReportParams 没有 ProjectID
}
