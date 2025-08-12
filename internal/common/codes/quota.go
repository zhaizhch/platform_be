package codes

import (
	"net/http"

	"google.golang.org/grpc/codes"
)

var (
	// QuotaNotEnough quota not enough
	QuotaNotEnough = Factory.RegisterCode("010001", "NumberTooLarge", codes.InvalidArgument, http.StatusBadRequest)
	//CreateQuotaErr create quota error
	CreateQuotaErr = Factory.RegisterCode("010002", "CreateQuotaErr", codes.Internal, http.StatusInternalServerError)
	//QueryQuotaErr query quota error
	QueryQuotaErr = Factory.RegisterCode("010003", "QueryQuotaErr", codes.Internal, http.StatusInternalServerError)
)
