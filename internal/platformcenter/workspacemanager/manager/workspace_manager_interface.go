// Package manager 定义开发环境任务管理接口
package manager

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/workspacemanager/api/entity"
)

// WorkspaceManagerInterface 定义开发环境任务管理接口
type WorkspaceManagerInterface interface {
	// GetWorkspaceDetail 根据 ID 获取开发环境任务详情
	GetWorkspaceDetail(ctx context.Context, workspaceID types.UUID) (*entity.WorkspaceJobsEntity, error)

	// GetWorkspaceLite 根据 ID 获取开发环境任务的轻量级详情，只包含状态和版本信息
	GetWorkspaceLite(ctx context.Context, workspaceID types.UUID) (*entity.WorkspaceJobsEntity, error)

	// BatchGetLite 批量获取开发环境任务的轻量级详情
	BatchGetLite(
		ctx context.Context,
		workspaceIDs []types.UUID,
	) ([]*entity.WorkspaceJobsEntity, error)

	// ListWorkspaces 根据条件获取任务列表
	ListWorkspaces(
		ctx context.Context,
		params *api.WorkspaceServiceQueryParams,
	) ([]*entity.WorkspaceJobsEntity, int64, error)

	// DeleteWorkspace 根据 ID 删除开发环境任务
	DeleteWorkspace(ctx context.Context, workspace *entity.WorkspaceJobsEntity) error

	// BatchDeleteWorkspaces 批量删除开发环境任务
	BatchDeleteWorkspaces(ctx context.Context, workspaces []*entity.WorkspaceJobsEntity) ([]string, error)

	// AddWorkspace 添加开发环境任务
	AddWorkspace(ctx context.Context, workspace *entity.WorkspaceJobsEntity) error

	// UpdateWorkspace 更新开发环境任务
	UpdateWorkspace(ctx context.Context, workspace *entity.WorkspaceJobsEntity) error

	// BatchUpdateWorkspaces 批量更新开发环境任务
	BatchUpdateWorkspaces(ctx context.Context, workspaces []*entity.WorkspaceJobsEntity,
		status int32) ([]string, error)

	// GetStats 统计开发环境任务数量，按运行状态分类
	GetStats(ctx context.Context, param *api.WorkspaceServiceQueryParams) (*api.WorkspaceStats, error)

	// GetWorkspaceLiteByTaskID 根据任务 ID 获取开发环境任务的轻量级详情
	GetWorkspaceLiteByTaskID(ctx context.Context, taskID types.UUID) (*entity.WorkspaceJobsEntity, error)
}
