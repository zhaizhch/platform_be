// Package repo 开发环境任务仓库接口定义
package repo

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/workspacemanager/api/entity"

	"gorm.io/gorm"
)

// WorkspaceServiceRepoInterface 开发环境任务仓库接口
// 封装对表 `workspace_jobs` 的 CRUD 与查询操作，支持在事务中使用
type WorkspaceServiceRepoInterface interface {
	// Add 新增一条开发环境任务记录。
	// - ctx: 上下文
	// - tx: 事务/DB 句柄
	// - workspace: 需要持久化的任务对象（必须包含必要字段）
	// 返回错误信息。
	Add(ctx context.Context, tx *gorm.DB, workspace *entity.WorkspaceJobsEntity) error

	// Delete 软删除一条开发环境任务记录。
	// - ctx: 上下文
	// - tx: 事务/DB 句柄
	// - workspace: 需要删除的任务对象（至少包含 ID）
	// 返回错误信息。
	Delete(ctx context.Context, tx *gorm.DB, workspace *entity.WorkspaceJobsEntity) error

	// Update 更新一条开发环境任务记录。
	// - ctx: 上下文
	// - tx: 事务/DB 句柄
	// - workspace: 需要更新的任务对象（至少包含 ID，其他为待更新字段）
	// 返回错误信息。
	Update(ctx context.Context, tx *gorm.DB, workspace *entity.WorkspaceJobsEntity) error

	// Get 根据主键 ID 查询任务。
	// - ctx: 上下文
	// - tx: 事务/DB 句柄
	// - id: 任务 ID
	// 返回任务对象和错误信息。
	Get(ctx context.Context, tx *gorm.DB, id types.UUID) (*entity.WorkspaceJobsEntity, error)

	// GetLite 根据主键 ID 查询任务的轻量级详情，只包含少量必要信息。
	// - ctx: 上下文
	// - tx: 事务/DB 句柄
	// - id: 任务 ID
	// 返回任务对象和错误信息。
	GetLite(ctx context.Context, tx *gorm.DB, id types.UUID) (*entity.WorkspaceJobsEntity, error)

	// BatchGetLite 根据主键 ID 列表批量查询任务的轻量级详情，只包含少量必要信息。
	// - ctx: 上下文
	// - tx: 事务/DB 句柄
	// - ids: 任务 ID 列表
	// 返回任务对象列表和错误信息。
	BatchGetLite(ctx context.Context, tx *gorm.DB, ids []types.UUID) ([]*entity.WorkspaceJobsEntity, error)

	// List 按过滤条件、分页与排序查询任务列表。
	// - ctx: 上下文
	// - tx: 事务/DB 句柄
	// - param: 查询参数（包含过滤条件、分页、排序字段）
	// 返回：任务列表、满足条件的总数、错误信息。
	List(
		ctx context.Context,
		tx *gorm.DB,
		param *api.WorkspaceServiceQueryParams,
	) ([]*entity.WorkspaceJobsEntity, int64, error)

	// Count 按过滤条件查询开发环境任务的数量。
	// - ctx: 上下文
	// - tx: 事务/DB 句柄
	// - param: 查询参数（包含过滤条件）
	// 返回满足条件的总数和错误信息。
	Count(ctx context.Context, tx *gorm.DB, param *api.WorkspaceServiceQueryParams) (int64, error)

	// BatchUpdateStatus 批量更新状态进行轻量级更新并检出未成功的任务
	BatchUpdateStatus(
		ctx context.Context,
		tx *gorm.DB,
		workspaces []*entity.WorkspaceJobsEntity,
	) ([]*entity.WorkspaceJobsEntity, error)

	// BatchDelete 批量删除批量任务 (软删除)
	BatchDelete(ctx context.Context, tx *gorm.DB, workspaceIDs []types.UUID) ([]types.UUID, error)

	// GetStats 统计开发环境任务数量，按运行状态分类
	GetStats(ctx context.Context, tx *gorm.DB, param *api.WorkspaceServiceQueryParams) (*api.WorkspaceStats, error)

	// GetWorkspaceLiteByTaskID 根据任务 ID 获取任务的轻量级详情，只包含少量必要信息。
	GetWorkspaceLiteByTaskID(ctx context.Context, tx *gorm.DB,
		taskID types.UUID) (*entity.WorkspaceJobsEntity, error)
}
