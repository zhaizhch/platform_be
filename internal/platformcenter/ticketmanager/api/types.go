package api

import "gitlab.bjuci.io/platform-be/internal/common/types"

// TicketType represents the type of ticket
type TicketType string

// Ticket type constants
const (
	TicketTypeDataImport  TicketType = "DATA_IMPORT"  // 数据导入工单
	TicketTypeModelImport TicketType = "MODEL_IMPORT" // 模型导入工单
)

// String returns the string representation of the ticket type
func (tt TicketType) String() string {
	return string(tt)
}

// IsValid returns true if the ticket type is valid
func (tt TicketType) IsValid() bool {
	switch tt {
	case TicketTypeDataImport, TicketTypeModelImport:
		return true
	default:
		return false
	}
}

// RequiresVersionID returns true if the ticket type requires version ID validation
func (tt TicketType) RequiresVersionID() bool {
	switch tt {
	case TicketTypeDataImport, TicketTypeModelImport:
		return true
	default:
		return false
	}
}

// FromStringTicketType converts string to TicketType
func FromStringTicketType(s string) TicketType {
	return TicketType(s)
}

// TicketStatus represents the status of a ticket
type TicketStatus string

// Ticket status constants
const (
	TicketStatusToBeProcessed TicketStatus = "TO_BE_PROCESSED"
	TicketStatusProcessing    TicketStatus = "PROCESSING"
	TicketStatusToBeAccepted  TicketStatus = "TO_BE_ACCEPTED"
	TicketStatusClose         TicketStatus = "CLOSE"
	TicketStatusRejected      TicketStatus = "REJECTED"
	TicketStatusCanceled      TicketStatus = "CANCELED"
)

// IsFinal returns true if the ticket status is a final status
func (ts TicketStatus) IsFinal() bool {
	switch ts {
	case TicketStatusClose, TicketStatusRejected, TicketStatusCanceled:
		return true
	default:
		return false
	}
}

// String returns the string representation of the ticket status
func (ts TicketStatus) String() string {
	return string(ts)
}

// IsValid returns true if the ticket status is valid
func (ts TicketStatus) IsValid() bool {
	switch ts {
	case TicketStatusToBeProcessed, TicketStatusProcessing, TicketStatusToBeAccepted,
		TicketStatusClose, TicketStatusRejected, TicketStatusCanceled:
		return true
	default:
		return false
	}
}

// FromStringTicketStatus converts string to TicketStatus
func FromStringTicketStatus(s string) TicketStatus {
	return TicketStatus(s)
}

// TicketAction represents the action that can be performed on a ticket
type TicketAction string

// Ticket action constants
const (
	TicketActionAccept         TicketAction = "ACCEPT"          // 管理员接单
	TicketActionCancel         TicketAction = "CANCEL"          // 用户撤销
	TicketActionReject         TicketAction = "REJECT"          // 管理员拒绝
	TicketActionComplete       TicketAction = "COMPLETE"        // 管理员完成
	TicketActionAcceptancePass TicketAction = "ACCEPTANCE_PASS" // 用户验收通过
	TicketActionAcceptanceFail TicketAction = "ACCEPTANCE_FAIL" // 用户验收失败
	TicketActionCreate         TicketAction = "CREATE"          // 工单创建
)

// String returns the string representation of the ticket action
func (ta TicketAction) String() string {
	return string(ta)
}

// IsValid returns true if the ticket action is valid
func (ta TicketAction) IsValid() bool {
	switch ta {
	case TicketActionAccept, TicketActionCancel, TicketActionReject,
		TicketActionComplete, TicketActionAcceptancePass, TicketActionAcceptanceFail, TicketActionCreate:
		return true
	default:
		return false
	}
}

// IsAdminAction returns true if the action can only be performed by admin
func (ta TicketAction) IsAdminAction() bool {
	switch ta {
	case TicketActionAccept, TicketActionComplete, TicketActionReject:
		return true
	default:
		return false
	}
}

// IsUserAction returns true if the action can be performed by user
func (ta TicketAction) IsUserAction() bool {
	switch ta {
	case TicketActionAcceptancePass, TicketActionAcceptanceFail, TicketActionCancel:
		return true
	default:
		return false
	}
}

// FromStringTicketAction converts string to TicketAction
func FromStringTicketAction(s string) TicketAction {
	return TicketAction(s)
}

// CountTicketsParams 工单统计入参（供 business/repo 使用）
type CountTicketsParams struct {
	OrganizationID types.UUID
	ProjectIDs     []types.UUID
	CreatorID      int64
}

// TicketStatsResult represents the result of ticket statistics
type TicketStatsResult struct {
	Total    int64            `json:"total"`
	ByType   map[string]int64 `json:"by_type"`
	ByStatus map[string]int64 `json:"by_status"`
}
