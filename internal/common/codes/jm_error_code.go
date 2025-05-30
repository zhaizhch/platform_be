package codes

import (
	"net/http"

	"google.golang.org/grpc/codes"
)

var (
	/* job manager related */

	// CreateQueueFailed create queue failed
	CreateQueueFailed = Factory.RegisterCode("060101", "CreateQueueFailed", codes.Internal, http.StatusInternalServerError)
)
