// Package repo 模型仓库数据访问层
// 定义模型版本任务相关的数据访问接口，提供数据库操作的抽象层
// 该层负责与数据库的直接交互，实现数据的持久化操作
package repo

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/api"

	"gorm.io/gorm"
)

// ModelRevisionJobRepo 模型版本任务数据访问接口
// 定义模型版本任务相关的所有数据库操作方法
// 支持事务操作，所有方法都接受*gorm.DB参数以支持事务和非事务操作
type ModelRevisionJobRepo interface {
	// BatchDeleteJobsBySourceIDs 根据 source ID 列表批量删除任务
	// 删除指定 source ID 列表关联的所有任务记录
	// 参数:
	//   - ctx: 上下文，用于超时控制和链路追踪
	//   - tx: 数据库连接或事务实例
	//   - sourceIDs: source ID 列表
	// 返回:
	//   - []*api.DeleteFailureItem: 删除失败的任务详情列表
	//   - error: 批量删除失败时的错误信息
	BatchDeleteJobsBySourceIDs(
		ctx context.Context,
		tx *gorm.DB,
		sourceIDs []string,
	) ([]*api.DeleteFailureItem, error)

	// BatchDeleteJobsByRevisionIDs 根据 revision ID 列表批量删除任务
	// 删除指定 revision ID 列表关联的所有任务记录
	// 参数:
	//   - ctx: 上下文，用于超时控制和链路追踪
	//   - tx: 数据库连接或事务实例
	//   - revisionIDs: revision ID 列表
	// 返回:
	//   - []*api.DeleteFailureItem: 删除失败的任务详情列表
	//   - error: 批量删除失败时的错误信息
	BatchDeleteJobsByRevisionIDs(
		ctx context.Context,
		tx *gorm.DB,
		revisionIDs []string,
	) ([]*api.DeleteFailureItem, error)

	// GetSourceIDsByRevisionIDs 根据 revision ID 列表获取对应的 source ID 列表
	// 用于在删除 revision 前获取相关的 source ID，以便删除对应的任务
	// 参数:
	//   - ctx: 上下文，用于超时控制和链路追踪
	//   - tx: 数据库连接或事务实例
	//   - revisionIDs: revision ID 列表
	// 返回:
	//   - []string: source ID 列表
	//   - error: 查询失败时的错误信息
	GetSourceIDsByRevisionIDs(
		ctx context.Context,
		tx *gorm.DB,
		revisionIDs []string,
	) ([]string, error)
}
