package repo

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/entity"

	"gorm.io/gorm"
)

// MetricsServiceRepo 实现 MetricsServiceRepo 接口
type MetricsServiceRepo struct{}

// NewMetricsServiceRepo 创建 MetricsServiceRepo 实例
func NewMetricsServiceRepo() MetricsServiceInterface {
	return &MetricsServiceRepo{}
}

// CreateBatch 新增若干条训练任务指标详情记录
func (r *MetricsServiceRepo) CreateBatch(
	ctx context.Context,
	tx *gorm.DB,
	metrics *[]entity.TrainMetricsDetailEntity,
) error {
	return tx.WithContext(ctx).CreateInBatches(metrics, 100).Error
}

// ListMetrics 查询指定训练任务的指标详情。
// 根据参数不同，可以查询:
// 1. 指定训练任务的所有指标详情（通过Count参数）
// 2. 指定训练任务指定步骤范围的指标详情（通过MinStep和MaxStep参数）
// - ctx: 上下文
// - tx: 事务/DB句柄
// - params: 查询参数
// 返回指标详情列表和错误信息。
func (r *MetricsServiceRepo) ListMetrics(
	ctx context.Context,
	tx *gorm.DB,
	params api.TrainMetricsQueryParams,
) ([]*entity.TrainMetricsDetailEntity, error) {
	if params.Count > 0 {
		// 按数量查询最新记录
		return r.listByTrainID(ctx, tx, params.TrainID, params.Count)
	}

	if params.MaxStep < params.MinStep {
		params.MaxStep = -1
	}
	// 按步骤范围查询
	return r.listByTrainIDAndStep(ctx, tx, params.TrainID, params.MinStep, params.MaxStep)
}

// ListByTrainID 查询指定训练任务的所有指标详情
func (r *MetricsServiceRepo) listByTrainID(
	ctx context.Context,
	tx *gorm.DB,
	trainID types.UUID,
	count int64,
) ([]*entity.TrainMetricsDetailEntity, error) {
	var metrics []*entity.TrainMetricsDetailEntity

	query := tx.WithContext(ctx).Where("train_id = ?", trainID)

	// 如果 count 大于 0，则限制返回的记录数
	if count > 0 {
		query = query.Limit(int(count))
	}

	// 按 step 字段升序排列
	query = query.Order("step ASC")

	if err := query.Find(&metrics).Error; err != nil {
		return nil, err
	}

	return metrics, nil
}

// ListByTrainIDAndStep 获取指定训练任务指定步骤范围的指标详情
func (r *MetricsServiceRepo) listByTrainIDAndStep(
	ctx context.Context,
	tx *gorm.DB,
	trainID types.UUID,
	minStep, maxStep float32,
) ([]*entity.TrainMetricsDetailEntity, error) {
	var metrics []*entity.TrainMetricsDetailEntity

	query := tx.WithContext(ctx).Where("train_id = ? AND step >= ?", trainID, minStep)
	// 只有当maxStep >= 0时才添加上限条件 先前已经判断大小关系
	if maxStep >= 0 {
		query = query.Where("step <= ?", maxStep)
	}

	if err := query.Order("step ASC").Find(&metrics).Error; err != nil {
		return nil, err
	}

	return metrics, nil
}
