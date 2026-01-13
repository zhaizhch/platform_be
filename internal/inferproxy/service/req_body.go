package service

import (
	"bytes"
	"context"

	"gitlab.bjuci.io/platform-be/internal/inferproxy/common"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	ext_procv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/ext_proc/v3"
	extProcPb "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
	envoyTypePb "github.com/envoyproxy/go-control-plane/envoy/type/v3"
	"go.uber.org/zap"
)

const (
	// MaxInspectRequestBodyBytes request body最大解析字节数
	MaxInspectRequestBodyBytes = 100
)

// HandleRequestBody handle user request body
func (s *Service) HandleRequestBody(
	ctx context.Context,
	req *extProcPb.ProcessingRequest,
	extProCtx *ExtProcContext,
) *extProcPb.ProcessingResponse {
	if extProCtx == nil || extProCtx.hvalue == nil {
		return common.GenerateErrorResponse(
			envoyTypePb.StatusCode_Forbidden, "invalid header", common.ErrorCodeInvalidRequest)
	}

	// 1.未鉴权，走鉴权流程
	setHeaders := []*corev3.HeaderValueOption{}
	if !extProCtx.authAlready {
		res, headerValueOptions := s.authorizeInHandleRequestBody(ctx, extProCtx, req)
		if res != nil {
			return res
		}
		setHeaders = append(setHeaders, headerValueOptions...)
	}

	// 2.限流逻辑
	setHeaders = append(setHeaders, handleRateLimiter(extProCtx)...)

	return getSuccessRequestBodyResponse(setHeaders)
}

// authorizeInHandleRequestBody authorize when handle RequestBody
func (s *Service) authorizeInHandleRequestBody(
	ctx context.Context,
	extProcCtx *ExtProcContext,
	req *extProcPb.ProcessingRequest,
) (*extProcPb.ProcessingResponse, []*corev3.HeaderValueOption) {
	// 1.从body中获取modelID，
	if extProcCtx.hvalue.ModelID == "" {
		extProcCtx.hvalue.ModelID = getModelFromRequestBody(req.GetRequestBody().GetBody(), &extProcCtx.bodyBuf)
		extProcCtx.logger.Infof("get model from body [%d][%s]", extProcCtx.bodyBuf.Len(), extProcCtx.hvalue.ModelID)
	}

	// 2.没有获取到modelID，判断是否需要继续等待下一次body
	if extProcCtx.hvalue.ModelID == "" {
		// 如果是最后一次body，或者buf内缓存的body已经超过预期的字节数，返回Forbidden
		if req.GetRequestBody().EndOfStream || extProcCtx.bodyBuf.Len() > MaxInspectRequestBodyBytes {
			return generateErrorResponse(
				envoyTypePb.StatusCode_BadRequest,
				"miss model", common.ErrorCodeInvalidRequest), nil
		}
		return getDefaultRequestBodyResponse(), nil
	}

	// 3.鉴权（认证&&授权）
	authResp, res, err := s.authProcessor.AuthorizeInferenceService(ctx, extProcCtx.hvalue)
	if res != nil {
		if err != nil {
			extProcCtx.logger.Warn("failed to authorize inference", zap.Error(err))
		}
		return res, nil
	}

	extProcCtx.authAlready = true
	extProcCtx.logger.Infof("request body authorize success, %v", *extProcCtx.hvalue)

	// 4.根据鉴权结果生成header
	return nil, generateHeaderValueOptionsByAuthResponse(authResp, extProcCtx)
}

// getDefaultRequestBodyResponse return default request body response
func getDefaultRequestBodyResponse() *extProcPb.ProcessingResponse {
	response := &extProcPb.ProcessingResponse_RequestBody{}
	response.RequestBody = &extProcPb.BodyResponse{}
	response.RequestBody.Response = &extProcPb.CommonResponse{}
	response.RequestBody.Response.Status = extProcPb.CommonResponse_CONTINUE

	return &extProcPb.ProcessingResponse{Response: response}
}

// getSuccessRequestBodyResponse return success request body response
func getSuccessRequestBodyResponse(setHeaders []*corev3.HeaderValueOption) *extProcPb.ProcessingResponse {
	response := &extProcPb.ProcessingResponse_RequestBody{}
	response.RequestBody = &extProcPb.BodyResponse{}
	response.RequestBody.Response = &extProcPb.CommonResponse{}
	response.RequestBody.Response.Status = extProcPb.CommonResponse_CONTINUE
	response.RequestBody.Response.HeaderMutation = &extProcPb.HeaderMutation{}
	response.RequestBody.Response.HeaderMutation.SetHeaders = setHeaders

	// 对后面的数据没有依赖，显式的告诉网关忽略后续的数据
	modeOverride := &ext_procv3.ProcessingMode{}
	modeOverride.ResponseBodyMode = ext_procv3.ProcessingMode_NONE
	modeOverride.ResponseHeaderMode = ext_procv3.ProcessingMode_SKIP

	return &extProcPb.ProcessingResponse{Response: response, ModeOverride: modeOverride}
}

// getModelFromRequestBody 从body的前MaxInspectRequestBodyBytes字节获取model
func getModelFromRequestBody(body []byte, buf *bytes.Buffer) string {
	if buf.Len() < MaxInspectRequestBodyBytes {
		remain := MaxInspectRequestBodyBytes - buf.Len()
		if len(body) > remain {
			buf.Write(body[:remain])
		} else {
			buf.Write(body)
		}
	} else {
		return ""
	}

	// 字符串扫描
	data := buf.Bytes()
	idx := bytes.Index(data, []byte(`"model"`))
	if idx == -1 {
		return ""
	}

	// 从 "model" 往后找 :
	colon := bytes.IndexByte(data[idx:], ':')
	if colon == -1 {
		return ""
	}

	rest := data[idx+colon+1:]

	// 跳过空白
	rest = bytes.TrimLeft(rest, " \t\r\n")

	if len(rest) == 0 || rest[0] != '"' {
		return ""
	}

	rest = rest[1:]
	end := bytes.IndexByte(rest, '"')
	if end == -1 {
		return ""
	}

	return string(rest[:end])
}
