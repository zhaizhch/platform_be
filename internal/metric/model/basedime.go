// Package model for models.
package model

import "time"

// Basedime for dimensions.
type Basedime struct {
	ID        int32
	CreatedAt time.Time
	UpdatedAt time.Time
	Status    StatusEnum
	Code      string
	Name      string
}

// StatusEnum for level.
type StatusEnum = int16

// Status enums.
const (
	INACTIVE StatusEnum = 1
	ACTIVE   StatusEnum = 2
)
