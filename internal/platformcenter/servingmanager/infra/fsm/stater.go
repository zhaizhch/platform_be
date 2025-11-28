// Package fsm implements the ServingTaskStater interface.
package fsm

import (
	"fmt"
	"sync"

	"gitlab.bjuci.io/platform-be/internal/common/statemachine"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"
	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	"go.uber.org/zap"
)

// ServingTaskStater 实现ServingTask状态机的Stater接口
type ServingTaskStater struct {
	// 任务信息
	jobID      types.UUID
	workloadID types.UUID
	// 双维度状态
	currentState         api.ServingTaskState
	currentOngoingStatus api.ServingOngoingStatus
	// 状态机实例 - 使用字符串状态
	stateMachine *statemachine.Machine[commonpb.JobState, string]
	// 互斥锁
	mutex sync.RWMutex
}

// NewServingTaskStater 创建新的ServingTaskStater
func NewServingTaskStater(jobID, workloadID types.UUID) *ServingTaskStater {
	stater := &ServingTaskStater{
		jobID:                jobID,
		workloadID:           workloadID,
		currentState:         api.ServingTaskStateUnspecified,
		currentOngoingStatus: api.ServingOngoingStatusUnknown,
	}

	// 初始化状态机
	stater.InitializeStateMachine()

	return stater
}

// GetID 返回任务ID
func (s *ServingTaskStater) GetID() types.UUID {
	return s.jobID
}

// CurrentState 返回当前状态（字符串格式）
func (s *ServingTaskStater) CurrentState() string {
	// 尝试获取读锁，如果已经持有锁则直接返回状态
	if s.mutex.TryRLock() {
		defer s.mutex.RUnlock()
		return s.encodeToStateString(s.currentState, s.currentOngoingStatus)
	}
	// 如果无法获取读锁，说明已经持有写锁，直接返回状态
	return s.encodeToStateString(s.currentState, s.currentOngoingStatus)
}

// encodeToStateString 将状态编码为状态机使用的字符串
func (s *ServingTaskStater) encodeToStateString(
	state api.ServingTaskState,
	ongoingStatus api.ServingOngoingStatus,
) string {
	// 如果 OngoingStatus 为 Unknown (0)，只显示主状态
	if ongoingStatus == api.ServingOngoingStatusUnknown {
		return state.String()
	}
	return fmt.Sprintf("%s:%d", state.String(), ongoingStatus)
}

// SetState 设置状态（字符串格式）
func (s *ServingTaskStater) SetState(stateStr string) {
	// 尝试获取写锁，如果已经持有锁则直接设置状态
	if s.mutex.TryLock() {
		defer s.mutex.Unlock()
		s.setStateUnsafe(stateStr)
		return
	}
	// 如果无法获取写锁，说明已经持有锁，直接设置状态
	s.setStateUnsafe(stateStr)
}

// setStateUnsafe 设置状态（字符串格式），不获取锁
func (s *ServingTaskStater) setStateUnsafe(stateStr string) {
	// 解码字符串状态
	newState, newOngoingStatus, err := DecodeFromStateString(stateStr)
	if err != nil {
		zap.S().Errorw("[FSM] failed to decode state string", "error", err, "stateStr", stateStr)
		return
	}

	s.currentState = newState
	s.currentOngoingStatus = newOngoingStatus

	// 如果进入终止态，清理状态机对象
	if isTerminalState(newState) {
		if s.stateMachine != nil {
			s.stateMachine = nil
			zap.S().Debugw("[FSM] State machine cleared for terminal state",
				"jobID", s.jobID,
				"workloadID", s.workloadID,
				"terminalState", stateStr,
			)
		}
	}
}

// Acquire 获取锁
func (s *ServingTaskStater) Acquire() {
	s.mutex.Lock()
}

// Release 释放锁
func (s *ServingTaskStater) Release() {
	s.mutex.Unlock()
}

// InitializeStateMachine 初始化状态机
func (s *ServingTaskStater) InitializeStateMachine() {
	// 创建状态转换规则
	rules := s.createStateRules()

	// 创建状态机
	s.stateMachine = statemachine.New(rules, s)
}

// GetStateMachine 获取状态机实例
// 如果当前处于终止态或状态机已被清理，返回nil
func (s *ServingTaskStater) GetStateMachine() *statemachine.Machine[commonpb.JobState, string] {
	// 如果状态机已被清理，直接返回nil
	if s.stateMachine == nil {
		return nil
	}

	// 如果当前处于终止态，返回nil
	if isTerminalState(s.currentState) {
		return nil
	}

	return s.stateMachine
}

// createStateRules 创建组合状态转换规则
func (s *ServingTaskStater) createStateRules() statemachine.Ruleset[commonpb.JobState, string] {
	rules := statemachine.Ruleset[commonpb.JobState, string]{}

	// 添加所有JobState规则
	s.addPendingRule(&rules)
	s.addScheduledRule(&rules)
	s.addStartingRule(&rules)
	s.addRunningRule(&rules)
	s.addStoppingRule(&rules)
	s.addStoppedRule(&rules)
	s.addSucceededRule(&rules)
	s.addFailedRule(&rules)
	s.addDeletedRule(&rules)

	return rules
}

// addPendingRule 添加PENDING规则 - 等待中，初始态
func (s *ServingTaskStater) addPendingRule(
	rules *statemachine.Ruleset[commonpb.JobState, string],
) {
	rule := &statemachine.Rule[commonpb.JobState, string]{
		Event: commonpb.JobState_PENDING,
		Originals: []string{
			"undeployed",  // 从未部署状态开始部署
			"deploying:1", // deploying + sending
		},
		Exits: []string{
			"deploying:2", // deploying + pending
		},
	}
	rules.AddRule(rule)
}

// addScheduledRule 添加SCHEDULED规则 - 已调度
func (s *ServingTaskStater) addScheduledRule(
	rules *statemachine.Ruleset[commonpb.JobState, string],
) {
	rule := &statemachine.Rule[commonpb.JobState, string]{
		Event: commonpb.JobState_SCHEDULED,
		Originals: []string{
			"undeployed",  // 从未部署状态开始部署
			"deploying:1", // deploying + sending
			"deploying:2", // deploying + pending
		},
		Exits: []string{
			"deploying:3", // deploying + in_progress
		},
	}
	rules.AddRule(rule)
}

// addStartingRule 添加STARTING规则 - 启动中
func (s *ServingTaskStater) addStartingRule(
	rules *statemachine.Ruleset[commonpb.JobState, string],
) {
	rule := &statemachine.Rule[commonpb.JobState, string]{
		Event: commonpb.JobState_STARTING,
		Originals: []string{
			"undeployed",  // 从未部署状态开始部署
			"deploying:1", // deploying + sending
			"deploying:2", // deploying + pending
			"deploying:3", // deploying + in_progress
		},
		Exits: []string{
			"deploying:3", // deploying + in_progress (保持不变)
		},
	}
	rules.AddRule(rule)
}

// addRunningRule 添加RUNNING规则 - 运行中
func (s *ServingTaskStater) addRunningRule(
	rules *statemachine.Ruleset[commonpb.JobState, string],
) {
	rule := &statemachine.Rule[commonpb.JobState, string]{
		Event: commonpb.JobState_RUNNING,
		Originals: []string{
			"deploying:3", // deploying + in_progress
			"deployed",    // deployed (no ongoing status)
			"scaling:1",   // scaling + sending
			"scaling:2",   // scaling + pending
			"scaling:3",   // scaling + in_progress
		},
		Exits: []string{
			"deployed",  // deployed (no ongoing status)
			"scaling:2", // scaling + pending
			"scaling:3", // scaling + in_progress
		},
	}
	rules.AddRule(rule)
}

// addStoppingRule 添加STOPPING规则 - 停止中
func (s *ServingTaskStater) addStoppingRule(
	rules *statemachine.Ruleset[commonpb.JobState, string],
) {
	rule := &statemachine.Rule[commonpb.JobState, string]{
		Event: commonpb.JobState_STOPPING,
		Originals: []string{
			"deploying:1", // deploying + sending
			"deploying:2", // deploying + pending
			"deploying:3", // deploying + in_progress
			"deployed",    // deployed (no ongoing status)
			"scaling:1",   // scaling + sending
			"scaling:2",   // scaling + pending
			"scaling:3",   // scaling + in_progress
		},
		Exits: []string{
			"stopping:3", // stopping + in_progress
		},
	}
	rules.AddRule(rule)
}

// addStoppedRule 添加STOPPED规则 - 已停止
func (s *ServingTaskStater) addStoppedRule(
	rules *statemachine.Ruleset[commonpb.JobState, string],
) {
	rule := &statemachine.Rule[commonpb.JobState, string]{
		Event: commonpb.JobState_STOPPED,
		Originals: []string{
			"deploying:1", // deploying + sending
			"deploying:2", // deploying + pending
			"deploying:3", // deploying + in_progress
			"deployed",    // deployed (no ongoing status)
			"scaling:1",   // scaling + sending
			"scaling:2",   // scaling + pending
			"scaling:3",   // scaling + in_progress
			"stopping:3",  // stopping + in_progress
		},
		Exits: []string{
			"stopping:3", // stopping + in_progress (保持不变)
		},
	}
	rules.AddRule(rule)
}

// addSucceededRule 添加SUCCEEDED规则 - 对于longrunning服务这代表失败
func (s *ServingTaskStater) addSucceededRule(
	rules *statemachine.Ruleset[commonpb.JobState, string],
) {
	rule := &statemachine.Rule[commonpb.JobState, string]{
		Event: commonpb.JobState_SUCCEEDED,
		Originals: []string{
			"deploying:3", // deploying + in_progress
			"deployed",    // deployed (no ongoing status)
			"scaling:3",   // scaling + in_progress
		},
		Exits: []string{
			"deploy_failed",
		},
	}
	rules.AddRule(rule)
}

// addFailedRule 添加FAILED规则 - 已失败
func (s *ServingTaskStater) addFailedRule(
	rules *statemachine.Ruleset[commonpb.JobState, string],
) {
	rule := &statemachine.Rule[commonpb.JobState, string]{
		Event: commonpb.JobState_FAILED,
		Originals: []string{
			"deploying:3", // deploying + in_progress
			"deployed",    // deployed (no ongoing status)
			"scaling:3",   // scaling + in_progress
		},
		Exits: []string{
			"deploy_failed",
		},
	}
	rules.AddRule(rule)
}

// addDeletedRule 添加DELETED规则 - 已删除 (从k8s删除CR会标记failed)
func (s *ServingTaskStater) addDeletedRule(
	rules *statemachine.Ruleset[commonpb.JobState, string],
) {
	rule := &statemachine.Rule[commonpb.JobState, string]{
		Event: commonpb.JobState_DELETED,
		Originals: []string{
			"deploying:1", // deploying + sending
			"deploying:2", // deploying + pending
			"deploying:3", // deploying + in_progress
			"deployed",    // deployed (no ongoing status)
			"scaling:1",   // scaling + sending
			"scaling:2",   // scaling + pending
			"scaling:3",   // scaling + in_progress
			"stopping:3",  // stopping + in_progress
			"deploy_failed",
		},
		Exits: []string{
			"undeployed", // undeployed (no ongoing status)
		},
	}
	rules.AddRule(rule)
}

// IsTerminalState 判断是否为终止态
// 终止态包括：未部署(undeployed)和部署失败(deploy_failed)
// 处于终止态的任务不再需要状态机，因为不会有进一步的状态转换
func IsTerminalState(state api.ServingTaskState) bool {
	return state == api.ServingTaskStateNotDeployed || state == api.ServingTaskStateDeployFailed
}

// isTerminalState 判断是否为终止态（内部使用）
func isTerminalState(state api.ServingTaskState) bool {
	return IsTerminalState(state)
}
