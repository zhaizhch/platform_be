package internalapi

import (
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/types"
)

func TestAreOrgUnitSlicesEqual(t *testing.T) {
	// 测试用的UUID
	uuid1 := types.NewUUID()
	uuid2 := types.NewUUID()

	tests := []struct {
		name     string
		sliceA   []*OrgUnit
		sliceB   []*OrgUnit
		expected bool
	}{
		{
			name:     "empty slice",
			sliceA:   []*OrgUnit{},
			sliceB:   []*OrgUnit{},
			expected: true,
		},
		{
			name: "slices with same elements",
			sliceA: []*OrgUnit{
				{Type: types.OrgUnitTypeProject, ID: uuid1},
				{Type: types.OrgUnitTypeOrganization, ID: uuid2},
			},
			sliceB: []*OrgUnit{
				{Type: types.OrgUnitTypeOrganization, ID: uuid2},
				{Type: types.OrgUnitTypeProject, ID: uuid1},
			},
			expected: true,
		},
		{
			name: "slices with different elements",
			sliceA: []*OrgUnit{
				{Type: types.OrgUnitTypeProject, ID: uuid1},
			},
			sliceB: []*OrgUnit{
				{Type: "project", ID: uuid2},
			},
			expected: false,
		},
		{
			name: "slices with different lengths",
			sliceA: []*OrgUnit{
				{Type: types.OrgUnitTypeProject, ID: uuid1},
				{Type: types.OrgUnitTypeOrganization, ID: uuid2},
			},
			sliceB: []*OrgUnit{
				{Type: types.OrgUnitTypeOrganization, ID: uuid2},
			},
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := EqualOrgUnitSlice(tt.sliceA, tt.sliceB)
			if result != tt.expected {
				t.Errorf("%s: expect %v, got %v", tt.name, tt.expected, result)
			}
		})
	}
}
