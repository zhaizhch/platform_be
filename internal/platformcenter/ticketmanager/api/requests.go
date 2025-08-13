package api

import (
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gorm.io/datatypes"
)

// 创建工单请求结构体
// 用于业务层和 service 层参数传递
// ExtraInfo 为已序列化的 JSON 字节数组
type CreateTicketRequest struct {
	Title          string         // 工单标题
	Description    *string        // 工单描述
	Type           string         // 工单类型（如 "DATA_IMPORT"）
	CreatorID      int64          // 创建人ID
	OrganizationID *types.UUID    // 组织ID，可选
	ProjectID      *types.UUID    // 项目ID，可选
	ExtraInfo      datatypes.JSON // 业务相关的额外信息，已序列化为 JSON
	Comment        *string        // 创建工单备注，可选
}
