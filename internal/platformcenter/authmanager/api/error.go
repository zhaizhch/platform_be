package api

import "gitlab.bjuci.io/platform-be/internal/common/codes"

type AuthErr struct {
	ErrorCode   codes.ErrorCode
	ErrorDetail string
}
