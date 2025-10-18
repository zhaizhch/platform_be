// Package statemachine provides a finite state machine implementation.
package statemachine

import (
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/types"

	"go.uber.org/zap"
)

// EventTypeInterface is the interface for the event type.
type EventTypeInterface interface {
	~int32 | ~string | ~int
}

// StateInterface is the interface for the state type.
type StateInterface interface {
	~int32 | ~string | ~int
}

// Event interface
type Event[E EventTypeInterface, S StateInterface] interface {
	// GetEventType return type
	GetEventType() E
	// Execute execute main logic
	Execute() (S, error)
	// Post execute some post operation, like update DB
	Post() error
}

// type (
// 	TmpType      string
// 	TmpType2 int32
// 	TmpInterface interface {
// 		String()
// 	}
// 	StateInterface interface {
// 		~string|~int32|~int
// 	}
// 	TmpRule [S StateInterface] struct {
// 		State S
// 	}
// )

// String implements TmpInterface.
// func (t *TmpType) String() {
// 	panic("unimplemented")
// }

// var _ TmpInterface = new(TmpType)

// Rule implement
type Rule[E EventTypeInterface, S StateInterface] struct {
	Event     E
	Originals []S
	Exits     []S
}

// VerifyEnterState verify enter state
func (t *Rule[E, S]) VerifyEnterState(state S) bool {
	for _, value := range t.Originals {
		if value == state {
			return true
		}
	}
	return false
}

// VerifyExitState verify exit state
func (t *Rule[E, S]) VerifyExitState(state S) bool {
	for _, value := range t.Exits {
		if value == state {
			return true
		}
	}
	return false
}

// Ruleset stores the rules for the state machine.
type Ruleset[E EventTypeInterface, S StateInterface] map[E]*Rule[E, S]

// Stater can be passed into the FSM. The Stater is responsible for setting
// its own default state. Behavior of a Stater without a State is undefined.
type Stater[E EventTypeInterface, S StateInterface] interface {
	// GetID func
	GetID() types.UUID
	// CurrentState func
	CurrentState() S
	// SetState func
	SetState(S)
	// Acquire func
	Acquire()
	// Release func
	Release()
	// InitializeStateMachine func
	InitializeStateMachine()
	// GetStateMachine func
	GetStateMachine() *Machine[E, S]
}

// AddRule adds Guards for the given Rule
func (r Ruleset[E, S]) AddRule(t *Rule[E, S]) {
	r[t.Event] = t
}

// CreateRuleset will establish a ruleset with the provided transitions.
// This eases initialization when storing within another structure.
func CreateRuleset[E EventTypeInterface, S StateInterface](transitions ...*Rule[E, S]) Ruleset[E, S] {
	r := Ruleset[E, S]{}

	for _, t := range transitions {
		r.AddRule(t)
	}

	return r
}

// Machine is a pairing of Rules and a Subject.
// The subject or rules may be changed at any time within
// the machine's lifecycle.
type Machine[E EventTypeInterface, S StateInterface] struct {
	Rules   Ruleset[E, S]
	Subject Stater[E, S]
}

// WithSubject is intended to be passed to New to set the Subject
func WithSubject[E EventTypeInterface, S StateInterface](s Stater[E, S]) func(*Machine[E, S]) {
	return func(m *Machine[E, S]) {
		m.Subject = s
	}
}

// WithRules is intended to be passed to New to set the Rules
func WithRules[E EventTypeInterface, S StateInterface](r Ruleset[E, S]) func(*Machine[E, S]) {
	return func(m *Machine[E, S]) {
		m.Rules = r
	}
}

// New initializes a machine
func New[E EventTypeInterface, S StateInterface](r Ruleset[E, S], s Stater[E, S]) *Machine[E, S] {
	return &Machine[E, S]{
		Rules:   r,
		Subject: s,
	}
}

func (m Machine[E, S]) doTransition(event Event[E, S]) error {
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
func (m Machine[E, S]) Transition(event Event[E, S]) error {
	err := m.doTransition(event)
	if err != nil {
		zap.S().Errorf("state transition error: %v", err)
	}

	return err
}
