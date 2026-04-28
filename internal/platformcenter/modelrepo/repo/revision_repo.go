// Package repo 模型仓库数据访问层
// 定义模型版本相关的数据访问接口，提供版本管理的数据库操作
package repo

import (
	"context"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/domain"

	"gorm.io/gorm"
)

// 使用 domain 层的统一定义，避免重复定义
// ModelRevisionInfo 现在在 domain 层定义

// ModelRevisionRepo 模型版本数据访问接口
// 定义模型版本相关的所有数据库操作方法
// 支持版本的创建、查询、更新、删除以及版本间的关系管理
// 所有方法都支持事务操作
type ModelRevisionRepo interface {
	// CreateModelRevision 创建模型版本
	// 在数据库中插入新的模型版本记录
	// 参数:
	//   - ctx: 上下文，用于超时控制和链路追踪
	//   - tx: 数据库连接或事务实例
	//   - revision: 要创建的模型版本实体
	// 返回:
	//   - *domain.ModelRevisionEntity: 创建成功的版本实体（包含生成的ID等信息）
	//   - error: 创建失败时的错误信息
	CreateModelRevision(
		ctx context.Context,
		tx *gorm.DB,
		revision *domain.ModelRevisionEntity,
	) (*domain.ModelRevisionEntity, error)

	// GetModelRevisionByID 根据ID获取模型版本
	// 根据版本的唯一标识符查询版本详细信息
	// 参数:
	//   - ctx: 上下文
	//   - tx: 数据库连接或事务实例
	//   - id: 版本的UUID
	// 返回:
	//   - *domain.ModelRevisionEntity: 查询到的版本实体，如果不存在则返回nil
	//   - error: 查询失败时的错误信息
	GetModelRevisionByID(
		ctx context.Context,
		tx *gorm.DB,
		id *types.UUID,
	) (*domain.ModelRevisionEntity, error)

	// GetModelRevisionByIDForShare 根据ID获取模型版本并加共享锁（SELECT FOR SHARE）
	// 用于在事务中读取 revision 时加共享锁，防止并发修改但允许并发读取
	// 锁顺序说明：
	// - 与 worker 的锁顺序一致：先 FOR SHARE 锁 revision，再 FOR UPDATE 锁 model
	// - 用于读取 revision 状态，不修改 revision
	//
	// 参数:
	//   - ctx: 上下文
	//   - tx: 数据库事务实例（必须在事务中调用）
	//   - id: 版本的UUID
	//
	// 返回:
	//   - *domain.ModelRevisionEntity: 查询到的版本实体，如果不存在则返回错误
	//   - error: 查询失败时的错误信息
	GetModelRevisionByIDForShare(
		ctx context.Context,
		tx *gorm.DB,
		id *types.UUID,
	) (*domain.ModelRevisionEntity, error)

	// GetModelRevisionByNameAndModelID 根据模型ID和版本名称获取模型版本
	// 用于验证版本名称在模型内部的唯一性
	// 参数:
	//   - ctx: 上下文
	//   - tx: 数据库连接或事务实例
	//   - modelID: 模型UUID
	//   - name: 版本名称
	// 返回:
	//   - *domain.ModelRevisionEntity: 查询到的版本实体，如果不存在则返回nil
	//   - error: 查询失败时的错误信息
	GetModelRevisionByNameAndModelID(
		ctx context.Context,
		tx *gorm.DB,
		modelID *types.UUID,
		name string,
	) (*domain.ModelRevisionEntity, error)

	// UpdateModelRevision 更新模型版本
	// 更新数据库中已存在的版本记录
	// 参数:
	//   - ctx: 上下文
	//   - tx: 数据库连接或事务实例
	//   - revision: 包含更新信息的版本实体
	// 返回:
	//   - *domain.ModelRevisionEntity: 更新后的版本实体
	//   - error: 更新失败时的错误信息
	UpdateModelRevision(
		ctx context.Context,
		tx *gorm.DB,
		revision *domain.ModelRevisionEntity,
	) (*domain.ModelRevisionEntity, error)

	// DeleteModelRevision 删除模型版本
	// 从数据库中删除指定的版本记录
	// 参数:
	//   - ctx: 上下文
	//   - tx: 数据库连接或事务实例
	//   - id: 要删除的版本UUID
	// 返回:
	//   - error: 删除失败时的错误信息
	DeleteModelRevision(ctx context.Context, tx *gorm.DB, id *types.UUID) error

	// ListModelRevisions 列出模型版本
	// 根据查询条件分页获取模型版本列表
	// 参数:
	//   - ctx: 上下文
	//   - tx: 数据库连接或事务实例
	//   - modelID: 模型ID
	//   - paging: 分页参数（可选）
	// 返回:
	//   - []*domain.ModelRevisionEntity: 版本实体列表
	//   - error: 查询失败时的错误信息
	ListModelRevisions(
		ctx context.Context,
		tx *gorm.DB,
		modelID *types.UUID,
		paging *domain.PagingRequest,
	) ([]*domain.ModelRevisionEntity, error)

	// BatchListModelRevisions 批量列出多个模型的版本
	// 根据模型ID列表批量查询版本，返回按模型ID分组的版本映射
	// 用于优化 N+1 查询问题，一次性查询多个模型的版本
	// 参数:
	//   - ctx: 上下文
	//   - tx: 数据库连接或事务实例
	//   - modelIDs: 模型ID列表
	// 返回:
	//   - map[types.UUID][]*domain.ModelRevisionEntity: 按模型ID分组的版本映射
	//   - error: 查询失败时的错误信息
	BatchListModelRevisions(
		ctx context.Context,
		tx *gorm.DB,
		modelIDs []types.UUID,
	) (map[types.UUID][]*domain.ModelRevisionEntity, error)

	// GetLatestModelRevision 获取模型的最新版本
	// 查询指定模型的最新版本（按创建时间排序的第一个）
	// 参数:
	//   - ctx: 上下文
	//   - tx: 数据库连接或事务实例
	//   - modelID: 模型的UUID
	// 返回:
	//   - *domain.ModelRevisionEntity: 最新的版本实体，如果没有版本则返回nil
	//   - error: 查询失败时的错误信息
	GetLatestModelRevision(ctx context.Context, tx *gorm.DB, modelID *types.UUID) (*domain.ModelRevisionEntity, error)

	// UpdateRevisionState 更新模型版本状态
	// 直接更新数据库中版本记录的状态字段
	// 参数:
	//   - ctx: 上下文
	//   - tx: 数据库连接或事务实例
	//   - revisionID: 版本的UUID
	//   - state: 新的版本状态
	// 返回:
	//   - error: 更新失败时的错误信息
	UpdateRevisionState(
		ctx context.Context,
		tx *gorm.DB,
		revisionID types.UUID,
		state types.RevisionState,
	) error

	// UpdateRevisionStateIfNotIn 条件更新模型版本状态（乐观锁，通用方法）
	// 只有当当前状态不在排除列表中时才更新
	// 使用原子性更新操作：UPDATE ... WHERE id = ? AND state NOT IN (...)
	// 这样可以原子性地完成检查和更新，避免先查询再更新的竞态条件
	// 参数:
	//   - ctx: 上下文
	//   - tx: 数据库连接或事务实例
	//   - revisionID: 版本的UUID
	//   - newState: 新的版本状态
	//   - excludeStates: 要排除的状态列表（如果当前状态在此列表中，则不更新）
	// 返回:
	//   - updated: 是否成功更新（true表示更新成功，false表示当前状态在排除列表中）
	//   - error: 更新失败时的错误信息
	UpdateRevisionStateIfNotIn(
		ctx context.Context,
		tx *gorm.DB,
		revisionID types.UUID,
		newState types.RevisionState,
		excludeStates []types.RevisionState,
	) (bool, error)

	// UpdateRevisionStateIfNotTerminal 条件更新模型版本状态（乐观锁，便捷方法）
	// 只有当当前状态不是终态（AVAILABLE、UNAVAILABLE、DELETING）时才更新
	// 这是 UpdateRevisionStateIfNotIn 的便捷方法，使用默认的终态列表
	// 参数:
	//   - ctx: 上下文
	//   - tx: 数据库连接或事务实例
	//   - revisionID: 版本的UUID
	//   - newState: 新的版本状态
	// 返回:
	//   - updated: 是否成功更新（true表示更新成功，false表示当前状态是终态）
	//   - error: 更新失败时的错误信息
	UpdateRevisionStateIfNotTerminal(
		ctx context.Context,
		tx *gorm.DB,
		revisionID types.UUID,
		newState types.RevisionState,
	) (bool, error)

	// BatchGetModelRevisionQuotaUsages 获取模型版本配额占用情况
	// 查询所有已分配配额的模型版本的配额占用情况
	// 参数:
	//   - ctx: 上下文
	//   - db: 数据库连接实例
	//   - conditions: 查询条件
	// 返回:
	//   - []*domain.ModelRevisionQuotaUsage: 配额占用情况列表
	//   - error: 查询失败时的错误信息
	BatchGetModelRevisionQuotaUsages(
		ctx context.Context,
		db *gorm.DB,
		conditions map[string]interface{},
	) ([]*domain.ModelRevisionQuotaUsage, error)

	// BatchPreCheckRevisionInfo 批量查询模型版本信息
	// 根据版本ID列表批量查询模型版本的详细信息，包括路径、状态和源名称
	// 参数:
	//   - ctx: 上下文
	//   - db: 数据库连接实例
	//   - revisionIDs: 版本ID列表
	//   - includeModel: 是否包含模型信息（usages, language, specs）
	// 返回:
	//   - []*domain.ModelRevisionInfo: 版本信息列表
	//   - error: 查询失败时的错误信息
	BatchPreCheckRevisionInfo(
		ctx context.Context,
		db *gorm.DB,
		revisionIDs []string,
		includeModel bool,
	) ([]*domain.ModelRevisionInfo, error)

	// GetModelIDsByRevisionIDs 根据版本ID列表获取对应的模型ID列表
	// 用于权限检查，批量查询版本对应的模型ID
	// 参数:
	//   - ctx: 上下文
	//   - db: 数据库连接实例
	//   - revisionIDs: 版本ID列表
	// 返回:
	//   - []types.UUID: 模型ID列表
	//   - error: 查询失败时的错误信息
	GetModelIDsByRevisionIDs(
		ctx context.Context,
		db *gorm.DB,
		revisionIDs []string,
	) ([]types.UUID, error)

	// GetModelInfosInGroupByRevisionIDs 根据版本ID列表获取按OwnerType分类的模型信息
	// 用于权限检查，批量查询版本对应的模型信息并按所有者类型分组
	// 参数:
	//   - ctx: 上下文
	//   - db: 数据库连接实例
	//   - revisionIDs: 版本ID列表
	// 返回:
	//   - *domain.ModelInfosByOwnerType: 按OwnerType分类的模型信息
	//   - error: 查询失败时的错误信息
	GetModelInfosInGroupByRevisionIDs(
		ctx context.Context,
		db *gorm.DB,
		revisionIDs []string,
	) (*domain.ModelInfosByOwnerType, error)

	// BatchGetRevisionsByModelIDs 根据模型ID列表批量查询版本ID
	// 用于删除用户模型时，根据模型ID列表获取所有相关的版本ID
	// 参数:
	//   - ctx: 上下文
	//   - tx: 数据库连接或事务实例
	//   - modelIDs: 模型ID列表
	// 返回:
	//   - []string: 版本ID列表
	//   - error: 查询失败时的错误信息
	BatchGetRevisionsByModelIDs(
		ctx context.Context,
		tx *gorm.DB,
		modelIDs []string,
	) ([]string, error)

	// BatchMarkRevisionsAsState 批量标记版本状态
	// 用于分阶段删除，批量更新版本状态为指定状态
	// 参数:
	//   - ctx: 上下文
	//   - tx: 数据库连接或事务实例
	//   - revisionIDs: 版本ID列表
	//   - state: 目标状态
	// 返回:
	//   - error: 标记失败时的错误信息
	BatchMarkRevisionsAsState(
		ctx context.Context,
		tx *gorm.DB,
		revisionIDs []string,
		state types.RevisionState,
	) error

	// GetOrphanedSourceIDs 查询孤立的 source ID
	// 通过将未删除的 revision 和 source 按 SourceID 做 join，找到孤立的 source
	// 参数:
	//   - ctx: 上下文
	//   - tx: 数据库连接或事务实例
	// 返回:
	//   - []string: 孤立的 source ID 列表
	//   - error: 查询失败时的错误信息
	GetOrphanedSourceIDs(
		ctx context.Context,
		tx *gorm.DB,
	) ([]string, error)

	// BatchMarkSourcesAsState 批量标记 source 状态
	// 用于分阶段删除，批量更新 source 状态为指定状态
	// 参数:
	//   - ctx: 上下文
	//   - tx: 数据库连接或事务实例
	//   - sourceIDs: source ID 列表
	//   - state: 目标状态
	// 返回:
	//   - error: 标记失败时的错误信息
	BatchMarkSourcesAsState(
		ctx context.Context,
		tx *gorm.DB,
		sourceIDs []string,
		state types.RevisionSourceState,
	) error

	// BatchDeleteSources 批量删除 source
	// 在事务中批量删除指定的 source ID 列表
	// 参数:
	//   - ctx: 上下文
	//   - tx: 数据库连接或事务实例
	//   - sourceIDs: 要删除的 source ID 列表
	// 返回:
	//   - []*domain.DeleteFailureItem: 删除失败的 source 详情列表
	//   - error: 批量删除失败时的错误信息
	BatchDeleteSources(
		ctx context.Context,
		tx *gorm.DB,
		sourceIDs []string,
	) ([]*domain.DeleteFailureItem, error)

	// BatchDeleteModelRevisions 批量删除模型版本
	// 在事务中批量删除指定的版本ID列表
	// 参数:
	//   - ctx: 上下文
	//   - tx: 数据库连接或事务实例
	//   - revisionIDs: 要删除的版本ID列表
	// 返回:
	//   - []*domain.DeleteFailureItem: 删除失败的版本详情列表
	//   - error: 批量删除失败时的错误信息
	BatchDeleteModelRevisions(
		ctx context.Context,
		tx *gorm.DB,
		revisionIDs []string,
	) ([]*domain.DeleteFailureItem, error)

	// GetModelRevisionStates 获取模型的所有版本状态
	// 查询指定模型的所有活跃版本的状态
	// 参数:
	//   - ctx: 上下文
	//   - tx: 数据库连接或事务实例
	//   - modelID: 模型ID
	// 返回:
	//   - []string: 版本状态列表
	//   - error: 查询失败时的错误信息
	GetModelRevisionStates(
		ctx context.Context,
		tx *gorm.DB,
		modelID types.UUID,
	) ([]string, error)

	// GetModelRevisionStatesForShare 获取模型的所有版本状态并加共享锁（SELECT FOR SHARE）
	// 用于在事务中读取 revision 状态时加共享锁，防止并发修改
	// 参数:
	//   - ctx: 上下文
	//   - tx: 数据库事务实例（必须在事务中调用）
	//   - modelID: 模型ID
	// 返回:
	//   - []string: 版本状态列表
	//   - error: 查询失败时的错误信息
	GetModelRevisionStatesForShare(
		ctx context.Context,
		tx *gorm.DB,
		modelID types.UUID,
	) ([]string, error)

	// GetSourceFileStoragePath 根据 source ID 获取文件存储路径
	// 通过 source ID 查询对应的 FileStoragePath
	// 参数:
	//   - ctx: 上下文
	//   - tx: 数据库连接或事务实例
	//   - sourceID: source 的 UUID
	// 返回:
	//   - string: 文件存储路径（相对路径）
	//   - error: 查询失败时的错误信息
	GetSourceFileStoragePath(
		ctx context.Context,
		tx *gorm.DB,
		sourceID types.UUID,
	) (string, error)

	// ListRevisionsByStateWithSource 根据状态查询 revision，并预加载关联的 source
	// 用于 failover 检查 source 状态
	// 参数:
	//   - ctx: 上下文
	//   - db: 数据库连接实例
	//   - state: 要查询的 revision 状态
	//   - beforeUpdatedAt: 更新时间早于此时间的 revision（为空则不限制）
	// 返回:
	//   - []*domain.ModelRevisionEntity: revision 实体列表（包含关联的 source）
	//   - error: 查询失败时的错误信息
	ListRevisionsByStateWithSource(
		ctx context.Context,
		db *gorm.DB,
		state types.RevisionState,
		beforeUpdatedAt *time.Time,
	) ([]*domain.ModelRevisionEntity, error)

	// ListImportingRevisionsNeedingRecovery 查询 IMPORTING 但需要恢复的 revision
	// 仅返回以下情况：
	// - source_id 为空，或
	// - source 状态为 COMPLETED/FAILED/CANCELED（终态但 revision 仍是 IMPORTING）
	// 可选按 updated_at 过滤，避免刚进入 IMPORTING 的正常任务
	ListImportingRevisionsNeedingRecovery(
		ctx context.Context,
		db *gorm.DB,
		beforeUpdatedAt time.Time,
	) ([]*domain.ModelRevisionEntity, error)

	// ListRevisionsByStateAndTime 根据状态和时间范围查询 revision
	// 用于查询长时间停留在某个状态的 revision
	// 参数:
	//   - ctx: 上下文
	//   - db: 数据库连接实例
	//   - state: 要查询的 revision 状态
	//   - beforeTime: 创建时间早于此时间的 revision
	// 返回:
	//   - []*domain.ModelRevisionEntity: revision 实体列表
	//   - error: 查询失败时的错误信息
	ListRevisionsByStateAndTime(
		ctx context.Context,
		db *gorm.DB,
		state types.RevisionState,
		beforeTime time.Time,
	) ([]*domain.ModelRevisionEntity, error)

	// ListRevisionsByFilters 根据多个条件查询 revision
	// 用于工单等场景，根据导入方法、状态列表和时间范围查询 revision
	// 参数:
	//   - ctx: 上下文
	//   - db: 数据库连接实例
	//   - importMethod: 导入方法（可选，为空则不限制）
	//   - states: 状态列表（可选，为空则不限制）
	//   - sinceTime: 创建时间晚于此时间的 revision（从现在开始向过去的时间跨度）
	// 返回:
	//   - []*domain.ModelRevisionEntity: revision 实体列表（仅包含 id, state, created_at 字段）
	//   - error: 查询失败时的错误信息
	ListRevisionsByFilters(
		ctx context.Context,
		db *gorm.DB,
		importMethod *types.ImportMethod,
		states []types.RevisionState,
		sinceTime time.Time,
	) ([]*domain.ModelRevisionEntity, error)
}
