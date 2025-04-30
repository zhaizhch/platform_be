package codes

import (
	"net/http"

	"google.golang.org/grpc/codes"
)

var (
	// NumberTooLarge is a exception to show how to do exception mapping
	NumberTooLarge = Factory.RegisterCode("001001", "NumberTooLarge", codes.InvalidArgument, http.StatusBadRequest)

	// CalClusterNotFound is not found
	CalClusterNotFound = Factory.RegisterCode("001002", "CalClusterNotFound", codes.InvalidArgument, http.StatusBadRequest)

	// CalClusterUnAvailable is not found
	CalClusterUnAvailable = Factory.RegisterCode("001003", "CalClusterUnAvailable", codes.InvalidArgument, http.StatusBadRequest)
)
