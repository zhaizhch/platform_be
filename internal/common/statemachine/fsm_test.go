package statemachine

import (
	"strings"
	"sync"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/types"

	"github.com/stretchr/testify/assert"
)

type Thing struct {
	sync.Mutex
	State        types.State
	ID           types.UUID
	StateMachine *Machine
	ExitState    types.State
}

// GetID func
func (t *Thing) GetID() types.UUID {
	return t.ID
}

// CurrentState func
func (t *Thing) CurrentState() types.State {
	return t.State
}

// SetState func
func (t *Thing) SetState(state types.State) {
	t.State = state
}

// Lock func
func (t *Thing) Acquire() {
	t.Mutex.Lock()
}

// UnLock func
func (t *Thing) Release() {
	t.Mutex.Unlock()
}

// InitializeStateMachine func
func (t *Thing) InitializeStateMachine() {}

// GetStateMachine func
func (t *Thing) GetStateMachine() *Machine {
	return t.StateMachine
}

type MockLaunchEvent struct {
	eventType EventType
	thing     *Thing
}

// GetEventType return type
func (lj *MockLaunchEvent) GetEventType() EventType {
	return lj.eventType
}

// Execute execute main logic
func (lj *MockLaunchEvent) Execute() (types.State, error) {
	return lj.thing.ExitState, nil
}

// Post func
func (lj *MockLaunchEvent) Post() error {
	// TODO: update DB
	return nil
}

// TestMachineTransition func
func TestMachineTransition(t *testing.T) {
	rules := Ruleset{}
	rules.AddRule(&Rule{
		Event:     LaunchJob,
		Originals: []types.State{types.Pending, types.Cancelled},
		Exits:     []types.State{types.Running}})

	someThing := Thing{
		State:     types.Pending,
		ID:        types.NewUUID(),
		ExitState: types.Running,
	}

	someThing.StateMachine = New(WithRules(rules), WithSubject(&someThing))

	_ = someThing.StateMachine.Transition(&MockLaunchEvent{
		eventType: LaunchJob,
		thing:     &someThing,
	})
	assert.Equal(t, someThing.State, types.Running, "state incorrect")

	someThing.State = types.Succeed
	someThing.ExitState = types.Running
	err := someThing.StateMachine.Transition(&MockLaunchEvent{
		thing: &someThing,
	})
	assert.True(t, strings.Contains(err.Error(), "invalid enter state"))

	err = someThing.StateMachine.Transition(&MockLaunchEvent{
		eventType: UpdateJobStatus,
		thing:     &someThing,
	})
	assert.True(t, strings.Contains(err.Error(), "unregister event type"))

	someThing.ExitState = types.Failed
	someThing.State = types.Pending
	err = someThing.StateMachine.Transition(&MockLaunchEvent{
		eventType: LaunchJob,
		thing:     &someThing,
	})
	assert.True(t, strings.Contains(err.Error(), "invalid exit state"))
}
