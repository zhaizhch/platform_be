package manager

import (
	"context"
	"errors"
	"time"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/workspacemanager/api/entity"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/serving"

	"go.uber.org/zap"
	"google.golang.org/protobuf/proto"
)

// servingTaskStateToWorkspaceStatus MQ消息状态到工作空间状态的映射
// ServingTaskStateNotDeployed -> Stopped
// ServingTaskStateDeployFailed -> Failed
// ServingTaskStateDeploying -> Pending
// ServingTaskStateDeployed -> Running
// ServingTaskStateStopping -> Stopping
var servingTaskStateToWorkspaceStatus = map[int32]types.State{
	1: types.Stopped,  // ServingTaskStateNotDeployed
	2: types.Failed,   // ServingTaskStateDeployFailed
	3: types.Pending,  // ServingTaskStateDeploying
	4: types.Running,  // ServingTaskStateDeployed
	6: types.Stopping, // ServingTaskStateStopping
}

// MsgManager 处理MQ消息的manager
type MsgManager struct {
	workspaceMgr WorkspaceManagerInterface
}

// NewMsgManager 创建MsgManager实例
func NewMsgManager(workspaceMgr WorkspaceManagerInterface) *MsgManager {
	return &MsgManager{
		workspaceMgr: workspaceMgr,
	}
}

// HandleJobManagerMessage 实现TaskMsgHandler接口，处理MQ消息
func (m *MsgManager) HandleJobManagerMessage(ctx context.Context, msg []byte) error {
	// 以protobuf格式解析消息
	event := &serving.InferServingStateEvent{}
	err := proto.Unmarshal(msg, event)
	if err != nil {
		zap.S().Errorf("Failed to unmarshal message as protobuf: %v", err)
		return nil
	}
	zap.S().Infof("Received MQ message: %+v", event)
	// 从数据库查询开发环境任务
	servingTaskID, err := types.ParseUUID(event.GetTaskId())
	if err != nil {
		zap.S().Errorf("Failed to parse workload_id as UUID: %v", err)
		return nil
	}

	// 使用lite函数查询开发环境任务
	workspace, err := m.workspaceMgr.GetWorkspaceLiteByTaskID(ctx, servingTaskID)
	if err != nil {
		if errors.Is(err, api.ErrNotFound) {
			zap.S().Warnf("Workspace %s not found, skipping update", servingTaskID.String())
			return nil
		}
		zap.S().Errorf("Failed to get workspace with ID %s: %v", servingTaskID.String(), err)
		return err
	}

	jobStatus := event.GetState()
	workspaceID := workspace.WorkspaceID

	// 通过map将MQ状态转换为工作空间状态
	targetStatus, exists := servingTaskStateToWorkspaceStatus[jobStatus]
	if !exists {
		zap.S().Warnf("Unknown serving task state: %d for workspace %s", jobStatus, workspaceID.String())
		return nil
	}

	// 更新条件判断：如果目标状态与当前状态相同，则无需更新
	if int32(targetStatus) == workspace.Status {
		return nil
	}

	// 更新开发环境任务状态
	return m.updateWorkspaceStatus(ctx, workspace, int32(targetStatus), workspaceID)
}

// updateWorkspaceStatus 更新开发环境任务状态
func (m *MsgManager) updateWorkspaceStatus(
	ctx context.Context,
	workspace *entity.WorkspaceJobsEntity,
	jobStatus int32,
	workspaceID types.UUID,
) error {
	originalStatus := workspace.Status
	workspace.Status = jobStatus
	workspace.UpdatedAt = time.Now()
	// 通过workspaceMgr更新任务而不是直接调用repo
	current := time.Now()
	if workspace.Status == int32(types.Running) {
		workspace.StartTime = &current
	} else if workspace.Status == int32(types.Stopped) {
		workspace.EndTime = &current
		// 做一点清理工作
		workspace.ExtraConfig = nil
	}
	if err := m.workspaceMgr.UpdateWorkspace(ctx, workspace); err != nil {
		if errors.Is(err, api.ErrNotFound) {
			zap.S().Warnf("Workspace %s not found, skipping update", workspaceID.String())
			return nil
		}
		zap.S().Errorf("Failed to update workspace %s: %v", workspaceID.String(), err)
		return err
	}

	zap.S().Infof("Successfully updated workspace %s status from %d to %d",
		workspaceID.String(), originalStatus, jobStatus)

	return nil
}
