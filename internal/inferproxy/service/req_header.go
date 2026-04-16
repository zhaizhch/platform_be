package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"gitlab.bjuci.io/platform-be/internal/common/dataplane"
	"gitlab.bjuci.io/platform-be/internal/inferproxy/auth"
	"gitlab.bjuci.io/platform-be/internal/inferproxy/common"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	ext_procv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/ext_proc/v3"
	extProcPb "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
	envoyTypePb "github.com/envoyproxy/go-control-plane/envoy/type/v3"
	"go.uber.org/zap"
)

// HeaderHandler handle func of header
type HeaderHandler func(h string, v *common.HeaderValue)

var headerHandlers = map[string]HeaderHandler{
	"authorization": func(h string, v *common.HeaderValue) {
		v.AuthHeader = h
	},
	"x-model-id": func(h string, v *common.HeaderValue) {
		if !v.ModelIDFromPath {
			v.ModelID = h
		}
	},
	"x-project-id": func(h string, v *common.HeaderValue) {
		v.ProjectID = h
	},
	"x-org-id": func(h string, v *common.HeaderValue) {
		v.OrganizationID = h
	},
	strings.ToLower(dataplane.AppTaskIDHeader): func(h string, v *common.HeaderValue) {
		v.AppTaskIDHeader = strings.TrimSpace(h)
	},
	strings.ToLower(dataplane.AppBypassPathPrefixesHeader): func(h string, v *common.HeaderValue) {
		parts := strings.Split(h, ",")
		for _, p := range parts {
			trimmed := strings.TrimSpace(p)
			if trimmed == "" || !strings.HasPrefix(trimmed, "/") {
				continue
			}
			if slices.Contains(v.AppAuthBypassPathPrefixes, trimmed) {
				continue
			}
			v.AppAuthBypassPathPrefixes = append(v.AppAuthBypassPathPrefixes, trimmed)
		}
	},
	":path": func(h string, v *common.HeaderValue) {
		if u, err := url.ParseRequestURI(h); err == nil {
			v.Path = u.Path
			// Extract model-id from path if it matches /apps/serving/<model-id>/...
			if strings.HasPrefix(v.Path, "/apps/serving/") {
				trimmed := strings.TrimPrefix(v.Path, "/apps/serving/")
				segments := strings.Split(trimmed, "/")
				if len(segments) > 0 && segments[0] != "" && segments[0] != "v1" {
					v.ModelID = segments[0]
					v.ModelIDFromPath = true
				}
			}
		} else {
			zap.S().Errorf("failed to parse request uri, invalid :path [%s] in header", h)
		}
	},
	"routing-strategy": func(h string, v *common.HeaderValue) {
		v.RoutingStrategy = h
	},
}

// HandleRequestHeaders processes request headers
func (s *Service) HandleRequestHeaders(
	ctx context.Context,
	extProCtx *ExtProcContext,
	req *extProcPb.ProcessingRequest,
) *extProcPb.ProcessingResponse {
	headers := req.GetRequestHeaders().GetHeaders()
	if headers == nil {
		extProCtx.logger.Warn("No request headers")
		return generateErrorResponse(
			envoyTypePb.StatusCode_BadRequest, "No request headers", "")
	}

	setHeaders := []*corev3.HeaderValueOption{}
	// 1.解析header，获取授权/路由/模型名等信息
	res, headerOptions := s.authorizeInHandleRequestHeaders(ctx, extProCtx, headers)
	if res != nil {
		return res
	}
	setHeaders = append(setHeaders, headerOptions...)

	// 2.限流逻辑
	setHeaders = append(setHeaders, handleRateLimiter(extProCtx)...)

	return getSuccessRequestHeaderResponse(setHeaders)
}

func (s *Service) authorizeInHandleRequestHeaders(
	ctx context.Context,
	extProCtx *ExtProcContext,
	headers *corev3.HeaderMap,
) (*extProcPb.ProcessingResponse, []*corev3.HeaderValueOption) {
	// 1.解析header，获取授权/路由/模型名等信息
	extProCtx.logger.Info("headers", headers.Headers)
	extProCtx.hvalue = getHandleRequestHeadersHeaderValue(headers.Headers)

	// 1.5 Registry dispatch for non-inference paths (APP, Jupyter, ...).
	// If no registry is configured or the path doesn't match any handler,
	// fall through to the existing inference flow below.
	if resp, opts := s.tryRegistryAuth(ctx, extProCtx, headers); resp != nil || opts != nil {
		return resp, opts
	}

	res, err := checkHandleRequestHeadersHeaderValue(extProCtx)
	if res != nil {
		if err != nil {
			extProCtx.logger.Warn("failed to check header value", zap.Error(err), *extProCtx.hvalue)
		}
		return res, nil
	}

	// 2.鉴权（认证&&授权）
	authResp, res, err := s.authProcessor.AuthorizeInferenceService(ctx, extProCtx.hvalue)
	if res != nil {
		if err != nil {
			extProCtx.logger.Warn("failed to authorize inference", zap.Error(err))
		}
		return res, nil
	}
	extProCtx.authAlready = true

	// 3.根据鉴权结果生成header
	headerValueOptions := generateHeaderValueOptionsByAuthResponse(authResp, extProCtx)
	headerMutationBuf, _ := json.Marshal(headerValueOptions)
	authRespBuf, _ := json.Marshal(authResp)
	extProCtx.logger.Infof(
		"Request allowed for user %s, model %s, headerMutation: %s",
		string(authRespBuf),
		extProCtx.hvalue.ModelID,
		string(headerMutationBuf),
	)

	return nil, headerValueOptions
}

// getSuccessRequestHeaderResponse return success request header response
func getSuccessRequestHeaderResponse(setHeaders []*corev3.HeaderValueOption) *extProcPb.ProcessingResponse {
	response := &extProcPb.ProcessingResponse_RequestHeaders{}
	response.RequestHeaders = &extProcPb.HeadersResponse{}
	response.RequestHeaders.Response = &extProcPb.CommonResponse{}
	response.RequestHeaders.Response.Status = extProcPb.CommonResponse_CONTINUE
	response.RequestHeaders.Response.HeaderMutation = &extProcPb.HeaderMutation{}
	response.RequestHeaders.Response.HeaderMutation.SetHeaders = setHeaders

	// 对后面的数据没有依赖，显式的告诉网关忽略后续的数据
	modeOverride := &ext_procv3.ProcessingMode{}
	modeOverride.ResponseBodyMode = ext_procv3.ProcessingMode_NONE
	modeOverride.ResponseHeaderMode = ext_procv3.ProcessingMode_SKIP

	return &extProcPb.ProcessingResponse{Response: response, ModeOverride: modeOverride}
}

// checkHeaderValue check the value in header.
func checkHandleRequestHeadersHeaderValue(extProCtx *ExtProcContext) (*extProcPb.ProcessingResponse, error) {
	if extProCtx.hvalue.AuthHeader == "" {
		return generateErrorResponse(
			envoyTypePb.StatusCode_Unauthorized,
			"Missing authorization header",
			common.ErrorCodeInvalidAPIKey,
		), fmt.Errorf("Missing authorization header")
	}

	if extProCtx.hvalue.ModelID == "" {
		// 无modelId无法完成鉴权, 在handleRequestBody中鉴权
		// 从request.body中获取最大MaxInspectRequestBodyBytes字节数据解析model
		extProCtx.bodyBuf.Grow(MaxInspectRequestBodyBytes)

		response := &extProcPb.ProcessingResponse_RequestHeaders{}
		response.RequestHeaders = &extProcPb.HeadersResponse{}
		response.RequestHeaders.Response = &extProcPb.CommonResponse{}
		response.RequestHeaders.Response.Status = extProcPb.CommonResponse_CONTINUE

		return &extProcPb.ProcessingResponse{Response: response}, nil
	}

	return nil, nil
}

// getHandleRequestHeadersHeaderValues get HandleRequestHeaders  header value
func getHandleRequestHeadersHeaderValue(headers []*corev3.HeaderValue) *common.HeaderValue {
	v := &common.HeaderValue{}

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

// tryRegistryAuth attempts to authorize the request via a registered AuthHandler.
// Returns (nil, nil) when the registry is absent or the path doesn't match,
// allowing the caller to fall through to the existing inference flow.
func (s *Service) tryRegistryAuth(
	ctx context.Context,
	extProCtx *ExtProcContext,
	headers *corev3.HeaderMap,
) (*extProcPb.ProcessingResponse, []*corev3.HeaderValueOption) {
	if s.registry == nil {
		return nil, nil
	}

	handler, resourceID, ok := s.registry.Match(extProCtx.hvalue.Path)
	if !ok {
		handler, resourceID, ok = s.registry.MatchAppByTaskIDHeader(extProCtx.hvalue.AppTaskIDHeader)
	}
	if !ok {
		return nil, nil
	}

	effectivePath := appEffectivePath(extProCtx.hvalue.Path)
	extProCtx.hvalue.EffectivePath = effectivePath
	if isBypassPath(effectivePath, extProCtx.hvalue.AppAuthBypassPathPrefixes) {
		return nil, []*corev3.HeaderValueOption{}
	}

	// APP: passthrough tasks use HTTPRoute label app-ext-proc=false and do not attach ext_proc.
	// Any APP request that reaches here is platform mode (or misconfigured); always AuthorizeAppService.

	// Cookie fallback: only for registry-matched paths, inference untouched.
	if extProCtx.hvalue.AuthHeader == "" && s.cookieName != "" {
		extProCtx.hvalue.AuthHeader = extractCookieToken(headers, s.cookieName)
	}

	result, err := s.registry.AuthorizeWithCache(ctx, handler, &auth.Request{
		Token:          extProCtx.hvalue.AuthHeader,
		ResourceID:     resourceID,
		ProjectID:      extProCtx.hvalue.ProjectID,
		OrganizationID: extProCtx.hvalue.OrganizationID,
		Path:           extProCtx.hvalue.Path,
	})
	if err != nil {
		extProCtx.logger.Warn("registry auth failed", zap.Error(err))
		return common.GenerateErrorResponse(
			envoyTypePb.StatusCode_ServiceUnavailable,
			"Authorization failed",
			common.ErrorCodeServiceUnavailable,
		), nil
	}
	if !result.Success {
		return common.GenerateErrorResponse(
			envoyTypePb.StatusCode_Unauthorized,
			"Authorization denied",
			common.ErrorCodeAuthentication,
		), nil
	}

	extProCtx.authAlready = true
	extProCtx.user = result.User
	return nil, authResultToHeaderOptions(result)
}

func appEffectivePath(path string) string {
	trimmed := strings.TrimPrefix(path, "/apps/")
	if trimmed == path {
		return path
	}
	parts := strings.Split(trimmed, "/")
	if len(parts) == 0 {
		return path
	}
	baseIdx := 1
	switch parts[0] {
	case "labelstudio", "jupyter", "agent":
		baseIdx = 2
	}
	if len(parts) < baseIdx {
		return path
	}
	rest := strings.Join(parts[baseIdx:], "/")
	if rest == "" {
		return "/"
	}
	return "/" + rest
}

func isBypassPath(path string, allowlist []string) bool {
	if len(allowlist) == 0 {
		return false
	}
	for _, prefix := range allowlist {
		if strings.HasPrefix(path, prefix) {
			return true
		}
	}
	return false
}

// extractCookieToken scans the raw Cookie header for a named cookie value.
// Only called from the registry branch; inference paths never reach here.
func extractCookieToken(headers *corev3.HeaderMap, cookieName string) string {
	for _, h := range headers.Headers {
		if !strings.EqualFold(h.Key, "cookie") {
			continue
		}
		raw := h.Value
		if raw == "" && h.RawValue != nil {
			raw = string(h.RawValue)
		}
		for _, part := range strings.Split(raw, "; ") {
			if k, v, ok := strings.Cut(part, "="); ok && k == cookieName {
				return v
			}
		}
	}
	return ""
}
