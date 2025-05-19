package codes

import (
	"google.golang.org/grpc/codes"
	"net/http"
)

var (
	// QuotaNotEnough quota not enough
	QuotaNotEnough = Factory.RegisterCode("010001", "NumberTooLarge", codes.InvalidArgument, http.StatusBadRequest)
)
