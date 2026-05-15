// Package repo 实现了自动容错模块的数据库存取操作。
package repo

import (
	"context"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/faulttolerance/model"

	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// 编译期类型断言：确保 NodeFaultRepo 实现了 NodeFaultRepoInterface 接口
var _ NodeFaultRepoInterface = (*NodeFaultRepo)(nil)

// QueryOrderBy defines supported ordering for Query.
type QueryOrderBy int

const (
	// QueryOrderByCreatedAtDesc orders records by created_at descending.
	QueryOrderByCreatedAtDesc QueryOrderBy = iota
	// QueryOrderByCreatedAtAsc orders records by created_at ascending.
	QueryOrderByCreatedAtAsc
)

// QueryParams 查询故障记录的通用参数。
// 空值表示不对该维度做过滤。
type QueryParams struct {
	// ID 按主键过滤；非 nil 时会追加 WHERE id = ?
	ID *types.UUID
	// IDs 按主键批量过滤；非空时追加 WHERE id IN (?...)；与 ID 可同时生效（AND）。
	IDs []types.UUID

	NodeName   string
	FaultType  *string
	FaultLevel *string
	Statuses   []model.FaultRecordStatus

	// CreatedAtStart 过滤创建时间起点（闭区间），零值表示不限
	CreatedAtStart time.Time
	// CreatedAtEnd 过滤创建时间终点（闭区间），零值表示不限
	CreatedAtEnd time.Time

	// OrderBy 排序字段与方向（仅允许白名单值，避免 SQL 注入）。
	OrderBy QueryOrderBy

	// 分页模式（Page/PageSize > 0 时生效）
	Page     int32
	PageSize int32

	// Limit/Offset 模式（当 Limit > 0 时优先生效）
	Limit  int
	Offset int

	// WithTotal 是否返回总数；为 true 时会额外执行 COUNT。
	WithTotal bool
}

// NodeFaultRepoInterface 定义故障记录仓储接口
// 使用接口设计方便单元测试时注入 Mock 实现
type NodeFaultRepoInterface interface {
	// Query 查询故障记录。
	//
	// 约定：
	//  - total 仅在 q.WithTotal=true 时返回有效值，否则为 0；
	//  - 当 Limit/PageSize 使得返回结果最多 1 条时，未命中返回空 slice，不返回 gorm.ErrRecordNotFound。
	Query(ctx context.Context, q *QueryParams) ([]model.NodeFaultRecord, int64, error)

	// CreateRecord 插入一条新故障事件记录。
	CreateRecord(ctx context.Context, record *model.NodeFaultRecord) error

	// UpdateByID 按主键更新指定记录的一个或多个字段，返回受影响行数。
	//
	// 说明：
	//  - 使用 map 更新，支持将字段清空为零值（例如 error_msg=""）。
	//  - 当 opts.StatusNot!=nil 时，会追加 WHERE status <> ?，用于幂等语义（例如避免重复更新）。
	UpdateByID(
		ctx context.Context,
		id types.UUID,
		fields map[string]interface{},
		opts *UpdateByIDOptions,
	) (int64, error)

	// ReclaimStaleProcessingFaultRecords 将长时间未更新的 PROCESSING 记录退回 PENDING，使用 SKIP LOCKED 避免副本间阻塞。
	ReclaimStaleProcessingFaultRecords(ctx context.Context, limit int, staleBefore time.Time) error

	// ClaimPendingFaultRecordsForProcessing 在事务内 FOR UPDATE SKIP LOCKED 抢占 PENDING 行并置为 PROCESSING。
	ClaimPendingFaultRecordsForProcessing(ctx context.Context, limit int) ([]model.NodeFaultRecord, error)
}

// UpdateByIDOptions UpdateByID 的可选约束条件。
type UpdateByIDOptions struct {
	// StatusNot 若非 nil，则追加 WHERE status <> *StatusNot。
	StatusNot *model.FaultRecordStatus
}

// ==============================
// 仓储实现
// ==============================

// NodeFaultRepo NodeFaultRecord 仓储的具体实现
type NodeFaultRepo struct {
	db *gorm.DB
}

// modelQuery 返回带 ctx 的 NodeFaultRecord 基础查询。
func (r *NodeFaultRepo) modelQuery(ctx context.Context) *gorm.DB {
	return r.db.WithContext(ctx).Model(&model.NodeFaultRecord{})
}

func (r *NodeFaultRepo) applyQueryFilters(query *gorm.DB, q *QueryParams) *gorm.DB {
	if q == nil {
		return query
	}
	if q.ID != nil {
		query = query.Where("id = ?", *q.ID)
	}
	if len(q.IDs) > 0 {
		query = query.Where("id IN ?", q.IDs)
	}
	if q.NodeName != "" {
		query = query.Where("node_name = ?", q.NodeName)
	}
	if q.FaultType != nil {
		query = query.Where("fault_type = ?", *q.FaultType)
	}
	if q.FaultLevel != nil {
		query = query.Where("fault_level = ?", *q.FaultLevel)
	}
	if len(q.Statuses) > 0 {
		query = query.Where("status IN ?", q.Statuses)
	}
	if !q.CreatedAtStart.IsZero() {
		query = query.Where("created_at >= ?", q.CreatedAtStart)
	}
	if !q.CreatedAtEnd.IsZero() {
		query = query.Where("created_at <= ?", q.CreatedAtEnd)
	}
	return query
}

func (r *NodeFaultRepo) applyQueryOrder(query *gorm.DB, q *QueryParams) *gorm.DB {
	orderBy := QueryOrderByCreatedAtDesc
	if q != nil {
		orderBy = q.OrderBy
	}
	switch orderBy {
	case QueryOrderByCreatedAtAsc:
		return query.Order("created_at ASC")
	default:
		return query.Order("created_at DESC")
	}
}

// updateByID 使用 map 更新指定记录（可用于清空零值字段）。
func (r *NodeFaultRepo) updateByID(
	ctx context.Context,
	id types.UUID,
	whereExtra string,
	whereArgs []interface{},
	fields map[string]interface{},
) (int64, error) {
	q := r.modelQuery(ctx).Where("id = ?", id)
	if whereExtra != "" {
		q = q.Where(whereExtra, whereArgs...)
	}
	result := q.Updates(fields)
	if result.Error != nil {
		return 0, result.Error
	}
	return result.RowsAffected, nil
}

// NewNodeFaultRepo 创建 NodeFaultRepo 实例
// 参数 db：已初始化好的 GORM 数据库连接（调用方负责管理连接生命周期）
func NewNodeFaultRepo(db *gorm.DB) *NodeFaultRepo {
	return &NodeFaultRepo{db: db}
}

// CreateRecord 插入新记录。
func (r *NodeFaultRepo) CreateRecord(ctx context.Context, record *model.NodeFaultRecord) error {
	if err := r.db.WithContext(ctx).Create(record).Error; err != nil {
		zap.S().Errorf("NodeFaultRepo.CreateRecord: insert failed for node=%s: %v", record.NodeName, err)
		return err
	}
	return nil
}

// Query queries node fault records by provided filters, ordering and pagination.
func (r *NodeFaultRepo) Query(ctx context.Context, q *QueryParams) ([]model.NodeFaultRecord, int64, error) {
	base := r.applyQueryFilters(r.modelQuery(ctx), q)

	var total int64
	if q != nil && q.WithTotal {
		if err := base.Count(&total).Error; err != nil {
			zap.S().Errorf("NodeFaultRepo.Query: count failed: %v", err)
			return nil, 0, err
		}
	}

	query := r.applyQueryOrder(base, q)

	limit, offset := resolveLimitOffset(q)
	query = query.Limit(limit).Offset(offset)

	var records []model.NodeFaultRecord
	if err := query.Find(&records).Error; err != nil {
		zap.S().Errorf("NodeFaultRepo.Query: query failed: %v", err)
		return nil, 0, err
	}
	return records, total, nil
}

// ReclaimStaleProcessingFaultRecords implements NodeFaultRepoInterface.
func (r *NodeFaultRepo) ReclaimStaleProcessingFaultRecords(
	ctx context.Context,
	limit int,
	staleBefore time.Time,
) error {
	if limit <= 0 {
		limit = 200
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		q := tx.Model(&model.NodeFaultRecord{}).
			Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).
			Where(
				"deleted_at IS NULL AND status = ? AND updated_at < ?",
				model.FaultRecordStatusProcessing,
				staleBefore,
			).
			Order("updated_at ASC").
			Limit(limit)
		var ids []types.UUID
		if err := q.Pluck("id", &ids).Error; err != nil {
			zap.S().Errorf("NodeFaultRepo.ReclaimStaleProcessingFaultRecords: pluck failed: %v", err)
			return err
		}
		if len(ids) == 0 {
			return nil
		}
		if err := tx.Model(&model.NodeFaultRecord{}).Where("id IN ?", ids).Updates(map[string]interface{}{
			"status":                model.FaultRecordStatusPending,
			"processing_claimed_at": nil,
		}).Error; err != nil {
			zap.S().Errorf("NodeFaultRepo.ReclaimStaleProcessingFaultRecords: update failed: %v", err)
			return err
		}
		return nil
	})
}

// ClaimPendingFaultRecordsForProcessing implements NodeFaultRepoInterface.
func (r *NodeFaultRepo) ClaimPendingFaultRecordsForProcessing(
	ctx context.Context,
	limit int,
) ([]model.NodeFaultRecord, error) {
	if limit <= 0 {
		limit = 200
	}
	var records []model.NodeFaultRecord
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		q := tx.Model(&model.NodeFaultRecord{}).
			Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).
			Where("deleted_at IS NULL AND status = ?", model.FaultRecordStatusPending).
			Order("created_at ASC").
			Limit(limit)
		var ids []types.UUID
		if err := q.Pluck("id", &ids).Error; err != nil {
			zap.S().Errorf("NodeFaultRepo.ClaimPendingFaultRecordsForProcessing: pluck failed: %v", err)
			return err
		}
		if len(ids) == 0 {
			return nil
		}
		if err := tx.Model(&model.NodeFaultRecord{}).Where("id IN ?", ids).Updates(map[string]interface{}{
			"status":                model.FaultRecordStatusProcessing,
			"processing_claimed_at": gorm.Expr("CURRENT_TIMESTAMP"),
		}).Error; err != nil {
			zap.S().Errorf("NodeFaultRepo.ClaimPendingFaultRecordsForProcessing: update failed: %v", err)
			return err
		}
		if err := tx.Where("id IN ?", ids).Find(&records).Error; err != nil {
			zap.S().Errorf("NodeFaultRepo.ClaimPendingFaultRecordsForProcessing: find failed: %v", err)
			return err
		}
		return nil
	})
	return records, err
}

// UpdateByID updates a record by primary key and returns affected rows.
func (r *NodeFaultRepo) UpdateByID(
	ctx context.Context,
	id types.UUID,
	fields map[string]interface{},
	opts *UpdateByIDOptions,
) (int64, error) {
	if len(fields) == 0 {
		return 0, nil
	}

	var whereExtra string
	var whereArgs []interface{}
	if opts != nil && opts.StatusNot != nil {
		whereExtra = "status <> ?"
		whereArgs = []interface{}{*opts.StatusNot}
	}

	rows, err := r.updateByID(ctx, id, whereExtra, whereArgs, fields)
	if err != nil {
		zap.S().Errorf("NodeFaultRepo.UpdateByID: failed id=%s, err=%v", id.String(), err)
		return 0, err
	}
	return rows, nil
}

func resolveLimitOffset(q *QueryParams) (limit int, offset int) {
	// limit/offset 模式优先
	if q != nil && q.Limit > 0 {
		return q.Limit, q.Offset
	}

	page := int32(1)
	pageSize := int32(20)
	if q != nil {
		if q.Page > 0 {
			page = q.Page
		}
		if q.PageSize > 0 {
			pageSize = q.PageSize
		}
	}
	return int(pageSize), int((page - 1) * pageSize)
}
