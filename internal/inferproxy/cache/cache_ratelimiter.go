package cache

// EnableRateLimiter whether enable ratelimiter or not
func (s *Store) EnableRateLimiter(key interface{}) bool {
	_, ok := s.ratelimiter.Get(key)
	return ok
}

// SetRateLimiter set user ratelimiter config
func (s *Store) SetRateLimiter(key interface{}) bool {
	return s.ratelimiter.Set(key, struct{}{}, 1)
}

// TruncateRateLimiter clear ratelimiter cache
func (s *Store) TruncateRateLimiter() {
	s.ratelimiter.Clear()
}
