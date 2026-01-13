package cache

import (
	"errors"
	"fmt"

	"github.com/dgraph-io/ristretto"
	"go.uber.org/zap"
)

var store = &Store{}

// Store contains core data structures and components of the caching system
type Store struct {
	initialized bool             // Initialization status flag
	authCache   *ristretto.Cache // Authotization cache
	ratelimiter *ristretto.Cache // ratelimiter cache
}

// NewStore creates a new cache store instance
func NewStore() (*Store, error) {
	authCache, err := ristretto.NewCache(&ristretto.Config{
		NumCounters: 1e6,    // 预期存储的 Key 数量的 10 倍（用于 TinyLFU 计数器）
		MaxCost:     100000, // 最大成本限制，set形参cost的累计值，不代表条数
		BufferItems: 64,     // 提升并发性能
	})
	if err != nil {
		err = fmt.Errorf("Error creating ristretto cache: %w", err)
		zap.S().Error(err)
		return nil, err
	}

	rateLimitCache, err := ristretto.NewCache(&ristretto.Config{
		NumCounters: 1e5,
		MaxCost:     100000,
		BufferItems: 16,
	})
	if err != nil {
		err = fmt.Errorf("Error creating ristretto cache: %w", err)
		zap.S().Error(err)
		return nil, err
	}

	tmp := &Store{
		initialized: true,
		authCache:   authCache,
		ratelimiter: rateLimitCache,
	}
	return tmp, nil
}

// Get retrieves the cache instance
// Returns:
//
//	Cache: Cache interface instance
//	error: Returns error if cache is not initialized
func Get() (Cache, error) {
	if !store.initialized {
		return nil, errors.New("cache is not initialized")
	}
	return store, nil
}

// init initializes the cache store
func init() {
	tmp, err := NewStore()
	if err != nil {
		zap.S().Fatalf("Error initializing cache: %v", err)
	}
	store = tmp
}
