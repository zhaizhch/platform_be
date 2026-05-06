package manager

import (
	"context"
	"errors"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/workspacemanager/api/entity"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"gorm.io/gorm"
)

// Package manager implements unit tests for WorkspaceManager

// MockWorkspaceServiceRepo 是WorkspaceServiceRepoInterface的模拟实现
type MockWorkspaceServiceRepo struct {
	mock.Mock
}

func (m *MockWorkspaceServiceRepo) Add(ctx context.Context, tx *gorm.DB, workspace *entity.WorkspaceJobsEntity) error {
	args := m.Called(ctx, tx, workspace)
	return args.Error(0)
}

func (m *MockWorkspaceServiceRepo) Delete(ctx context.Context, tx *gorm.DB, workspace *entity.WorkspaceJobsEntity) error {
	args := m.Called(ctx, tx, workspace)
	return args.Error(0)
}

func (m *MockWorkspaceServiceRepo) Update(ctx context.Context, tx *gorm.DB, workspace *entity.WorkspaceJobsEntity) error {
	args := m.Called(ctx, tx, workspace)
	return args.Error(0)
}

func (m *MockWorkspaceServiceRepo) Get(
	ctx context.Context,
	tx *gorm.DB,
	id types.UUID,
) (*entity.WorkspaceJobsEntity, error) {
	args := m.Called(ctx, tx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*entity.WorkspaceJobsEntity), args.Error(1)
}

func (m *MockWorkspaceServiceRepo) GetLite(
	ctx context.Context,
	tx *gorm.DB,
	id types.UUID,
) (*entity.WorkspaceJobsEntity, error) {
	args := m.Called(ctx, tx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*entity.WorkspaceJobsEntity), args.Error(1)
}

func (m *MockWorkspaceServiceRepo) BatchGetLite(
	ctx context.Context,
	tx *gorm.DB,
	ids []types.UUID,
) ([]*entity.WorkspaceJobsEntity, error) {
	args := m.Called(ctx, tx, ids)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*entity.WorkspaceJobsEntity), args.Error(1)
}

func (m *MockWorkspaceServiceRepo) List(
	ctx context.Context,
	tx *gorm.DB,
	param *api.WorkspaceServiceQueryParams,
) ([]*entity.WorkspaceJobsEntity, int64, error) {
	args := m.Called(ctx, tx, param)
	if args.Get(0) == nil {
		return nil, 0, args.Error(2)
	}
	return args.Get(0).([]*entity.WorkspaceJobsEntity), args.Get(1).(int64), args.Error(2)
}

func (m *MockWorkspaceServiceRepo) Count(
	ctx context.Context,
	tx *gorm.DB,
	param *api.WorkspaceServiceQueryParams,
) (int64, error) {
	args := m.Called(ctx, tx, param)
	return args.Get(0).(int64), args.Error(1)
}

func (m *MockWorkspaceServiceRepo) BatchUpdateStatus(
	ctx context.Context,
	tx *gorm.DB,
	workspaces []*entity.WorkspaceJobsEntity,
) ([]*entity.WorkspaceJobsEntity, error) {
	args := m.Called(ctx, tx, workspaces)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*entity.WorkspaceJobsEntity), args.Error(1)
}

func (m *MockWorkspaceServiceRepo) BatchDelete(
	ctx context.Context,
	tx *gorm.DB,
	workspaceIDs []types.UUID,
) ([]types.UUID, error) {
	args := m.Called(ctx, tx, workspaceIDs)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]types.UUID), args.Error(1)
}

func (m *MockWorkspaceServiceRepo) GetStats(
	ctx context.Context,
	tx *gorm.DB,
	param *api.WorkspaceServiceQueryParams,
) (*api.WorkspaceStats, error) {
	args := m.Called(ctx, tx, param)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*api.WorkspaceStats), args.Error(1)
}

func (m *MockWorkspaceServiceRepo) GetWorkspaceLiteByTaskID(
	ctx context.Context,
	tx *gorm.DB,
	taskID types.UUID,
) (*entity.WorkspaceJobsEntity, error) {
	args := m.Called(ctx, tx, taskID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*entity.WorkspaceJobsEntity), args.Error(1)
}

func TestWorkspaceJobsManager_GetWorkspaceDetail(t *testing.T) {
	mockWorkspaceRepo := new(MockWorkspaceServiceRepo)

	manager := &WorkspaceManager{
		workspaceRepo: mockWorkspaceRepo,
		db:            nil,
	}

	workspaceID := types.NewUUID()
	expectedWorkspace := &entity.WorkspaceJobsEntity{
		WorkspaceID:   workspaceID,
		WorkspaceName: "test_workspace",
	}

	// 成功获取任务详情
	mockWorkspaceRepo.On("Get", mock.Anything, mock.Anything, workspaceID).Return(expectedWorkspace, nil).Once()

	workspace, err := manager.GetWorkspaceDetail(context.Background(), workspaceID)
	assert.NoError(t, err)
	assert.Equal(t, expectedWorkspace, workspace)

	// 任务不存在的情况
	mockWorkspaceRepo.On("Get", mock.Anything, mock.Anything, workspaceID).Return(nil, gorm.ErrRecordNotFound).Once()

	workspace, err = manager.GetWorkspaceDetail(context.Background(), workspaceID)
	assert.Error(t, err)
	assert.True(t, errors.Is(err, api.ErrNotFound))
	assert.Nil(t, workspace)

	mockWorkspaceRepo.AssertExpectations(t)
}

func TestWorkspaceJobsManager_GetWorkspaceLite(t *testing.T) {
	mockWorkspaceRepo := new(MockWorkspaceServiceRepo)

	manager := &WorkspaceManager{
		workspaceRepo: mockWorkspaceRepo,
		db:            nil,
	}

	workspaceID := types.NewUUID()
	expectedWorkspace := &entity.WorkspaceJobsEntity{
		WorkspaceID: workspaceID,
		UserID:      1,
		Status:      1,
		Version:     1,
	}

	// 成功获取任务轻量详情
	mockWorkspaceRepo.On("GetLite", mock.Anything, mock.Anything, workspaceID).Return(expectedWorkspace, nil).Once()

	workspace, err := manager.GetWorkspaceLite(context.Background(), workspaceID)
	assert.NoError(t, err)
	assert.Equal(t, expectedWorkspace, workspace)

	// 任务不存在的情况
	mockWorkspaceRepo.On("GetLite", mock.Anything, mock.Anything, workspaceID).Return(nil, gorm.ErrRecordNotFound).Once()

	workspace, err = manager.GetWorkspaceLite(context.Background(), workspaceID)
	assert.Error(t, err)
	assert.True(t, errors.Is(err, api.ErrNotFound))
	assert.Nil(t, workspace)

	mockWorkspaceRepo.AssertExpectations(t)
}

func TestWorkspaceJobsManager_BatchGetLite(t *testing.T) {
	mockWorkspaceRepo := new(MockWorkspaceServiceRepo)

	manager := &WorkspaceManager{
		workspaceRepo: mockWorkspaceRepo,
		db:            nil,
	}

	workspaceID1 := types.NewUUID()
	workspaceID2 := types.NewUUID()
	workspaceIDs := []types.UUID{workspaceID1, workspaceID2}

	expectedWorkspaces := []*entity.WorkspaceJobsEntity{
		{
			WorkspaceID: workspaceID1,
			Status:      1,
			Version:     1,
		},
		{
			WorkspaceID: workspaceID2,
			Status:      2,
			Version:     1,
		},
	}

	// 成功批量获取任务轻量详情
	mockWorkspaceRepo.On("BatchGetLite", mock.Anything, mock.Anything, workspaceIDs).Return(expectedWorkspaces, nil).Once()

	workspaces, err := manager.BatchGetLite(context.Background(), workspaceIDs)
	assert.NoError(t, err)
	assert.Equal(t, expectedWorkspaces, workspaces)
	assert.Equal(t, 2, len(workspaces))

	// 批量获取失败的情况
	mockWorkspaceRepo.On("BatchGetLite", mock.Anything, mock.Anything, workspaceIDs).
		Return([]*entity.WorkspaceJobsEntity(nil), errors.New("batch get failed")).Once()

	workspaces, err = manager.BatchGetLite(context.Background(), workspaceIDs)
	assert.Error(t, err)
	assert.Nil(t, workspaces)

	mockWorkspaceRepo.AssertExpectations(t)
}

func TestWorkspaceJobsManager_ListWorkspaces(t *testing.T) {
	mockWorkspaceRepo := new(MockWorkspaceServiceRepo)

	manager := &WorkspaceManager{
		workspaceRepo: mockWorkspaceRepo,
		db:            nil,
	}

	params := &api.WorkspaceServiceQueryParams{}

	expectedWorkspaces := []*entity.WorkspaceJobsEntity{
		{WorkspaceID: types.NewUUID(), WorkspaceName: "workspace1"},
		{WorkspaceID: types.NewUUID(), WorkspaceName: "workspace2"},
	}
	expectedCount := int64(2)

	// 成功获取任务列表
	mockWorkspaceRepo.On("List", mock.Anything, mock.Anything, params).Return(expectedWorkspaces, expectedCount, nil).Once()

	workspaces, count, err := manager.ListWorkspaces(context.Background(), params)
	assert.NoError(t, err)
	assert.Equal(t, expectedWorkspaces, workspaces)
	assert.Equal(t, expectedCount, count)

	// 获取失败的情况
	mockWorkspaceRepo.On("List", mock.Anything, mock.Anything, params).
		Return([]*entity.WorkspaceJobsEntity(nil), int64(0), errors.New("list failed")).Once()

	workspaces, count, err = manager.ListWorkspaces(context.Background(), params)
	assert.NoError(t, err)
	assert.Nil(t, workspaces)
	assert.Equal(t, int64(0), count)

	mockWorkspaceRepo.AssertExpectations(t)
}

func TestWorkspaceJobsManager_DeleteWorkspace(t *testing.T) {
	mockWorkspaceRepo := new(MockWorkspaceServiceRepo)

	manager := &WorkspaceManager{
		workspaceRepo: mockWorkspaceRepo,
		db:            nil,
	}

	workspaceID := types.NewUUID()
	workspace := &entity.WorkspaceJobsEntity{
		WorkspaceID: workspaceID,
		Version:     1,
	}

	// 成功删除任务
	mockWorkspaceRepo.On("Delete", mock.Anything, mock.Anything, workspace).Return(nil).Once()

	err := manager.DeleteWorkspace(context.Background(), workspace)
	assert.NoError(t, err)

	// 删除失败 - 记录不存在
	mockWorkspaceRepo.On("Delete", mock.Anything, mock.Anything, workspace).Return(gorm.ErrRecordNotFound).Once()

	err = manager.DeleteWorkspace(context.Background(), workspace)
	assert.Error(t, err)
	assert.True(t, errors.Is(err, api.ErrNotFound))

	// 删除失败 - 其他错误
	mockWorkspaceRepo.On("Delete", mock.Anything, mock.Anything, workspace).Return(errors.New("delete failed")).Once()

	err = manager.DeleteWorkspace(context.Background(), workspace)
	assert.Error(t, err)
	assert.True(t, errors.Is(err, api.ErrInternal))

	mockWorkspaceRepo.AssertExpectations(t)
}

func TestWorkspaceJobsManager_BatchDeleteWorkspaces(t *testing.T) {
	mockWorkspaceRepo := new(MockWorkspaceServiceRepo)

	manager := &WorkspaceManager{
		workspaceRepo: mockWorkspaceRepo,
		db:            nil,
	}

	workspaceID1 := types.NewUUID()
	workspaceID2 := types.NewUUID()
	workspaces := []*entity.WorkspaceJobsEntity{
		{WorkspaceID: workspaceID1},
		{WorkspaceID: workspaceID2},
	}
	workspaceIDs := []types.UUID{workspaceID1, workspaceID2}

	expectedFailedIDs := []types.UUID{workspaceID2}

	// 成功批量删除
	mockWorkspaceRepo.On("BatchDelete", mock.Anything, mock.Anything, workspaceIDs).Return(expectedFailedIDs, nil).Once()

	failedIDs, err := manager.BatchDeleteWorkspaces(context.Background(), workspaces)
	assert.NoError(t, err)
	assert.Equal(t, 1, len(failedIDs))
	assert.Equal(t, workspaceID2.String(), failedIDs[0])

	// 批量删除失败
	mockWorkspaceRepo.On("BatchDelete", mock.Anything, mock.Anything, workspaceIDs).
		Return([]types.UUID(nil), errors.New("batch delete failed")).Once()

	_, err = manager.BatchDeleteWorkspaces(context.Background(), workspaces)
	assert.Error(t, err)
	assert.True(t, errors.Is(err, api.ErrInternal))

	// 空列表情况
	failedIDs, err = manager.BatchDeleteWorkspaces(context.Background(), []*entity.WorkspaceJobsEntity{})
	assert.NoError(t, err)
	assert.Nil(t, failedIDs)

	mockWorkspaceRepo.AssertExpectations(t)
}

func TestWorkspaceJobsManager_AddWorkspace(t *testing.T) {
	mockWorkspaceRepo := new(MockWorkspaceServiceRepo)

	manager := &WorkspaceManager{
		workspaceRepo: mockWorkspaceRepo,
		db:            nil,
	}

	workspace := &entity.WorkspaceJobsEntity{
		WorkspaceID:   types.NewUUID(),
		WorkspaceName: "test_workspace",
	}

	// 成功添加任务
	mockWorkspaceRepo.On("Add", mock.Anything, mock.Anything, workspace).Return(nil).Once()

	err := manager.AddWorkspace(context.Background(), workspace)
	assert.NoError(t, err)

	// 添加失败 - 唯一约束冲突
	mockWorkspaceRepo.On("Add", mock.Anything, mock.Anything, workspace).Return(gorm.ErrDuplicatedKey).Once()

	err = manager.AddWorkspace(context.Background(), workspace)
	assert.Error(t, err)
	assert.True(t, errors.Is(err, api.ErrAlreadyExists))

	// 添加失败 - 其他错误
	mockWorkspaceRepo.On("Add", mock.Anything, mock.Anything, workspace).Return(errors.New("add failed")).Once()

	err = manager.AddWorkspace(context.Background(), workspace)
	assert.Error(t, err)
	assert.True(t, errors.Is(err, api.ErrInternal))

	mockWorkspaceRepo.AssertExpectations(t)
}

func TestWorkspaceJobsManager_UpdateWorkspace(t *testing.T) {
	mockWorkspaceRepo := new(MockWorkspaceServiceRepo)

	manager := &WorkspaceManager{
		workspaceRepo: mockWorkspaceRepo,
		db:            nil,
	}

	workspaceID := types.NewUUID()
	workspace := &entity.WorkspaceJobsEntity{
		WorkspaceID: workspaceID,
		Version:     1,
	}

	// 成功更新任务
	mockWorkspaceRepo.On("Update", mock.Anything, mock.Anything, mock.MatchedBy(func(w *entity.WorkspaceJobsEntity) bool {
		return w.WorkspaceID == workspaceID && w.Version == 2
	})).Return(nil)

	err := manager.UpdateWorkspace(context.Background(), workspace)
	assert.NoError(t, err)
	assert.Equal(t, int32(2), workspace.Version)

	// 更新失败 - 记录不存在
	mockWorkspaceRepo.On("Update", mock.Anything, mock.Anything, mock.MatchedBy(func(w *entity.WorkspaceJobsEntity) bool {
		return w.WorkspaceID == workspaceID && w.Version == 3
	})).Return(gorm.ErrRecordNotFound)

	err = manager.UpdateWorkspace(context.Background(), workspace)
	assert.Error(t, err)
	assert.True(t, errors.Is(err, api.ErrNotFound))
	assert.Equal(t, int32(3), workspace.Version)

	// 更新失败 - 其他错误
	mockWorkspaceRepo.On("Update", mock.Anything, mock.Anything, mock.MatchedBy(func(w *entity.WorkspaceJobsEntity) bool {
		return w.WorkspaceID == workspaceID && w.Version == 4
	})).Return(errors.New("update failed"))

	err = manager.UpdateWorkspace(context.Background(), workspace)
	assert.Error(t, err)
	assert.True(t, errors.Is(err, api.ErrInternal))
	assert.Equal(t, int32(4), workspace.Version)

	mockWorkspaceRepo.AssertExpectations(t)
}

func TestWorkspaceJobsManager_BatchUpdateWorkspaces(t *testing.T) {
	mockWorkspaceRepo := new(MockWorkspaceServiceRepo)

	manager := &WorkspaceManager{
		workspaceRepo: mockWorkspaceRepo,
		db:            nil,
	}

	workspaceID1 := types.NewUUID()
	workspaceID2 := types.NewUUID()

	workspaces := []*entity.WorkspaceJobsEntity{
		{
			WorkspaceID: workspaceID1,
			Version:     1,
		},
		{
			WorkspaceID: workspaceID2,
			Version:     1,
		},
	}

	expectedFailedWorkspaces := []*entity.WorkspaceJobsEntity{
		{
			WorkspaceID: workspaceID2,
			Version:     2,
		},
	}

	// 成功批量更新状态
	mockWorkspaceRepo.On("BatchUpdateStatus",
		mock.Anything, // ctx
		mock.Anything, // tx
		mock.AnythingOfType("[]*entity.WorkspaceJobsEntity")).Return(expectedFailedWorkspaces, nil).Once()

	failedIDs, err := manager.BatchUpdateWorkspaces(context.Background(), workspaces, 2)
	assert.NoError(t, err)
	assert.Equal(t, 1, len(failedIDs))
	assert.Equal(t, workspaceID2.String(), failedIDs[0])

	// 检查版本号是否正确递增
	assert.Equal(t, int32(2), workspaces[0].Version)
	assert.Equal(t, int32(2), workspaces[1].Version)
	// 检查状态是否正确更新
	assert.Equal(t, int32(2), workspaces[0].Status)
	assert.Equal(t, int32(2), workspaces[1].Status)

	// 批量更新失败
	mockWorkspaceRepo.On("BatchUpdateStatus",
		mock.Anything,
		mock.Anything,
		mock.AnythingOfType("[]*entity.WorkspaceJobsEntity")).
		Return([]*entity.WorkspaceJobsEntity(nil), errors.New("batch update failed")).Once()

	workspaces[0].Version = 2
	workspaces[1].Version = 2

	_, err = manager.BatchUpdateWorkspaces(context.Background(), workspaces, 3)
	assert.Error(t, err)
	assert.True(t, errors.Is(err, api.ErrInternal))

	// 空列表情况
	failedIDs, err = manager.BatchUpdateWorkspaces(context.Background(), []*entity.WorkspaceJobsEntity{}, 1)
	assert.NoError(t, err)
	assert.Nil(t, failedIDs)

	mockWorkspaceRepo.AssertExpectations(t)
}

func TestWorkspaceJobsManager_GetStats(t *testing.T) {
	mockWorkspaceRepo := new(MockWorkspaceServiceRepo)

	manager := &WorkspaceManager{
		workspaceRepo: mockWorkspaceRepo,
		db:            nil,
	}

	params := &api.WorkspaceServiceQueryParams{}

	expectedStats := &api.WorkspaceStats{
		Total:   10,
		Running: 4,
		Pending: 2,
		Init:    1,
		Stopped: 2,
		Other:   1,
	}

	// 成功获取统计数据
	mockWorkspaceRepo.On("GetStats", mock.Anything, mock.Anything, params).Return(expectedStats, nil).Once()

	stats, err := manager.GetStats(context.Background(), params)
	assert.NoError(t, err)
	assert.Equal(t, expectedStats, stats)
	assert.Equal(t, int64(10), stats.Total)
	assert.Equal(t, int64(4), stats.Running)
	assert.Equal(t, int64(2), stats.Pending)
	assert.Equal(t, int64(1), stats.Init)
	assert.Equal(t, int64(2), stats.Stopped)
	assert.Equal(t, int64(1), stats.Other)
	// 验证总数等于各状态之和
	assert.Equal(t, stats.Total, stats.Running+stats.Pending+stats.Init+stats.Stopped+stats.Other)

	// 获取失败的情况
	mockWorkspaceRepo.On("GetStats", mock.Anything, mock.Anything, params).
		Return((*api.WorkspaceStats)(nil), errors.New("get stats failed")).Once()

	stats, err = manager.GetStats(context.Background(), params)
	assert.Error(t, err)
	assert.True(t, errors.Is(err, api.ErrInternal))
	assert.Nil(t, stats)

	mockWorkspaceRepo.AssertExpectations(t)
}

func TestWorkspaceJobsManager_GetWorkspaceLiteByTaskID(t *testing.T) {
	mockWorkspaceRepo := new(MockWorkspaceServiceRepo)

	manager := &WorkspaceManager{
		workspaceRepo: mockWorkspaceRepo,
		db:            nil,
	}

	taskID := types.NewUUID()
	workspaceID := types.NewUUID()
	expectedWorkspace := &entity.WorkspaceJobsEntity{
		WorkspaceID:   workspaceID,
		ServingTaskID: taskID,
		UserID:        1,
		Status:        1,
		Version:       1,
	}

	// 成功获取任务轻量详情
	mockWorkspaceRepo.On("GetWorkspaceLiteByTaskID", mock.Anything, mock.Anything, taskID).Return(expectedWorkspace, nil).Once()

	workspace, err := manager.GetWorkspaceLiteByTaskID(context.Background(), taskID)
	assert.NoError(t, err)
	assert.Equal(t, expectedWorkspace, workspace)
	assert.Equal(t, workspaceID, workspace.WorkspaceID)
	assert.Equal(t, taskID, workspace.ServingTaskID)

	// 任务不存在的情况
	mockWorkspaceRepo.On("GetWorkspaceLiteByTaskID", mock.Anything, mock.Anything, taskID).Return(nil, gorm.ErrRecordNotFound).Once()

	workspace, err = manager.GetWorkspaceLiteByTaskID(context.Background(), taskID)
	assert.Error(t, err)
	assert.True(t, errors.Is(err, api.ErrNotFound))
	assert.Nil(t, workspace)

	mockWorkspaceRepo.AssertExpectations(t)
}
