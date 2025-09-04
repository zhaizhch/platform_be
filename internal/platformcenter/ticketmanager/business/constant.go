// Package business provides business logic constants and types for ticket management.
package business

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
