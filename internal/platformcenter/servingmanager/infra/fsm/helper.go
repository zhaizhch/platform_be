// Package fsm implements the ServingTaskStater interface.
package fsm

import (
	"fmt"
	"strings"

	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"
	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbjm "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/jobmanager"
)

// DecodeFromStateString 从状态机字符串解码为组合状态
func DecodeFromStateString(stateStr string) (api.ServingTaskState, api.ServingOngoingStatus, error) {
	// 解析格式: "deploying:1" 或 "deployed" -> (state, ongoingStatus)
	parts := strings.Split(stateStr, ":")
	if len(parts) == 1 {
		// 只有主状态，OngoingStatus 为 Unknown
		state, err := parseMainState(parts[0])
		if err != nil {
			return api.ServingTaskStateUnspecified, api.ServingOngoingStatusUnknown, err
		}
		return state, api.ServingOngoingStatusUnknown, nil
	}
	if len(parts) != 2 {
		return api.ServingTaskStateUnspecified, api.ServingOngoingStatusUnknown, fmt.Errorf(
			"invalid state string format: %s",
			stateStr,
		)
	}

	// 解析主状态
	state, err := parseMainState(parts[0])
	if err != nil {
		return api.ServingTaskStateUnspecified, api.ServingOngoingStatusUnknown, err
	}

	// 解析操作状态
	var ongoingStatus api.ServingOngoingStatus
	if _, err := fmt.Sscanf(parts[1], "%d", &ongoingStatus); err != nil {
		return api.ServingTaskStateUnspecified, api.ServingOngoingStatusUnknown, fmt.Errorf(
			"invalid ongoing status: %s",
			parts[1],
		)
	}

	return state, ongoingStatus, nil
}

// parseMainState 解析主状态字符串
func parseMainState(stateStr string) (api.ServingTaskState, error) {
	switch stateStr {
	case "unspecified":
		return api.ServingTaskStateUnspecified, nil
	case "undeployed":
		return api.ServingTaskStateNotDeployed, nil
	case "deploying":
		return api.ServingTaskStateDeploying, nil
	case "deployed":
		return api.ServingTaskStateDeployed, nil
	case "deploy_failed":
		return api.ServingTaskStateDeployFailed, nil
	case "stopping":
		return api.ServingTaskStateStopping, nil
	case "scaling":
		return api.ServingTaskStateScaling, nil
	default:
		return api.ServingTaskStateUnspecified, fmt.Errorf("unknown state: %s", stateStr)
	}
}

// InferNewStateFromJobStatus 根据当前状态和JobStatus推断出新的状态字符串
// currentStateStr 为空时，仅以Job状态为准，用于初始化
// currentStateStr 不为空时，考虑当前状态和Job状态的组合
func InferNewStateFromJobStatus(
	currentStateStr string,
	jobState commonpb.JobState,
	jobStatus *pbjm.JobStatus,
) (string, error) {
	// 解析当前状态（如果提供）
	var currentState api.ServingTaskState
	var currentOngoingStatus api.ServingOngoingStatus
	if currentStateStr != "" {
		var err error
		currentState, currentOngoingStatus, err = DecodeFromStateString(currentStateStr)
		if err != nil {
			return "", fmt.Errorf("failed to decode current state: %w", err)
		}
	}

	// 直接调用核心推断逻辑，避免不必要的编码/解码
	return inferStateByJobState(jobState, jobStatus, currentState, currentOngoingStatus)
}

// inferStateByJobState 根据Job状态推断新状态的公共逻辑
func inferStateByJobState(
	jobState commonpb.JobState,
	jobStatus *pbjm.JobStatus,
	currentState api.ServingTaskState,
	currentOngoingStatus api.ServingOngoingStatus,
) (string, error) {
	var newState api.ServingTaskState
	var newOngoingStatus api.ServingOngoingStatus

	switch jobState {
	case commonpb.JobState_PENDING:
		newState = api.ServingTaskStateDeploying
		newOngoingStatus = api.ServingOngoingStatusPending

	case commonpb.JobState_SCHEDULED:
		newState = api.ServingTaskStateDeploying
		newOngoingStatus = api.ServingOngoingStatusInProgress

	case commonpb.JobState_STARTING:
		newState = api.ServingTaskStateDeploying
		newOngoingStatus = api.ServingOngoingStatusInProgress

	case commonpb.JobState_RUNNING:
		// 检查是否有当前状态（通过检查是否为Unspecified来判断）
		if currentState != api.ServingTaskStateUnspecified {
			// 有当前状态，使用复杂逻辑处理
			newState, newOngoingStatus = handleRunningState(currentState, currentOngoingStatus, jobStatus)
		} else {
			// 没有当前状态，使用简单逻辑处理
			newState = api.ServingTaskStateDeployed
			// 检查是否有扩缩容操作
			if jobStatus != nil && jobStatus.OngoingScaleOp != nil {
				newState = api.ServingTaskStateScaling
				newOngoingStatus = inferOngoingStatusFromScaleOp(jobStatus.OngoingScaleOp)
			}
		}

	case commonpb.JobState_STOPPING:
		newState = api.ServingTaskStateStopping
		newOngoingStatus = api.ServingOngoingStatusInProgress

	case commonpb.JobState_STOPPED:
		newState = api.ServingTaskStateStopping
		newOngoingStatus = api.ServingOngoingStatusInProgress

	case commonpb.JobState_SUCCEEDED:
		newState = api.ServingTaskStateDeployFailed

	case commonpb.JobState_FAILED:
		newState = api.ServingTaskStateDeployFailed

	case commonpb.JobState_DELETED:
		newState = api.ServingTaskStateNotDeployed

	default:
		return "", fmt.Errorf("invalid job state: %s", jobState)
	}

	return MapTaskStateToFSMState(newState, newOngoingStatus), nil
}

// inferOngoingStatusFromScaleOp 根据扩缩容操作的状态推断ongoingStatus
// scheduled = false: 等待调度，返回Pending
// scheduled = true: 已调度执行中，返回InProgress
func inferOngoingStatusFromScaleOp(scaleOp *pbjm.JobScaleOperation) api.ServingOngoingStatus {
	if scaleOp == nil {
		return api.ServingOngoingStatusUnknown
	}
	if !scaleOp.Scheduled {
		return api.ServingOngoingStatusPending
	}
	return api.ServingOngoingStatusInProgress
}

// handleRunningState 处理RUNNING状态的复杂逻辑
func handleRunningState(
	currentState api.ServingTaskState,
	currentOngoingStatus api.ServingOngoingStatus,
	jobStatus *pbjm.JobStatus,
) (api.ServingTaskState, api.ServingOngoingStatus) {
	switch currentState {
	case api.ServingTaskStateDeploying:
		// 从deploying转换到deployed
		return api.ServingTaskStateDeployed, api.ServingOngoingStatusUnknown

	case api.ServingTaskStateScaling:
		// 如果有jobStatus和OngoingScaleOp，根据OngoingScaleOp判断状态
		if jobStatus != nil && jobStatus.OngoingScaleOp != nil {
			ongoingStatus := inferOngoingStatusFromScaleOp(jobStatus.OngoingScaleOp)
			return api.ServingTaskStateScaling, ongoingStatus
		}
		// 没有扩缩容操作，说明已完成，转换到deployed
		return api.ServingTaskStateDeployed, api.ServingOngoingStatusUnknown

	case api.ServingTaskStateStopping:
		// 从stopping转换到deployed（停止操作被取消）
		return api.ServingTaskStateDeployed, api.ServingOngoingStatusUnknown

	case api.ServingTaskStateDeployed:
		// 如果已经是deployed状态，检查是否有扩缩容操作
		if jobStatus != nil && jobStatus.OngoingScaleOp != nil {
			// 有扩缩容操作进行中，转换到scaling状态
			ongoingStatus := inferOngoingStatusFromScaleOp(jobStatus.OngoingScaleOp)
			return api.ServingTaskStateScaling, ongoingStatus
		}
		// 没有扩缩容操作，保持deployed状态
		return api.ServingTaskStateDeployed, api.ServingOngoingStatusUnknown

	default:
		// 其他情况保持当前状态
		return currentState, currentOngoingStatus
	}
}

// MapTaskStateToFSMState 将任务状态映射到FSM状态
func MapTaskStateToFSMState(
	taskState api.ServingTaskState,
	ongoingStatus api.ServingOngoingStatus,
) string {
	// 如果 OngoingStatus 为 Unknown (0)，只显示主状态
	if ongoingStatus == api.ServingOngoingStatusUnknown {
		return taskState.String()
	}
	return fmt.Sprintf("%s:%d", taskState.String(), ongoingStatus)
}
