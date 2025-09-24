package types

// ScopeType maps to the ScopeType defined in pm_delete.proto
type ScopeType int32

const (
	// ScopePlatform maps to "SCOPE_PLATFORM"
	ScopePlatform ScopeType = iota + 1
	// 	ScopeOrganization maps to "SCOPE_ORGANIZATION"
	ScopeOrganization
	// 	ScopeProject maps to "SCOPE_PROJECT"
	ScopeProject
	// ScopeQueue maps to "SCOPE_QUEUE"
	ScopeQueue
)

// String returns the string of the ScopeType
func (scope ScopeType) String() string {
	switch scope {
	case ScopePlatform:
		return "Platform"
	case ScopeOrganization:
		return "Organization"
	case ScopeProject:
		return "Project"
	case ScopeQueue:
		return "Queue"
	default:
		return ""
	}
}
