// Package manager 负责处理开发环境任务的业务逻辑
package manager

import (
	"context"
	"errors"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/workspacemanager/api/entity"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/workspacemanager/repo"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// WorkspaceManager 实现 WorkspaceManagerInterface 接口
type WorkspaceManager struct {
	workspaceRepo repo.WorkspaceServiceRepoInterface
	db            *gorm.DB
}

// NewWorkspaceManager 创建 WorkspaceManager 实例
func NewWorkspaceManager(db *gorm.DB) WorkspaceManagerInterface {
	return &WorkspaceManager{
		workspaceRepo: repo.NewWorkspaceServiceRepo(),
		db:            db,
	}
}

// GetWorkspaceDetail 根据ID获取开发环境任务详情
func (m *WorkspaceManager) GetWorkspaceDetail(
	ctx context.Context,
	workspaceID types.UUID,
) (*entity.WorkspaceJobsEntity, error) {
	// 从数据库中获取开发环境任务详情
	workspace, err := m.workspaceRepo.Get(ctx, m.db, workspaceID)
	if err != nil {
		// 处理数据库错误，如记录不存在等
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, api.ErrNotFound
		}
		zap.S().Errorf("failed to get workspace detail: %v", err)
		return nil, api.ErrInternal
	}

	return workspace, nil
}

// GetWorkspaceLite 根据ID获取开发环境任务的轻量级详情，只包含状态和版本信息
func (m *WorkspaceManager) GetWorkspaceLite(
	ctx context.Context,
	workspaceID types.UUID,
) (*entity.WorkspaceJobsEntity, error) {
	// 从数据库中获取开发环境任务的轻量级详情
	workspace, err := m.workspaceRepo.GetLite(ctx, m.db, workspaceID)
	if err != nil {
		// 处理数据库错误，如记录不存在等
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, api.ErrNotFound
		}
		zap.S().Errorf("failed to get workspace detail lite: %v", err)
		return nil, api.ErrInternal
	}

	return workspace, nil
}

// BatchGetLite 根据ID列表批量获取开发环境任务的轻量级详情
func (m *WorkspaceManager) BatchGetLite(
	ctx context.Context,
	workspaceIDs []types.UUID,
) ([]*entity.WorkspaceJobsEntity, error) {
	// 批量获取任务详情
	workspaces, err := m.workspaceRepo.BatchGetLite(ctx, m.db, workspaceIDs)
	if err != nil {
		// 处理数据库错误
		zap.S().Errorf("failed to batch get workspace jobs lite: %v", err)
		return nil, api.ErrInternal
	}

	return workspaces, nil
}

// ListWorkspaces 根据条件获取任务列表的通用方法
func (m *WorkspaceManager) ListWorkspaces(
	ctx context.Context,
	params *api.WorkspaceServiceQueryParams,
) ([]*entity.WorkspaceJobsEntity, int64, error) {
	workspaces, count, err := m.workspaceRepo.List(ctx, m.db, params)
	if err != nil {
		// 处理数据库错误
		zap.S().Errorf("failed to list workspace jobs: %v", err)

		return nil, 0, nil
	}

	return workspaces, count, nil
}

// DeleteWorkspace 根据ID删除开发环境任务
func (m *WorkspaceManager) DeleteWorkspace(ctx context.Context, workspace *entity.WorkspaceJobsEntity) error {
	// 调用仓库层的Delete方法删除任务
	if err := m.workspaceRepo.Delete(ctx, m.db, workspace); err != nil {
		// 处理数据库错误
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return api.ErrNotFound
		}

		zap.S().Errorf("failed to delete workspace : %v", err)
		return api.ErrInternal
	}

	return nil
}

// BatchDeleteWorkspaces 批量删除开发环境任务
func (m *WorkspaceManager) BatchDeleteWorkspaces(
	ctx context.Context,
	workspaces []*entity.WorkspaceJobsEntity,
) ([]string, error) {
	if len(workspaces) == 0 {
		return nil, nil
	}

	// 收集任务ID
	workspaceIDs := make([]types.UUID, len(workspaces))
	for i, workspace := range workspaces {
		workspaceIDs[i] = workspace.WorkspaceID
	}

	// 调用仓库层的BatchDelete方法批量删除任务
	failedWorkspaceIDs, err := m.workspaceRepo.BatchDelete(ctx, m.db, workspaceIDs)
	if err != nil {
		// 处理数据库错误
		return nil, api.ErrInternal
	}

	// 转换失败任务ID为字符串列表
	var failedWorkspaceIDStrings []string
	if len(failedWorkspaceIDs) > 0 {
		failedWorkspaceIDStrings = make([]string, len(failedWorkspaceIDs))
		for i, workspaceID := range failedWorkspaceIDs {
			failedWorkspaceIDStrings[i] = workspaceID.String()
		}
	}

	return failedWorkspaceIDStrings, nil
}

// AddWorkspace 添加开发环境任务
func (m *WorkspaceManager) AddWorkspace(ctx context.Context, workspace *entity.WorkspaceJobsEntity) error {
	// 调用仓库层的Add方法添加任务
	if err := m.workspaceRepo.Add(ctx, m.db, workspace); err != nil {
		zap.S().Errorf("failed to add workspace : %v", err)
		// 处理唯一约束冲突错误
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return api.ErrAlreadyExists
		}
		return api.ErrInternal
	}

	return nil
}

// UpdateWorkspace 更新开发环境任务
func (m *WorkspaceManager) UpdateWorkspace(ctx context.Context, workspace *entity.WorkspaceJobsEntity) error {
	// 使用实体中的版本号进行乐观锁控制
	workspace.Version++

	// 调用仓库层的Update方法更新任务
	if err := m.workspaceRepo.Update(ctx, m.db, workspace); err != nil {
		zap.S().Errorf("failed to update workspace : %v", err)
		// 处理数据库错误
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return api.ErrNotFound
		}
		return api.ErrInternal
	}

	return nil
}

// BatchUpdateWorkspaces 批量更新开发环境任务
func (m *WorkspaceManager) BatchUpdateWorkspaces(
	ctx context.Context,
	workspaces []*entity.WorkspaceJobsEntity,
	status int32,
) ([]string, error) {
	if len(workspaces) == 0 {
		return nil, nil
	}

	// 更新每个任务的版本号
	for _, workspace := range workspaces {
		workspace.Version++
		workspace.Status = status
	}

	// 调用仓库层的BatchUpdateStatus方法批量更新任务状态
	failedWorkspaces, err := m.workspaceRepo.BatchUpdateStatus(ctx, m.db, workspaces)
	if err != nil {
		zap.S().Errorf("failed to batch update workspace jobs: %v", err)
		// 处理数据库错误
		return nil, api.ErrInternal
	}

	// 收集更新失败的任务ID列表
	var failedWorkspaceIDs []string
	if len(failedWorkspaces) > 0 {
		zap.S().Warnf("failed to update %d workspace jobs", len(failedWorkspaces))
		failedWorkspaceIDs = make([]string, len(failedWorkspaces))
		for i, workspace := range failedWorkspaces {
			failedWorkspaceIDs[i] = workspace.WorkspaceID.String()
		}
	}

	return failedWorkspaceIDs, nil
}

// GetStats 统计开发环境任务数量，按运行状态分类
func (m *WorkspaceManager) GetStats(
	ctx context.Context,
	param *api.WorkspaceServiceQueryParams,
) (*api.WorkspaceStats, error) {
	stats, err := m.workspaceRepo.GetStats(ctx, m.db, param)
	if err != nil {
		zap.S().Errorf("failed to get workspace stats: %v", err)
		return nil, api.ErrInternal
	}

	return stats, nil
}

// GetWorkspaceLiteByTaskID 根据任务 ID 获取开发环境任务的轻量级详情
func (m *WorkspaceManager) GetWorkspaceLiteByTaskID(
	ctx context.Context,
	taskID types.UUID,
) (*entity.WorkspaceJobsEntity, error) {
	// 从数据库中获取开发环境任务的轻量级详情
	workspace, err := m.workspaceRepo.GetWorkspaceLiteByTaskID(ctx, m.db, taskID)
	if err != nil {
		// 处理数据库错误，如记录不存在等
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, api.ErrNotFound
		}
		zap.S().Errorf("failed to get workspace detail lite by task ID: %v", err)
		return nil, api.ErrInternal
	}

	return workspace, nil
}
