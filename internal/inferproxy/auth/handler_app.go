package auth

import (
	"context"
	"strings"

	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/serving"
)

// AppAuthHandler handles authorization for APP tasks whose data-plane
// paths follow the pattern /apps/<task-uuid>/...
type AppAuthHandler struct {
	client pb.OnlineInferenceServiceClient
}

// NewAppAuthHandler creates a new AppAuthHandler.
func NewAppAuthHandler(client pb.OnlineInferenceServiceClient) *AppAuthHandler {
	return &AppAuthHandler{client: client}
}

// Name returns the handler identifier for cache keys.
func (h *AppAuthHandler) Name() string { return "app" }

// Match checks if the path matches /apps/<task-id>/... and returns the task-id.
func (h *AppAuthHandler) Match(path string) (string, bool) {
	if !strings.HasPrefix(path, "/apps/") {
		return "", false
	}
	trimmed := strings.TrimPrefix(path, "/apps/")
	segments := strings.SplitN(trimmed, "/", 2)
	if len(segments) > 0 && segments[0] != "" {
		return segments[0], true
	}
	return "", false
}

// Authorize calls the backend AuthorizeAppService RPC and maps the response.
func (h *AppAuthHandler) Authorize(ctx context.Context, req *Request) (*Result, error) {
	header := &pbcommon.Header{Token: req.Token}
	if req.ProjectID != "" || req.OrganizationID != "" {
		header.Context = &pbcommon.Context{
			ProjectId:      req.ProjectID,
			OrganizationId: req.OrganizationID,
		}
	}

	resp, err := h.client.AuthorizeAppService(ctx, &pb.AuthorizeAppServiceRequest{
		Header: header,
		TaskId: req.ResourceID,
	})
	if err != nil {
		return nil, err
	}

	result := &Result{Success: resp.Success}
	if resp.Success {
		result.User = resp.UserId
		for _, kv := range resp.IdentityHeaders {
			result.Headers = append(result.Headers, &HeaderKV{Key: kv.Key, Value: kv.Value})
		}
	}
	return result, nil
}
