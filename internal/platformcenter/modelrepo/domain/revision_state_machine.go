// Package domain defines the domain layer entities and business logic for model repository.
package domain

import (
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/types"
)

// RevisionStateMachine 版本状态机
// 管理版本状态的转换规则和验证
type RevisionStateMachine struct {
	// 状态转换规则：从当前状态可以转换到哪些状态
	transitions map[types.RevisionState][]types.RevisionState
}

// NewRevisionStateMachine 创建版本状态机实例
func NewRevisionStateMachine() *RevisionStateMachine {
	fsm := &RevisionStateMachine{
		transitions: make(map[types.RevisionState][]types.RevisionState),
	}
	fsm.initTransitions()
	return fsm
}

// initTransitions 初始化状态转换规则
// 状态转换顺序：
//   - 工单方式（MANUAL_UPLOAD）：CREATED -> ALLOCATING -> ALLOCATED -> IMPORTING -> IMPORT_COMMITTING -> IMPORTED -> AVAILABLE / UNAVAILABLE -> DELETING
//   - 非工单方式（DOWNLOAD、SAVE_AS）：CREATED -> ALLOCATING -> ALLOCATED -> IMPORTING -> AVAILABLE / UNAVAILABLE -> DELETING
//   - 分享流程（SHARE）：CREATED -> ALLOCATING -> ALLOCATED -> AVAILABLE（worker 创建软链接后直接可用）
func (fsm *RevisionStateMachine) initTransitions() {
	// CREATED 可以转换到 ALLOCATING 或 DELETING
	fsm.transitions[types.RevisionStateCreated] = []types.RevisionState{
		types.RevisionStateAllocating, // 开始配额分配流程
		types.RevisionStateDeleting,   // 允许直接删除
	}

	// ALLOCATING 可以转换到 ALLOCATED 或 DELETING
	// ALLOCATING 表示正在尝试分配配额，如果配额分配成功则转换到 ALLOCATED
	// 如果配额分配失败或需要取消，可以转换到 DELETING（由 failover 处理）
	fsm.transitions[types.RevisionStateAllocating] = []types.RevisionState{
		types.RevisionStateAllocated, // 配额分配成功
		types.RevisionStateDeleting,  // 配额分配失败或超时，由 failover 清理
	}

	// ALLOCATED 可以转换到 IMPORTING、AVAILABLE 或 DELETING
	// 允许从 ALLOCATED 转换到 AVAILABLE 是为了支持分享模型（SHARE）场景：
	// 分享模型时，源版本已经是 AVAILABLE 状态，worker 只需要创建软链接，
	// 不需要实际导入，因此可以直接从 ALLOCATED 转换到 AVAILABLE
	fsm.transitions[types.RevisionStateAllocated] = []types.RevisionState{
		types.RevisionStateImporting,
		types.RevisionStateAvailable, // 分享模型场景：直接创建软链接
		types.RevisionStateDeleting,
	}

	// IMPORTING 可以转换到 IMPORT_COMMITTING、AVAILABLE、UNAVAILABLE 或 DELETING
	// 注意：IMPORTING -> IMPORTED 的转换已移除，因为：
	//   - 非工单方式（DOWNLOAD、SAVE_AS、SHARE）：IMPORTING -> AVAILABLE（worker 完成后直接可用）
	//   - 工单方式（MANUAL_UPLOAD）：IMPORTING -> IMPORT_COMMITTING -> IMPORTED -> AVAILABLE（需要 CompleteUpload 和 AcceptRevision）
	fsm.transitions[types.RevisionStateImporting] = []types.RevisionState{
		types.RevisionStateImportCommitting, // 计算大小完成，进入提交阶段（仅 MANUAL_UPLOAD）
		types.RevisionStateAvailable,        // 导入成功（DOWNLOAD、SAVE_AS 直接到 AVAILABLE）
		types.RevisionStateUnavailable,      // 导入失败
		types.RevisionStateDeleting,
	}

	// IMPORT_COMMITTING 可以转换到 IMPORTED、IMPORTING 或 DELETING
	fsm.transitions[types.RevisionStateImportCommitting] = []types.RevisionState{
		types.RevisionStateImported,  // 配额扣减成功
		types.RevisionStateImporting, // 配额扣减失败，回退（可选）
		types.RevisionStateDeleting,
	}

	// IMPORTED 可以转换到 AVAILABLE、IMPORTING 或 DELETING
	fsm.transitions[types.RevisionStateImported] = []types.RevisionState{
		types.RevisionStateAvailable, // 验收成功
		types.RevisionStateImporting, // 验收失败
		types.RevisionStateDeleting,
	}

	// AVAILABLE 可以转换到 UNAVAILABLE 或 DELETING
	// 如果模型出现问题（文件损坏、验证失败等），暂时没有机制可以标记为UNAVAILABLE
	fsm.transitions[types.RevisionStateAvailable] = []types.RevisionState{
		types.RevisionStateDeleting,
	}

	// UNAVAILABLE 可以转换到 IMPORTING（重新导入）、AVAILABLE（恢复）或 DELETING
	fsm.transitions[types.RevisionStateUnavailable] = []types.RevisionState{
		types.RevisionStateImporting, // 重新导入
		types.RevisionStateAvailable, // 恢复可用
		types.RevisionStateDeleting,
	}

	// DELETING 是终态，不能转换到其他状态
	fsm.transitions[types.RevisionStateDeleting] = []types.RevisionState{}
}

// CanTransition 检查是否可以从当前状态转换到目标状态
// 参数:
//   - from: 当前状态
//   - to: 目标状态
//
// 返回:
//   - bool: 是否可以转换
//   - error: 如果状态无效，返回错误
func (fsm *RevisionStateMachine) CanTransition(from, to types.RevisionState) (bool, error) {
	// 验证状态是否合法
	if !ValidateRevisionState(from) {
		return false, fmt.Errorf("invalid source state: %s", from)
	}
	if !ValidateRevisionState(to) {
		return false, fmt.Errorf("invalid target state: %s", to)
	}

	// 如果状态相同，允许（幂等操作）
	if from == to {
		return true, nil
	}

	// 检查转换规则
	allowedStates, exists := fsm.transitions[from]
	if !exists {
		return false, fmt.Errorf("no transition rules defined for state: %s", from)
	}

	// 检查目标状态是否在允许的转换列表中
	for _, allowedState := range allowedStates {
		if allowedState == to {
			return true, nil
		}
	}

	return false, nil
}

// ValidateTransition 验证状态转换是否合法，如果不合法返回错误
// 参数:
//   - from: 当前状态
//   - to: 目标状态
//
// 返回:
//   - error: 如果转换不合法，返回错误；否则返回nil
func (fsm *RevisionStateMachine) ValidateTransition(from, to types.RevisionState) error {
	canTransition, err := fsm.CanTransition(from, to)
	if err != nil {
		return err
	}
	if !canTransition {
		return fmt.Errorf("invalid state transition: cannot transition from %s to %s", from, to)
	}
	return nil
}

// GetAllowedTransitions 获取从指定状态可以转换到的所有状态
// 参数:
//   - from: 当前状态
//
// 返回:
//   - []types.RevisionState: 允许转换到的状态列表（包含自身状态，支持幂等操作）
//   - error: 如果状态无效，返回错误
func (fsm *RevisionStateMachine) GetAllowedTransitions(from types.RevisionState) ([]types.RevisionState, error) {
	// 验证状态是否合法
	if !ValidateRevisionState(from) {
		return nil, fmt.Errorf("invalid state: %s", from)
	}

	allowedStates, exists := fsm.transitions[from]
	if !exists {
		return nil, fmt.Errorf("no transition rules defined for state: %s", from)
	}

	// 返回副本，避免外部修改
	// 包含自身状态，因为状态到自身的转换是允许的（幂等操作）
	result := make([]types.RevisionState, len(allowedStates)+1)
	copy(result, allowedStates)
	result[len(allowedStates)] = from // 添加自身状态
	return result, nil
}

// IsTerminalState 检查状态是否为终态（不能再转换到其他状态）
// 参数:
//   - state: 要检查的状态
//
// 返回:
//   - bool: 是否为终态
func (fsm *RevisionStateMachine) IsTerminalState(state types.RevisionState) bool {
	allowedStates, exists := fsm.transitions[state]
	if !exists {
		return false
	}
	return len(allowedStates) == 0
}

var defaultStateMachine *RevisionStateMachine

// GetDefaultStateMachine 获取默认的状态机实例（单例模式）
// 返回:
//   - *RevisionStateMachine: 默认的状态机实例
func GetDefaultStateMachine() *RevisionStateMachine {
	if defaultStateMachine == nil {
		defaultStateMachine = NewRevisionStateMachine()
	}
	return defaultStateMachine
}

// ValidateRevisionStateTransition 验证版本状态转换是否合法（便捷函数）
// 使用默认状态机进行验证
// 参数:
//   - from: 当前状态
//   - to: 目标状态
//
// 返回:
//   - error: 如果转换不合法，返回错误；否则返回nil
func ValidateRevisionStateTransition(from, to types.RevisionState) error {
	return GetDefaultStateMachine().ValidateTransition(from, to)
}

// CanTransitionRevisionState 检查是否可以从当前状态转换到目标状态（便捷函数）
// 使用默认状态机进行验证
// 参数:
//   - from: 当前状态
//   - to: 目标状态
//
// 返回:
//   - bool: 是否可以转换
//   - error: 如果状态无效，返回错误
func CanTransitionRevisionState(from, to types.RevisionState) (bool, error) {
	return GetDefaultStateMachine().CanTransition(from, to)
}

// IsQuotaOccupyingState 判断状态是否占用配额
// 占用配额的状态包括：ALLOCATED、IMPORTING、IMPORT_COMMITTING、IMPORTED、AVAILABLE、UNAVAILABLE、DELETING
// 不占用配额的状态：CREATED（刚创建但尚未分配存储配额）、ALLOCATING（正在尝试分配配额，但尚未成功）
// 参数:
//   - state: 要检查的状态
//
// 返回:
//   - bool: 是否占用配额
func IsQuotaOccupyingState(state types.RevisionState) bool {
	switch state {
	case types.RevisionStateAllocated,
		types.RevisionStateImporting,
		types.RevisionStateImportCommitting,
		types.RevisionStateImported,
		types.RevisionStateAvailable,
		types.RevisionStateUnavailable,
		types.RevisionStateDeleting:
		return true
	case types.RevisionStateCreated,
		types.RevisionStateAllocating:
		// CREATED 和 ALLOCATING 状态不占用配额
		// CREATED: 刚创建但尚未分配存储配额
		// ALLOCATING: 正在尝试分配配额，但配额尚未成功扣除
		return false
	default:
		// 对于未知状态，为了安全起见，假设占用配额
		// 这样可以避免配额泄漏
		return true
	}
}

// GetQuotaOccupyingStates 获取所有占用配额的状态列表
// 返回:
//   - []types.RevisionState: 占用配额的状态列表
func GetQuotaOccupyingStates() []types.RevisionState {
	return []types.RevisionState{
		types.RevisionStateAllocated,
		types.RevisionStateImporting,
		types.RevisionStateImportCommitting,
		types.RevisionStateImported,
		types.RevisionStateAvailable,
		types.RevisionStateUnavailable,
		types.RevisionStateDeleting,
	}
}
