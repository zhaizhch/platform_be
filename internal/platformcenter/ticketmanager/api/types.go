package api

// TicketType represents the type of a ticket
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

// DataImportInfo data import extra info structure
type DataImportInfo struct {
	DatasetID string `json:"dataset_id"`
	VersionID string `json:"version_id"`
	Category  string `json:"category"`
	Format    string `json:"format"`
	Path      string `json:"path"`
	Size      int64  `json:"size"`
}

// ModelImportInfo model import extra info structure
type ModelImportInfo struct {
	ModelID   string `json:"model_id"`
	VersionID string `json:"version_id"`
	Path      string `json:"path"`
	Size      int64  `json:"size"`
}
