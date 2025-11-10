// Package repo 训练微调任务仓库接口定义
package repo

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	trainapi "gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/entity"

	"gorm.io/gorm"
)

// TrainServiceRepoInterface 训练微调任务仓库接口
// 封装对表 `train_task` 的CRUD与查询操作，支持在事务中使用
type TrainServiceRepoInterface interface {
	// Add 新增一条训练微调任务记录。
	// - ctx: 上下文
	// - tx: 事务/DB句柄
	// - task: 需要持久化的任务对象（必须包含必要字段）
	// 返回错误信息。
	Add(ctx context.Context, tx *gorm.DB, task *entity.TrainDetailEntity) error

	// Delete 删除一条训练微调任务记录。
	// - ctx: 上下文
	// - tx: 事务/DB句柄
	// - task: 需要删除的任务对象（至少包含ID）
	// 返回错误信息。
	Delete(ctx context.Context, tx *gorm.DB, task *entity.TrainDetailEntity) error

	// Update 更新一条训练微调任务记录。
	// - ctx: 上下文
	// - tx: 事务/DB句柄
	// - task: 需要更新的任务对象（至少包含ID，其他为待更新字段）
	// 返回错误信息。
	Update(ctx context.Context, tx *gorm.DB, task *entity.TrainDetailEntity) error

	// Get 根据主键ID查询任务。
	// - ctx: 上下文
	// - tx: 事务/DB句柄
	// - id: 任务ID
	// 返回任务对象和错误信息。
	Get(ctx context.Context, tx *gorm.DB, id types.UUID) (*entity.TrainDetailEntity, error)

	// GetLite 根据主键ID查询任务的轻量级详情，只包含少量必要信息。
	// - ctx: 上下文
	// - tx: 事务/DB句柄
	// - id: 任务ID
	// 返回任务对象和错误信息。
	GetLite(ctx context.Context, tx *gorm.DB, id types.UUID) (*entity.TrainDetailEntity, error)

	// BatchGetLite 根据主键ID列表批量查询任务的轻量级详情，只包含少量必要信息。
	// - ctx: 上下文
	// - tx: 事务/DB句柄
	// - ids: 任务ID列表
	// 返回任务对象列表和错误信息。
	BatchGetLite(ctx context.Context, tx *gorm.DB, ids []types.UUID) ([]*entity.TrainDetailEntity, error)

	// List 按过滤条件、分页与排序查询任务列表。
	// - ctx: 上下文
	// - tx: 事务/DB句柄
	// - param: 查询参数（包含过滤条件、分页、排序字段）
	// 返回：任务列表、满足条件的总数、错误信息。
	List(
		ctx context.Context,
		tx *gorm.DB,
		param *api.TrainServiceQueryParams,
	) ([]*entity.TrainDetailEntity, int64, error)

	// Count 按过滤条件查询训练微调任务的数量。
	// - ctx: 上下文
	// - tx: 事务/DB句柄
	// - param: 查询参数（包含过滤条件）
	// 返回满足条件的总数和错误信息。
	Count(ctx context.Context, tx *gorm.DB, param *api.TrainServiceQueryParams) (int64, error)

	// BatchUpdateStatus 批量更新状态 进行轻量级更新并检出未成功的任务
	BatchUpdateStatus(
		ctx context.Context,
		tx *gorm.DB,
		jobs []*entity.TrainDetailEntity,
	) ([]*entity.TrainDetailEntity, error)

	// BatchDelete 批量删除批量任务(软删除)
	BatchDelete(ctx context.Context, tx *gorm.DB, jobIDs []types.UUID) ([]types.UUID, error)
}

// MetricsServiceInterface 接口定义了训练任务指标详情的仓库操作
// 封装对表 `train_metrics_detail` 的CRUD与查询操作，支持在事务中使用
// 注意：该接口仅定义方法签名，具体实现需要在 repo 包中完成。
// 该接口用于处理训练任务的指标详情数据。
type MetricsServiceInterface interface {
	// CreateBatch 新增若干条训练任务指标详情记录。
	// - ctx: 上下文
	// - tx: 事务/DB句柄
	// - metrics: 需要持久化的指标
	CreateBatch(ctx context.Context, tx *gorm.DB, metrics *[]entity.TrainMetricsDetailEntity) error

	// ListMetrics 查询指定训练任务的指标详情。
	// 根据参数不同，可以查询:
	// 1. 指定训练任务的所有指标详情（通过Count参数）
	// 2. 指定训练任务指定步骤范围的指标详情（通过MinStep和MaxStep参数）
	// - ctx: 上下文
	// - tx: 事务/DB句柄
	// - params: 查询参数
	// 返回指标详情列表和错误信息。
	ListMetrics(
		ctx context.Context,
		tx *gorm.DB,
		params trainapi.TrainMetricsQueryParams,
	) ([]*entity.TrainMetricsDetailEntity, error)
}
