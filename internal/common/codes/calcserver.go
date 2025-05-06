package codes

import (
	"net/http"

	"google.golang.org/grpc/codes"
)

var (
	// NumberTooLarge is an exception to show how to do exception mapping
	NumberTooLarge = Factory.RegisterCode("001001", "NumberTooLarge", codes.InvalidArgument, http.StatusBadRequest)
)
