package api

import "gitlab.bjuci.io/platform-be/internal/common/types"

// Priority defines priority type
type Priority int

const (
	// PriorityHigh high
	PriorityHigh Priority = 1000000
	// PriorityMedium medium
	PriorityMedium Priority = 1000
	// PriorityLow low
	PriorityLow Priority = -1
)

// PriorityMap maps priority string to int value
var PriorityMap = map[types.JobPriority]Priority{
	types.High:   PriorityHigh,
	types.Medium: PriorityMedium,
	types.Low:    PriorityLow,
}

// PriorityNotationMap maps priority int value to string notation
var PriorityNotationMap = map[Priority]types.JobPriority{
	PriorityHigh:   types.High,
	PriorityMedium: types.Medium,
	PriorityLow:    types.Low,
}

// String returns Priority's string notation
func (p Priority) String() string {
	return PriorityNotationMap[p]
}
