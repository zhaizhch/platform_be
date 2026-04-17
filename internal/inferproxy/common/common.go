//nolint:revive // common is legacy package
package common

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/env"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	extProcPb "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
	envoyTypePb "github.com/envoyproxy/go-control-plane/envoy/type/v3"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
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
	AuthHeader                string
	ModelID                   string
	ProjectID                 string
	OrganizationID            string
	Path                      string
	EffectivePath             string
	AppTaskIDHeader           string // X-Aipilot-App-Task-Id from gateway (APP routes)
	AppAuthBypassPathPrefixes []string
	RoutingStrategy           string
	ModelIDFromPath           bool // Flag to indicate ModelID was extracted from path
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

// GetRedisClient aibrix redis service client
func GetRedisClient() *redis.Client {
	redisHost := env.GetEnvOrDefault("REDIS_HOST", "localhost")
	redisPort := env.GetEnvOrDefault("REDIS_PORT", "6379")
	redisPassword := env.GetEnvOrDefault("REDIS_PASSWORD", "")
	// Connect to Redis
	client := redis.NewClient(&redis.Options{
		Addr:     redisHost + ":" + redisPort,
		Password: redisPassword,
		DB:       0, // Default DB
	})
	pong, err := client.Ping(context.Background()).Result()
	if err != nil {
		zap.S().Fatalf("Error connecting to Redis: %v", err)
	}
	zap.S().Infof("Connected to Redis [%s]: %s", redisHost, pong)
	return client
}
