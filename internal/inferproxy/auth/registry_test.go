package auth

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

// stubHandler is a minimal Handler for testing dispatch logic.
type stubHandler struct {
	name      string
	matchID   string
	matchOK   bool
	authRes   *Result
	authErr   error
	callCount int
}

func (h *stubHandler) Name() string { return h.name }
func (h *stubHandler) Match(_ string) (string, bool) {
	return h.matchID, h.matchOK
}

func (h *stubHandler) Authorize(_ context.Context, _ *Request) (*Result, error) {
	h.callCount++
	return h.authRes, h.authErr
}

func TestRegistry_Match_FirstWins(t *testing.T) {
	r := &Registry{}
	h1 := &stubHandler{name: "first", matchOK: false}
	h2 := &stubHandler{name: "second", matchID: "id-2", matchOK: true}
	h3 := &stubHandler{name: "third", matchID: "id-3", matchOK: true}
	r.Register(h1)
	r.Register(h2)
	r.Register(h3)

	handler, resourceID, ok := r.Match("/any")
	if !ok {
		t.Fatal("expected match")
	}
	if handler.Name() != "second" {
		t.Errorf("expected handler %q, got %q", "second", handler.Name())
	}
	if resourceID != "id-2" {
		t.Errorf("expected resourceID %q, got %q", "id-2", resourceID)
	}
}

func TestRegistry_Match_NoMatch(t *testing.T) {
	r := &Registry{}
	r.Register(&stubHandler{name: "a", matchOK: false})

	_, _, ok := r.Match("/none")
	if ok {
		t.Fatal("expected no match")
	}
}

func TestRegistry_Match_Empty(t *testing.T) {
	r := &Registry{}
	_, _, ok := r.Match("/any")
	if ok {
		t.Fatal("expected no match on empty registry")
	}
}

func TestRegistry_MatchAppByTaskIDHeader(t *testing.T) {
	valid := uuid.New().String()
	r := &Registry{}
	r.Register(&stubHandler{name: AppHandlerName, matchOK: false})

	h, id, ok := r.MatchAppByTaskIDHeader(valid)
	if !ok {
		t.Fatal("expected match by task id header")
	}
	if h.Name() != AppHandlerName {
		t.Fatalf("handler: got %q", h.Name())
	}
	if id != valid {
		t.Fatalf("resource id: got %q", id)
	}

	_, _, ok = r.MatchAppByTaskIDHeader("")
	if ok {
		t.Fatal("expected no match for empty task id")
	}
	_, _, ok = r.MatchAppByTaskIDHeader("not-a-uuid")
	if ok {
		t.Fatal("expected no match for invalid uuid")
	}
}

func TestRegistry_AuthorizeWithCache_Error(t *testing.T) {
	r := &Registry{cache: &noopCache{}}
	h := &stubHandler{
		name:    "err",
		authErr: errors.New("rpc failed"),
	}

	_, err := r.AuthorizeWithCache(context.Background(), h, &Request{Token: "t", ResourceID: "r"})
	if err == nil {
		t.Fatal("expected error")
	}
	if h.callCount != 1 {
		t.Errorf("expected 1 call, got %d", h.callCount)
	}
}

func TestRegistry_AuthorizeWithCache_Success(t *testing.T) {
	r := &Registry{cache: &noopCache{}}
	h := &stubHandler{
		name:    "ok",
		authRes: &Result{Success: true, User: "42"},
	}

	result, err := r.AuthorizeWithCache(context.Background(), h, &Request{Token: "t", ResourceID: "r"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !result.Success {
		t.Error("expected success")
	}
	if result.User != "42" {
		t.Errorf("expected user %q, got %q", "42", result.User)
	}
}

// noopCache implements cache.Cache with no-op operations for testing.
type noopCache struct{}

func (c *noopCache) DeleteAuthorization(_ interface{})                  {}
func (c *noopCache) GetAuthorization(_ interface{}) (interface{}, bool) { return nil, false }
func (c *noopCache) SetAuthorizationWithTTL(_, _ interface{}, _ time.Duration) bool {
	return true
}
func (c *noopCache) EnableRateLimiter(_ interface{}) bool { return false }
func (c *noopCache) SetRateLimiter(_ interface{}) bool    { return true }
func (c *noopCache) TruncateRateLimiter()                 {}
