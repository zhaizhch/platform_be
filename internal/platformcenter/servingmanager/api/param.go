package api

import (
	"fmt"
	"strings"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	pbjm "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/jobmanager"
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
	// 精确匹配多个 task_type 值（范围编码）
	TaskTypes []ServingTaskType
	// 按大类过滤: "inference"=1xx大类, "app"=3xx大类, ""=不过滤
	TaskTypeFamily string

	// 当前的查询范围（平台，组织或项目）
	ScopeType types.OwnerType
	// 普通用户因为增加了用户过滤，所以为了简化可以不需要设置此参数
	VisibleProjects []types.UUID
}

// ServingTaskRecoverQuery parameters for recovery-time queries
// Use OnlyWithJobID to fetch tasks that already have JobID set.
// Provide IDs to batch fetch specific tasks regardless of JobID.
type ServingTaskRecoverQuery struct {
	OnlyWithJobID bool
	IDs           []types.UUID
}

// DebugString returns a human-readable string for logging. Only non-empty fields are included.
func (p *ServingTaskQueryParams) DebugString() string {
	var b strings.Builder
	// paging is always helpful to print
	fmt.Fprintf(&b, "  - paging: page=%d, pageSize=%d\n", p.Paging.Page, p.Paging.PageSize)

	if p.Name != "" {
		fmt.Fprintf(&b, "  - name filter: %s\n", p.Name)
	}

	// scope info
	if p.ScopeType != 0 || !p.OrganizationID.IsEmpty() || !p.ProjectID.IsEmpty() {
		fmt.Fprintf(&b, "  - scope: type=%d, orgID=%s, projID=%s\n", p.ScopeType, p.OrganizationID, p.ProjectID)
	}

	if p.CreatorID > 0 {
		fmt.Fprintf(&b, "  - creatorID: %d\n", p.CreatorID)
	}

	if len(p.States) > 0 {
		fmt.Fprintf(&b, "  - states: %v\n", p.States)
	}
	if len(p.DeployModes) > 0 {
		fmt.Fprintf(&b, "  - deployModes: %v\n", p.DeployModes)
	}
	if len(p.HealthStatuses) > 0 {
		fmt.Fprintf(&b, "  - healthStatuses: %v\n", p.HealthStatuses)
	}
	if len(p.Priorities) > 0 {
		fmt.Fprintf(&b, "  - priorities: %v\n", p.Priorities)
	}

	if !p.QueueID.IsEmpty() {
		fmt.Fprintf(&b, "  - queueID: %s\n", p.QueueID)
	}
	if len(p.VisibleProjects) > 0 {
		fmt.Fprintf(&b, "  - visibleProjects: %v\n", p.VisibleProjects)
	}

	return strings.TrimRight(b.String(), "\n")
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
	ModelTypes     []types.ModelType     // 模型类型

	IncludeAncestorShared bool            // 仅用于项目级别，同时返回组织和平台共享
	ScopeType             types.OwnerType // 当前的查询范围（平台，组织或项目）
	// 下面是根据当前查询范围，并通过项目管理获取的实际有访问权限的组织和项目
	VisibleOrgs     []types.UUID
	VisibleProjects []types.UUID
	Protocol        string // 协议类型: "openai" | "custom"
}

// DebugString returns a human-readable string for logging. Only non-empty fields are included.
func (p *InferServiceQueryParams) DebugString() string {
	var b strings.Builder
	// paging is always helpful to print
	fmt.Fprintf(&b, "  - paging: page=%d, pageSize=%d\n", p.Paging.Page, p.Paging.PageSize)

	if p.Name != "" {
		fmt.Fprintf(&b, "  - name filter: %s\n", p.Name)
	}

	// scope info
	if p.ScopeType != 0 || !p.OrganizationID.IsEmpty() || !p.ProjectID.IsEmpty() {
		fmt.Fprintf(&b, "  - scope: type=%d, orgID=%s, projID=%s\n", p.ScopeType, p.OrganizationID, p.ProjectID)
	}

	if p.CreatorID > 0 {
		fmt.Fprintf(&b, "  - creatorID: %d\n", p.CreatorID)
	}

	if p.IncludeAncestorShared {
		fmt.Fprintf(&b, "  - includeAncestorShared: %v\n", p.IncludeAncestorShared)
	}

	if len(p.States) > 0 {
		fmt.Fprintf(&b, "  - states: %v\n", p.States)
	}

	if len(p.OwnerTypes) > 0 {
		fmt.Fprintf(&b, "  - ownerTypes: %v\n", p.OwnerTypes)
	}

	if len(p.ModelTypes) > 0 {
		fmt.Fprintf(&b, "  - modelTypes: %v\n", p.ModelTypes)
	}

	if len(p.HealthStatuses) > 0 {
		fmt.Fprintf(&b, "  - healthStatuses: %v\n", p.HealthStatuses)
	}

	if p.ModelID != "" {
		fmt.Fprintf(&b, "  - modelID: %s\n", p.ModelID)
	}

	if len(p.VisibleOrgs) > 0 {
		fmt.Fprintf(&b, "  - visibleOrgs: %v\n", p.VisibleOrgs)
	}

	if p.Protocol != "" {
		fmt.Fprintf(&b, "  - protocol: %s\n", p.Protocol)
	}

	if len(p.VisibleProjects) > 0 {
		fmt.Fprintf(&b, "  - visibleProjects: %v\n", p.VisibleProjects)
	}

	return strings.TrimRight(b.String(), "\n")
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

	ScopeType      types.OwnerType
	ProjectID      types.UUID
	OrganizationID types.UUID
}

// ServingTaskReportParams parameters for reporting servingtask items
type ServingTaskReportParams struct {
	BaseReportParams

	ScopeType      types.OwnerType
	States         []ServingTaskState
	TaskTypeFamily string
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

// DebugString returns a human-readable string for logging. Only non-empty fields are included.
func (p *InferServiceReportParams) DebugString() string {
	var b strings.Builder

	// scope info
	if p.ScopeType != 0 || !p.OrganizationID.IsEmpty() || !p.ProjectID.IsEmpty() {
		fmt.Fprintf(&b, "  - scope: type=%d, orgID=%s, projID=%s\n", p.ScopeType, p.OrganizationID, p.ProjectID)
	}

	if p.OwnerID != 0 {
		fmt.Fprintf(&b, "  - ownerID: %d\n", p.OwnerID)
	}

	if p.OrgAll {
		fmt.Fprintf(&b, "  - orgAll: true\n")
	}
	if len(p.VisibleOrgs) > 0 {
		fmt.Fprintf(&b, "  - visibleOrgs: %v\n", p.VisibleOrgs)
	}

	if p.ProjAll {
		fmt.Fprintf(&b, "  - projAll: true\n")
	}
	if len(p.VisibleProjects) > 0 {
		fmt.Fprintf(&b, "  - visibleProjects: %v\n", p.VisibleProjects)
	}

	return strings.TrimRight(b.String(), "\n")
}

// PostProcessTaskStateChangeParams 任务状态变更后置处理参数
type PostProcessTaskStateChangeParams struct {
	TaskID    types.UUID
	JobID     string
	State     ServingTaskState     // 新的任务状态
	Ongoing   ServingOngoingStatus // 新的进行中状态
	JobStatus *pbjm.JobStatus
}
