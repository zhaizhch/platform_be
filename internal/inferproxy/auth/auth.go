// Package auth ext_proc authorize
package auth

import (
	"context"
	"fmt"
	"time"

	"gitlab.bjuci.io/platform-be/internal/inferproxy/cache"
	"gitlab.bjuci.io/platform-be/internal/inferproxy/common"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/serving"

	extProcPb "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
	envoyTypePb "github.com/envoyproxy/go-control-plane/envoy/type/v3"
	"go.uber.org/zap"
)

// Processor handle authorization and authentication
type Processor struct {
	client pb.OnlineInferenceServiceClient
	cache  cache.Cache
}

// NewProcessor init and return *Processor
func NewProcessor(client pb.OnlineInferenceServiceClient) (*Processor, error) {
	c, err := cache.Get()
	if err != nil {
		return nil, err
	}

	return &Processor{
		client: client,
		cache:  c,
	}, nil
}

// AuthorizeInferenceService infercenter authorize
func (s *Processor) AuthorizeInferenceService(
	ctx context.Context,
	hValue *common.HeaderValue,
) (authResp *pb.AuthorizeInferenceServiceResponse, proRes *extProcPb.ProcessingResponse, err error) {
	// 1.缓存获取
	cacheKey := getAuthCacheKey(hValue.AuthHeader, hValue.ModelID)
	if cacheRes, ok := s.cache.GetAuthorization(cacheKey); ok {
		authResp, ok = cacheRes.(*pb.AuthorizeInferenceServiceResponse)
		if !ok {
			zap.S().Errorf("Invalid cache response for model %s: %v", hValue.ModelID, cacheRes)
			s.cache.DeleteAuthorization(cacheKey)
		} else {
			zap.S().Infof("get cache success for model %s: %v", hValue.ModelID, cacheRes)
		}
	}

	// 2.缓存获取失败，调infercenter鉴权
	if authResp == nil {
		authResp, proRes, err = authorizeInferenceServiceByClient(ctx, s.client, hValue)
		if err != nil {
			return authResp, proRes, err
		}

		if authResp.Success {
			s.cache.SetAuthorizationWithTTL(cacheKey, authResp, time.Minute*5)
		} else {
			s.cache.SetAuthorizationWithTTL(cacheKey, authResp, time.Minute)
		}
	}

	// 3.判断授权结果
	if !authResp.Success {
		return nil, common.GenerateErrorResponse(
			envoyTypePb.StatusCode_Unauthorized,
			fmt.Sprintf("Authorization failed for model %s", hValue.ModelID),
			common.ErrorCodeAuthentication), fmt.Errorf("Authorization denied for model %s", hValue.ModelID)
	}
	return authResp, nil, nil
}

// getAuthCacheKey lru cache key
func getAuthCacheKey(token, modelID string) string {
	buf := make([]byte, 0, len(token)+len(modelID)+len(common.StrDelimiter))
	buf = append(buf, token...)
	buf = append(buf, common.StrDelimiter...)
	buf = append(buf, modelID...)
	return string(buf)
}

// authorizeInferenceServiceByClient authorize by infercenter rpc func
func authorizeInferenceServiceByClient(
	ctx context.Context,
	client pb.OnlineInferenceServiceClient,
	hValue *common.HeaderValue,
) (*pb.AuthorizeInferenceServiceResponse, *extProcPb.ProcessingResponse, error) {
	// Build Header for RPC call to infercenter, which will handle authentication via its interceptor
	header := &pbcommon.Header{
		Token: hValue.AuthHeader,
	}
	if hValue.ProjectID != "" || hValue.OrganizationID != "" {
		header.Context = &pbcommon.Context{}
		if hValue.ProjectID != "" {
			header.Context.ProjectId = hValue.ProjectID
		}
		if hValue.OrganizationID != "" {
			header.Context.OrganizationId = hValue.OrganizationID
		}
	}

	authResp, err := client.AuthorizeInferenceService(ctx, &pb.AuthorizeInferenceServiceRequest{
		Header:  header,
		ModelId: hValue.ModelID,
	})
	if err != nil {
		return nil, common.GenerateErrorResponse(
			envoyTypePb.StatusCode_ServiceUnavailable,
			"Authorization failed", common.ErrorCodeServiceUnavailable,
		), fmt.Errorf("Authorization failed for model %s: %w", hValue.ModelID, err)
	}
	return authResp, nil, nil
}
