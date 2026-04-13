// Package repo implements the repository interface.
package repo

import (
	"context"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"

	"gorm.io/gorm"
)

// ServingTaskRepoInterface 在线任务仓库接口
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

	// GetWithInstance 根据主键ID查询任务及其运行时实例信息。
	// 这个方法会关联查询 infer_serving 和 infer_serving_instances 两张表。
	// - ctx: 上下文
	// - tx: 事务/DB句柄
	// - id: 任务ID
	// 返回任务对象（包含实例信息）和错误信息。
	GetWithInstance(ctx context.Context, tx *gorm.DB, id types.UUID) (*api.ServingTaskPO, error)

	// GetBatchByIDs 批量查询指定ID的推理任务，支持组织和项目过滤
	// - ctx: 上下文
	// - tx: 事务/DB句柄
	// - ids: 需要查询的任务ID列表
	// - organizationID: 组织ID（可选，为空时不过滤）
	// - projectID: 项目ID（可选，为空时不过滤）
	// 返回任务对象列表和错误信息
	GetBatchByIDs(
		ctx context.Context,
		tx *gorm.DB,
		ids []types.UUID,
		organizationID, projectID types.UUID,
	) ([]*api.ServingTaskPO, error)

	// List 按过滤条件、分页与排序查询任务列表。
	// - ctx: 上下文
	// - tx: 事务/DB句柄
	// - param: 查询参数（包含过滤条件、分页、排序字段）
	// 返回：任务列表、满足条件的总数、错误信息。
	List(ctx context.Context, tx *gorm.DB, param *api.ServingTaskQueryParams) ([]*api.ServingTaskInfo, int64, error)

	// ReportCountsByState 统计指定范围内按状态分组的推理任务数量（高效单次查询）。
	// - ctx: 上下文
	// - tx: 事务/DB句柄
	// - param: 统计参数（OrgIDs, ProjIDs, QueueIDs, OwnerID, States）
	// 返回：map[string]int64（状态名称 -> 数量）、错误信息。
	ReportCountsByState(ctx context.Context, tx *gorm.DB, param *api.ServingTaskReportParams) (map[string]int64, error)

	// UpdateStatus 更新任务的状态相关字段
	// - ctx: 上下文
	// - tx: 事务/DB句柄
	// - taskID: 任务ID
	// - updates: 需要更新的字段映射
	// 返回错误信息。
	UpdateStatus(ctx context.Context, tx *gorm.DB, taskID types.UUID, updates map[string]interface{}) error

	// GetByJobID 获取指定JobID的推理任务数据库对象。
	// - ctx: 上下文
	// - tx: 事务/DB句柄
	// - jobID: 任务在 JM 的 Job ID
	// 返回任务对象和错误信息。
	GetByJobID(ctx context.Context, tx *gorm.DB, jobID string) (*api.ServingTaskPO, error)

	// FindTaskIDByCustomHostname 按 custom_hostname 与库内 JSON 字段精确匹配查找未删除任务（不做 trim/lower）。
	// excludeTaskID 非空时排除该任务（用于更新场景）。未找到返回空 UUID。
	FindTaskIDByCustomHostname(
		ctx context.Context,
		tx *gorm.DB,
		hostname string,
		excludeTaskID types.UUID,
	) (types.UUID, error)
}

// InferServiceRepoInterface 发布服务仓库接口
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
	DeleteByServingTask(ctx context.Context, tx *gorm.DB, taskID types.UUID) error

	// Update 更新一条已发布推理服务记录。
	// - ctx: 上下文
	// - tx: 事务/DB句柄
	// - service: 需要更新的发布服务对象（至少包含ID）
	// 返回错误信息。
	Update(ctx context.Context, tx *gorm.DB, service *api.InferServicePO) error

	// UpdateFields 更新指定字段，只更新传入的字段，不影响其他字段
	// - ctx: 上下文
	// - tx: 事务/DB句柄
	// - id: 服务ID
	// - updates: 要更新的字段映射
	// 返回错误信息。
	UpdateFields(ctx context.Context, tx *gorm.DB, id types.UUID, updates map[string]interface{}) error

	// DeleteByScope 按范围删除已发布推理服务记录。
	// - ctx: 上下文
	// - tx: 事务/DB句柄
	// - scopeType: 范围类型（组织/项目/队列）
	// - scopeID: 范围ID
	// - isRemoveMember: 是否为删除成员操作
	// - userID: 用户ID
	// 返回错误信息。
	DeleteByScope(
		ctx context.Context,
		tx *gorm.DB,
		scopeType types.OwnerType,
		scopeID types.UUID,
		isRemoveMember bool,
		userID int64,
	) error

	// Get 根据主键ID查询已发布推理服务。
	// - ctx: 上下文
	// - tx: 事务/DB句柄
	// - id: 发布服务ID
	// 返回发布服务对象和错误信息。
	Get(ctx context.Context, tx *gorm.DB, id types.UUID) (*api.InferServicePO, error)

	// GetForUpdate 根据主键ID查询已发布推理服务并加行级锁。
	// - ctx: 上下文
	// - tx: 事务/DB句柄
	// - id: 发布服务ID
	// 返回发布服务对象和错误信息。
	GetForUpdate(ctx context.Context, tx *gorm.DB, id types.UUID) (*api.InferServicePO, error)

	// List 按过滤条件、分页与排序查询发布服务列表。
	// - ctx: 上下文
	// - tx: 事务/DB句柄
	// - param: 查询参数（包含过滤条件、分页、排序字段）
	// 返回：发布服务列表、满足条件的总数、错误信息。
	List(ctx context.Context, tx *gorm.DB, params *api.InferServiceQueryParams) ([]*api.InferServicePO, int64, error)

	// GetByModel 按model_id/state查询发布服务列表总数。
	// - ctx: 上下文
	// - tx: 事务/DB句柄
	// 返回：满足条件的列表、错误信息。
	GetByModel(
		ctx context.Context,
		tx *gorm.DB,
		modelID string,
		state api.InferServiceState,
	) ([]*InferServiceOwnerInfo, error)

	// ReportCounts 统计某个范围内的总数量与指定 owner 的数量（高效单次查询）。
	// - ctx: 上下文
	// - tx: 事务/DB句柄
	// - param: 统计参数（ScopeType, ScopeID, OwnerID）
	// 返回：ownerCount（指定owner的数量）、scopeCount（范围内的总数）、错误信息。
	ReportCounts(ctx context.Context, tx *gorm.DB, param *api.InferServiceReportParams) (int64, int64, error)

	// BatchDelete 批量删除推理服务记录
	// - ctx: 上下文
	// - tx: 事务/DB句柄
	// - ids: 需要删除的服务ID列表
	// 返回：成功删除的ID列表、失败项列表、错误信息
	BatchDelete(
		ctx context.Context,
		tx *gorm.DB,
		ids []types.UUID,
	) ([]types.UUID, []*api.DeleteFailureItem, error)

	// GetBatchByIDs 批量查询指定ID的推理服务，支持组织和项目过滤
	// - ctx: 上下文
	// - tx: 事务/DB句柄
	// - ids: 需要查询的服务ID列表
	// - organizationID: 组织ID（可选，为空时不过滤）
	// - projectID: 项目ID（可选，为空时不过滤）
	// 返回：发布服务对象列表和错误信息
	GetBatchByIDs(
		ctx context.Context,
		tx *gorm.DB,
		ids []types.UUID,
		organizationID, projectID types.UUID,
	) ([]*api.InferServicePO, error)

	// UpdateStateByTaskID 根据推理任务ID批量更新关联的推理服务状态
	// 主要用于批量更新状态，比如在用、停用等
	// - ctx: 上下文
	// - tx: 事务/DB句柄
	// - taskID: 推理任务ID
	// - state: 目标状态
	// 返回错误信息
	UpdateStateByTaskID(
		ctx context.Context,
		tx *gorm.DB,
		taskID types.UUID,
		state api.InferServiceState,
	) error
}

// ServingInstanceRepoInterface 推理服务实例仓库接口
// 封装对表 `infer_serving_instances` 的CRUD与查询操作，支持在事务中使用
type ServingInstanceRepoInterface interface {
	// Add 新增一条推理服务实例记录。
	// - ctx: 上下文
	// - tx: 事务/DB句柄
	// - instance: 需要持久化的实例对象
	// 返回错误信息。
	Add(ctx context.Context, tx *gorm.DB, instance *api.ServingInstancePO) error

	// Delete 删除一条推理服务实例记录。
	// - ctx: 上下文
	// - tx: 事务/DB句柄
	// - instance: 需要删除的实例对象（至少包含ID）
	// 返回错误信息。
	Delete(ctx context.Context, tx *gorm.DB, instance *api.ServingInstancePO) error

	// DeleteByServingID 根据推理任务ID删除对应的实例记录。
	// - ctx: 上下文
	// - tx: 事务/DB句柄
	// - servingID: 推理任务ID
	// 返回错误信息。
	DeleteByServingID(ctx context.Context, tx *gorm.DB, servingID types.UUID) error

	// Update 更新一条推理服务实例记录。
	// - ctx: 上下文
	// - tx: 事务/DB句柄
	// - instance: 需要更新的实例对象（至少包含ID）
	// 返回错误信息。
	Update(ctx context.Context, tx *gorm.DB, instance *api.ServingInstancePO) error

	// Get 根据主键ID查询实例。
	// - ctx: 上下文
	// - tx: 事务/DB句柄
	// - id: 实例ID
	// 返回实例对象和错误信息。
	Get(ctx context.Context, tx *gorm.DB, id types.UUID) (*api.ServingInstancePO, error)

	// GetByServingID 根据推理任务ID查询实例。
	// - ctx: 上下文
	// - tx: 事务/DB句柄
	// - servingID: 推理任务ID
	// 返回实例对象和错误信息。
	GetByServingID(ctx context.Context, tx *gorm.DB, servingID types.UUID) (*api.ServingInstancePO, error)

	// GetForUpdate 根据主键ID查询实例并加行级锁（FOR UPDATE）。
	// 适用于需要在事务中更新记录的场景，避免并发写冲突。
	// - ctx: 上下文
	// - tx: 事务/DB句柄
	// - id: 实例ID
	// 返回实例对象和错误信息。
	GetForUpdate(ctx context.Context, tx *gorm.DB, id types.UUID) (*api.ServingInstancePO, error)

	// UpdateStatus 更新实例的状态相关字段
	// 这个方法专门用于状态变更，只更新指定的字段，不影响其他字段
	// - ctx: 上下文
	// - tx: 事务/DB句柄
	// - servingID: 推理任务ID
	// - updates: 需要更新的字段映射
	// 返回错误信息。
	UpdateStatus(ctx context.Context, tx *gorm.DB, servingID types.UUID, updates map[string]interface{}) error
}

// InferServingEventRepoInterface infer_serving_event 表访问（追加写、Outbox、清理）。
type InferServingEventRepoInterface interface {
	Append(ctx context.Context, tx *gorm.DB, row *api.InferServingEventPO) error
	// ListUnpublishedState 取待投递 STATE 行（按 id 升序，小批量；多实例下可能重复投递，依赖消费者幂等）。
	ListUnpublishedState(ctx context.Context, db *gorm.DB, limit int) ([]*api.InferServingEventPO, error)
	MarkPublished(ctx context.Context, db *gorm.DB, id int64) (int64, error)
	// PurgeActionBefore 删除 ACTION 且 occurred_at < cutoff，限制条数。
	PurgeActionBefore(ctx context.Context, db *gorm.DB, cutoff time.Time, limit int) (int64, error)
	// PurgePublishedStateBefore 删除已投递 STATE 且 occurred_at < cutoff。
	PurgePublishedStateBefore(ctx context.Context, db *gorm.DB, cutoff time.Time, limit int) (int64, error)
	// PurgeStaleUnpublishedStateBefore 删除长期未投递 STATE（毒行），occurred_at < cutoff。
	PurgeStaleUnpublishedStateBefore(ctx context.Context, db *gorm.DB, cutoff time.Time, limit int) (int64, error)
}
