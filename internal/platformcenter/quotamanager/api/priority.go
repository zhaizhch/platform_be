package api

// Priority defines priority type
type Priority int

const (
	// PriorityHigh high
	PriorityHigh Priority = 1000000
	// PriorityGuaranteed medium
	PriorityGuaranteed Priority = 1000
	// PriorityNonGuaranteed low
	PriorityNonGuaranteed Priority = -1
)

// QuotaPriority define quota priority string type
type QuotaPriority = string

const (
	// High type
	High QuotaPriority = "high"
	// Guaranteed type
	Guaranteed QuotaPriority = "guaranteed"
	// NonGuaranteed type
	NonGuaranteed QuotaPriority = "non-guaranteed"
)

// PriorityMap maps priority string to int value
var PriorityMap = map[QuotaPriority]Priority{
	High:          PriorityHigh,
	Guaranteed:    PriorityGuaranteed,
	NonGuaranteed: PriorityNonGuaranteed,
}

// PriorityNotationMap maps priority int value to string notation
var PriorityNotationMap = map[Priority]QuotaPriority{
	PriorityHigh:          High,
	PriorityGuaranteed:    Guaranteed,
	PriorityNonGuaranteed: NonGuaranteed,
}

// String returns Priority's string notation
func (p Priority) String() string {
	return PriorityNotationMap[p]
}
