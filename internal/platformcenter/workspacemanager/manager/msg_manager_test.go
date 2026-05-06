package manager

import (
	"context"
	"errors"
	"testing"

	commonApi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/workspacemanager/api/entity"
	servingpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/serving"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"google.golang.org/protobuf/proto"
)

// MockWorkspaceManagerInterface 是 WorkspaceManagerInterface 的模拟实现
type MockWorkspaceManagerInterface struct {
	mock.Mock
}

func (m *MockWorkspaceManagerInterface) GetWorkspaceDetail(
	ctx context.Context,
	workspaceID types.UUID,
) (*entity.WorkspaceJobsEntity, error) {
	args := m.Called(ctx, workspaceID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*entity.WorkspaceJobsEntity), args.Error(1)
}

func (m *MockWorkspaceManagerInterface) GetWorkspaceLite(
	ctx context.Context,
	workspaceID types.UUID,
) (*entity.WorkspaceJobsEntity, error) {
	args := m.Called(ctx, workspaceID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*entity.WorkspaceJobsEntity), args.Error(1)
}

func (m *MockWorkspaceManagerInterface) BatchGetLite(
	ctx context.Context,
	workspaceIDs []types.UUID,
) ([]*entity.WorkspaceJobsEntity, error) {
	args := m.Called(ctx, workspaceIDs)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*entity.WorkspaceJobsEntity), args.Error(1)
}

func (m *MockWorkspaceManagerInterface) ListWorkspaces(
	ctx context.Context,
	params *commonApi.WorkspaceServiceQueryParams,
) ([]*entity.WorkspaceJobsEntity, int64, error) {
	args := m.Called(ctx, params)
	if args.Get(0) == nil {
		return nil, 0, args.Error(2)
	}
	return args.Get(0).([]*entity.WorkspaceJobsEntity), args.Get(1).(int64), args.Error(2)
}

func (m *MockWorkspaceManagerInterface) DeleteWorkspace(
	ctx context.Context,
	workspace *entity.WorkspaceJobsEntity,
) error {
	args := m.Called(ctx, workspace)
	return args.Error(0)
}

func (m *MockWorkspaceManagerInterface) BatchDeleteWorkspaces(
	ctx context.Context,
	workspaces []*entity.WorkspaceJobsEntity,
) ([]string, error) {
	args := m.Called(ctx, workspaces)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]string), args.Error(1)
}

func (m *MockWorkspaceManagerInterface) AddWorkspace(
	ctx context.Context,
	workspace *entity.WorkspaceJobsEntity,
) error {
	args := m.Called(ctx, workspace)
	return args.Error(0)
}

func (m *MockWorkspaceManagerInterface) UpdateWorkspace(
	ctx context.Context,
	workspace *entity.WorkspaceJobsEntity,
) error {
	args := m.Called(ctx, workspace)
	return args.Error(0)
}

func (m *MockWorkspaceManagerInterface) BatchUpdateWorkspaces(
	ctx context.Context,
	workspaces []*entity.WorkspaceJobsEntity,
	status int32,
) ([]string, error) {
	args := m.Called(ctx, workspaces, status)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]string), args.Error(1)
}

func (m *MockWorkspaceManagerInterface) GetStats(
	ctx context.Context,
	param *commonApi.WorkspaceServiceQueryParams,
) (*commonApi.WorkspaceStats, error) {
	args := m.Called(ctx, param)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*commonApi.WorkspaceStats), args.Error(1)
}

func (m *MockWorkspaceManagerInterface) GetWorkspaceLiteByTaskID(
	ctx context.Context,
	taskID types.UUID,
) (*entity.WorkspaceJobsEntity, error) {
	args := m.Called(ctx, taskID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*entity.WorkspaceJobsEntity), args.Error(1)
}

func TestNewMsgManager(t *testing.T) {
	mockWorkspaceMgr := new(MockWorkspaceManagerInterface)
	manager := NewMsgManager(mockWorkspaceMgr)

	assert.NotNil(t, manager)
	assert.Equal(t, mockWorkspaceMgr, manager.workspaceMgr)
}

func TestMsgManager_HandleJobManagerMessage_InvalidProtobuf(t *testing.T) {
	mockWorkspaceMgr := new(MockWorkspaceManagerInterface)
	manager := NewMsgManager(mockWorkspaceMgr)
	defer mockWorkspaceMgr.AssertExpectations(t)

	// 无效的protobuf消息
	invalidMsg := []byte("{invalid protobuf}")

	err := manager.HandleJobManagerMessage(context.Background(), invalidMsg)

	// protobuf解析失败后，返回nil以避免MQ消费者重试
	assert.NoError(t, err)
}

func TestMsgManager_HandleJobManagerMessage_InvalidUUID(t *testing.T) {
	mockWorkspaceMgr := new(MockWorkspaceManagerInterface)
	manager := NewMsgManager(mockWorkspaceMgr)
	defer mockWorkspaceMgr.AssertExpectations(t)

	// 使用protobuf格式构造消息，但task_id不是有效的UUID
	event := &servingpb.InferServingStateEvent{
		TaskId: "invalid-uuid",
		State:  4, // ServingTaskStateDeployed
	}
	msg, err := proto.Marshal(event)
	assert.NoError(t, err)

	err = manager.HandleJobManagerMessage(context.Background(), msg)

	// UUID解析失败后，返回nil以避免MQ消费者重试
	assert.NoError(t, err)
	// 确保没有调用GetWorkspaceLiteByTaskID，因为会在解析UUID时就失败
	mockWorkspaceMgr.AssertNotCalled(t, "GetWorkspaceLiteByTaskID", mock.Anything, mock.Anything)
}

func TestMsgManager_HandleJobManagerMessage_GetWorkspaceLiteByTaskIDError(t *testing.T) {
	mockWorkspaceMgr := new(MockWorkspaceManagerInterface)
	manager := NewMsgManager(mockWorkspaceMgr)
	defer mockWorkspaceMgr.AssertExpectations(t)

	// 使用protobuf格式构造消息
	taskID := types.NewUUID()
	event := &servingpb.InferServingStateEvent{
		TaskId: taskID.String(),
		State:  4, // ServingTaskStateDeployed
	}
	msg, err := proto.Marshal(event)
	assert.NoError(t, err)

	expectedError := errors.New("database error")
	mockWorkspaceMgr.On("GetWorkspaceLiteByTaskID", mock.Anything, taskID).Return(nil, expectedError)

	err = manager.HandleJobManagerMessage(context.Background(), msg)

	assert.Error(t, err)
	assert.Equal(t, expectedError, err)
	mockWorkspaceMgr.AssertExpectations(t)
}

func TestMsgManager_HandleJobManagerMessage_WorkspaceNotFound(t *testing.T) {
	mockWorkspaceMgr := new(MockWorkspaceManagerInterface)
	manager := NewMsgManager(mockWorkspaceMgr)
	defer mockWorkspaceMgr.AssertExpectations(t)

	taskID := types.NewUUID()
	event := &servingpb.InferServingStateEvent{
		TaskId: taskID.String(),
		State:  4, // ServingTaskStateDeployed
	}
	msg, err := proto.Marshal(event)
	assert.NoError(t, err)

	// 工作空间不存在
	mockWorkspaceMgr.On("GetWorkspaceLiteByTaskID", mock.Anything, taskID).Return(nil, commonApi.ErrNotFound)

	err = manager.HandleJobManagerMessage(context.Background(), msg)

	// 找不到工作空间时应该返回nil，不报错
	assert.NoError(t, err)
	mockWorkspaceMgr.AssertExpectations(t)
}

func TestMsgManager_HandleJobManagerMessage_StatusNotChanged(t *testing.T) {
	mockWorkspaceMgr := new(MockWorkspaceManagerInterface)
	manager := NewMsgManager(mockWorkspaceMgr)
	defer mockWorkspaceMgr.AssertExpectations(t)

	taskID := types.NewUUID()
	workspaceID := types.NewUUID()
	event := &servingpb.InferServingStateEvent{
		TaskId: taskID.String(),
		State:  4, // ServingTaskStateDeployed -> Running
	}
	msg, err := proto.Marshal(event)
	assert.NoError(t, err)

	// 数据库中的状态与消息状态相同
	workspace := &entity.WorkspaceJobsEntity{
		WorkspaceID:   workspaceID,
		ServingTaskID: taskID,
		Status:        int32(types.Running), // Running
		Version:       1,
	}
	mockWorkspaceMgr.On("GetWorkspaceLiteByTaskID", mock.Anything, taskID).Return(workspace, nil)

	err = manager.HandleJobManagerMessage(context.Background(), msg)

	assert.NoError(t, err)
	// 状态相同，不应该调用UpdateWorkspace
	mockWorkspaceMgr.AssertNotCalled(t, "UpdateWorkspace", mock.Anything, mock.Anything)
	mockWorkspaceMgr.AssertExpectations(t)
}

func TestMsgManager_HandleJobManagerMessage_SuccessfulUpdate_Running(t *testing.T) {
	mockWorkspaceMgr := new(MockWorkspaceManagerInterface)
	manager := NewMsgManager(mockWorkspaceMgr)

	taskID := types.NewUUID()
	workspaceID := types.NewUUID()
	event := &servingpb.InferServingStateEvent{
		TaskId: taskID.String(),
		State:  4, // ServingTaskStateDeployed -> Running
	}
	msg, err := proto.Marshal(event)
	assert.NoError(t, err)

	// 数据库中的状态与消息状态不同
	workspace := &entity.WorkspaceJobsEntity{
		WorkspaceID:   workspaceID,
		ServingTaskID: taskID,
		Status:        int32(types.Pending), // Pending
		Version:       1,
	}
	mockWorkspaceMgr.On("GetWorkspaceLiteByTaskID", mock.Anything, taskID).Return(workspace, nil)
	mockWorkspaceMgr.On("UpdateWorkspace", mock.Anything, workspace).Return(nil)

	err = manager.HandleJobManagerMessage(context.Background(), msg)

	assert.NoError(t, err)
	// 验证状态是否正确更新为Running
	assert.Equal(t, int32(types.Running), workspace.Status)
	// 验证StartTime是否被设置
	assert.NotNil(t, workspace.StartTime)
	mockWorkspaceMgr.AssertExpectations(t)
}

func TestMsgManager_HandleJobManagerMessage_SuccessfulUpdate_Stopped(t *testing.T) {
	mockWorkspaceMgr := new(MockWorkspaceManagerInterface)
	manager := NewMsgManager(mockWorkspaceMgr)

	taskID := types.NewUUID()
	workspaceID := types.NewUUID()
	event := &servingpb.InferServingStateEvent{
		TaskId: taskID.String(),
		State:  1, // ServingTaskStateNotDeployed -> Stopped
	}
	msg, err := proto.Marshal(event)
	assert.NoError(t, err)

	// 数据库中的状态与消息状态不同
	workspace := &entity.WorkspaceJobsEntity{
		WorkspaceID:   workspaceID,
		ServingTaskID: taskID,
		Status:        int32(types.Running), // Running
		Version:       1,
	}
	mockWorkspaceMgr.On("GetWorkspaceLiteByTaskID", mock.Anything, taskID).Return(workspace, nil)
	mockWorkspaceMgr.On("UpdateWorkspace", mock.Anything, workspace).Return(nil)

	err = manager.HandleJobManagerMessage(context.Background(), msg)

	assert.NoError(t, err)
	// 验证状态是否正确更新为Stopped
	assert.Equal(t, int32(types.Stopped), workspace.Status)
	// 验证EndTime是否被设置
	assert.NotNil(t, workspace.EndTime)
	mockWorkspaceMgr.AssertExpectations(t)
}

func TestMsgManager_HandleJobManagerMessage_UpdateError(t *testing.T) {
	mockWorkspaceMgr := new(MockWorkspaceManagerInterface)
	manager := NewMsgManager(mockWorkspaceMgr)

	taskID := types.NewUUID()
	workspaceID := types.NewUUID()
	event := &servingpb.InferServingStateEvent{
		TaskId: taskID.String(),
		State:  4, // ServingTaskStateDeployed -> Running
	}
	msg, err := proto.Marshal(event)
	assert.NoError(t, err)

	// 数据库中的状态与消息状态不同
	workspace := &entity.WorkspaceJobsEntity{
		WorkspaceID:   workspaceID,
		ServingTaskID: taskID,
		Status:        int32(types.Pending), // Pending
		Version:       1,
	}
	expectedError := errors.New("update failed")
	mockWorkspaceMgr.On("GetWorkspaceLiteByTaskID", mock.Anything, taskID).Return(workspace, nil)
	mockWorkspaceMgr.On("UpdateWorkspace", mock.Anything, workspace).Return(expectedError)

	err = manager.HandleJobManagerMessage(context.Background(), msg)

	assert.Error(t, err)
	assert.Equal(t, expectedError, err)
	mockWorkspaceMgr.AssertExpectations(t)
}

func TestMsgManager_HandleJobManagerMessage_UpdateNotFound(t *testing.T) {
	mockWorkspaceMgr := new(MockWorkspaceManagerInterface)
	manager := NewMsgManager(mockWorkspaceMgr)

	taskID := types.NewUUID()
	workspaceID := types.NewUUID()
	event := &servingpb.InferServingStateEvent{
		TaskId: taskID.String(),
		State:  4, // ServingTaskStateDeployed -> Running
	}
	msg, err := proto.Marshal(event)
	assert.NoError(t, err)

	// 数据库中的状态与消息状态不同
	workspace := &entity.WorkspaceJobsEntity{
		WorkspaceID:   workspaceID,
		ServingTaskID: taskID,
		Status:        int32(types.Pending), // Pending
		Version:       1,
	}
	// 更新时返回NotFound错误，应该被视为成功
	mockWorkspaceMgr.On("GetWorkspaceLiteByTaskID", mock.Anything, taskID).Return(workspace, nil)
	mockWorkspaceMgr.On("UpdateWorkspace", mock.Anything, workspace).Return(commonApi.ErrNotFound)

	err = manager.HandleJobManagerMessage(context.Background(), msg)

	// NotFound错误应该被忽略，返回nil
	assert.NoError(t, err)
	mockWorkspaceMgr.AssertExpectations(t)
}
