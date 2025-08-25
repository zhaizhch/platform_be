package internalapi

// EqualOrgUnitSlice verify if the two OrgUnit slice contain exact same elements
// the order of elements is insensitive
func EqualOrgUnitSlice(a, b []OrgUnit) bool {
	if len(a) != len(b) {
		return false
	}

	counts := make(map[OrgUnit]int, len(a))
	for _, t := range a {
		counts[t]++
	}

	for _, t := range b {
		if counts[t] <= 0 {
			return false
		}
		counts[t]--
	}

	return true
}

// EqualOrgUnitWithAncestor verify if the two OrgUnitWithAncestor type inputs are same
func EqualOrgUnitWithAncestor(a, b *OrgUnitWithAncestor) bool {
	//a and b are the same object or both nil
	if a == b {
		return true
	}

	if a == nil || b == nil {
		return false
	}

	if a.Type != b.Type ||
		a.ID != b.ID ||
		a.Name != b.Name {
		return false
	}

	// check Parent recursively
	return EqualOrgUnitWithAncestor(a.Parent, b.Parent)
}

// EqualOrgUnitWithAncestorMap verify if the two maps are same
func EqualOrgUnitWithAncestorMap(mapA, mapB map[string]OrgUnitWithAncestor) bool {
	if len(mapA) != len(mapB) {
		return false
	}

	for key, valA := range mapA {
		valB, exists := mapB[key]
		if !exists || !EqualOrgUnitWithAncestor(&valA, &valB) {
			return false
		}
	}
	return true
}

// OrgUnitWithAncestorSliceToMap  convert the OrgUnitWithAncestor type slice to map
func OrgUnitWithAncestorSliceToMap(slice []OrgUnitWithAncestor) map[string]OrgUnitWithAncestor {
	if slice == nil {
		return nil
	}

	result := make(map[string]OrgUnitWithAncestor, len(slice))
	for i := range slice {
		result[slice[i].ID.String()] = slice[i]
	}
	return result
}
