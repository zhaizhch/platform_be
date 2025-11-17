package model

import "time"

// Basefact for facts.
type Basefact struct {
	ID        int64     `json:"id,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}
