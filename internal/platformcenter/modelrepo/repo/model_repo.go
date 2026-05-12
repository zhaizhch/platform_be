// Package repo 模型仓库数据访问层
// 定义模型和版本相关的数据访问接口，提供数据库操作的抽象层
// 该层负责与数据库的直接交互，实现数据的持久化操作
package repo

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/domain"

	"gorm.io/gorm"
)

// ModelRepo 模型数据访问接口
// 定义模型相关的所有数据库操作方法
// 支持事务操作，所有方法都接受*gorm.DB参数以支持事务和非事务操作
type ModelRepo interface {
	// CreateModel 创建模型
	// 在数据库中插入新的模型记录
	// 参数:
	//   - ctx: 上下文，用于超时控制和链路追踪
	//   - tx: 数据库连接或事务实例
	//   - model: 要创建的模型实体
	// 返回:
	//   - *domain.ModelEntity: 创建成功的模型实体（包含生成的ID等信息）
	//   - error: 创建失败时的错误信息
	CreateModel(ctx context.Context, tx *gorm.DB, model *domain.ModelEntity) (*domain.ModelEntity, error)

	// GetModelByID 根据ID获取模型
	// 根据模型的唯一标识符查询模型详细信息
	// 参数:
	//   - ctx: 上下文
	//   - tx: 数据库连接或事务实例
	//   - id: 模型的UUID
	// 返回:
	//   - *domain.ModelEntity: 查询到的模型实体，如果不存在则返回nil
	//   - error: 查询失败时的错误信息
	GetModelByID(ctx context.Context, tx *gorm.DB, id *types.UUID) (*domain.ModelEntity, error)

	// GetModelByIDForUpdate 根据ID获取模型并加行级锁（SELECT FOR UPDATE）
	// 用于在事务中锁定 model 行，防止并发更新导致的竞态条件
	// 参数:
	//   - ctx: 上下文
	//   - tx: 数据库事务实例（必须在事务中调用）
	//   - id: 模型的UUID
	// 返回:
	//   - *domain.ModelEntity: 查询到的模型实体，如果不存在则返回错误
	//   - error: 查询失败时的错误信息
	GetModelByIDForUpdate(ctx context.Context, tx *gorm.DB, id *types.UUID) (*domain.ModelEntity, error)

	// UpdateModel 更新模型
	// 更新数据库中已存在的模型记录
	// 参数:
	//   - ctx: 上下文
	//   - tx: 数据库连接或事务实例
	//   - model: 包含更新信息的模型实体
	// 返回:
	//   - *domain.ModelEntity: 更新后的模型实体
	//   - error: 更新失败时的错误信息
	UpdateModel(ctx context.Context, tx *gorm.DB, model *domain.ModelEntity) (*domain.ModelEntity, error)

	// DeleteModel 删除模型
	// 从数据库中删除指定的模型记录
	// 参数:
	//   - ctx: 上下文
	//   - tx: 数据库连接或事务实例
	//   - id: 要删除的模型UUID
	// 返回:
	//   - error: 删除失败时的错误信息
	DeleteModel(ctx context.Context, tx *gorm.DB, id *types.UUID) error

	// ListModels 列出模型
	// 根据查询条件分页获取模型列表
	// 参数:
	//   - ctx: 上下文
	//   - tx: 数据库连接或事务实例
	//   - scopeConditions: 权限范围条件map（用于权限控制）
	//   - filterConditions: 业务过滤条件map（用于业务筛选）
	//   - pageNo: 页码，从1开始
	//   - pageSize: 每页大小
	//   - sort: 排序字段
	//   - order: 排序方向(ASC/DESC)
	// 返回:
	//   - []*domain.ModelEntity: 模型实体列表
	//   - int64: 符合条件的总记录数
	//   - error: 查询失败时的错误信息
	ListModels(
		ctx context.Context,
		tx *gorm.DB,
		scopeConditions interface{}, filterConditions map[string]interface{},
		pageNo, pageSize int32,
		sort, order string,
	) ([]*domain.ModelEntity, int64, error)

	// GetModelByName 根据名称获取模型
	// 根据模型名称查询模型信息，用于名称唯一性检查
	// 参数:
	//   - ctx: 上下文
	//   - tx: 数据库连接或事务实例
	//   - name: 模型名称
	// 返回:
	//   - *domain.ModelEntity: 查询到的模型实体，如果不存在则返回nil
	//   - error: 查询失败时的错误信息
	GetModelByName(ctx context.Context, tx *gorm.DB, name string) (*domain.ModelEntity, error)

	// GetModelByNameAndProject 根据名称和项目ID获取模型
	// 根据模型名称和项目ID查询模型信息，用于项目内名称唯一性检查
	// 参数:
	//   - ctx: 上下文
	//   - tx: 数据库连接或事务实例
	//   - name: 模型名称
	//   - projectID: 项目ID
	// 返回:
	//   - *domain.ModelEntity: 查询到的模型实体，如果不存在则返回nil
	//   - error: 查询失败时的错误信息
	GetModelByNameAndProject(
		ctx context.Context,
		tx *gorm.DB,
		name string,
		projectID string,
	) (*domain.ModelEntity, error)

	// BatchGetUserModelsInProjects 批量查询用户在指定项目中的所有模型
	// 用于删除用户模型时的批量查询，获取所有需要删除的模型ID
	// 参数:
	//   - ctx: 上下文
	//   - tx: 数据库连接或事务实例
	//   - userID: 用户ID
	//   - projectIDs: 项目ID列表（UUID格式）
	// 返回:
	//   - []string: 模型ID列表
	//   - error: 查询失败时的错误信息
	BatchGetUserModelsInProjects(
		ctx context.Context,
		tx *gorm.DB,
		userID int64,
		projectIDs []types.UUID,
	) ([]string, error)

	// BatchGetModelsInProjects 批量查询指定项目中的所有模型
	// 用于删除项目所有模型时的批量查询，获取所有需要删除的模型ID
	// 参数:
	//   - ctx: 上下文
	//   - tx: 数据库连接或事务实例
	//   - projectIDs: 项目ID列表（UUID格式）
	// 返回:
	//   - []string: 模型ID列表
	//   - error: 查询失败时的错误信息
	BatchGetModelsInProjects(
		ctx context.Context,
		tx *gorm.DB,
		projectIDs []types.UUID,
	) ([]string, error)

	// BatchGetUserModelsInOrgs 批量查询用户在指定组织中的所有模型
	// 用于删除用户模型时的批量查询，获取所有需要删除的模型ID
	// 参数:
	//   - ctx: 上下文
	//   - tx: 数据库连接或事务实例
	//   - userID: 用户ID
	//   - orgIDs: 组织ID列表（UUID格式）
	// 返回:
	//   - []string: 模型ID列表
	//   - error: 查询失败时的错误信息
	BatchGetUserModelsInOrgs(
		ctx context.Context,
		tx *gorm.DB,
		userID int64,
		orgIDs []types.UUID,
	) ([]string, error)

	// BatchGetModelsInOrgs 批量查询指定组织中的所有模型
	// 用于删除组织所有模型时的批量查询，获取所有需要删除的模型ID
	// 参数:
	//   - ctx: 上下文
	//   - tx: 数据库连接或事务实例
	//   - orgIDs: 组织ID列表（UUID格式）
	// 返回:
	//   - []string: 模型ID列表
	//   - error: 查询失败时的错误信息
	BatchGetModelsInOrgs(
		ctx context.Context,
		tx *gorm.DB,
		orgIDs []types.UUID,
	) ([]string, error)

	// BatchGetUserAllModels 批量查询用户的所有模型
	// 用于删除用户所有模型时的批量查询，获取所有需要删除的模型ID
	// 参数:
	//   - ctx: 上下文
	//   - tx: 数据库连接或事务实例
	//   - userID: 用户ID
	// 返回:
	//   - []string: 模型ID列表
	//   - error: 查询失败时的错误信息
	BatchGetUserAllModels(
		ctx context.Context,
		tx *gorm.DB,
		userID int64,
	) ([]string, error)

	// BatchDeleteModels 批量删除模型
	// 在事务中批量删除指定的模型ID列表
	// 参数:
	//   - ctx: 上下文
	//   - tx: 数据库连接或事务实例
	//   - modelIDs: 要删除的模型ID列表
	// 返回:
	//   - []*domain.DeleteFailureItem: 删除失败的模型详情列表
	//   - error: 批量删除失败时的错误信息
	BatchDeleteModels(
		ctx context.Context,
		tx *gorm.DB,
		modelIDs []string,
	) ([]*domain.DeleteFailureItem, error)

	// BatchMarkModelsAsState 批量标记模型状态
	// 在事务中批量更新指定模型的状态
	// 参数:
	//   - ctx: 上下文
	//   - tx: 数据库连接或事务实例
	//   - modelIDs: 要更新状态的模型ID列表
	//   - state: 目标状态
	// 返回:
	//   - []*domain.DeleteFailureItem: 更新失败的模型详情列表
	//   - error: 批量更新失败时的错误信息
	BatchMarkModelsAsState(
		ctx context.Context,
		tx *gorm.DB,
		modelIDs []string,
		state types.ModelState,
	) ([]*domain.DeleteFailureItem, error)

	// UpdateModelState 更新单个模型状态
	// 在事务中更新指定模型的状态
	// 参数:
	//   - ctx: 上下文
	//   - tx: 数据库连接或事务实例
	//   - modelID: 模型ID
	//   - state: 目标状态
	// 返回:
	//   - error: 更新失败时的错误信息
	UpdateModelState(
		ctx context.Context,
		tx *gorm.DB,
		modelID types.UUID,
		state types.ModelState,
	) error

	// CountPrivateModelsInScope 统计指定可见范围内的私人模型数量（owner_id = userID）
	CountPrivateModelsInScope(
		ctx context.Context,
		tx *gorm.DB,
		scopeConditions interface{},
		userID int64,
	) (int64, error)

	// CountSharedModelsInScope 统计指定可见范围内的共享模型数量（平台/组织/项目共享）
	CountSharedModelsInScope(
		ctx context.Context,
		tx *gorm.DB,
		scopeConditions interface{},
	) (int64, error)

	// ListModelsWithoutRevisions 查询没有 revision 的 model
	// 用于 failover 检查 model 是否创建失败
	// 参数:
	//   - ctx: 上下文
	//   - db: 数据库连接实例
	// 返回:
	//   - []*domain.ModelEntity: 没有 revision 的 model 列表
	//   - error: 查询失败时的错误信息
	ListModelsWithoutRevisions(
		ctx context.Context,
		db *gorm.DB,
	) ([]*domain.ModelEntity, error)

	// DeleteRecommendationsForModel 删除模型对应的 recommendations 行（硬删除）
	DeleteRecommendationsForModel(ctx context.Context, tx *gorm.DB, modelID types.UUID) error

	// UpsertModelRecommendation 按 (recommend_type, entity_id) 插入或更新推荐运营记录
	UpsertModelRecommendation(ctx context.Context, tx *gorm.DB, rec *domain.RecommendationEntity) error

	// HasAtLeastPlatformModelsWithRecommendScore 判断平台共享且 recommend_score!=0 的模型数是否达到阈值（可排除某一 id）
	HasAtLeastPlatformModelsWithRecommendScore(
		ctx context.Context,
		tx *gorm.DB,
		excludeID *types.UUID,
		minRequired int,
	) (bool, error)

	// ListPlatformRecommendedModels 平台共享模型的推荐列表（见设计 ListRecommendedModels）
	ListPlatformRecommendedModels(
		ctx context.Context,
		tx *gorm.DB,
		mode string,
		topK, topN int,
		pageNo, pageSize int32,
		filterConditions map[string]interface{},
	) ([]*domain.RecommendedModelRow, int64, error)

	// PlatformTopRecommendModelIDSet 首推 TopK 的 model id 集合（得分序 + recommended_at 兜底）
	PlatformTopRecommendModelIDSet(ctx context.Context, tx *gorm.DB, topK int) (map[string]struct{}, error)

	// PlatformGeneralRecommendModelIDSet 一般推荐 TopN 的 model id 集合（仅按得分排序）
	PlatformGeneralRecommendModelIDSet(ctx context.Context, tx *gorm.DB, topN int) (map[string]struct{}, error)
}
