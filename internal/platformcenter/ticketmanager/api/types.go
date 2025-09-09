package api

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
