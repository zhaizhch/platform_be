package statemachine

import (
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/types"

	"go.uber.org/zap"
)

type EventType = int32

const (
	// LaunchJob to launch job
	LaunchJob EventType = 0
	// UpdateJobStatus to update job status
	UpdateJobStatus EventType = 1
	// UpdatePodStatus to update pod status
	UpdatePodStatus EventType = 2
	// CancelJob to cancel job
	CancelJob EventType = 3
)

// Event interface
type Event interface {
	// GetEventType return type
	GetEventType() EventType
	// Execute execute main logic
	Execute() (types.State, error)
	// Post execute some post operation, like update DB
	Post() error
}

// Rule implement
type Rule struct {
	Event     EventType
	Originals []types.State
	Exits     []types.State
}

// VerifyEnterState verify enter state
func (t *Rule) VerifyEnterState(state types.State) bool {
	for _, value := range t.Originals {
		if value == state {
			return true
		}
	}
	return false
}

// VerifyExitState verify exit state
func (t *Rule) VerifyExitState(state types.State) bool {
	for _, value := range t.Exits {
		if value == state {
			return true
		}
	}
	return false
}

// Ruleset stores the rules for the state machine.
type Ruleset map[EventType]*Rule

// Stater can be passed into the FSM. The Stater is responsible for setting
// its own default state. Behavior of a Stater without a State is undefined.
type Stater interface {
	// GetID func
	GetID() types.UUID
	// CurrentState func
	CurrentState() types.State
	// SetState func
	SetState(types.State)
	// Acquire func
	Acquire()
	// Release func
	Release()
	// InitializeStateMachine func
	InitializeStateMachine()
	// GetStateMachine func
	GetStateMachine() *Machine
}

// AddRule adds Guards for the given Rule
func (r Ruleset) AddRule(t *Rule) {
	r[t.Event] = t
}

// CreateRuleset will establish a ruleset with the provided transitions.
// This eases initialization when storing within another structure.
func CreateRuleset(transitions ...*Rule) Ruleset {
	r := Ruleset{}

	for _, t := range transitions {
		r.AddRule(t)
	}

	return r
}

// Machine is a pairing of Rules and a Subject.
// The subject or rules may be changed at any time within
// the machine's lifecycle.
type Machine struct {
	Rules   Ruleset
	Subject Stater
}

// WithSubject is intended to be passed to New to set the Subject
func WithSubject(s Stater) func(*Machine) {
	return func(m *Machine) {
		m.Subject = s
	}
}

// WithRules is intended to be passed to New to set the Rules
func WithRules(r Ruleset) func(*Machine) {
	return func(m *Machine) {
		m.Rules = r
	}
}

// New initializes a machine
func New(opts ...func(*Machine)) *Machine {
	var m Machine

	for _, opt := range opts {
		opt(&m)
	}

	return &m
}

func (m Machine) doTransition(event Event) error {
	m.Subject.Acquire()
	defer m.Subject.Release()

	eventType := event.GetEventType()
	ID := m.Subject.GetID()
	stater := m.Subject

	rule, ok := m.Rules[eventType]
	if !ok {
		return fmt.Errorf("unregister event type<%v> for %T ID<%v>", eventType, stater, ID)
	}
	enterState := stater.CurrentState()
	if rule.VerifyEnterState(enterState) {
		exitState, err := event.Execute()
		if err != nil {
			return err
		}
		if rule.VerifyExitState(exitState) {
			stater.SetState(exitState)
			return event.Post()
		}
		return fmt.Errorf("invalid exit state<%v>, enter state<%v>, event type<%v> for %T ID<%v>",
			exitState, enterState, eventType, stater, ID)
	}

	return fmt.Errorf("invalid enter state<%v>, event type<%v> for %T ID<%v>",
		enterState, eventType, stater, ID)

}

// Transition attempts to move the Subject to the Goal state.
func (m Machine) Transition(event Event) error {
	err := m.doTransition(event)
	if err != nil {
		zap.S().Errorf("state transition error: %v", err)
	}

	return err
}
