// Package cache tinylfu cache
package cache

import (
	"time"
)

// SetAuthorizationWithTTL store key and value with ttl time
func (t *Store) SetAuthorizationWithTTL(key, auth interface{}, ttl time.Duration) bool {
	if t.authCache == nil {
		return false
	}

	return t.authCache.SetWithTTL(key, auth, 1, ttl)
}

// GetAuthorization return the authorization of key
func (t *Store) GetAuthorization(key interface{}) (interface{}, bool) {
	if t.authCache == nil {
		return nil, false
	}

	return t.authCache.Get(key)
}

// DeleteAuthorization delete the authorization of the key provided
func (t *Store) DeleteAuthorization(key interface{}) {
	if t.authCache == nil {
		return
	}

	t.authCache.Del(key)
}
