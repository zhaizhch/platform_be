package cache

import (
	"time"
)

// Cache is the root interface aggregating caching functionalities
type Cache interface {
	AuthCache
	RateLimiterCache
}

// AuthCache caching functionalities for authorization
type AuthCache interface {
	DeleteAuthorization(key interface{})
	GetAuthorization(key interface{}) (interface{}, bool)
	SetAuthorizationWithTTL(key, auth interface{}, ttl time.Duration) bool
}

// RateLimiterCache caching functionalities for ratelimiter
type RateLimiterCache interface {
	EnableRateLimiter(key interface{}) bool
	SetRateLimiter(key interface{}) bool
	TruncateRateLimiter()
}
