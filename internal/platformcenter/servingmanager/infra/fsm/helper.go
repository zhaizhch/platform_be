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
	// 如果是初始化情况（currentStateStr为空），直接根据Job状态推断
	if currentStateStr == "" {
		return inferStateFromJobOnly(jobState, jobStatus)
	}

	// 解析当前状态
	currentState, currentOngoingStatus, err := DecodeFromStateString(currentStateStr)
	if err != nil {
		return "", fmt.Errorf("failed to decode current state: %w", err)
	}

	// 考虑当前状态和Job状态的组合
	return inferStateWithCurrentState(currentState, currentOngoingStatus, jobState, jobStatus)
}

// inferStateFromJobOnly 仅根据Job状态推断新状态（用于初始化）
func inferStateFromJobOnly(jobState commonpb.JobState, jobStatus *pbjm.JobStatus) (string, error) {
	// 使用公共的状态推断逻辑，不传入当前状态
	return inferStateByJobState(jobState, jobStatus, "")
}

// inferStateWithCurrentState 考虑当前状态和Job状态的组合推断新状态
func inferStateWithCurrentState(
	currentState api.ServingTaskState,
	currentOngoingStatus api.ServingOngoingStatus,
	jobState commonpb.JobState,
	jobStatus *pbjm.JobStatus,
) (string, error) {
	// 将当前状态编码为字符串
	currentStateStr := MapTaskStateToFSMState(currentState, currentOngoingStatus)
	// 使用公共的状态推断逻辑，传入当前状态
	return inferStateByJobState(jobState, jobStatus, currentStateStr)
}

// inferStateByJobState 根据Job状态推断新状态的公共逻辑
func inferStateByJobState(
	jobState commonpb.JobState,
	jobStatus *pbjm.JobStatus,
	currentStateStr string,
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
		if currentStateStr != "" {
			// 有当前状态，使用复杂逻辑处理
			currentState, currentOngoingStatus, err := DecodeFromStateString(currentStateStr)
			if err != nil {
				return "", fmt.Errorf("failed to decode current state: %w", err)
			}
			newState, newOngoingStatus = handleRunningState(currentState, currentOngoingStatus, jobStatus)
		} else {
			// 没有当前状态，使用简单逻辑处理
			newState = api.ServingTaskStateDeployed
			// 检查是否有扩缩容操作
			if jobStatus != nil && jobStatus.OngoingScaleOp != nil {
				newState = api.ServingTaskStateScaling
				newOngoingStatus = api.ServingOngoingStatusInProgress
			}
		}

	case commonpb.JobState_STOPPED:
		newState = api.ServingTaskStateStopping
		newOngoingStatus = api.ServingOngoingStatusInProgress

	case commonpb.JobState_SUCCEEDED:
		newState = api.ServingTaskStateStopping
		newOngoingStatus = api.ServingOngoingStatusInProgress

	case commonpb.JobState_FAILED:
		newState = api.ServingTaskStateDeployFailed

	case commonpb.JobState_DELETED:
		newState = api.ServingTaskStateNotDeployed

	default:
		if currentStateStr != "" {
			// 有当前状态，保持当前状态
			currentState, currentOngoingStatus, err := DecodeFromStateString(currentStateStr)
			if err != nil {
				return "", fmt.Errorf("failed to decode current state: %w", err)
			}
			newState = currentState
			newOngoingStatus = currentOngoingStatus
		} else {
			// 没有当前状态，默认为未部署
			newState = api.ServingTaskStateNotDeployed
		}
	}

	return MapTaskStateToFSMState(newState, newOngoingStatus), nil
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
		// 从scaling转换到deployed
		return api.ServingTaskStateDeployed, api.ServingOngoingStatusUnknown

	case api.ServingTaskStateDeployed:
		// 如果已经是deployed状态，检查是否有扩缩容操作
		if jobStatus != nil && jobStatus.OngoingScaleOp != nil {
			// 有扩缩容操作进行中，转换到scaling状态
			return api.ServingTaskStateScaling, api.ServingOngoingStatusInProgress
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
