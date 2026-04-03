// Package service implements the Envoy External Processing service for the inferproxy.
package service

import (
	"bytes"
	"context"
	"errors"
	"io"
	"reflect"
	"strings"

	"gitlab.bjuci.io/platform-be/internal/inferproxy/auth"
	"gitlab.bjuci.io/platform-be/internal/inferproxy/common"
	"gitlab.bjuci.io/platform-be/internal/inferproxy/ratelimiter"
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

// Service implements the Envoy External Processing service
type Service struct {
	inferClient pb.OnlineInferenceServiceClient

	// authorize processor (inference, unchanged)
	authProcessor *auth.Processor

	// registry dispatches non-inference paths (APP, Jupyter, ...) to pluggable handlers
	registry *auth.Registry

	// cookieName is the platform session cookie name used for browser-based APP auth.
	// Empty means cookie-based auth is disabled.
	cookieName string
}

// Option configures the Service at creation time.
type Option func(*Service)

// WithRegistry injects an auth handler registry for non-inference paths.
func WithRegistry(r *auth.Registry) Option {
	return func(s *Service) { s.registry = r }
}

// WithCookieName sets the cookie name used to extract platform session tokens.
func WithCookieName(name string) Option {
	return func(s *Service) { s.cookieName = name }
}

// ExtProcContext params and result data context
type ExtProcContext struct {
	hvalue      *common.HeaderValue
	authAlready bool
	requestID   string
	logger      *zap.SugaredLogger
	bodyBuf     bytes.Buffer
	user        string
}

// NewService creates a new External Processing service.
// Existing callers that pass only inferClient keep working unchanged;
// new callers can pass WithRegistry / WithCookieName options.
func NewService(inferClient pb.OnlineInferenceServiceClient, opts ...Option) (*Service, error) {
	authProcessor, err := auth.NewProcessor(inferClient)
	if err != nil {
		return nil, err
	}

	svc := &Service{
		inferClient:   inferClient,
		authProcessor: authProcessor,
	}
	for _, opt := range opts {
		opt(svc)
	}
	return svc, nil
}

// Process implements the ExternalProcessor service
func (s *Service) Process(srv extProcPb.ExternalProcessor_ProcessServer) error {
	var requestID string
	ctx := srv.Context()

	extProCtx := &ExtProcContext{requestID: uuid.New().String()}
	extProCtx.logger = zap.S().With("requestID", extProCtx.requestID)
	extProCtx.logger.Info("processing request")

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
			resp = s.HandleRequestHeaders(ctx, extProCtx, req)

		case *extProcPb.ProcessingRequest_RequestBody:
			resp = s.HandleRequestBody(ctx, req, extProCtx)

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
			extProCtx.logger.Infof("Unknown Request type %+v\n", v)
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

		extProCtx.logger.Infof("request type %+v\n", reflect.TypeOf(req.Request))
		if err := srv.Send(resp); err != nil {
			extProCtx.logger.Error("failed to send response", zap.Error(err))
			if errors.Is(err, context.Canceled) || strings.Contains(err.Error(), "EOF") {
				extProCtx.logger.Warn("Stream already closed by client", zap.String("requestID", requestID))
			}
			return err
		}
	}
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

// generateHeaderValueOptionsByAuthResponse generate corev3.HeaderValueOption by authorization response
func generateHeaderValueOptionsByAuthResponse(
	authResp *pb.AuthorizeInferenceServiceResponse,
	ctx *ExtProcContext,
) []*corev3.HeaderValueOption {
	if authResp == nil || ctx.hvalue.RoutingStrategy != "" {
		return nil
	}

	routingInDefaultHeader := ""
	for _, header := range authResp.DefaultHeaders {
		if strings.EqualFold(header.Key, "routing-strategy") {
			routingInDefaultHeader = header.Value
		}
		if strings.EqualFold(header.Key, "user") {
			ctx.user = header.Value
		}
	}

	if routingInDefaultHeader != "" {
		headerValueOption := &corev3.HeaderValueOption{
			Header: &corev3.HeaderValue{
				Key: "routing-strategy", RawValue: []byte(routingInDefaultHeader),
			},
		}
		return []*corev3.HeaderValueOption{headerValueOption}
	}

	return nil
}

func handleRateLimiter(ctx *ExtProcContext) []*corev3.HeaderValueOption {
	if ctx.user != "" {
		if ratelimiter.EnableRateLimiter(ctx.user) {
			return []*corev3.HeaderValueOption{
				{Header: &corev3.HeaderValue{Key: "user", RawValue: []byte(ctx.user)}},
			}
		}
		ratelimiter.SetUserRateLimiter(ctx.user)
	}
	return nil
}

// authResultToHeaderOptions converts an AuthResult from the registry into
// Envoy HeaderValueOption entries. Used only by the registry branch;
// the existing generateHeaderValueOptionsByAuthResponse is untouched.
func authResultToHeaderOptions(result *auth.Result) []*corev3.HeaderValueOption {
	if len(result.Headers) == 0 {
		return nil
	}
	opts := make([]*corev3.HeaderValueOption, 0, len(result.Headers))
	for _, h := range result.Headers {
		opts = append(opts, &corev3.HeaderValueOption{
			Header: &corev3.HeaderValue{Key: h.Key, RawValue: []byte(h.Value)},
		})
	}
	return opts
}
