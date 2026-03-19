package auth

import "context"

// Request contains common fields for authorization by a registered handler.
type Request struct {
	Token          string
	ResourceID     string // task-id, session-id, etc.
	ProjectID      string
	OrganizationID string
	Path           string
}

// Result is the unified result from any registered auth handler.
// The handler decides which headers to inject; the proxy layer does not
// distinguish between identity headers and handler-specific headers.
type Result struct {
	Success bool
	User    string      // for rate limiting
	Headers []*HeaderKV // all headers to inject upstream
}

// HeaderKV is a simple key-value pair for HTTP headers.
type HeaderKV struct {
	Key   string
	Value string
}

// Handler is the pluggable interface for each non-inference service type.
// Authorize returns a domain-level result only; Envoy ProcessingResponse
// construction is handled by the service layer, keeping auth handlers free
// of Envoy dependencies and easy to unit-test.
type Handler interface {
	// Name returns a unique identifier for this handler (used in cache keys).
	Name() string
	// Match checks whether the request path belongs to this handler.
	// On match it returns the extracted resource identifier (e.g. task-id).
	Match(path string) (resourceID string, matched bool)
	// Authorize performs the actual authorization against the backend.
	Authorize(ctx context.Context, req *Request) (*Result, error)
}
