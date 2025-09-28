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

	// UpdateRevisionSourceStatus 更新模型版本源状态
	// 直接更新数据库中版本源记录的状态字段
	// 参数:
	//   - ctx: 上下文
	//   - tx: 数据库连接或事务实例
	//   - revisionID: 版本的UUID
	//   - status: 新的版本源状态
	// 返回:
	//   - error: 更新失败时的错误信息
	UpdateRevisionSourceStatus(
		ctx context.Context,
		tx *gorm.DB,
		revisionID types.UUID,
		status types.RevisionSourceStatus,
	) error
}
