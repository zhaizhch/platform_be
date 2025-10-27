// Package repositories 包提供与镜像相关的数据持久化仓库实现
package repositories

import (
	"errors"
	"time"

	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/models"

	"gorm.io/gorm"
)

// OperationRepository 定义了镜像相关异步操作（ImageOperation）的持久化接口
type OperationRepository interface {
	// Create 创建一条操作记录
	Create(operation *models.ImageOperation) error
	// Update 更新操作记录
	Update(operation *models.ImageOperation) error
	// GetByID 根据 ID 查询操作记录
	GetByID(id string) (*models.ImageOperation, error)
	// SetStatus 更新操作记录状态（原 utils.SetOperationStatus 的下沉实现）
	SetStatus(id string, status models.OpStatus) error
	// ListByStatusBefore 按状态查询在指定时间之前创建或启动的操作记录
	ListByStatusBefore(status models.OpStatus, before time.Time) ([]*models.ImageOperation, error)
}

// operationRepository 是基于 gorm 的实现
type operationRepository struct {
	db *gorm.DB
}

// NewOperationRepository 创建 OperationRepository 实例
// 用于初始化镜像操作仓库的 gorm 实现
//
// 参数:
// - db: gorm.DB 句柄，不能为空
//
// 返回值:
// - OperationRepository: 构造完成的操作仓库实现
// - error: db 为空时返回错误，成功时为 nil
//
// 处理流程:
// 1. 校验 db 是否为 nil
// 2. 返回 operationRepository 结构体实例
func NewOperationRepository(db *gorm.DB) (OperationRepository, error) {
	if db == nil {
		return nil, errors.New("nil gorm.DB passed to NewOperationRepository")
	}
	return &operationRepository{db: db}, nil
}

// Create 插入新的操作记录
// 将镜像异步操作写入数据库
//
// 参数:
// - operation: 待创建的操作实体，不能为空
//
// 返回值:
// - error: 插入失败时返回错误，成功时为 nil
//
// 处理流程:
// 1. 直接调用 gorm Create 写入记录
func (r *operationRepository) Create(operation *models.ImageOperation) error {
	return r.db.Create(operation).Error
}

// Update 更新操作记录
// 持久化操作状态或元数据的变更
//
// 参数:
// - operation: 目标操作实体，需包含 ID
//
// 返回值:
// - error: 更新失败时返回错误，成功时为 nil
//
// 处理流程:
// 1. 调用 gorm Save 持久化 operation
func (r *operationRepository) Update(operation *models.ImageOperation) error {
	return r.db.Save(operation).Error
}

// GetByID 查询操作记录
// 根据唯一 ID 返回镜像操作详情
//
// 参数:
// - id: 操作唯一标识
//
// 返回值:
// - *models.ImageOperation: 查询得到的操作实体
// - error: 查询失败时返回错误
//
// 处理流程:
// 1. 构造按 ID 过滤的查询
// 2. 返回查询结果及错误信息
func (r *operationRepository) GetByID(id string) (*models.ImageOperation, error) {
	var operation models.ImageOperation
	err := r.db.Where("id = ?", id).First(&operation).Error
	return &operation, err
}

// SetStatus 更新操作状态
// 根据操作 ID 写入新状态并刷新时间戳
//
// 参数:
// - id: 操作唯一标识
// - status: 目标状态枚举
//
// 返回值:
// - error: 更新失败时返回错误，成功时为 nil
//
// 处理流程:
// 1. 查询操作记录
// 2. 更新状态、更新时间及必要的完成时间
// 3. 调用 Save 持久化变更
func (r *operationRepository) SetStatus(id string, status models.OpStatus) error {
	var operation models.ImageOperation
	if err := r.db.Where("id = ?", id).First(&operation).Error; err != nil {
		return err
	}
	operation.Status = status
	now := time.Now()
	operation.UpdatedAt = &now
	if status == models.Success || status == models.FailedOp {
		operation.CompletedAt = &now
	}
	return r.db.Save(&operation).Error
}

// ListByStatusBefore 返回在指定时间点之前的指定状态的操作记录集合。
// Running 状态使用 started_at 作为判断依据，其余状态使用 created_at。
func (r *operationRepository) ListByStatusBefore(
	status models.OpStatus,
	before time.Time,
) ([]*models.ImageOperation, error) {
	var operations []*models.ImageOperation

	query := r.db.Where("status = ?", status)
	switch status {
	case models.Running:
		query = query.Where("(started_at IS NULL OR started_at < ?)", before)
	case models.Pending:
		query = query.Where("created_at < ?", before)
	default:
		query = query.Where("(updated_at IS NULL OR updated_at < ?)", before)
	}

	if err := query.Find(&operations).Error; err != nil {
		return nil, err
	}
	return operations, nil
}
