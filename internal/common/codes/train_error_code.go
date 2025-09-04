// Package codes defines error codes for train manager
package codes

import (
	"net/http"

	"google.golang.org/grpc/codes"
)

// train manager related
var (

	// GetTrainDetailFailed means unexpected error
	GetTrainDetailFailed = Factory.RegisterCode(
		"890001",
		"GetTrainDetailFailed",
		codes.Unknown,
		http.StatusInternalServerError)
)
