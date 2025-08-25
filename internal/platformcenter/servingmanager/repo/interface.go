package repo

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"

	"gorm.io/gorm"
)

// 在线任务仓库接口
// 封装对表 `infer_serving` 的CRUD与查询操作，支持在事务中使用
type ServingTaskRepoInterface interface {
	// Add 新增一条在线推理任务记录。
	// - ctx: 上下文
	// - tx: 事务/DB句柄
	// - task: 需要持久化的任务对象（必须包含必要字段）
	// 返回错误信息。
	Add(ctx context.Context, tx *gorm.DB, task *api.ServingTaskPO) error

	// Delete 删除一条在线推理任务记录。
	// - ctx: 上下文
	// - tx: 事务/DB句柄
	// - task: 需要删除的任务对象（至少包含ID）
	// 返回错误信息。
	Delete(ctx context.Context, tx *gorm.DB, task *api.ServingTaskPO) error

	// Update 更新一条在线推理任务记录。
	// - ctx: 上下文
	// - tx: 事务/DB句柄
	// - task: 需要更新的任务对象（至少包含ID，其他为待更新字段）
	// 返回错误信息。
	Update(ctx context.Context, tx *gorm.DB, task *api.ServingTaskPO) error

	// Get 根据主键ID查询任务。
	// - ctx: 上下文
	// - tx: 事务/DB句柄
	// - id: 任务ID
	// 返回任务对象和错误信息。
	Get(ctx context.Context, tx *gorm.DB, id types.UUID) (*api.ServingTaskPO, error)

	// GetForUpdate 根据主键ID查询任务并加行级锁（FOR UPDATE）。
	// 适用于需要在事务中更新记录的场景，避免并发写冲突。
	// - ctx: 上下文
	// - tx: 事务/DB句柄
	// - id: 任务ID
	// 返回任务对象和错误信息。
	GetForUpdate(ctx context.Context, tx *gorm.DB, id types.UUID) (*api.ServingTaskPO, error)

	// List 按过滤条件、分页与排序查询任务列表。
	// - ctx: 上下文
	// - tx: 事务/DB句柄
	// - param: 查询参数（包含过滤条件、分页、排序字段）
	// 返回：任务列表、满足条件的总数、错误信息。
	List(ctx context.Context, tx *gorm.DB, param *api.ServingTaskQueryParams) ([]*api.ServingTaskInfo, int32, error)

	// Count 按过滤条件查询推理任务的数量。
	// - ctx: 上下文
	// - tx: 事务/DB句柄
	// - param: 查询参数（包含过滤条件）
	// 返回：满足条件的总数、错误信息。
	Count(ctx context.Context, tx *gorm.DB, param *api.ServingTaskQueryParams) (int32, error)
}

// 发布服务仓库接口
// 封装对表 `infer_serving_services` 的CRUD与查询操作，支持在事务中使用
type InferServiceRepoInterface interface {
	// Add 新增一条已发布推理服务记录。
	// - ctx: 上下文
	// - tx: 事务/DB句柄
	// - service: 需要持久化的发布服务对象
	// 返回错误信息。
	Add(ctx context.Context, tx *gorm.DB, service *api.InferServicePO) error

	// Delete 删除一条已发布推理服务记录。
	// - ctx: 上下文
	// - tx: 事务/DB句柄
	// - service: 需要删除的发布服务对象（至少包含ID）
	// 返回错误信息。
	Delete(ctx context.Context, tx *gorm.DB, service *api.InferServicePO) error

	// Delete 删除一条在线推理任务时清理服务发布表。
	// - ctx: 上下文
	// - tx: 事务/DB句柄
	// - task_id: 被删除的在线推理任务
	// 返回错误信息。
	DeleteByServingTask(ctx context.Context, tx *gorm.DB, task_id types.UUID) error

	// Update 更新一条已发布推理服务记录。
	// - ctx: 上下文
	// - tx: 事务/DB句柄
	// - service: 需要更新的发布服务对象（至少包含ID）
	// 返回错误信息。
	Update(ctx context.Context, tx *gorm.DB, service *api.InferServicePO) error

	// Get 根据主键ID查询已发布推理服务。
	// - ctx: 上下文
	// - tx: 事务/DB句柄
	// - id: 发布服务ID
	// 返回发布服务对象和错误信息。
	Get(ctx context.Context, tx *gorm.DB, id types.UUID) (*api.InferServicePO, error)

	// List 按过滤条件、分页与排序查询发布服务列表。
	// - ctx: 上下文
	// - tx: 事务/DB句柄
	// - param: 查询参数（包含过滤条件、分页、排序字段）
	// 返回：发布服务列表、满足条件的总数、错误信息。
	List(ctx context.Context, tx *gorm.DB, param api.InferServiceQueryParams) ([]*api.InferServicePO, error)

	// Count 按过滤条件查询发布服务的数量。
	// - ctx: 上下文
	// - tx: 事务/DB句柄
	// - param: 查询参数（包含过滤条件）
	// 返回：满足条件的总数、错误信息。
	Count(ctx context.Context, tx *gorm.DB, param api.InferServiceQueryParams) (int32, error)
}
