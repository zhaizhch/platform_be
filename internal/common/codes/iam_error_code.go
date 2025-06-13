package codes

import (
	"net/http"

	"google.golang.org/grpc/codes"
)

var (
	/* iam related */

	// BadValidTime bad valid time specified
	BadValidTime    = Factory.RegisterCode("070101", "BadValidTime", codes.InvalidArgument, http.StatusBadRequest)
	FailGenerateJWT = Factory.RegisterCode("070102", "FailGenerateJWT", codes.Internal, http.StatusInternalServerError)
	FailOnUserDBOps = Factory.RegisterCode("070103", "FailOnUserDBOps", codes.Internal, http.StatusInternalServerError)
	UserNotExist    = Factory.RegisterCode("070104", "UserNotExist", codes.Internal, http.StatusInternalServerError)
	InvalidPassword = Factory.RegisterCode("070105", "InvalidPassword", codes.Internal, http.StatusInternalServerError)
)
