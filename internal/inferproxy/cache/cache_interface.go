package cache

import (
	"time"
)

// Cache is the root interface aggregating caching functionalities
type Cache interface {
	AuthCache
}

// AuthCache caching functionalities for authorization
type AuthCache interface {
	DeleteAuthorization(key interface{})
	GetAuthorization(key interface{}) (interface{}, bool)
	SetAuthorizationWithTTL(key, auth interface{}, ttl time.Duration) bool
}
