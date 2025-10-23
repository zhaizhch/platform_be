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
		return "platform"
	case ScopeOrganization:
		return "organization"
	case ScopeProject:
		return "project"
	case ScopeQueue:
		return "queue"
	default:
		return ""
	}
}

// GetScopeTypeFromString get ScopeType type from the string type
func GetScopeTypeFromString(s string) ScopeType {
	switch s {
	case "platform":
		return ScopePlatform
	case "organization":
		return ScopeOrganization
	case "project":
		return ScopeProject
	case "queue":
		return ScopeQueue
	default:
		return 0
	}
}
