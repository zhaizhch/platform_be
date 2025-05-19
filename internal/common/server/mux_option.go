package server

import (
	"context"
	"net/http"

	"gitlab.bjuci.io/platform-be/proto/platform/v1/common"

	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

// HTTPStatusConverterFunc convert a app error code into HTTP error code.
type HTTPStatusConverterFunc func(code string) (httpStatus int)

// extractMetaFromHeader: extract rpc metadata from http headers
func (s *platformCommonServer) extractMetaFromHeader(ctx context.Context, request *http.Request) metadata.MD {
	keptMeta := make(map[string]string)
	if s.extractIncomingHTTPHeaderFields != nil {
		for source, target := range s.extractIncomingHTTPHeaderFields {
			currVal := request.Header.Get(source)
			if currVal == "" {
				continue
			}

			if target == "" {
				target = source
			}
			keptMeta[target] = currVal
		}
	}

	return metadata.New(keptMeta)
}

// exportMetaToHeader: export rpc metadata to http header
func (s *platformCommonServer) exportMetaToHeader(key string) (string, bool) {
	if target, exists := s.exportOutgoingMetadataFields[key]; exists {
		return target, true
	}
	return key, false // ignore
}

// buildRoutingErrorHandler create RoutingErrorHandlerFunc
func (s *platformCommonServer) buildRoutingErrorHandler(handler http.Handler) runtime.RoutingErrorHandlerFunc {
	return func(ctx context.Context, mux *runtime.ServeMux, marshaler runtime.Marshaler, writer http.ResponseWriter, request *http.Request, httpStatus int) {
		if httpStatus == http.StatusNotFound { // fallback to given handler
			// trying to handle with given handler
			handler.ServeHTTP(writer, request)
			return
		}
		runtime.DefaultRoutingErrorHandler(ctx, mux, marshaler, writer, request, httpStatus)
	}
}

// handleHttpError: expose customized http status
func (s *platformCommonServer) handleHTTPError(ctx context.Context, mux *runtime.ServeMux, marshaler runtime.Marshaler, w http.ResponseWriter, r *http.Request, err error) {
	st, ok := status.FromError(err)
	if !ok {
		runtime.DefaultHTTPErrorHandler(ctx, mux, marshaler, w, r, err)
		return
	}
	for _, detail := range st.Details() {
		if errResp, ok := detail.(*common.ErrorResponse); ok {
			httpStatus := s.httpStatusConverter(errResp.Code)
			if s.writeHTTPResponse(ctx, mux, marshaler, w, httpStatus, errResp) {
				return
			}
		}
	}
	runtime.DefaultHTTPErrorHandler(ctx, mux, marshaler, w, r, err)
}

/*
	 writeHttpResponse: write error response
	 example:
	 	```
		HTTP/1.1 400 Bad Request
		Content-Type: application/json
		Set-Token: new-token

		{
			"code": "001001",
			"message": "number should not larger than 1000: lhs=1, rhs=1001",
			"reason": "NumberTooLarge"
		}
	 	```
*/
func (s *platformCommonServer) writeHTTPResponse(ctx context.Context, mux *runtime.ServeMux, marshaler runtime.Marshaler, w http.ResponseWriter, httpStatus int, response interface{}) bool {
	// 1. prepare response
	// prepare response header
	md, ok := runtime.ServerMetadataFromContext(ctx)
	if !ok {
		s.accessLogger.Warn("Failed to extract ServerMetadata from context")
	}

	// prepare response body
	buf, merr := marshaler.Marshal(response)
	if merr != nil {
		s.accessLogger.Sugar().Warnf("Failed to marshal error message %q: %v", response, merr)
		return false
	}

	// 2. write response
	w.Header().Set("Content-Type", "application/json")
	for k, vs := range md.HeaderMD {
		if h, ok := s.exportMetaToHeader(k); ok {
			for _, v := range vs {
				w.Header().Add(h, v)
			}
		}
	}

	w.WriteHeader(httpStatus)
	if _, err := w.Write(buf); err != nil {
		s.accessLogger.Sugar().Warnf("Failed to write response: %v", err)
	}
	return true
}
