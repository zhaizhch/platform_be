package api

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestServingTaskState_String(t *testing.T) {
	tests := []struct {
		name     string
		state    ServingTaskState
		expected string
	}{
		{
			name:     "unspecified",
			state:    ServingTaskStateUnspecified,
			expected: "unspecified",
		},
		{
			name:     "not deployed",
			state:    ServingTaskStateNotDeployed,
			expected: "undeployed",
		},
		{
			name:     "deploying",
			state:    ServingTaskStateDeploying,
			expected: "deploying",
		},
		{
			name:     "deployed",
			state:    ServingTaskStateDeployed,
			expected: "deployed",
		},
		{
			name:     "deploy failed",
			state:    ServingTaskStateDeployFailed,
			expected: "deploy_failed",
		},
		{
			name:     "stopping",
			state:    ServingTaskStateStopping,
			expected: "stopping",
		},
		{
			name:     "scaling",
			state:    ServingTaskStateScaling,
			expected: "scaling",
		},
		{
			name:     "unknown state",
			state:    ServingTaskState(999),
			expected: "unspecified",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, tt.state.String())
		})
	}
}
