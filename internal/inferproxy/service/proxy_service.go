// Package service implements the Envoy External Processing service for the inferproxy.
package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"reflect"
	"strings"

	common "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/serving"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	extProcPb "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
	envoyTypePb "github.com/envoyproxy/go-control-plane/envoy/type/v3"
	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	// ErrorCodeInvalidAPIKey for external processing
	ErrorCodeInvalidAPIKey = "invalid_api_key"
	// ErrorCodeServiceUnavailable for service unavailable
	ErrorCodeServiceUnavailable = "service_unavailable"
)

type headerHandler func(h string, v *headerValue)

var headerHandlers = map[string]headerHandler{
	"authorization": func(h string, v *headerValue) {
		v.AuthHeader = h
	},
	"x-model-id": func(h string, v *headerValue) {
		v.ModelID = h
	},
	"x-project-id": func(h string, v *headerValue) {
		v.ProjectID = h
	},
	"x-org-id": func(h string, v *headerValue) {
		v.OrganizationID = h
	},
	":path": func(h string, v *headerValue) {
		v.Path = h
	},
	"routing-strategy": func(h string, v *headerValue) {
		v.RoutingStrategy = h
	},
}

// Service implements the Envoy External Processing service
type Service struct {
	inferClient pb.OnlineInferenceServiceClient

	// Rate limiting configuration
	rateLimitConfig *RateLimitConfig
}

// RateLimitConfig holds rate limiting configuration
type RateLimitConfig struct {
	// Requests per second per user
	RequestsPerSecond float64
	// Burst size
	Burst int
}

// NewService creates a new External Processing service
func NewService(
	inferClient pb.OnlineInferenceServiceClient,
	rateLimitConfig *RateLimitConfig,
) *Service {
	if rateLimitConfig == nil {
		rateLimitConfig = &RateLimitConfig{
			RequestsPerSecond: 10.0,
			Burst:             20,
		}
	}

	return &Service{
		inferClient:     inferClient,
		rateLimitConfig: rateLimitConfig,
	}
}

// Process implements the ExternalProcessor service
func (s *Service) Process(srv extProcPb.ExternalProcessor_ProcessServer) error {
	var requestID string
	ctx := srv.Context()

	requestID = uuid.New().String()
	logger := zap.S().With("requestID", requestID)

	logger.Info("processing request")

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		req, err := srv.Recv()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return status.Errorf(codes.Unknown, "cannot receive stream request: %v", err)
		}

		var resp *extProcPb.ProcessingResponse

		switch v := req.Request.(type) {
		case *extProcPb.ProcessingRequest_RequestHeaders:
			resp = s.HandleRequestHeaders(ctx, requestID, req)
		case *extProcPb.ProcessingRequest_RequestBody:
			// Body processing can be added here if needed
			resp = &extProcPb.ProcessingResponse{
				Response: &extProcPb.ProcessingResponse_RequestBody{
					RequestBody: &extProcPb.BodyResponse{
						Response: &extProcPb.CommonResponse{
							Status: extProcPb.CommonResponse_CONTINUE,
						},
					},
				},
			}

		case *extProcPb.ProcessingRequest_ResponseHeaders:
			// Response headers processing can be added here if needed
			resp = &extProcPb.ProcessingResponse{
				Response: &extProcPb.ProcessingResponse_ResponseHeaders{
					ResponseHeaders: &extProcPb.HeadersResponse{
						Response: &extProcPb.CommonResponse{
							Status: extProcPb.CommonResponse_CONTINUE,
						},
					},
				},
			}

		case *extProcPb.ProcessingRequest_ResponseBody:
			// Response body processing can be added here if needed
			resp = &extProcPb.ProcessingResponse{
				Response: &extProcPb.ProcessingResponse_ResponseBody{
					ResponseBody: &extProcPb.BodyResponse{
						Response: &extProcPb.CommonResponse{
							Status: extProcPb.CommonResponse_CONTINUE,
						},
					},
				},
			}

		default:
			logger.Infof("Unknown Request type %+v\n", v)
			resp = &extProcPb.ProcessingResponse{
				Response: &extProcPb.ProcessingResponse_RequestHeaders{
					RequestHeaders: &extProcPb.HeadersResponse{
						Response: &extProcPb.CommonResponse{
							Status: extProcPb.CommonResponse_CONTINUE,
						},
					},
				},
			}
		}

		logger.Infof("request type %+v\n", reflect.TypeOf(req.Request))
		if err := srv.Send(resp); err != nil {
			logger.Error("failed to send response", zap.Error(err))
			if errors.Is(err, context.Canceled) || strings.Contains(err.Error(), "EOF") {
				logger.Warn("Stream already closed by client", zap.String("requestID", requestID))
			}
			return err
		}
	}
}

// HandleRequestHeaders processes request headers
func (s *Service) HandleRequestHeaders(
	ctx context.Context,
	requestID string,
	req *extProcPb.ProcessingRequest,
) *extProcPb.ProcessingResponse {
	logger := zap.S().With("requestID", requestID)
	headers := req.GetRequestHeaders().GetHeaders()
	if headers == nil {
		logger.Warn("No request headers")
		return generateErrorResponse(
			envoyTypePb.StatusCode_BadRequest, "No request headers", "")
	}

	// Extract headers
	logger.Info("headers", headers.Headers)
	hValue := getHandleRequestHeadersHeaderValues(headers.Headers)
	res, err := checkHeaderValue(hValue)
	if res != nil {
		if err != nil {
			logger.Warn("failed to check header value", zap.Error(err), *hValue)
		}
		return res
	}

	// permission check
	authResp, res, err := authorizeInferenceService(ctx, s.inferClient, hValue)
	if res != nil {
		if err != nil {
			logger.Warn("failed to authorize inference", zap.Error(err))
		}
		return res
	}

	headerMutation := generateHandleRequestHeadersHeaderMutation(authResp, hValue.RoutingStrategy)
	headerMutationBuf, _ := json.Marshal(headerMutation)
	authRespBuf, _ := json.Marshal(authResp)
	logger.Infof(
		"Request allowed for user %s, model %s, headerMutation: %s",
		string(authRespBuf),
		hValue.ModelID,
		string(headerMutationBuf),
	)

	return &extProcPb.ProcessingResponse{
		Response: &extProcPb.ProcessingResponse_RequestHeaders{
			RequestHeaders: &extProcPb.HeadersResponse{
				Response: &extProcPb.CommonResponse{
					HeaderMutation: headerMutation,
					Status:         extProcPb.CommonResponse_CONTINUE,
				},
			},
		},
	}
}

// checkHeaderValue check the value in header.
func checkHeaderValue(hvalue *headerValue) (*extProcPb.ProcessingResponse, error) {
	if u, err := url.ParseRequestURI(hvalue.Path); err == nil && u.Path == "/apps/serving/v1/models" {
		response := &extProcPb.ProcessingResponse_RequestHeaders{}
		response.RequestHeaders = &extProcPb.HeadersResponse{}
		response.RequestHeaders.Response = &extProcPb.CommonResponse{Status: extProcPb.CommonResponse_CONTINUE}
		return &extProcPb.ProcessingResponse{Response: response}, nil
	}

	if hvalue.AuthHeader == "" {
		return generateErrorResponse(
			envoyTypePb.StatusCode_Unauthorized,
			"Missing authorization header",
			ErrorCodeInvalidAPIKey,
		), fmt.Errorf("Missing authorization header")
	}

	if hvalue.ModelID == "" {
		return generateErrorResponse(
			envoyTypePb.StatusCode_BadRequest,
			"Missing model_id in header or path",
			"",
		), fmt.Errorf("Missing model_id in header or path")
	}

	return nil, nil
}

type headerValue struct {
	AuthHeader      string
	ModelID         string
	ProjectID       string
	OrganizationID  string
	Path            string
	RoutingStrategy string
}

// getHandleRequestHeadersHeaderValues get HandleRequestHeaders  header value
func getHandleRequestHeadersHeaderValues(headers []*corev3.HeaderValue) *headerValue {
	v := &headerValue{}

	for _, h := range headers {
		if handler, ok := headerHandlers[strings.ToLower(h.Key)]; ok {
			if h.Value != "" {
				handler(h.Value, v)
			} else if h.RawValue != nil {
				handler(string(h.RawValue), v)
			}
		}
	}

	return v
}

// generateErrorResponse generates an error response for Envoy
func generateErrorResponse(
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

// authorizeInferenceService infercenter authorize
func authorizeInferenceService(
	ctx context.Context,
	client pb.OnlineInferenceServiceClient,
	hValue *headerValue,
) (*pb.AuthorizeInferenceServiceResponse, *extProcPb.ProcessingResponse, error) {
	// Build Header for RPC call to infercenter
	// infercenter will handle authentication via its interceptor
	header := &common.Header{
		Token: hValue.AuthHeader,
	}
	if hValue.ProjectID != "" || hValue.OrganizationID != "" {
		header.Context = &common.Context{}
		if hValue.ProjectID != "" {
			header.Context.ProjectId = hValue.ProjectID
		}
		if hValue.OrganizationID != "" {
			header.Context.OrganizationId = hValue.OrganizationID
		}
	}

	// Authorize using infercenter's AuthorizeInferenceService
	// This will handle authentication and authorization
	if client == nil {
		return nil, generateErrorResponse(
			envoyTypePb.StatusCode_ServiceUnavailable,
			"Service unavailable",
			ErrorCodeServiceUnavailable,
		), errors.New("inferClient is nil")
	}

	authReq := &pb.AuthorizeInferenceServiceRequest{
		Header:  header,
		ModelId: hValue.ModelID,
	}

	authResp, err := client.AuthorizeInferenceService(ctx, authReq)
	if err != nil {
		// Check if it's an authentication error
		if strings.Contains(err.Error(), "permission denied") || strings.Contains(err.Error(), "unauthorized") {
			return nil, generateErrorResponse(
				envoyTypePb.StatusCode_Unauthorized,
				fmt.Sprintf("Authorization failed for model %s: %v", hValue.ModelID, err),
				ErrorCodeInvalidAPIKey,
			), fmt.Errorf("Authorization failed for model %s: %w", hValue.ModelID, err)
		}
		return nil, generateErrorResponse(
			envoyTypePb.StatusCode_Forbidden,
			fmt.Sprintf("Authorization failed: %v", err),
			"",
		), fmt.Errorf("Authorization failed for model %s: %w", hValue.ModelID, err)
	}

	if !authResp.Success {
		return nil, generateErrorResponse(
			envoyTypePb.StatusCode_Unauthorized,
			fmt.Sprintf("Authorization denied for model %s", hValue.ModelID),
			""), fmt.Errorf("Authorization denied for model %s", hValue.ModelID)
	}
	return authResp, nil, nil
}

// generateHeaderMutation generate HandleRequestHeaders response HeaderMutation
func generateHandleRequestHeadersHeaderMutation(
	authResp *pb.AuthorizeInferenceServiceResponse,
	routingStrategy string,
) *extProcPb.HeaderMutation {
	if authResp == nil {
		return nil
	}

	userInDefaultHeader, routingInDefaultHeader := "", ""
	for _, header := range authResp.DefaultHeaders {
		switch strings.ToLower(header.Key) {
		case "routing-strategy":
			routingInDefaultHeader = header.Value
		case "user":
			userInDefaultHeader = header.Value
		}
	}
	var headerMutation *extProcPb.HeaderMutation
	if userInDefaultHeader != "" || (routingStrategy == "" && routingInDefaultHeader != "") {
		headerMutation = &extProcPb.HeaderMutation{
			SetHeaders: make([]*corev3.HeaderValueOption, 0, 2),
		}
		if userInDefaultHeader != "" {
			setHeaders := &corev3.HeaderValueOption{
				Header: &corev3.HeaderValue{
					Key: "user", Value: userInDefaultHeader,
				},
				AppendAction: corev3.HeaderValueOption_OVERWRITE_IF_EXISTS_OR_ADD,
			}
			headerMutation.SetHeaders = append(headerMutation.SetHeaders, setHeaders)
		}
		if routingStrategy == "" && routingInDefaultHeader != "" {
			setHeaders := &corev3.HeaderValueOption{
				Header: &corev3.HeaderValue{
					Key: "routing-strategy", Value: routingInDefaultHeader,
				},
				AppendAction: corev3.HeaderValueOption_OVERWRITE_IF_EXISTS_OR_ADD,
			}
			headerMutation.SetHeaders = append(headerMutation.SetHeaders, setHeaders)
		}
	}

	return headerMutation
}

// AttachToServer implements PlatformService interface
func (s *Service) AttachToServer(server *grpc.Server) {
	extProcPb.RegisterExternalProcessorServer(server, s)
}

// IsAllClientConnected implements PlatformService interface
func (s *Service) IsAllClientConnected() bool {
	// For inferproxy, we don't have downstream clients to check
	return true
}

// CollectMetrics implements PlatformService interface
func (s *Service) CollectMetrics() []prometheus.Collector {
	// Return empty metrics for now, can be extended later
	return []prometheus.Collector{}
}

// ServiceName implements PlatformService interface
func (s *Service) ServiceName() string {
	return "inferproxy"
}
