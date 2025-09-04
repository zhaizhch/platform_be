package api

import (
	"gitlab.bjuci.io/platform-be/internal/common/types"

	"gorm.io/datatypes"
)

// CreateTicketRequest 创建工单请求结构体，用于业务层和 service 层参数传递。
// ExtraInfo 为已序列化为 JSON 的字节数组
type CreateTicketRequest struct {
	Title          string         // 工单标题
	Description    *string        // 工单描述
	Type           string         // 工单类型（如 "DATA_IMPORT"）
	CreatorID      int64          // 创建人ID
	OrganizationID *types.UUID    // 组织ID，可选
	ProjectID      *types.UUID    // 项目ID，可选
	ExtraInfo      datatypes.JSON // 业务相关的额外信息，已序列化为 JSON
	Comment        *string        // 创建工单备注，可选
	RefTicketID    *string        // 引用的工单ID，用于复制创建工单，可选
}

// ListTicketsParams 列表查询入参（供 business/repo 使用）
type ListTicketsParams struct {
	types.Paging
	CreatorID      int64
	Scope          string
	Types          []string
	Statuses       []string
	Title          *string
	CreatedAtStart *string
	CreatedAtEnd   *string
	OrganizationID types.UUID
	ProjectIDs     []types.UUID
}

// ListTicketsResult 列表查询结果（业务层返回）
type ListTicketsResult struct {
	Tickets []*Ticket
	Total   int64
}
