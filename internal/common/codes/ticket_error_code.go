package codes

import (
	"net/http"

	"google.golang.org/grpc/codes"
)

var (
	/* Ticket manager related */

	// CreateTicketFailed create ticket failed
	CreateTicketFailed = Factory.RegisterCode(
		"110201",
		"CreateTicketFailed",
		codes.Internal,
		http.StatusInternalServerError,
	)
	// TicketNotFound ticket not found
	TicketNotFound = Factory.RegisterCode("110202", "TicketNotFound", codes.NotFound, http.StatusNotFound)
	// ListTicketsFailed failed to list tickets
	ListTicketsFailed = Factory.RegisterCode(
		"110203",
		"ListTicketsFailed",
		codes.Internal,
		http.StatusInternalServerError,
	)
	// TicketAlreadyExists ticket already exists
	TicketAlreadyExists = Factory.RegisterCode(
		"110204",
		"TicketAlreadyExists",
		codes.AlreadyExists,
		http.StatusConflict,
	)
)
