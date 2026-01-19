package domain

import (
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/types"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestRevisionStateMachine_CanTransition 测试状态转换检查
func TestRevisionStateMachine_CanTransition(t *testing.T) {
	fsm := NewRevisionStateMachine()

	testCases := []struct {
		name       string
		from       types.RevisionState
		to         types.RevisionState
		canTransit bool
		shouldErr  bool
	}{
		// 正常流程转换（新设计：引入 ALLOCATING 状态）
		{
			name:       "CREATED -> ALLOCATING",
			from:       types.RevisionStateCreated,
			to:         types.RevisionStateAllocating,
			canTransit: true,
			shouldErr:  false,
		},
		{
			name:       "ALLOCATING -> ALLOCATED",
			from:       types.RevisionStateAllocating,
			to:         types.RevisionStateAllocated,
			canTransit: true,
			shouldErr:  false,
		},
		{
			name:       "ALLOCATED -> IMPORTING",
			from:       types.RevisionStateAllocated,
			to:         types.RevisionStateImporting,
			canTransit: true,
			shouldErr:  false,
		},
		{
			name:       "ALLOCATED -> AVAILABLE (Share Model)",
			from:       types.RevisionStateAllocated,
			to:         types.RevisionStateAvailable,
			canTransit: true,
			shouldErr:  false,
		},
		{
			name:       "IMPORTING -> IMPORT_COMMITTING",
			from:       types.RevisionStateImporting,
			to:         types.RevisionStateImportCommitting,
			canTransit: true,
			shouldErr:  false,
		},
		{
			name:       "IMPORTING -> IMPORTED (Invalid, removed)",
			from:       types.RevisionStateImporting,
			to:         types.RevisionStateImported,
			canTransit: false,
			shouldErr:  false,
		},
		{
			name:       "IMPORTING -> AVAILABLE",
			from:       types.RevisionStateImporting,
			to:         types.RevisionStateAvailable,
			canTransit: true,
			shouldErr:  false,
		},
		{
			name:       "IMPORTED -> AVAILABLE",
			from:       types.RevisionStateImported,
			to:         types.RevisionStateAvailable,
			canTransit: true,
			shouldErr:  false,
		},
		// 无效转换
		{
			name:       "CREATED -> AVAILABLE (Invalid)",
			from:       types.RevisionStateCreated,
			to:         types.RevisionStateAvailable,
			canTransit: false,
			shouldErr:  false,
		},
		{
			name:       "AVAILABLE -> CREATED (Invalid)",
			from:       types.RevisionStateAvailable,
			to:         types.RevisionStateCreated,
			canTransit: false,
			shouldErr:  false,
		},
		// 幂等操作（状态相同）
		{
			name:       "AVAILABLE -> AVAILABLE (Idempotent)",
			from:       types.RevisionStateAvailable,
			to:         types.RevisionStateAvailable,
			canTransit: true,
			shouldErr:  false,
		},
		{
			name:       "ALLOCATED -> ALLOCATED (Idempotent)",
			from:       types.RevisionStateAllocated,
			to:         types.RevisionStateAllocated,
			canTransit: true,
			shouldErr:  false,
		},
		// 删除转换
		{
			name:       "ANY_STATE -> DELETING",
			from:       types.RevisionStateAvailable,
			to:         types.RevisionStateDeleting,
			canTransit: true,
			shouldErr:  false,
		},
		// 无效状态
		{
			name:       "Invalid from state",
			from:       types.RevisionState("INVALID"),
			to:         types.RevisionStateAvailable,
			canTransit: false,
			shouldErr:  true,
		},
		{
			name:       "Invalid to state",
			from:       types.RevisionStateAvailable,
			to:         types.RevisionState("INVALID"),
			canTransit: false,
			shouldErr:  true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			canTransit, err := fsm.CanTransition(tc.from, tc.to)

			if tc.shouldErr {
				require.Error(t, err, "Expected error for %s", tc.name)
			} else {
				require.NoError(t, err, "Unexpected error for %s: %v", tc.name, err)
			}

			assert.Equal(t, tc.canTransit, canTransit,
				"CanTransition result mismatch for %s: from=%s, to=%s",
				tc.name, tc.from, tc.to)
		})
	}
}

// TestRevisionStateMachine_ValidateTransition 测试状态转换验证
func TestRevisionStateMachine_ValidateTransition(t *testing.T) {
	fsm := NewRevisionStateMachine()

	testCases := []struct {
		name      string
		from      types.RevisionState
		to        types.RevisionState
		shouldErr bool
		errMsg    string
	}{
		{
			name:      "Valid: ALLOCATED -> AVAILABLE",
			from:      types.RevisionStateAllocated,
			to:        types.RevisionStateAvailable,
			shouldErr: false,
		},
		{
			name:      "Valid: ALLOCATED -> IMPORTING",
			from:      types.RevisionStateAllocated,
			to:        types.RevisionStateImporting,
			shouldErr: false,
		},
		{
			name:      "Valid: Idempotent (same state)",
			from:      types.RevisionStateAvailable,
			to:        types.RevisionStateAvailable,
			shouldErr: false,
		},
		{
			name:      "Invalid: CREATED -> AVAILABLE",
			from:      types.RevisionStateCreated,
			to:        types.RevisionStateAvailable,
			shouldErr: true,
			errMsg:    "invalid state transition",
		},
		{
			name:      "Invalid: AVAILABLE -> CREATED",
			from:      types.RevisionStateAvailable,
			to:        types.RevisionStateCreated,
			shouldErr: true,
			errMsg:    "invalid state transition",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			err := fsm.ValidateTransition(tc.from, tc.to)

			if tc.shouldErr {
				require.Error(t, err, "Expected error for %s", tc.name)
				if tc.errMsg != "" {
					assert.Contains(t, err.Error(), tc.errMsg,
						"Error message should contain '%s' for %s", tc.errMsg, tc.name)
				}
			} else {
				require.NoError(t, err, "Unexpected error for %s: %v", tc.name, err)
			}
		})
	}
}

// TestRevisionStateMachine_GetAllowedTransitions 测试获取允许的转换列表
func TestRevisionStateMachine_GetAllowedTransitions(t *testing.T) {
	fsm := NewRevisionStateMachine()

	testCases := []struct {
		name           string
		from           types.RevisionState
		expectedStates []types.RevisionState
		shouldErr      bool
	}{
		{
			name: "ALLOCATED transitions",
			from: types.RevisionStateAllocated,
			expectedStates: []types.RevisionState{
				types.RevisionStateImporting,
				types.RevisionStateAvailable, // 新增：分享模型场景
				types.RevisionStateDeleting,
				types.RevisionStateAllocated, // 自身状态（幂等）
			},
			shouldErr: false,
		},
		{
			name: "CREATED transitions",
			from: types.RevisionStateCreated,
			expectedStates: []types.RevisionState{
				types.RevisionStateAllocating, // 新设计：CREATED 先转换到 ALLOCATING
				types.RevisionStateDeleting,
				types.RevisionStateCreated, // 自身状态（幂等）
			},
			shouldErr: false,
		},
		{
			name: "ALLOCATING transitions",
			from: types.RevisionStateAllocating,
			expectedStates: []types.RevisionState{
				types.RevisionStateAllocated,  // 配额分配成功
				types.RevisionStateDeleting,   // 配额分配失败或超时
				types.RevisionStateAllocating, // 自身状态（幂等）
			},
			shouldErr: false,
		},
		{
			name: "AVAILABLE transitions",
			from: types.RevisionStateAvailable,
			expectedStates: []types.RevisionState{
				types.RevisionStateDeleting,
				types.RevisionStateAvailable, // 自身状态（幂等）
			},
			shouldErr: false,
		},
		{
			name:      "Invalid state",
			from:      types.RevisionState("INVALID"),
			shouldErr: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			allowedStates, err := fsm.GetAllowedTransitions(tc.from)

			if tc.shouldErr {
				require.Error(t, err, "Expected error for %s", tc.name)
				assert.Nil(t, allowedStates)
			} else {
				require.NoError(t, err, "Unexpected error for %s: %v", tc.name, err)
				require.NotNil(t, allowedStates)

				// 验证包含所有期望的状态
				for _, expectedState := range tc.expectedStates {
					found := false
					for _, allowedState := range allowedStates {
						if allowedState == expectedState {
							found = true
							break
						}
					}
					assert.True(t, found,
						"Expected state %s should be in allowed transitions from %s, got: %v",
						expectedState, tc.from, allowedStates)
				}

				// 验证长度匹配（允许额外的状态，但不应该少）
				assert.GreaterOrEqual(t, len(allowedStates), len(tc.expectedStates),
					"Allowed transitions should contain at least expected states")
			}
		})
	}
}

// TestRevisionStateMachine_ShareModelTransition 专门测试分享模型场景的状态转换
func TestRevisionStateMachine_ShareModelTransition(t *testing.T) {
	fsm := NewRevisionStateMachine()

	t.Run("Share Model: ALLOCATED -> AVAILABLE", func(t *testing.T) {
		// 分享模型场景：源版本已经是 AVAILABLE，worker 创建软链接后，
		// 新版本可以直接从 ALLOCATED 转换到 AVAILABLE
		canTransit, err := fsm.CanTransition(
			types.RevisionStateAllocated,
			types.RevisionStateAvailable,
		)

		require.NoError(t, err)
		assert.True(t, canTransit,
			"ALLOCATED -> AVAILABLE transition should be allowed for share model scenario")

		// 验证 ValidateTransition 也允许这个转换
		err = fsm.ValidateTransition(
			types.RevisionStateAllocated,
			types.RevisionStateAvailable,
		)
		require.NoError(t, err,
			"ValidateTransition should allow ALLOCATED -> AVAILABLE for share model scenario")
	})

	t.Run("Share Model: Verify in GetAllowedTransitions", func(t *testing.T) {
		// 验证 GetAllowedTransitions 包含 AVAILABLE
		allowedStates, err := fsm.GetAllowedTransitions(types.RevisionStateAllocated)
		require.NoError(t, err)

		hasAvailable := false
		for _, state := range allowedStates {
			if state == types.RevisionStateAvailable {
				hasAvailable = true
				break
			}
		}

		assert.True(t, hasAvailable,
			"GetAllowedTransitions should include AVAILABLE for ALLOCATED state (share model scenario)")
	})
}

// TestRevisionStateMachine_IsTerminalState 测试终态检查
func TestRevisionStateMachine_IsTerminalState(t *testing.T) {
	fsm := NewRevisionStateMachine()

	testCases := []struct {
		name       string
		state      types.RevisionState
		isTerminal bool
	}{
		{
			name:       "DELETING is terminal",
			state:      types.RevisionStateDeleting,
			isTerminal: true,
		},
		{
			name:       "AVAILABLE is not terminal",
			state:      types.RevisionStateAvailable,
			isTerminal: false,
		},
		{
			name:       "ALLOCATED is not terminal",
			state:      types.RevisionStateAllocated,
			isTerminal: false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			result := fsm.IsTerminalState(tc.state)
			assert.Equal(t, tc.isTerminal, result,
				"IsTerminalState result mismatch for %s", tc.name)
		})
	}
}

// TestRevisionStateMachine_ConvenienceFunctions 测试便捷函数
func TestRevisionStateMachine_ConvenienceFunctions(t *testing.T) {
	t.Run("ValidateRevisionStateTransition", func(t *testing.T) {
		// 测试便捷函数 ValidateRevisionStateTransition
		err := ValidateRevisionStateTransition(
			types.RevisionStateAllocated,
			types.RevisionStateAvailable,
		)
		require.NoError(t, err, "ValidateRevisionStateTransition should allow ALLOCATED -> AVAILABLE")

		err = ValidateRevisionStateTransition(
			types.RevisionStateCreated,
			types.RevisionStateAvailable,
		)
		require.Error(t, err, "ValidateRevisionStateTransition should reject CREATED -> AVAILABLE")
		assert.Contains(t, err.Error(), "invalid state transition")
	})

	t.Run("CanTransitionRevisionState", func(t *testing.T) {
		// 测试便捷函数 CanTransitionRevisionState
		canTransit, err := CanTransitionRevisionState(
			types.RevisionStateAllocated,
			types.RevisionStateAvailable,
		)
		require.NoError(t, err)
		assert.True(t, canTransit, "CanTransitionRevisionState should allow ALLOCATED -> AVAILABLE")

		canTransit, err = CanTransitionRevisionState(
			types.RevisionStateCreated,
			types.RevisionStateAvailable,
		)
		require.NoError(t, err)
		assert.False(t, canTransit, "CanTransitionRevisionState should reject CREATED -> AVAILABLE")
	})
}
