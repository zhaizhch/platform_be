package repo

import (
	"context"
	"time"

	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"

	"gorm.io/gorm"
)

// InferServingEventRepo infer_serving_event 仓库。
type InferServingEventRepo struct{}

// NewInferServingEventRepo 构造函数。
func NewInferServingEventRepo() *InferServingEventRepo {
	return &InferServingEventRepo{}
}

// Append 插入一行事件（与业务同一事务）。
func (r *InferServingEventRepo) Append(ctx context.Context, tx *gorm.DB, row *api.InferServingEventPO) error {
	if tx == nil || row == nil {
		return gorm.ErrInvalidDB
	}
	if row.OccurredAt.IsZero() {
		row.OccurredAt = time.Now().UTC()
	}
	return tx.WithContext(ctx).Create(row).Error
}

// ListUnpublishedState 批量读取待投递 STATE 行。
func (r *InferServingEventRepo) ListUnpublishedState(
	ctx context.Context,
	db *gorm.DB,
	limit int,
) ([]*api.InferServingEventPO, error) {
	if db == nil || limit <= 0 {
		return nil, gorm.ErrInvalidDB
	}
	var rows []*api.InferServingEventPO
	err := db.WithContext(ctx).
		Where("event_category = ? AND published_at IS NULL", api.InferServingEventCategoryState).
		Order("id ASC").
		Limit(limit).
		Find(&rows).Error
	return rows, err
}

// MarkPublished 标记已投递；返回影响行数（0 表示已被他实例处理）。
func (r *InferServingEventRepo) MarkPublished(ctx context.Context, db *gorm.DB, id int64) (int64, error) {
	if db == nil {
		return 0, gorm.ErrInvalidDB
	}
	res := db.WithContext(ctx).Model(&api.InferServingEventPO{}).
		Where("id = ? AND published_at IS NULL", id).
		Update("published_at", time.Now().UTC())
	return res.RowsAffected, res.Error
}

func pluckIDsToDelete(
	ctx context.Context,
	db *gorm.DB,
	limit int,
	conds string,
	args ...interface{},
) ([]int64, error) {
	var ids []int64
	q := db.WithContext(ctx).Model(&api.InferServingEventPO{}).Where(conds, args...).Order("id ASC").Limit(limit)
	if err := q.Pluck("id", &ids).Error; err != nil {
		return nil, err
	}
	return ids, nil
}

// PurgeActionBefore 删除过期 ACTION。
func (r *InferServingEventRepo) PurgeActionBefore(
	ctx context.Context,
	db *gorm.DB,
	cutoff time.Time,
	limit int,
) (int64, error) {
	if db == nil || limit <= 0 {
		return 0, gorm.ErrInvalidDB
	}
	ids, err := pluckIDsToDelete(ctx, db, limit,
		"event_category = ? AND occurred_at < ?", api.InferServingEventCategoryAction, cutoff)
	if err != nil {
		return 0, err
	}
	if len(ids) == 0 {
		return 0, nil
	}
	res := db.WithContext(ctx).Where("id IN ?", ids).Delete(&api.InferServingEventPO{})
	return res.RowsAffected, res.Error
}

// PurgePublishedStateBefore 删除已投递且过期的 STATE。
func (r *InferServingEventRepo) PurgePublishedStateBefore(
	ctx context.Context,
	db *gorm.DB,
	cutoff time.Time,
	limit int,
) (int64, error) {
	if db == nil || limit <= 0 {
		return 0, gorm.ErrInvalidDB
	}
	ids, err := pluckIDsToDelete(ctx, db, limit,
		"event_category = ? AND published_at IS NOT NULL AND occurred_at < ?",
		api.InferServingEventCategoryState, cutoff)
	if err != nil {
		return 0, err
	}
	if len(ids) == 0 {
		return 0, nil
	}
	res := db.WithContext(ctx).Where("id IN ?", ids).Delete(&api.InferServingEventPO{})
	return res.RowsAffected, res.Error
}

// PurgeStaleUnpublishedStateBefore 删除长期未投递的 STATE（毒行）。
func (r *InferServingEventRepo) PurgeStaleUnpublishedStateBefore(
	ctx context.Context,
	db *gorm.DB,
	cutoff time.Time,
	limit int,
) (int64, error) {
	if db == nil || limit <= 0 {
		return 0, gorm.ErrInvalidDB
	}
	ids, err := pluckIDsToDelete(ctx, db, limit,
		"event_category = ? AND published_at IS NULL AND occurred_at < ?",
		api.InferServingEventCategoryState, cutoff)
	if err != nil {
		return 0, err
	}
	if len(ids) == 0 {
		return 0, nil
	}
	res := db.WithContext(ctx).Where("id IN ?", ids).Delete(&api.InferServingEventPO{})
	return res.RowsAffected, res.Error
}
