// Package model for models.
package model

import "time"

// Basedime for dimensions.
type Basedime struct {
	ID        int32      `json:"id,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
	Status    StatusEnum `json:"status,omitempty"`
	Code      string     `json:"code,omitempty"`
	Name      string     `json:"name,omitempty"`
}

// StatusEnum for level.
type StatusEnum = int16

// Status enums.
const (
	INACTIVE StatusEnum = 1
	ACTIVE   StatusEnum = 2
)
