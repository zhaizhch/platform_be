package auth

import (
	"context"
	"strings"
	"time"

	"gitlab.bjuci.io/platform-be/internal/inferproxy/cache"
	"gitlab.bjuci.io/platform-be/internal/inferproxy/common"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

// Registry holds an ordered list of Handlers and provides path-based
// dispatch with unified caching. Handlers are tried in registration order;
// the first match wins.
type Registry struct {
	handlers []Handler
	cache    cache.Cache
}

// NewRegistry creates a Registry backed by the singleton auth cache.
func NewRegistry() (*Registry, error) {
	c, err := cache.Get()
	if err != nil {
		return nil, err
	}
	return &Registry{cache: c}, nil
}

// Register appends a handler to the registry.
func (r *Registry) Register(h Handler) {
	r.handlers = append(r.handlers, h)
}

// Match iterates handlers in registration order and returns the first match.
func (r *Registry) Match(path string) (Handler, string, bool) {
	for _, h := range r.handlers {
		if resourceID, ok := h.Match(path); ok {
			return h, resourceID, true
		}
	}
	return nil, "", false
}

// MatchAppByTaskIDHeader resolves the app handler when :path was rewritten and no longer
// contains /apps/... but the gateway set X-Aipilot-App-Task-Id.
func (r *Registry) MatchAppByTaskIDHeader(taskID string) (Handler, string, bool) {
	taskID = strings.TrimSpace(taskID)
	if taskID == "" {
		return nil, "", false
	}
	if _, err := uuid.Parse(taskID); err != nil {
		return nil, "", false
	}
	for _, h := range r.handlers {
		if h.Name() == AppHandlerName {
			return h, taskID, true
		}
	}
	return nil, "", false
}

// AuthorizeWithCache wraps handler.Authorize with unified cache logic.
// It returns domain-level results only; the caller (service layer) is
// responsible for converting errors to Envoy ProcessingResponse.
func (r *Registry) AuthorizeWithCache(
	ctx context.Context, h Handler, req *Request,
) (*Result, error) {
	cacheKey := h.Name() + common.StrDelimiter + req.Token +
		common.StrDelimiter + req.ResourceID

	if cached, ok := r.cache.GetAuthorization(cacheKey); ok {
		if result, ok := cached.(*Result); ok {
			zap.S().Infof("registry cache hit for handler=%s resource=%s", h.Name(), req.ResourceID)
			return result, nil
		}
		r.cache.DeleteAuthorization(cacheKey)
	}

	result, err := h.Authorize(ctx, req)
	if err != nil {
		return nil, err
	}

	ttl := 5 * time.Minute
	if !result.Success {
		ttl = time.Minute
	}
	r.cache.SetAuthorizationWithTTL(cacheKey, result, ttl)

	return result, nil
}
