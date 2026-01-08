//nolint:revive // common is legacy package
package common

import (
	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	extProcPb "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
	envoyTypePb "github.com/envoyproxy/go-control-plane/envoy/type/v3"
)

const (
	// ErrorCodeInvalidAPIKey error code of invalid api key
	ErrorCodeInvalidAPIKey = "invalid_api_key"
	// ErrorCodeModelNotFound error code model not found
	ErrorCodeModelNotFound = "model_not_found"
	// ErrorCodeRateLimitExceeded error code rate limited
	ErrorCodeRateLimitExceeded = "rate_limit_exceeded"
	// ErrorCodeServiceUnavailable service unavailable
	ErrorCodeServiceUnavailable = "service_unavailable"
	// ErrorCodeAuthentication authorize fail error
	ErrorCodeAuthentication = "authentication_error"
	// ErrorCodeInvalidRequest invalid request
	ErrorCodeInvalidRequest = "invalid_request_error"
	// ErrorCodeRateLimit rate limit error
	ErrorCodeRateLimit = "rate_limit_error"

	// StrDelimiter strings delimiter
	StrDelimiter = "#*#"
)

// HeaderValue the data of headers
type HeaderValue struct {
	AuthHeader      string
	ModelID         string
	ProjectID       string
	OrganizationID  string
	Path            string
	RoutingStrategy string
}

// GenerateErrorResponse generates an error response for Envoy
func GenerateErrorResponse(
	statusCode envoyTypePb.StatusCode,
	errMsg, errorCode string,
) *extProcPb.ProcessingResponse {
	headerMutation := &extProcPb.HeaderMutation{}
	if errorCode != "" {
		// Add error code to headers if needed
		headerMutation.SetHeaders = append(headerMutation.SetHeaders, &corev3.HeaderValueOption{
			Header: &corev3.HeaderValue{
				Key:   "X-Error-Code",
				Value: errorCode,
			},
		})
	}

	immediateResponse := &extProcPb.ImmediateResponse{
		Status: &envoyTypePb.HttpStatus{
			Code: statusCode,
		},
		Body:    []byte(errMsg),
		Headers: headerMutation,
		// Details: errorDetails,
	}

	return &extProcPb.ProcessingResponse{
		Response: &extProcPb.ProcessingResponse_ImmediateResponse{
			ImmediateResponse: immediateResponse,
		},
	}
}
