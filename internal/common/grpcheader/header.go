// Package grpcheader provides helpers to build internal gRPC request headers.
package grpcheader

import (
	"gitlab.bjuci.io/platform-be/internal/common/env"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
)

// InternalRequestHeader constructs a request header for internal service-to-service calls.
//
// inManagementMode controls whether the request is marked as "management mode" for downstream authorization checks.
func InternalRequestHeader(inManagementMode bool) *pbcommon.Header {
	h := &pbcommon.Header{
		Token: env.GetServiceTokenWithPrefix(),
	}
	if inManagementMode {
		h.Context = &pbcommon.Context{InManagementMode: true}
	}
	return h
}
