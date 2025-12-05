package fsm

import (
	"testing"

	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"
	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbjm "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/jobmanager"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDecodeFromStateString(t *testing.T) {
	tests := []struct {
		name            string
		stateStr        string
		expectedState   api.ServingTaskState
		expectedOngoing api.ServingOngoingStatus
		expectError     bool
	}{
		{
			name:            "only main state - undeployed",
			stateStr:        "undeployed",
			expectedState:   api.ServingTaskStateNotDeployed,
			expectedOngoing: api.ServingOngoingStatusUnknown,
			expectError:     false,
		},
		{
			name:            "only main state - deploying",
			stateStr:        "deploying",
			expectedState:   api.ServingTaskStateDeploying,
			expectedOngoing: api.ServingOngoingStatusUnknown,
			expectError:     false,
		},
		{
			name:            "only main state - deployed",
			stateStr:        "deployed",
			expectedState:   api.ServingTaskStateDeployed,
			expectedOngoing: api.ServingOngoingStatusUnknown,
			expectError:     false,
		},
		{
			name:            "state with ongoing status - deploying:1",
			stateStr:        "deploying:1",
			expectedState:   api.ServingTaskStateDeploying,
			expectedOngoing: api.ServingOngoingStatusSending,
			expectError:     false,
		},
		{
			name:            "state with ongoing status - deploying:2",
			stateStr:        "deploying:2",
			expectedState:   api.ServingTaskStateDeploying,
			expectedOngoing: api.ServingOngoingStatusPending,
			expectError:     false,
		},
		{
			name:            "state with ongoing status - deploying:3",
			stateStr:        "deploying:3",
			expectedState:   api.ServingTaskStateDeploying,
			expectedOngoing: api.ServingOngoingStatusInProgress,
			expectError:     false,
		},
		{
			name:            "state with ongoing status - scaling:2",
			stateStr:        "scaling:2",
			expectedState:   api.ServingTaskStateScaling,
			expectedOngoing: api.ServingOngoingStatusPending,
			expectError:     false,
		},
		{
			name:            "state with ongoing status - scaling:3",
			stateStr:        "scaling:3",
			expectedState:   api.ServingTaskStateScaling,
			expectedOngoing: api.ServingOngoingStatusInProgress,
			expectError:     false,
		},
		{
			name:            "state with ongoing status - stopping:3",
			stateStr:        "stopping:3",
			expectedState:   api.ServingTaskStateStopping,
			expectedOngoing: api.ServingOngoingStatusInProgress,
			expectError:     false,
		},
		{
			name:            "invalid format - multiple colons",
			stateStr:        "deploying:1:2",
			expectedState:   api.ServingTaskStateUnspecified,
			expectedOngoing: api.ServingOngoingStatusUnknown,
			expectError:     true,
		},
		{
			name:            "invalid main state",
			stateStr:        "unknown_state",
			expectedState:   api.ServingTaskStateUnspecified,
			expectedOngoing: api.ServingOngoingStatusUnknown,
			expectError:     true,
		},
		{
			name:            "invalid ongoing status - not a number",
			stateStr:        "deploying:abc",
			expectedState:   api.ServingTaskStateUnspecified,
			expectedOngoing: api.ServingOngoingStatusUnknown,
			expectError:     true,
		},
		{
			name:            "deploy_failed state",
			stateStr:        "deploy_failed",
			expectedState:   api.ServingTaskStateDeployFailed,
			expectedOngoing: api.ServingOngoingStatusUnknown,
			expectError:     false,
		},
		{
			name:            "stopping state without ongoing",
			stateStr:        "stopping",
			expectedState:   api.ServingTaskStateStopping,
			expectedOngoing: api.ServingOngoingStatusUnknown,
			expectError:     false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			state, ongoing, err := DecodeFromStateString(tt.stateStr)

			if tt.expectError {
				assert.Error(t, err)
				assert.Equal(t, api.ServingTaskStateUnspecified, state)
				assert.Equal(t, api.ServingOngoingStatusUnknown, ongoing)
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tt.expectedState, state)
				assert.Equal(t, tt.expectedOngoing, ongoing)
			}
		})
	}
}

func TestParseMainState(t *testing.T) {
	tests := []struct {
		name          string
		stateStr      string
		expectedState api.ServingTaskState
		expectError   bool
	}{
		{
			name:          "unspecified",
			stateStr:      "unspecified",
			expectedState: api.ServingTaskStateUnspecified,
			expectError:   false,
		},
		{
			name:          "undeployed",
			stateStr:      "undeployed",
			expectedState: api.ServingTaskStateNotDeployed,
			expectError:   false,
		},
		{
			name:          "deploying",
			stateStr:      "deploying",
			expectedState: api.ServingTaskStateDeploying,
			expectError:   false,
		},
		{
			name:          "deployed",
			stateStr:      "deployed",
			expectedState: api.ServingTaskStateDeployed,
			expectError:   false,
		},
		{
			name:          "deploy_failed",
			stateStr:      "deploy_failed",
			expectedState: api.ServingTaskStateDeployFailed,
			expectError:   false,
		},
		{
			name:          "stopping",
			stateStr:      "stopping",
			expectedState: api.ServingTaskStateStopping,
			expectError:   false,
		},
		{
			name:          "scaling",
			stateStr:      "scaling",
			expectedState: api.ServingTaskStateScaling,
			expectError:   false,
		},
		{
			name:          "unknown state",
			stateStr:      "unknown",
			expectedState: api.ServingTaskStateUnspecified,
			expectError:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			state, err := parseMainState(tt.stateStr)

			if tt.expectError {
				assert.Error(t, err)
				assert.Equal(t, api.ServingTaskStateUnspecified, state)
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tt.expectedState, state)
			}
		})
	}
}

func TestMapTaskStateToFSMState(t *testing.T) {
	tests := []struct {
		name          string
		taskState     api.ServingTaskState
		ongoingStatus api.ServingOngoingStatus
		expected      string
	}{
		{
			name:          "state with unknown ongoing",
			taskState:     api.ServingTaskStateDeployed,
			ongoingStatus: api.ServingOngoingStatusUnknown,
			expected:      "deployed",
		},
		{
			name:          "state with ongoing status",
			taskState:     api.ServingTaskStateDeploying,
			ongoingStatus: api.ServingOngoingStatusSending,
			expected:      "deploying:1",
		},
		{
			name:          "state with pending ongoing",
			taskState:     api.ServingTaskStateDeploying,
			ongoingStatus: api.ServingOngoingStatusPending,
			expected:      "deploying:2",
		},
		{
			name:          "state with in_progress ongoing",
			taskState:     api.ServingTaskStateDeploying,
			ongoingStatus: api.ServingOngoingStatusInProgress,
			expected:      "deploying:3",
		},
		{
			name:          "scaling with in_progress",
			taskState:     api.ServingTaskStateScaling,
			ongoingStatus: api.ServingOngoingStatusInProgress,
			expected:      "scaling:3",
		},
		{
			name:          "stopping with in_progress",
			taskState:     api.ServingTaskStateStopping,
			ongoingStatus: api.ServingOngoingStatusInProgress,
			expected:      "stopping:3",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := MapTaskStateToFSMState(tt.taskState, tt.ongoingStatus)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestInferNewStateFromJobStatus(t *testing.T) {
	tests := []struct {
		name            string
		currentStateStr string
		jobState        commonpb.JobState
		jobStatus       *pbjm.JobStatus
		expected        string
		expectError     bool
	}{
		{
			name:            "empty current state - PENDING",
			currentStateStr: "",
			jobState:        commonpb.JobState_PENDING,
			jobStatus:       nil,
			expected:        "deploying:2",
			expectError:     false,
		},
		{
			name:            "empty current state - SCHEDULED",
			currentStateStr: "",
			jobState:        commonpb.JobState_SCHEDULED,
			jobStatus:       nil,
			expected:        "deploying:3",
			expectError:     false,
		},
		{
			name:            "empty current state - STARTING",
			currentStateStr: "",
			jobState:        commonpb.JobState_STARTING,
			jobStatus:       nil,
			expected:        "deploying:3",
			expectError:     false,
		},
		{
			name:            "empty current state - RUNNING without scale op",
			currentStateStr: "",
			jobState:        commonpb.JobState_RUNNING,
			jobStatus:       &pbjm.JobStatus{},
			expected:        "deployed",
			expectError:     false,
		},
		{
			name:            "empty current state - RUNNING with scale op (scheduled)",
			currentStateStr: "",
			jobState:        commonpb.JobState_RUNNING,
			jobStatus: &pbjm.JobStatus{
				OngoingScaleOp: &pbjm.JobScaleOperation{
					Scheduled: true,
				},
			},
			expected:    "scaling:3",
			expectError: false,
		},
		{
			name:            "empty current state - RUNNING with scale op (not scheduled)",
			currentStateStr: "",
			jobState:        commonpb.JobState_RUNNING,
			jobStatus: &pbjm.JobStatus{
				OngoingScaleOp: &pbjm.JobScaleOperation{
					Scheduled: false,
				},
			},
			expected:    "scaling:2",
			expectError: false,
		},
		{
			name:            "empty current state - STOPPING",
			currentStateStr: "",
			jobState:        commonpb.JobState_STOPPING,
			jobStatus:       nil,
			expected:        "stopping:3",
			expectError:     false,
		},
		{
			name:            "empty current state - STOPPED",
			currentStateStr: "",
			jobState:        commonpb.JobState_STOPPED,
			jobStatus:       nil,
			expected:        "stopping:3",
			expectError:     false,
		},
		{
			name:            "empty current state - SUCCEEDED",
			currentStateStr: "",
			jobState:        commonpb.JobState_SUCCEEDED,
			jobStatus:       nil,
			expected:        "deploy_failed",
			expectError:     false,
		},
		{
			name:            "empty current state - FAILED",
			currentStateStr: "",
			jobState:        commonpb.JobState_FAILED,
			jobStatus:       nil,
			expected:        "deploy_failed",
			expectError:     false,
		},
		{
			name:            "empty current state - DELETED",
			currentStateStr: "",
			jobState:        commonpb.JobState_DELETED,
			jobStatus:       nil,
			expected:        "undeployed",
			expectError:     false,
		},
		{
			name:            "from deploying to RUNNING",
			currentStateStr: "deploying:3",
			jobState:        commonpb.JobState_RUNNING,
			jobStatus:       nil,
			expected:        "deployed",
			expectError:     false,
		},
		{
			name:            "from deployed to RUNNING without scale op",
			currentStateStr: "deployed",
			jobState:        commonpb.JobState_RUNNING,
			jobStatus:       &pbjm.JobStatus{},
			expected:        "deployed",
			expectError:     false,
		},
		{
			name:            "from deployed to RUNNING with scale op (scheduled)",
			currentStateStr: "deployed",
			jobState:        commonpb.JobState_RUNNING,
			jobStatus: &pbjm.JobStatus{
				OngoingScaleOp: &pbjm.JobScaleOperation{
					Scheduled: true,
				},
			},
			expected:    "scaling:3",
			expectError: false,
		},
		{
			name:            "from deployed to RUNNING with scale op (not scheduled)",
			currentStateStr: "deployed",
			jobState:        commonpb.JobState_RUNNING,
			jobStatus: &pbjm.JobStatus{
				OngoingScaleOp: &pbjm.JobScaleOperation{
					Scheduled: false,
				},
			},
			expected:    "scaling:2",
			expectError: false,
		},
		{
			name:            "from scaling to RUNNING",
			currentStateStr: "scaling:3",
			jobState:        commonpb.JobState_RUNNING,
			jobStatus:       nil,
			expected:        "deployed",
			expectError:     false,
		},
		{
			name:            "from stopping to RUNNING",
			currentStateStr: "stopping:3",
			jobState:        commonpb.JobState_RUNNING,
			jobStatus:       nil,
			expected:        "deployed",
			expectError:     false,
		},
		{
			name:            "invalid current state string",
			currentStateStr: "invalid:state",
			jobState:        commonpb.JobState_RUNNING,
			jobStatus:       nil,
			expected:        "",
			expectError:     true,
		},
		{
			name:            "invalid job state",
			currentStateStr: "",
			jobState:        commonpb.JobState_JOB_STATE_UNSPECIFIED,
			jobStatus:       nil,
			expected:        "",
			expectError:     true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := InferNewStateFromJobStatus(tt.currentStateStr, tt.jobState, tt.jobStatus)

			if tt.expectError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tt.expected, result)
			}
		})
	}
}

func TestHandleRunningState(t *testing.T) {
	tests := []struct {
		name            string
		currentState    api.ServingTaskState
		currentOngoing  api.ServingOngoingStatus
		jobStatus       *pbjm.JobStatus
		expectedState   api.ServingTaskState
		expectedOngoing api.ServingOngoingStatus
	}{
		{
			name:            "from deploying to deployed",
			currentState:    api.ServingTaskStateDeploying,
			currentOngoing:  api.ServingOngoingStatusInProgress,
			jobStatus:       nil,
			expectedState:   api.ServingTaskStateDeployed,
			expectedOngoing: api.ServingOngoingStatusUnknown,
		},
		{
			name:            "from scaling to deployed",
			currentState:    api.ServingTaskStateScaling,
			currentOngoing:  api.ServingOngoingStatusInProgress,
			jobStatus:       nil,
			expectedState:   api.ServingTaskStateDeployed,
			expectedOngoing: api.ServingOngoingStatusUnknown,
		},
		{
			name:            "from stopping to deployed",
			currentState:    api.ServingTaskStateStopping,
			currentOngoing:  api.ServingOngoingStatusInProgress,
			jobStatus:       nil,
			expectedState:   api.ServingTaskStateDeployed,
			expectedOngoing: api.ServingOngoingStatusUnknown,
		},
		{
			name:            "from deployed to deployed without scale op",
			currentState:    api.ServingTaskStateDeployed,
			currentOngoing:  api.ServingOngoingStatusUnknown,
			jobStatus:       &pbjm.JobStatus{},
			expectedState:   api.ServingTaskStateDeployed,
			expectedOngoing: api.ServingOngoingStatusUnknown,
		},
		{
			name:           "from deployed to scaling with scale op (scheduled)",
			currentState:   api.ServingTaskStateDeployed,
			currentOngoing: api.ServingOngoingStatusUnknown,
			jobStatus: &pbjm.JobStatus{
				OngoingScaleOp: &pbjm.JobScaleOperation{
					Scheduled: true,
				},
			},
			expectedState:   api.ServingTaskStateScaling,
			expectedOngoing: api.ServingOngoingStatusInProgress,
		},
		{
			name:           "from scaling to scaling with scale op (scheduled)",
			currentState:   api.ServingTaskStateScaling,
			currentOngoing: api.ServingOngoingStatusPending,
			jobStatus: &pbjm.JobStatus{
				OngoingScaleOp: &pbjm.JobScaleOperation{
					Scheduled: true,
				},
			},
			expectedState:   api.ServingTaskStateScaling,
			expectedOngoing: api.ServingOngoingStatusInProgress,
		},
		{
			name:           "from scaling to scaling with scale op (not scheduled)",
			currentState:   api.ServingTaskStateScaling,
			currentOngoing: api.ServingOngoingStatusInProgress,
			jobStatus: &pbjm.JobStatus{
				OngoingScaleOp: &pbjm.JobScaleOperation{
					Scheduled: false,
				},
			},
			expectedState:   api.ServingTaskStateScaling,
			expectedOngoing: api.ServingOngoingStatusPending,
		},
		{
			name:            "unknown current state - keep state",
			currentState:    api.ServingTaskStateUnspecified,
			currentOngoing:  api.ServingOngoingStatusUnknown,
			jobStatus:       nil,
			expectedState:   api.ServingTaskStateUnspecified,
			expectedOngoing: api.ServingOngoingStatusUnknown,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			state, ongoing := handleRunningState(tt.currentState, tt.currentOngoing, tt.jobStatus)
			assert.Equal(t, tt.expectedState, state)
			assert.Equal(t, tt.expectedOngoing, ongoing)
		})
	}
}

func TestInferStateFromJobOnly(t *testing.T) {
	tests := []struct {
		name        string
		jobState    commonpb.JobState
		jobStatus   *pbjm.JobStatus
		expectError bool
	}{
		{
			name:        "PENDING",
			jobState:    commonpb.JobState_PENDING,
			jobStatus:   nil,
			expectError: false,
		},
		{
			name:     "RUNNING with scale op",
			jobState: commonpb.JobState_RUNNING,
			jobStatus: &pbjm.JobStatus{
				OngoingScaleOp: &pbjm.JobScaleOperation{},
			},
			expectError: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// 测试空状态字符串的情况（初始化场景）
			result, err := InferNewStateFromJobStatus("", tt.jobState, tt.jobStatus)
			if tt.expectError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
				assert.NotEmpty(t, result)
			}
		})
	}
}

func TestInferStateWithCurrentState(t *testing.T) {
	tests := []struct {
		name           string
		currentState   api.ServingTaskState
		currentOngoing api.ServingOngoingStatus
		jobState       commonpb.JobState
		jobStatus      *pbjm.JobStatus
		expectError    bool
	}{
		{
			name:           "deploying to RUNNING",
			currentState:   api.ServingTaskStateDeploying,
			currentOngoing: api.ServingOngoingStatusInProgress,
			jobState:       commonpb.JobState_RUNNING,
			jobStatus:      nil,
			expectError:    false,
		},
		{
			name:           "deployed to RUNNING with scale op",
			currentState:   api.ServingTaskStateDeployed,
			currentOngoing: api.ServingOngoingStatusUnknown,
			jobState:       commonpb.JobState_RUNNING,
			jobStatus: &pbjm.JobStatus{
				OngoingScaleOp: &pbjm.JobScaleOperation{},
			},
			expectError: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// 将状态编码为字符串，然后通过 InferNewStateFromJobStatus 测试
			currentStateStr := MapTaskStateToFSMState(tt.currentState, tt.currentOngoing)
			result, err := InferNewStateFromJobStatus(currentStateStr, tt.jobState, tt.jobStatus)
			if tt.expectError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
				assert.NotEmpty(t, result)
			}
		})
	}
}

func TestInferStateByJobState(t *testing.T) {
	tests := []struct {
		name            string
		jobState        commonpb.JobState
		jobStatus       *pbjm.JobStatus
		currentStateStr string
		expectError     bool
	}{
		{
			name:            "PENDING without current state",
			jobState:        commonpb.JobState_PENDING,
			jobStatus:       nil,
			currentStateStr: "",
			expectError:     false,
		},
		{
			name:            "RUNNING without current state and without scale op",
			jobState:        commonpb.JobState_RUNNING,
			jobStatus:       &pbjm.JobStatus{},
			currentStateStr: "",
			expectError:     false,
		},
		{
			name:     "RUNNING without current state with scale op",
			jobState: commonpb.JobState_RUNNING,
			jobStatus: &pbjm.JobStatus{
				OngoingScaleOp: &pbjm.JobScaleOperation{},
			},
			currentStateStr: "",
			expectError:     false,
		},
		{
			name:            "RUNNING with current state deploying",
			jobState:        commonpb.JobState_RUNNING,
			jobStatus:       nil,
			currentStateStr: "deploying:3",
			expectError:     false,
		},
		{
			name:            "invalid job state",
			jobState:        commonpb.JobState_JOB_STATE_UNSPECIFIED,
			jobStatus:       nil,
			currentStateStr: "",
			expectError:     true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// 解析当前状态字符串（如果提供）
			var currentState api.ServingTaskState
			var currentOngoingStatus api.ServingOngoingStatus
			if tt.currentStateStr != "" {
				var err error
				currentState, currentOngoingStatus, err = DecodeFromStateString(tt.currentStateStr)
				if err != nil {
					t.Fatalf("failed to decode current state: %v", err)
				}
			}

			result, err := inferStateByJobState(tt.jobState, tt.jobStatus, currentState, currentOngoingStatus)
			if tt.expectError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
				assert.NotEmpty(t, result)
			}
		})
	}
}

func TestDecodeEncodeRoundTrip(t *testing.T) {
	testCases := []struct {
		name     string
		stateStr string
	}{
		{"deployed", "deployed"},
		{"deploying:1", "deploying:1"},
		{"deploying:2", "deploying:2"},
		{"deploying:3", "deploying:3"},
		{"scaling:3", "scaling:3"},
		{"stopping:3", "stopping:3"},
		{"undeployed", "undeployed"},
		{"deploy_failed", "deploy_failed"},
	}

	for _, tt := range testCases {
		t.Run(tt.name, func(t *testing.T) {
			state, ongoing, err := DecodeFromStateString(tt.stateStr)
			require.NoError(t, err)

			encoded := MapTaskStateToFSMState(state, ongoing)
			assert.Equal(t, tt.stateStr, encoded)
		})
	}
}
