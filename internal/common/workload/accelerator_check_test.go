package workload

import (
	"testing"

	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	"github.com/stretchr/testify/assert"
)

func TestRequestsAcceleratorForTrain(t *testing.T) {
	tests := []struct {
		name           string
		resourceGroups map[string]*commonpb.ComputingQuotaItem
		expected       bool
	}{
		{
			name:           "nil resource groups",
			resourceGroups: nil,
			expected:       false,
		},
		{
			name:           "empty resource groups",
			resourceGroups: map[string]*commonpb.ComputingQuotaItem{},
			expected:       false,
		},
		{
			name: "no accelerator - CPU only",
			resourceGroups: map[string]*commonpb.ComputingQuotaItem{
				"Worker": {
					ComputingResourceSpec: &commonpb.ComputingResourceSpec{
						MachineModel:     "CPU",
						AcceleratorCount: 0,
						CpuCores:         4,
						HostMemMib:       8192,
					},
					Replica: 1,
				},
			},
			expected: false,
		},
		{
			name: "single role with GPU",
			resourceGroups: map[string]*commonpb.ComputingQuotaItem{
				"Worker": {
					ComputingResourceSpec: &commonpb.ComputingResourceSpec{
						MachineModel:     "A100",
						AcceleratorCount: 2,
						CpuCores:         8,
						HostMemMib:       16384,
					},
					Replica: 1,
				},
			},
			expected: true,
		},
		{
			name: "multiple roles with GPU in one",
			resourceGroups: map[string]*commonpb.ComputingQuotaItem{
				"Master": {
					ComputingResourceSpec: &commonpb.ComputingResourceSpec{
						MachineModel:     "CPU",
						AcceleratorCount: 0,
						CpuCores:         4,
						HostMemMib:       8192,
					},
					Replica: 1,
				},
				"Worker": {
					ComputingResourceSpec: &commonpb.ComputingResourceSpec{
						MachineModel:     "V100",
						AcceleratorCount: 4,
						CpuCores:         16,
						HostMemMib:       32768,
					},
					Replica: 2,
				},
			},
			expected: true,
		},
		{
			name: "multiple roles all without GPU",
			resourceGroups: map[string]*commonpb.ComputingQuotaItem{
				"Master": {
					ComputingResourceSpec: &commonpb.ComputingResourceSpec{
						MachineModel:     "CPU",
						AcceleratorCount: 0,
						CpuCores:         4,
						HostMemMib:       8192,
					},
					Replica: 1,
				},
				"Worker": {
					ComputingResourceSpec: &commonpb.ComputingResourceSpec{
						MachineModel:     "CPU",
						AcceleratorCount: 0,
						CpuCores:         8,
						HostMemMib:       16384,
					},
					Replica: 2,
				},
			},
			expected: false,
		},
		{
			name: "nil quota item",
			resourceGroups: map[string]*commonpb.ComputingQuotaItem{
				"Worker": nil,
			},
			expected: false,
		},
		{
			name: "nil computing resource spec",
			resourceGroups: map[string]*commonpb.ComputingQuotaItem{
				"Worker": {
					ComputingResourceSpec: nil,
				},
			},
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := AcceleratorCheck(tt.resourceGroups)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestRequestsAcceleratorForBatchInfer(t *testing.T) {
	tests := []struct {
		name           string
		resourceConfig map[string]*commonpb.ComputingQuotaItem
		expected       bool
	}{
		{
			name:           "nil resource config",
			resourceConfig: nil,
			expected:       false,
		},
		{
			name:           "empty resource config",
			resourceConfig: map[string]*commonpb.ComputingQuotaItem{},
			expected:       false,
		},
		{
			name: "with GPU",
			resourceConfig: map[string]*commonpb.ComputingQuotaItem{
				"Worker": {
					ComputingResourceSpec: &commonpb.ComputingResourceSpec{
						MachineModel:     "A100",
						AcceleratorCount: 1,
						CpuCores:         8,
						HostMemMib:       16384,
					},
					Replica: 1,
				},
			},
			expected: true,
		},
		{
			name: "without GPU",
			resourceConfig: map[string]*commonpb.ComputingQuotaItem{
				"Worker": {
					ComputingResourceSpec: &commonpb.ComputingResourceSpec{
						MachineModel:     "CPU",
						AcceleratorCount: 0,
						CpuCores:         4,
						HostMemMib:       8192,
					},
					Replica: 1,
				},
			},
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := AcceleratorCheck(tt.resourceConfig)
			assert.Equal(t, tt.expected, result)
		})
	}
}
