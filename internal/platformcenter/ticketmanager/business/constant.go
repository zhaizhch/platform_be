// Package business provides business logic constants and types for ticket management.
package business

import "gitlab.bjuci.io/platform-be/internal/platformcenter/ticketmanager/api"

// TicketStatus represents the status of a ticket
type TicketStatus = api.TicketStatus

// Ticket status constants
const (
	TicketStatusToBeProcessed = api.TicketStatusToBeProcessed
	TicketStatusProcessing    = api.TicketStatusProcessing
	TicketStatusToBeAccepted  = api.TicketStatusToBeAccepted
	TicketStatusClose         = api.TicketStatusClose
	TicketStatusRejected      = api.TicketStatusRejected
	TicketStatusCanceled      = api.TicketStatusCanceled
)

// FromStringTicketStatus converts string to TicketStatus
func FromStringTicketStatus(s string) TicketStatus {
	return api.FromStringTicketStatus(s)
}

// TicketAction represents the action that can be performed on a ticket
type TicketAction = api.TicketAction

// Ticket action constants
const (
	TicketActionAccept         = api.TicketActionAccept
	TicketActionCancel         = api.TicketActionCancel
	TicketActionReject         = api.TicketActionReject
	TicketActionComplete       = api.TicketActionComplete
	TicketActionAcceptancePass = api.TicketActionAcceptancePass
	TicketActionAcceptanceFail = api.TicketActionAcceptanceFail
	TicketActionCreate         = api.TicketActionCreate
)

// FromStringTicketAction converts string to TicketAction
func FromStringTicketAction(s string) TicketAction {
	return api.FromStringTicketAction(s)
}
