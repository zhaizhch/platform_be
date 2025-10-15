package statemachine

import (
	"errors"
	"fmt"
)

// TransitionErrorType 定义状态变迁错误的类型
type TransitionErrorType int

const (
	// TransitionErrorTypeUnregisteredEvent 未注册的事件类型
	TransitionErrorTypeUnregisteredEvent TransitionErrorType = iota
	// TransitionErrorTypeInvalidEnterState 无效的进入状态
	TransitionErrorTypeInvalidEnterState
	// TransitionErrorTypeInvalidExitState 无效的退出状态
	TransitionErrorTypeInvalidExitState
)

// TransitionError 状态变迁不允许的错误
type TransitionError[E EventTypeInterface, S StateInterface] struct {
	Type       TransitionErrorType
	EventType  E
	EnterState S
	ExitState  S
	SubjectID  string
	Message    string
}

// Error 实现 error 接口
func (e *TransitionError[E, S]) Error() string {
	return e.Message
}

// GetType 获取错误类型
func (e *TransitionError[E, S]) GetType() TransitionErrorType {
	return e.Type
}

// IsTransitionError 检查错误是否为状态变迁错误
func IsTransitionError(err error) bool {
	_, ok := err.(interface{ GetType() TransitionErrorType })
	return ok
}

// AsTransitionError 将错误转换为状态变迁错误
func AsTransitionError[E EventTypeInterface, S StateInterface](err error) (*TransitionError[E, S], bool) {
	var transitionErr *TransitionError[E, S]
	ok := errors.As(err, &transitionErr)
	return transitionErr, ok
}

// IsTransitionErrorType 检查错误是否为指定的状态变迁错误类型
func IsTransitionErrorType(err error, errorType TransitionErrorType) bool {
	if typedErr, ok := err.(interface{ GetType() TransitionErrorType }); ok {
		return typedErr.GetType() == errorType
	}
	return false
}

// NewTransitionError 创建状态变迁错误
func NewTransitionError[E EventTypeInterface, S StateInterface](
	errorType TransitionErrorType,
	eventType E,
	enterState S,
	exitState S,
	subjectID string,
) *TransitionError[E, S] {
	var message string
	switch errorType {
	case TransitionErrorTypeUnregisteredEvent:
		message = fmt.Sprintf("unregister event type<%v> for ID<%v>", eventType, subjectID)
	case TransitionErrorTypeInvalidEnterState:
		message = fmt.Sprintf("invalid enter state<%v>, event type<%v> for ID<%v>",
			enterState, eventType, subjectID)
	case TransitionErrorTypeInvalidExitState:
		message = fmt.Sprintf("invalid exit state<%v>, enter state<%v>, event type<%v> for ID<%v>",
			exitState, enterState, eventType, subjectID)
	default:
		message = fmt.Sprintf("unknown transition error for ID<%v>", subjectID)
	}

	return &TransitionError[E, S]{
		Type:       errorType,
		EventType:  eventType,
		EnterState: enterState,
		ExitState:  exitState,
		SubjectID:  subjectID,
		Message:    message,
	}
}
