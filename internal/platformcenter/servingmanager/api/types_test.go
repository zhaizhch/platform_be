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

func TestServingTaskType_IsApp_AndInternalRestrictions(t *testing.T) {
	assert.True(t, ServingTaskTypeAppGeneral.IsApp())
	assert.True(t, ServingTaskTypeAppInternalDataLabel.IsApp())
	assert.True(t, ServingTaskTypeAppInternalJupyter.IsApp())
	assert.False(t, ServingTaskTypeInference.IsApp())
	assert.False(t, ServingTaskType(199).IsApp())
	assert.False(t, ServingTaskType(201).IsApp())

	assert.True(t, ServingTaskTypeAppInternalDataLabel.UsesInternalAppControlPlaneRestrictions())
	assert.True(t, ServingTaskTypeAppInternalJupyter.UsesInternalAppControlPlaneRestrictions())
	assert.False(t, ServingTaskTypeAppGeneral.UsesInternalAppControlPlaneRestrictions())

	assert.True(t, ServingTaskTypeAppGeneral.IsGeneralApp())
	assert.True(t, ServingTaskTypeAppAgent.IsGeneralApp())
	assert.False(t, ServingTaskTypeAppInternalDataLabel.IsGeneralApp())
	assert.False(t, ServingTaskTypeInference.IsGeneralApp())

	assert.True(t, ServingTaskTypeAppGeneral.ForbidsModel())
	assert.False(t, ServingTaskTypeAppInternalDataLabel.ForbidsModel())
	assert.False(t, ServingTaskTypeAppInternalJupyter.ForbidsModel())
	assert.False(t, ServingTaskTypeInference.ForbidsModel())

	assert.Equal(t, "labelstudio", ServingTaskTypeAppInternalDataLabel.AppGatewayKindSegment())
	assert.Equal(t, "jupyter", ServingTaskTypeAppInternalJupyter.AppGatewayKindSegment())
	assert.Equal(t, "agent", ServingTaskTypeAppAgent.AppGatewayKindSegment())
	assert.Equal(t, "", ServingTaskTypeAppGeneral.AppGatewayKindSegment())
	assert.Equal(t, "", ServingTaskTypeAppMCPServer.AppGatewayKindSegment())
}
