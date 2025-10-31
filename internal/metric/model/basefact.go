package model

import "time"

// Basefact for facts.
type Basefact struct {
	ID        int64
	CreatedAt time.Time
}
