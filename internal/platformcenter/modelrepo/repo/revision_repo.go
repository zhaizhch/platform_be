// Package repo 模型仓库数据访问层
// 定义模型版本相关的数据访问接口，提供版本管理的数据库操作
package repo

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/domain"

	"gorm.io/gorm"
)

// ModelRevisionQuotaUsage 模型版本配额占用情况
// 用于查询和返回模型版本的配额占用信息
type ModelRevisionQuotaUsage struct {
	RevisionID     string `json:"revision_id"`     // 版本ID
	ModelID        string `json:"model_id"`        // 模型ID
	OrganizationID string `json:"organization_id"` // 组织ID（如果有）
	ProjectID      string `json:"project_id"`      // 项目ID（如果有）
	OwnerID        string `json:"owner_id"`        // 拥有者ID（如果有）
	OwnerType      string `json:"owner_type"`      // 拥有者类型
	TotalSize      int64  `json:"total_size"`      // 总大小（字节）
}

// ModelRevisionPathInfo 模型版本信息（批量查询返回的简化信息）
type ModelRevisionInfo struct {
	RevisionID    string `json:"revision_id"`     // 版本ID
	ModelID       string `json:"model_id"`        // 模型ID
	FileMountPath string `json:"file_mount_path"` // 文件挂载路径
	State         string `json:"state"`           // 版本状态
	SourceName    string `json:"source_name"`     // 源名称（source_model_id 或 upload_model_id）
}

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
	//   - req: 列表查询请求，包含模型ID、状态过滤和分页参数
	// 返回:
	//   - []*domain.ModelRevisionEntity: 版本实体列表
	//   - error: 查询失败时的错误信息
	ListModelRevisions(
		ctx context.Context,
		tx *gorm.DB,
		req *api.ListModelRevisionsRequest,
	) ([]*domain.ModelRevisionEntity, error)

	// // GetModelRevisionsByModelID 根据模型ID获取版本列表
	// // 查询指定模型的所有版本，按创建时间倒序排列
	// // 参数:
	// //   - ctx: 上下文
	// //   - tx: 数据库连接或事务实例
	// //   - modelID: 模型的UUID
	// // 返回:
	// //   - []*domain.ModelRevisionEntity: 该模型的所有版本列表
	// //   - error: 查询失败时的错误信息
	// GetModelRevisionsByModelID(
	// 	ctx context.Context,
	// 	tx *gorm.DB,
	// 	modelID *types.UUID,
	// ) ([]*domain.ModelRevisionEntity, error)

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

	// GetFileStoragePathByModelAndRevision 根据模型ID和版本ID获取文件存储路径
	// 通过模型ID和版本ID查询对应的FileStoragePath
	// 参数:
	//   - ctx: 上下文
	//   - tx: 数据库连接或事务实例
	//   - modelID: 模型的UUID
	//   - revisionID: 版本的UUID
	// 返回:
	//   - string: 文件存储路径
	//   - error: 查询失败时的错误信息
	GetFileStoragePathByModelAndRevision(
		ctx context.Context,
		tx *gorm.DB,
		modelID, revisionID types.UUID,
	) (string, error)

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

	// BatchGetModelRevisionQuotaUsages 获取模型版本配额占用情况
	// 查询所有已分配配额的模型版本的配额占用情况
	// 参数:
	//   - ctx: 上下文
	//   - db: 数据库连接实例
	//   - conditions: 查询条件
	// 返回:
	//   - []*ModelRevisionQuotaUsage: 配额占用情况列表
	//   - error: 查询失败时的错误信息
	BatchGetModelRevisionQuotaUsages(
		ctx context.Context,
		db *gorm.DB,
		conditions map[string]interface{},
	) ([]*ModelRevisionQuotaUsage, error)

	// BatchGetModelRevisionInfo 批量查询模型版本信息
	// 根据版本ID列表批量查询模型版本的详细信息，包括路径、状态和源名称
	// 参数:
	//   - ctx: 上下文
	//   - db: 数据库连接实例
	//   - revisionIDs: 版本ID列表
	// 返回:
	//   - []*ModelRevisionInfo: 版本信息列表
	//   - []string: 未找到的版本ID列表
	//   - error: 查询失败时的错误信息
	BatchGetModelRevisionInfo(
		ctx context.Context,
		db *gorm.DB,
		revisionIDs []string,
	) ([]*ModelRevisionInfo, []string, error)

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
		state types.RevisionSourceStatus,
	) error

	// BatchDeleteSources 批量删除 source
	// 在事务中批量删除指定的 source ID 列表
	// 参数:
	//   - ctx: 上下文
	//   - tx: 数据库连接或事务实例
	//   - sourceIDs: 要删除的 source ID 列表
	// 返回:
	//   - []*api.DeleteFailureItem: 删除失败的 source 详情列表
	//   - error: 批量删除失败时的错误信息
	BatchDeleteSources(
		ctx context.Context,
		tx *gorm.DB,
		sourceIDs []string,
	) ([]*api.DeleteFailureItem, error)

	// BatchDeleteModelRevisions 批量删除模型版本
	// 在事务中批量删除指定的版本ID列表
	// 参数:
	//   - ctx: 上下文
	//   - tx: 数据库连接或事务实例
	//   - revisionIDs: 要删除的版本ID列表
	// 返回:
	//   - []*api.DeleteFailureItem: 删除失败的版本详情列表
	//   - error: 批量删除失败时的错误信息
	BatchDeleteModelRevisions(
		ctx context.Context,
		tx *gorm.DB,
		revisionIDs []string,
	) ([]*api.DeleteFailureItem, error)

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
}
