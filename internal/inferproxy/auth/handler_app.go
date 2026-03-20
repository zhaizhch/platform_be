package auth

import (
	"context"
	"strings"

	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/serving"

	"github.com/google/uuid"
)

// AppHandlerName is the registry name for AppAuthHandler (used by service layer dispatch).
const AppHandlerName = "app"

// AppAuthHandler handles authorization for APP tasks whose data-plane paths are:
//   - /apps/<task-uuid>/...
//   - /apps/labelstudio|jupyter|agent/<task-uuid>/...
//
// /apps/serving/... is excluded (legacy inference). Kind segments must match api.ServingTaskType.AppGatewayKindSegment().
type AppAuthHandler struct {
	client pb.OnlineInferenceServiceClient
}

// NewAppAuthHandler creates a new AppAuthHandler.
func NewAppAuthHandler(client pb.OnlineInferenceServiceClient) *AppAuthHandler {
	return &AppAuthHandler{client: client}
}

// Name returns the handler identifier for cache keys.
func (h *AppAuthHandler) Name() string { return AppHandlerName }

// Match returns the task UUID from an APP gateway path. Task id must be a valid UUID string.
func (h *AppAuthHandler) Match(path string) (string, bool) {
	if !strings.HasPrefix(path, "/apps/") {
		return "", false
	}
	if strings.HasPrefix(path, "/apps/serving/") {
		return "", false
	}
	trimmed := strings.TrimPrefix(path, "/apps/")
	parts := strings.Split(trimmed, "/")
	if len(parts) == 0 || parts[0] == "" {
		return "", false
	}
	switch parts[0] {
	case "labelstudio", "jupyter", "agent":
		if len(parts) < 2 {
			return "", false
		}
		if _, err := uuid.Parse(parts[1]); err != nil {
			return "", false
		}
		return parts[1], true
	default:
		if _, err := uuid.Parse(parts[0]); err != nil {
			return "", false
		}
		return parts[0], true
	}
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
