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
		return PlatformLevel
	case ScopeOrganization:
		return OrganizationLevel
	case ScopeProject:
		return ProjectLevel
	case ScopeQueue:
		return QueueLevel
	default:
		return ""
	}
}

// GetScopeTypeFromString get ScopeType type from the string type
func GetScopeTypeFromString(s string) ScopeType {
	switch s {
	case PlatformLevel:
		return ScopePlatform
	case OrganizationLevel:
		return ScopeOrganization
	case ProjectLevel:
		return ScopeProject
	case QueueLevel:
		return ScopeQueue
	default:
		return 0
	}
}
