package fsm

import (
	"sync"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"
	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewServingTaskStater(t *testing.T) {
	jobID := types.NewUUID()
	workloadID := types.NewUUID()

	stater := NewServingTaskStater(jobID, workloadID)

	assert.NotNil(t, stater)
	assert.Equal(t, jobID, stater.GetID())
	assert.Equal(t, api.ServingTaskStateUnspecified, stater.currentState)
	assert.Equal(t, api.ServingOngoingStatusUnknown, stater.currentOngoingStatus)
	assert.NotNil(t, stater.stateMachine)
}

func TestServingTaskStater_GetID(t *testing.T) {
	jobID := types.NewUUID()
	workloadID := types.NewUUID()

	stater := NewServingTaskStater(jobID, workloadID)

	assert.Equal(t, jobID, stater.GetID())
}

func TestServingTaskStater_CurrentState(t *testing.T) {
	tests := []struct {
		name           string
		currentState   api.ServingTaskState
		currentOngoing api.ServingOngoingStatus
		expected       string
	}{
		{
			name:           "unspecified state",
			currentState:   api.ServingTaskStateUnspecified,
			currentOngoing: api.ServingOngoingStatusUnknown,
			expected:       "unspecified",
		},
		{
			name:           "deployed state without ongoing",
			currentState:   api.ServingTaskStateDeployed,
			currentOngoing: api.ServingOngoingStatusUnknown,
			expected:       "deployed",
		},
		{
			name:           "deploying state with ongoing",
			currentState:   api.ServingTaskStateDeploying,
			currentOngoing: api.ServingOngoingStatusInProgress,
			expected:       "deploying:3",
		},
		{
			name:           "scaling state with ongoing",
			currentState:   api.ServingTaskStateScaling,
			currentOngoing: api.ServingOngoingStatusPending,
			expected:       "scaling:2",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			jobID := types.NewUUID()
			workloadID := types.NewUUID()
			stater := NewServingTaskStater(jobID, workloadID)

			stater.currentState = tt.currentState
			stater.currentOngoingStatus = tt.currentOngoing

			result := stater.CurrentState()
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestServingTaskStater_EncodeToStateString(t *testing.T) {
	tests := []struct {
		name          string
		state         api.ServingTaskState
		ongoingStatus api.ServingOngoingStatus
		expected      string
	}{
		{
			name:          "state with unknown ongoing",
			state:         api.ServingTaskStateDeployed,
			ongoingStatus: api.ServingOngoingStatusUnknown,
			expected:      "deployed",
		},
		{
			name:          "state with ongoing status",
			state:         api.ServingTaskStateDeploying,
			ongoingStatus: api.ServingOngoingStatusSending,
			expected:      "deploying:1",
		},
		{
			name:          "state with pending ongoing",
			state:         api.ServingTaskStateDeploying,
			ongoingStatus: api.ServingOngoingStatusPending,
			expected:      "deploying:2",
		},
		{
			name:          "state with in_progress ongoing",
			state:         api.ServingTaskStateDeploying,
			ongoingStatus: api.ServingOngoingStatusInProgress,
			expected:      "deploying:3",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			jobID := types.NewUUID()
			workloadID := types.NewUUID()
			stater := NewServingTaskStater(jobID, workloadID)

			result := stater.encodeToStateString(tt.state, tt.ongoingStatus)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestServingTaskStater_SetState(t *testing.T) {
	tests := []struct {
		name            string
		stateStr        string
		expectedState   api.ServingTaskState
		expectedOngoing api.ServingOngoingStatus
	}{
		{
			name:            "set deployed state",
			stateStr:        "deployed",
			expectedState:   api.ServingTaskStateDeployed,
			expectedOngoing: api.ServingOngoingStatusUnknown,
		},
		{
			name:            "set deploying:3 state",
			stateStr:        "deploying:3",
			expectedState:   api.ServingTaskStateDeploying,
			expectedOngoing: api.ServingOngoingStatusInProgress,
		},
		{
			name:            "set scaling:2 state",
			stateStr:        "scaling:2",
			expectedState:   api.ServingTaskStateScaling,
			expectedOngoing: api.ServingOngoingStatusPending,
		},
		{
			name:            "set stopping:3 state",
			stateStr:        "stopping:3",
			expectedState:   api.ServingTaskStateStopping,
			expectedOngoing: api.ServingOngoingStatusInProgress,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			jobID := types.NewUUID()
			workloadID := types.NewUUID()
			stater := NewServingTaskStater(jobID, workloadID)

			stater.SetState(tt.stateStr)

			assert.Equal(t, tt.expectedState, stater.currentState)
			assert.Equal(t, tt.expectedOngoing, stater.currentOngoingStatus)
		})
	}
}

func TestServingTaskStater_SetState_InvalidState(t *testing.T) {
	jobID := types.NewUUID()
	workloadID := types.NewUUID()
	stater := NewServingTaskStater(jobID, workloadID)

	initialState := stater.currentState
	initialOngoing := stater.currentOngoingStatus

	// Set invalid state - should not change state
	stater.SetState("invalid:state")

	// State should remain unchanged
	assert.Equal(t, initialState, stater.currentState)
	assert.Equal(t, initialOngoing, stater.currentOngoingStatus)
}

func TestServingTaskStater_SetStateUnsafe(t *testing.T) {
	tests := []struct {
		name            string
		stateStr        string
		expectedState   api.ServingTaskState
		expectedOngoing api.ServingOngoingStatus
	}{
		{
			name:            "set deployed state",
			stateStr:        "deployed",
			expectedState:   api.ServingTaskStateDeployed,
			expectedOngoing: api.ServingOngoingStatusUnknown,
		},
		{
			name:            "set deploying:3 state",
			stateStr:        "deploying:3",
			expectedState:   api.ServingTaskStateDeploying,
			expectedOngoing: api.ServingOngoingStatusInProgress,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			jobID := types.NewUUID()
			workloadID := types.NewUUID()
			stater := NewServingTaskStater(jobID, workloadID)

			stater.setStateUnsafe(tt.stateStr)

			assert.Equal(t, tt.expectedState, stater.currentState)
			assert.Equal(t, tt.expectedOngoing, stater.currentOngoingStatus)
		})
	}
}

func TestServingTaskStater_AcquireRelease(_ *testing.T) {
	jobID := types.NewUUID()
	workloadID := types.NewUUID()
	stater := NewServingTaskStater(jobID, workloadID)

	// Test that acquire/release works
	stater.Acquire()
	// If we can acquire, the lock was not already held
	stater.Release()

	// Test concurrent access
	var wg sync.WaitGroup
	concurrentCount := 10
	wg.Add(concurrentCount)

	for i := 0; i < concurrentCount; i++ {
		go func() {
			defer wg.Done()
			stater.Acquire()
			defer stater.Release()
			// Perform some operations
			_ = stater.CurrentState()
			stater.SetState("deployed")
		}()
	}

	wg.Wait()
	// If we get here without deadlock, acquire/release works correctly
}

func TestServingTaskStater_InitializeStateMachine(t *testing.T) {
	jobID := types.NewUUID()
	workloadID := types.NewUUID()
	stater := NewServingTaskStater(jobID, workloadID)

	// State machine should already be initialized by NewServingTaskStater
	assert.NotNil(t, stater.stateMachine)

	// Re-initialize should work
	stater.InitializeStateMachine()
	assert.NotNil(t, stater.stateMachine)
}

func TestServingTaskStater_GetStateMachine(t *testing.T) {
	jobID := types.NewUUID()
	workloadID := types.NewUUID()
	stater := NewServingTaskStater(jobID, workloadID)

	stateMachine := stater.GetStateMachine()
	assert.NotNil(t, stateMachine)
	assert.Equal(t, stater.stateMachine, stateMachine)
}

func TestServingTaskStater_GetStateMachine_TerminalState(t *testing.T) {
	tests := []struct {
		name     string
		stateStr string
	}{
		{
			name:     "undeployed terminal state",
			stateStr: "undeployed",
		},
		{
			name:     "deploy_failed terminal state",
			stateStr: "deploy_failed",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			jobID := types.NewUUID()
			workloadID := types.NewUUID()
			stater := NewServingTaskStater(jobID, workloadID)

			// Initially, state machine should exist
			assert.NotNil(t, stater.GetStateMachine())

			// Set to terminal state
			stater.SetState(tt.stateStr)

			// State machine should be nil for terminal states
			stateMachine := stater.GetStateMachine()
			assert.Nil(t, stateMachine, "State machine should be nil for terminal state: %s", tt.stateStr)
		})
	}
}

func TestServingTaskStater_CreateStateRules(t *testing.T) {
	jobID := types.NewUUID()
	workloadID := types.NewUUID()
	stater := NewServingTaskStater(jobID, workloadID)

	rules := stater.createStateRules()

	// Verify that all expected rules are present
	expectedEvents := []commonpb.JobState{
		commonpb.JobState_PENDING,
		commonpb.JobState_SCHEDULED,
		commonpb.JobState_STARTING,
		commonpb.JobState_RUNNING,
		commonpb.JobState_STOPPING,
		commonpb.JobState_STOPPED,
		commonpb.JobState_SUCCEEDED,
		commonpb.JobState_FAILED,
		commonpb.JobState_DELETED,
	}

	for _, event := range expectedEvents {
		rule, exists := rules[event]
		assert.True(t, exists, "Rule for event %v should exist", event)
		assert.NotNil(t, rule, "Rule for event %v should not be nil", event)
		assert.Equal(t, event, rule.Event)
	}
}

func TestServingTaskStater_AddPendingRule(t *testing.T) {
	jobID := types.NewUUID()
	workloadID := types.NewUUID()
	stater := NewServingTaskStater(jobID, workloadID)

	// We need to test the rule structure
	// Since addPendingRule is private, we test it through createStateRules
	allRules := stater.createStateRules()
	rule := allRules[commonpb.JobState_PENDING]

	require.NotNil(t, rule)
	assert.Equal(t, commonpb.JobState_PENDING, rule.Event)
	assert.Contains(t, rule.Originals, "undeployed")
	assert.Contains(t, rule.Originals, "deploying:1")
	assert.Contains(t, rule.Exits, "deploying:2")
}

func TestServingTaskStater_AddScheduledRule(t *testing.T) {
	jobID := types.NewUUID()
	workloadID := types.NewUUID()
	stater := NewServingTaskStater(jobID, workloadID)

	allRules := stater.createStateRules()
	rule := allRules[commonpb.JobState_SCHEDULED]

	require.NotNil(t, rule)
	assert.Equal(t, commonpb.JobState_SCHEDULED, rule.Event)
	assert.Contains(t, rule.Originals, "undeployed")
	assert.Contains(t, rule.Originals, "deploying:1")
	assert.Contains(t, rule.Originals, "deploying:2")
	assert.Contains(t, rule.Exits, "deploying:3")
}

func TestServingTaskStater_AddStartingRule(t *testing.T) {
	jobID := types.NewUUID()
	workloadID := types.NewUUID()
	stater := NewServingTaskStater(jobID, workloadID)

	allRules := stater.createStateRules()
	rule := allRules[commonpb.JobState_STARTING]

	require.NotNil(t, rule)
	assert.Equal(t, commonpb.JobState_STARTING, rule.Event)
	assert.Contains(t, rule.Originals, "undeployed")
	assert.Contains(t, rule.Originals, "deploying:1")
	assert.Contains(t, rule.Originals, "deploying:2")
	assert.Contains(t, rule.Originals, "deploying:3")
	assert.Contains(t, rule.Exits, "deploying:3")
}

func TestServingTaskStater_AddRunningRule(t *testing.T) {
	jobID := types.NewUUID()
	workloadID := types.NewUUID()
	stater := NewServingTaskStater(jobID, workloadID)

	allRules := stater.createStateRules()
	rule := allRules[commonpb.JobState_RUNNING]

	require.NotNil(t, rule)
	assert.Equal(t, commonpb.JobState_RUNNING, rule.Event)
	assert.Contains(t, rule.Originals, "deploying:3")
	assert.Contains(t, rule.Originals, "deployed")
	assert.Contains(t, rule.Originals, "scaling:2")
	assert.Contains(t, rule.Originals, "scaling:3")
	assert.Contains(t, rule.Exits, "deployed")
	assert.Contains(t, rule.Exits, "scaling:2")
	assert.Contains(t, rule.Exits, "scaling:3")
}

func TestServingTaskStater_AddStoppingRule(t *testing.T) {
	jobID := types.NewUUID()
	workloadID := types.NewUUID()
	stater := NewServingTaskStater(jobID, workloadID)

	allRules := stater.createStateRules()
	rule := allRules[commonpb.JobState_STOPPING]

	require.NotNil(t, rule)
	assert.Equal(t, commonpb.JobState_STOPPING, rule.Event)
	assert.Contains(t, rule.Originals, "deploying:1")
	assert.Contains(t, rule.Originals, "deploying:2")
	assert.Contains(t, rule.Originals, "deploying:3")
	assert.Contains(t, rule.Originals, "deployed")
	assert.Contains(t, rule.Originals, "scaling:2")
	assert.Contains(t, rule.Originals, "scaling:3")
	assert.Contains(t, rule.Exits, "stopping:3")
}

func TestServingTaskStater_AddStoppedRule(t *testing.T) {
	jobID := types.NewUUID()
	workloadID := types.NewUUID()
	stater := NewServingTaskStater(jobID, workloadID)

	allRules := stater.createStateRules()
	rule := allRules[commonpb.JobState_STOPPED]

	require.NotNil(t, rule)
	assert.Equal(t, commonpb.JobState_STOPPED, rule.Event)
	assert.Contains(t, rule.Originals, "stopping:3")
	assert.Contains(t, rule.Exits, "stopping:3")
}

func TestServingTaskStater_AddSucceededRule(t *testing.T) {
	jobID := types.NewUUID()
	workloadID := types.NewUUID()
	stater := NewServingTaskStater(jobID, workloadID)

	allRules := stater.createStateRules()
	rule := allRules[commonpb.JobState_SUCCEEDED]

	require.NotNil(t, rule)
	assert.Equal(t, commonpb.JobState_SUCCEEDED, rule.Event)
	assert.Contains(t, rule.Originals, "deploying:3")
	assert.Contains(t, rule.Originals, "deployed")
	assert.Contains(t, rule.Originals, "scaling:3")
	assert.Contains(t, rule.Exits, "deploy_failed")
}

func TestServingTaskStater_AddFailedRule(t *testing.T) {
	jobID := types.NewUUID()
	workloadID := types.NewUUID()
	stater := NewServingTaskStater(jobID, workloadID)

	allRules := stater.createStateRules()
	rule := allRules[commonpb.JobState_FAILED]

	require.NotNil(t, rule)
	assert.Equal(t, commonpb.JobState_FAILED, rule.Event)
	assert.Contains(t, rule.Originals, "deploying:3")
	assert.Contains(t, rule.Originals, "deployed")
	assert.Contains(t, rule.Originals, "scaling:3")
	assert.Contains(t, rule.Exits, "deploy_failed")
}

func TestServingTaskStater_AddDeletedRule(t *testing.T) {
	jobID := types.NewUUID()
	workloadID := types.NewUUID()
	stater := NewServingTaskStater(jobID, workloadID)

	allRules := stater.createStateRules()
	rule := allRules[commonpb.JobState_DELETED]

	require.NotNil(t, rule)
	assert.Equal(t, commonpb.JobState_DELETED, rule.Event)
	assert.Contains(t, rule.Originals, "deploy_failed")
	assert.Contains(t, rule.Originals, "stopping:3")
	assert.Contains(t, rule.Exits, "undeployed")
}

func TestServingTaskStater_CurrentState_Concurrent(t *testing.T) {
	jobID := types.NewUUID()
	workloadID := types.NewUUID()
	stater := NewServingTaskStater(jobID, workloadID)

	stater.SetState("deployed")

	var wg sync.WaitGroup
	concurrentCount := 10
	wg.Add(concurrentCount)

	for i := 0; i < concurrentCount; i++ {
		go func() {
			defer wg.Done()
			state := stater.CurrentState()
			assert.Equal(t, "deployed", state)
		}()
	}

	wg.Wait()
}

func TestServingTaskStater_SetState_Concurrent(_ *testing.T) {
	jobID := types.NewUUID()
	workloadID := types.NewUUID()
	stater := NewServingTaskStater(jobID, workloadID)

	var wg sync.WaitGroup
	concurrentCount := 10
	wg.Add(concurrentCount)

	states := []string{"deployed", "deploying:3", "scaling:2", "stopping:3"}

	for i := 0; i < concurrentCount; i++ {
		go func(idx int) {
			defer wg.Done()
			stateStr := states[idx%len(states)]
			stater.SetState(stateStr)
		}(i)
	}

	wg.Wait()
	// If we get here without panic, concurrent SetState works
}
