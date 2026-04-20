// Package repo 实现了自动容错模块的数据库存取操作。
// 包含 NodeFaultRecord 的 CRUD 以及基于时间窗口的故障防抖（去重）逻辑：
// 同一 node_name + fault_type 组合在 15 分钟内或存在 PENDING 记录时，
// 视为重复脉冲并予以丢弃，防止监控告警风暴引发重复驱逐。
package repo

import (
	"context"
	"errors"
	"time"

	"gitlab.bjuci.io/platform-be/internal/platformcenter/faulttolerance/model"

	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// 编译期类型断言：确保 NodeFaultRepo 实现了 NodeFaultRepoInterface 接口
var _ NodeFaultRepoInterface = (*NodeFaultRepo)(nil)

// ==============================
// 常量与接口定义
// ==============================

const (
	// debounceWindow 防抖时间窗口：同一节点相同故障类型在此窗口内只处理一次
	debounceWindow = 15 * time.Minute
)

// NodeFaultRepoInterface 定义故障记录仓储接口
// 使用接口设计方便单元测试时注入 Mock 实现
type NodeFaultRepoInterface interface {
	// CreateRecord 持久化一条新的故障记录
	CreateRecord(ctx context.Context, record *model.NodeFaultRecord) error
	// IsDebounced 检查指定节点+故障类型在防抖窗口内是否已存在记录
	// 返回 true 表示命中防抖规则，应丢弃本次告警
	IsDebounced(ctx context.Context, nodeName string, faultType model.FaultType) (bool, error)
	// UpdateStatus 更新指定记录的处理状态及可选的错误信息
	UpdateStatus(ctx context.Context, id int64, status model.FaultRecordStatus, errMsg string) error
	// UpdateAffectedTargets 更新指定记录关联的受影响 Pod 清单
	UpdateAffectedTargets(ctx context.Context, id int64, targets model.AffectedTargets) error

	// CheckAndCreateRecord 事务级操作：加写锁检查防抖状态，如未防抖则插入数据，解决并发数据冲突
	CheckAndCreateRecord(ctx context.Context, record *model.NodeFaultRecord) (bool, error)
}

// ==============================
// 仓储实现
// ==============================

// NodeFaultRepo NodeFaultRecord 仓储的具体实现
type NodeFaultRepo struct {
	// db GORM 数据库连接，由外部注入
	db *gorm.DB
}

// NewNodeFaultRepo 创建 NodeFaultRepo 实例
// 参数 db：已初始化好的 GORM 数据库连接（调用方负责管理连接生命周期）
func NewNodeFaultRepo(db *gorm.DB) *NodeFaultRepo {
	return &NodeFaultRepo{db: db}
}

// CreateRecord 将一条故障记录写入 node_fault_records 表。
// 使用 GORM 的 Create，主键 ID 由数据库自增生成；
// 创建成功后 record.ID 将被更新为数据库自动生成的值。
func (r *NodeFaultRepo) CreateRecord(ctx context.Context, record *model.NodeFaultRecord) error {
	if err := r.db.WithContext(ctx).Create(record).Error; err != nil {
		return err
	}
	return nil
}

// hitDebounceRule 基于最新一条故障记录判断当前告警是否命中防抖规则。
//
// 防抖规则（任意一条命中即返回 true）：
//  1. 最新记录状态仍处于 PENDING，说明上一次恢复流水线尚未结束（或卡住），
//     此时继续触发会造成重复驱逐/强杀。
//  2. 最新记录的创建时间距今在 debounceWindow 窗口内（如 15 分钟），
//     视为高频连续脉冲或并发重试，予以去重丢弃。
//
// 参数 caller 仅用于日志前缀，便于区分调用来源（IsDebounced / CheckAndCreateRecord）。
// 该方法不访问 DB，仅做纯规则判断，方便上层在普通查询或事务加锁查询后统一复用。
func (r *NodeFaultRepo) hitDebounceRule(caller string, latest *model.NodeFaultRecord) bool {
	if latest.Status == model.FaultRecordStatusPending {
		zap.S().Warnf(
			"%s: debounced (latest status pending), node=%s, faultType=%d, existingID=%d",
			caller, latest.NodeName, latest.FaultType, latest.ID)
		return true
	}
	if age := time.Since(latest.CreatedAt); age < debounceWindow {
		zap.S().Warnf(
			"%s: debounced (within %v window), node=%s, faultType=%d, existingID=%d, age=%v, status=%s",
			caller, debounceWindow, latest.NodeName, latest.FaultType, latest.ID, age, latest.Status)
		return true
	}
	return false
}

// IsDebounced 基于防抖规则判断当前告警是否应被丢弃。
// 防抖规则详见 hitDebounceRule；此方法仅负责以普通查询拉取最新记录并委托规则判断。
//
// 实现细节：
// - 通过倒序查询（ORDER BY created_at DESC LIMIT 1）获取最新一条记录。
// - 若无匹配记录（gorm.ErrRecordNotFound），说明首次告警，不应防抖，返回 false。
func (r *NodeFaultRepo) IsDebounced(ctx context.Context, nodeName string, faultType model.FaultType) (bool, error) {
	var latest model.NodeFaultRecord

	err := r.db.WithContext(ctx).
		Where("node_name = ? AND fault_type = ?", nodeName, faultType).
		Order("created_at DESC").
		First(&latest).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return false, nil
		}
		zap.S().Errorf("NodeFaultRepo.IsDebounced: failed to query latest record, node=%s, faultType=%d, err=%v",
			nodeName, faultType, err)
		return false, err
	}

	return r.hitDebounceRule("NodeFaultRepo.IsDebounced", &latest), nil
}

// UpdateStatus 更新指定 ID 故障记录的处理状态。
// 参数 errMsg：处理失败时记录错误信息；成功时传入空字符串即可。
//
// 注意：使用 map 而非 struct 更新，确保 error_msg="" 时能将数据库字段真正清空，
// 避免 GORM 对结构体零值字段的默认跳过行为。
func (r *NodeFaultRepo) UpdateStatus(
	ctx context.Context,
	id int64,
	status model.FaultRecordStatus,
	errMsg string,
) error {
	result := r.db.WithContext(ctx).
		Model(&model.NodeFaultRecord{}).
		Where("id = ?", id).
		Updates(map[string]interface{}{
			"status":    status,
			"error_msg": errMsg,
		})

	if result.Error != nil {
		zap.S().Errorf("NodeFaultRepo.UpdateStatus: failed to update status, id=%d, status=%s, err=%v",
			id, status, result.Error)
		return result.Error
	}
	return nil
}

// UpdateAffectedTargets 更新指定 ID 故障记录关联的受影响 Pod 清单。
// 此方法在容错引擎完成 Pod 检索后异步调用，将实际干预的 Pod 列表持久化以便审计。
func (r *NodeFaultRepo) UpdateAffectedTargets(ctx context.Context, id int64, targets model.AffectedTargets) error {
	result := r.db.WithContext(ctx).
		Model(&model.NodeFaultRecord{}).
		Where("id = ?", id).
		Update("affected_targets", targets)

	if result.Error != nil {
		zap.S().Errorf("NodeFaultRepo.UpdateAffectedTargets: failed to update targets, id=%d, err=%v",
			id, result.Error)
		return result.Error
	}
	return nil
}

// CheckAndCreateRecord 在单一数据库事务中原子性地加锁、校验防抖规则并写入记录。
// 返回 (debounced=true, nil) 代表触发防抖已被拦截；(false, nil) 代表插入成功。
func (r *NodeFaultRepo) CheckAndCreateRecord(
	ctx context.Context,
	record *model.NodeFaultRecord,
) (debounced bool, err error) {
	err = r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var latest model.NodeFaultRecord

		// 1. 根据节点名和故障类型拉取最新记录，并施加 FOR UPDATE 排他写锁，阻塞并发同参数读写
		qErr := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("node_name = ? AND fault_type = ?", record.NodeName, record.FaultType).
			Order("created_at DESC").
			First(&latest).Error

		if qErr != nil && !errors.Is(qErr, gorm.ErrRecordNotFound) {
			zap.S().
				Errorf("NodeFaultRepo.CheckAndCreateRecord: select for update failed for node=%s: %v", record.NodeName, qErr)
			return qErr
		}

		// 2. 如果查到了过往记录，复用统一的防抖规则进行判断
		//    命中防抖规则时直接终止当前流，不执行插入，正常提交空事务
		if qErr == nil && r.hitDebounceRule("NodeFaultRepo.CheckAndCreateRecord", &latest) {
			debounced = true
			return nil
		}

		// 3. 不在防抖窗口内（或者是首次告警），安全执行写入持久化操作
		if cErr := tx.Create(record).Error; cErr != nil {
			zap.S().Errorf("NodeFaultRepo.CheckAndCreateRecord: insert failed for node=%s: %v", record.NodeName, cErr)
			return cErr
		}
		return nil
	})

	return debounced, err
}
